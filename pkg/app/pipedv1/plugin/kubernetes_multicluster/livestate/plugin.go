// Copyright 2025 The PipeCD Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package livestate

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.uber.org/zap"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/pipe-cd/piped-plugin-sdk-go/diff"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/provider"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/toolregistry"
)

type Plugin struct{}

func (p Plugin) GetLivestate(ctx context.Context, pluginCfg *kubeconfig.KubernetesPluginConfig, deployTargets []*sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig], input *sdk.GetLivestateInput[kubeconfig.KubernetesApplicationSpec]) (*sdk.GetLivestateResponse, error) {
	cfg, err := input.Request.DeploymentSource.AppConfig()
	if err != nil {
		input.Logger.Error("Failed to load application config", zap.Error(err))
		return nil, err
	}
	pluginCfg.SetHelmChartInsecure(cfg.Spec.Input.HelmChart)

	logger := input.Logger

	type targetConfig struct {
		deployTarget *sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]
		multiTarget  *kubeconfig.KubernetesMultiTarget
	}

	deployTargetMap := make(map[string]*sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig], 0)
	targetConfigs := make([]targetConfig, 0, len(deployTargets))

	// prevent the deployment when its deployTarget is not found in the piped config
	for _, target := range deployTargets {
		deployTargetMap[target.Name] = target
	}

	// If no multi-targets are specified, sync to all deploy targets.
	if len(cfg.Spec.Input.MultiTargets) == 0 {
		for _, dt := range deployTargets {
			targetConfigs = append(targetConfigs, targetConfig{
				deployTarget: dt,
				multiTarget:  nil,
			})
		}
	} else {
		// Sync to the specified multi-targets.
		for _, multiTarget := range cfg.Spec.Input.MultiTargets {
			dt, ok := deployTargetMap[multiTarget.Target.Name]
			if !ok {
				logger.Info("Ignore multi target '%s': not matched any deployTarget", zap.String("multiTargetName", multiTarget.Target.Name))
				continue
			}

			targetConfigs = append(targetConfigs, targetConfig{
				deployTarget: dt,
				multiTarget:  &multiTarget,
			})
		}
	}

	// TODO: find the way to hold the tool registry and loader in the plugin.
	// Currently, we create them every time the stage is executed because we can't pass input.Client.toolRegistry to the plugin when starting the plugin.
	toolRegistry := toolregistry.NewRegistry(input.Client.ToolRegistry())

	liveStates := make([]sdk.ApplicationLiveState, 0, len(targetConfigs))
	syncStates := make([]sdk.ApplicationSyncState, 0, len(targetConfigs))
	for _, tc := range targetConfigs {
		// Get the kubectl tool path.
		kubectlPath, err := toolRegistry.Kubectl(ctx, cfg.Spec.Input.KubectlVersionFor(tc.deployTarget.Config, tc.multiTarget))
		if err != nil {
			input.Logger.Error("Failed to get kubectl tool", zap.Error(err))
			return nil, err
		}

		// Create the kubectl wrapper for the target cluster.
		kubectl := provider.NewKubectl(kubectlPath)

		namespacedLiveResources, clusterScopedLiveResources, err := provider.GetLiveResources(ctx, kubectl, tc.deployTarget.Config.KubeConfigPath, input.Request.ApplicationID)
		if err != nil {
			input.Logger.Error("Failed to get live resources", zap.Error(err))
			return nil, err
		}

		// Filter live resources by include/exclude rules from the deploy target's AppStateInformer config.
		informer := tc.deployTarget.Config.AppStateInformer
		liveState := p.makeAppLivestate(
			filterByAppStateInformer(namespacedLiveResources, informer),
			filterByAppStateInformer(clusterScopedLiveResources, informer),
			tc.deployTarget,
		)
		liveStates = append(liveStates, liveState)

		liveManifests := make([]provider.Manifest, 0, len(namespacedLiveResources)+len(clusterScopedLiveResources))
		liveManifests = append(liveManifests, namespacedLiveResources...)
		liveManifests = append(liveManifests, clusterScopedLiveResources...)

		manifests, err := p.loadManifests(ctx, input, cfg.Spec, provider.NewLoader(toolRegistry), input.Logger, tc.multiTarget)
		if err != nil {
			input.Logger.Error("Failed to load manifests", zap.Error(err))
			return nil, err
		}

		syncState, err := p.makeAppSyncState(liveManifests, manifests, tc.deployTarget, input.Request.DeploymentSource.CommitHash, logger)
		if err != nil {
			input.Logger.Error("Failed to make app sync state", zap.Error(err), zap.String("deployTarget", tc.deployTarget.Name))
			return nil, err
		}
		syncStates = append(syncStates, syncState)
	}

	appLiveState := sdk.ApplicationLiveState{}
	for _, ls := range liveStates {
		appLiveState.Resources = append(appLiveState.Resources, ls.Resources...)
	}

	appSyncState := sdk.ApplicationSyncState{}
	for _, ss := range syncStates {
		appSyncState.Reason = fmt.Sprintf("%s\n%s", appSyncState.Reason, ss.Reason)
		appSyncState.ShortReason = fmt.Sprintf("%s\n%s", appSyncState.ShortReason, ss.ShortReason)
	}
	appSyncState.Status = calculateSyncStatus(syncStates)

	return &sdk.GetLivestateResponse{
		LiveState: appLiveState,
		SyncState: appSyncState,
	}, nil
}

func (p Plugin) makeAppLivestate(namespacedLiveResources, clusterScopedLiveResources []provider.Manifest, dt *sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]) sdk.ApplicationLiveState {
	resourceStates := make([]sdk.ResourceState, 0, len(namespacedLiveResources)+len(clusterScopedLiveResources))
	for _, m := range namespacedLiveResources {
		resourceStates = append(resourceStates, m.ToResourceState(dt.Name))
	}
	for _, m := range clusterScopedLiveResources {
		resourceStates = append(resourceStates, m.ToResourceState(dt.Name))
	}

	return sdk.ApplicationLiveState{
		Resources: resourceStates,
	}
}

func (p Plugin) makeAppSyncState(liveManifests, gitManifests []provider.Manifest, dt *sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig], commit string, logger *zap.Logger) (sdk.ApplicationSyncState, error) {
	// Filter out resources annotated to be ignored from drift detection.
	diffResult, err := provider.DiffList(
		filterIgnoringManifests(liveManifests),
		filterIgnoringManifests(gitManifests),
		logger,
		diff.WithEquateEmpty(),
		diff.WithIgnoreAddingMapKeys(),
		diff.WithCompareNumberAndNumericString(),
	)
	if err != nil {
		return sdk.ApplicationSyncState{}, err
	}

	filterDiffByAppStateInformer(diffResult, dt.Config.AppStateInformer)

	return calculateSyncState(diffResult, commit, dt), nil
}

// filterIgnoringManifests removes manifests that are annotated to be excluded from drift detection.
// Resources with the annotation pipecd.dev/ignore-drift-detection=true are skipped.
func filterIgnoringManifests(manifests []provider.Manifest) []provider.Manifest {
	out := make([]provider.Manifest, 0, len(manifests))
	for _, m := range manifests {
		if m.GetAnnotations()[provider.LabelIgnoreDriftDirection] == provider.IgnoreDriftDetectionTrue {
			continue
		}
		out = append(out, m)
	}
	return out
}

// filterByAppStateInformer returns only the manifests watched by the AppStateInformer config of the deploy target.
func filterByAppStateInformer(manifests []provider.Manifest, informer kubeconfig.KubernetesAppStateInformer) []provider.Manifest {
	out := make([]provider.Manifest, 0, len(manifests))
	for _, m := range manifests {
		if isWatched(m, informer, matchesResourceMatcher) {
			out = append(out, m)
		}
	}
	return out
}

// filterDiffByAppStateInformer removes the resources that are not watched from the diff.
// It works on the diff, not on the compared manifests, because the cluster can return a resource
// in another API version than the one in Git. Filtering both sides on their own could then remove
// only one of them, and the resource would be reported as added or deleted.
func filterDiffByAppStateInformer(result *provider.DiffListResult, informer kubeconfig.KubernetesAppStateInformer) {
	// A missing resource is only known from Git, and the cluster could return it in another version.
	// So only the group of its API version is compared.
	result.Adds = slices.DeleteFunc(result.Adds, func(m provider.Manifest) bool {
		return !isWatched(m, informer, matchesGroupKind)
	})
	result.Deletes = filterByAppStateInformer(result.Deletes, informer)
	result.Changes = slices.DeleteFunc(result.Changes, func(c provider.DiffListChange) bool {
		return !isWatched(c.Old, informer, matchesResourceMatcher)
	})
}

// isWatched returns true if the manifest is watched by the given AppStateInformer config.
// A resource matching any entry of ExcludeResources is not watched.
// If IncludeResources is set, only the resources matching at least one of its entries are watched.
func isWatched(m provider.Manifest, informer kubeconfig.KubernetesAppStateInformer, matches func(provider.Manifest, kubeconfig.KubernetesResourceMatcher) bool) bool {
	matchesManifest := func(matcher kubeconfig.KubernetesResourceMatcher) bool {
		return matches(m, matcher)
	}
	if slices.ContainsFunc(informer.ExcludeResources, matchesManifest) {
		return false
	}
	return len(informer.IncludeResources) == 0 || slices.ContainsFunc(informer.IncludeResources, matchesManifest)
}

// matchesResourceMatcher returns true if the manifest matches the given resource matcher.
// An empty APIVersion or Kind in the matcher acts as a wildcard for that field.
func matchesResourceMatcher(m provider.Manifest, matcher kubeconfig.KubernetesResourceMatcher) bool {
	if matcher.APIVersion != "" && m.APIVersion() != matcher.APIVersion {
		return false
	}
	if matcher.Kind != "" && m.Kind() != matcher.Kind {
		return false
	}
	return true
}

// matchesGroupKind works like matchesResourceMatcher, but ignores the version of the API group.
func matchesGroupKind(m provider.Manifest, matcher kubeconfig.KubernetesResourceMatcher) bool {
	if matcher.APIVersion != "" && apiGroup(m.APIVersion()) != apiGroup(matcher.APIVersion) {
		return false
	}
	return matcher.Kind == "" || m.Kind() == matcher.Kind
}

// apiGroup returns the group of an API version. It is empty for the core group, such as in "v1".
func apiGroup(apiVersion string) string {
	group, _, found := strings.Cut(apiVersion, "/")
	if !found {
		return ""
	}
	return group
}

func calculateSyncState(diffResult *provider.DiffListResult, commit string, dt *sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]) sdk.ApplicationSyncState {
	if diffResult.NoChanges() {
		return sdk.ApplicationSyncState{
			Status:      sdk.ApplicationSyncStateSynced,
			ShortReason: "",
			Reason:      "",
		}
	}

	total := len(diffResult.Adds) + len(diffResult.Deletes) + len(diffResult.Changes)
	shortReason := fmt.Sprintf("There are %d manifests not synced (%d adds, %d deletes, %d changes)",
		total,
		len(diffResult.Adds),
		len(diffResult.Deletes),
		len(diffResult.Changes),
	)

	if len(commit) > 7 {
		commit = commit[:7]
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Diff between the defined state in Git at commit %s and actual state in cluster: %s\n\n", commit, dt.Name)
	b.WriteString("--- Actual   (LiveState)\n+++ Expected (Git)\n\n")

	details := diffResult.Render(provider.DiffRenderOptions{
		MaskSecret:          true,
		MaskConfigMap:       true,
		MaxChangedManifests: 3,
	})
	b.WriteString(details)

	return sdk.ApplicationSyncState{
		Status:      sdk.ApplicationSyncStateOutOfSync,
		ShortReason: shortReason,
		Reason:      b.String(),
	}
}

// calculateSyncStatus returns the highest-priority sync status among the given states.
// Priority: InvalidConfig > Unknown > OutOfSync > Synced.
func calculateSyncStatus(states []sdk.ApplicationSyncState) sdk.ApplicationSyncStatus {
	var (
		hasInvalidConfig bool
		hasUnknown       bool
		hasOutOfSync     bool
	)
	for _, state := range states {
		switch state.Status {
		case sdk.ApplicationSyncStateInvalidConfig:
			hasInvalidConfig = true
		case sdk.ApplicationSyncStateUnknown:
			hasUnknown = true
		case sdk.ApplicationSyncStateOutOfSync:
			hasOutOfSync = true
		}
	}

	if hasInvalidConfig {
		return sdk.ApplicationSyncStateInvalidConfig
	}

	if hasUnknown {
		return sdk.ApplicationSyncStateUnknown
	}

	if hasOutOfSync {
		return sdk.ApplicationSyncStateOutOfSync
	}

	return sdk.ApplicationSyncStateSynced
}

type loader interface {
	// LoadManifests renders and loads all manifests for application.
	LoadManifests(ctx context.Context, input provider.LoaderInput) ([]provider.Manifest, error)
}

func (p Plugin) loadManifests(ctx context.Context, input *sdk.GetLivestateInput[kubeconfig.KubernetesApplicationSpec], spec *kubeconfig.KubernetesApplicationSpec, loader loader, logger *zap.Logger, multiTarget *kubeconfig.KubernetesMultiTarget) ([]provider.Manifest, error) {
	// override values if multiTarget has value.
	manifestPathes := spec.Input.Manifests
	kustomizeDir := ""
	kustomizeVersion := spec.Input.KustomizeVersion
	kustomizeOptions := spec.Input.KustomizeOptions
	if multiTarget != nil {
		if len(multiTarget.Manifests) > 0 {
			manifestPathes = multiTarget.Manifests
		}
		kustomizeDir = multiTarget.KustomizeDir
		if multiTarget.KustomizeVersion != "" {
			kustomizeVersion = multiTarget.KustomizeVersion
		}
		if len(multiTarget.KustomizeOptions) > 0 {
			kustomizeOptions = multiTarget.KustomizeOptions
		}
	}

	manifests, err := loader.LoadManifests(ctx, provider.LoaderInput{
		PipedID:          input.Request.PipedID,
		AppID:            input.Request.ApplicationID,
		CommitHash:       input.Request.DeploymentSource.CommitHash,
		AppName:          input.Request.ApplicationName,
		AppDir:           input.Request.DeploymentSource.ApplicationDirectory,
		ConfigFilename:   input.Request.DeploymentSource.ApplicationConfigFilename,
		Manifests:        manifestPathes,
		Namespace:        spec.Input.Namespace,
		KustomizeVersion: kustomizeVersion,
		KustomizeDir:     kustomizeDir,
		KustomizeOptions: kustomizeOptions,
		HelmVersion:      spec.Input.HelmVersion,
		HelmChart:        spec.Input.HelmChart,
		HelmOptions:      spec.Input.HelmOptions,
		Logger:           logger,
	})

	if err != nil {
		return nil, err
	}

	// Add builtin labels and annotations for tracking application live state.
	// The commit hash is not added because it is the commit of the deployment that applied the resource,
	// which differs from the head commit whenever the repository has a commit that does not trigger a deployment.
	for i := range manifests {
		manifests[i].AddLabels(map[string]string{
			provider.LabelManagedBy:   provider.ManagedByPiped,
			provider.LabelPiped:       input.Request.PipedID,
			provider.LabelApplication: input.Request.ApplicationID,
		})
		manifests[i].AddAnnotations(map[string]string{
			provider.LabelManagedBy:          provider.ManagedByPiped,
			provider.LabelPiped:              input.Request.PipedID,
			provider.LabelApplication:        input.Request.ApplicationID,
			provider.LabelOriginalAPIVersion: manifests[i].APIVersion(),
			provider.LabelResourceKey:        manifests[i].Key().String(),
		})
	}

	return manifests, nil
}
