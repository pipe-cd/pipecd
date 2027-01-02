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

package deployment

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/provider"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/toolregistry"
)

func (p *Plugin) executeK8sMultiPrimaryRolloutStage(ctx context.Context, input *sdk.ExecuteStageInput[kubeconfig.KubernetesApplicationSpec], dts []*sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]) (sdk.StageStatus, []sdk.DeployTargetStatus) {
	lp := input.Client.LogPersister()

	cfg, err := input.Request.TargetDeploymentSource.AppConfig()
	if err != nil {
		lp.Errorf("Failed while decoding application config (%v)", err.Error())
		return sdk.StageStatusFailure, nil
	}

	var stageCfg kubeconfig.K8sPrimaryRolloutStageOptions
	if len(input.Request.StageConfig) > 0 {
		if err := json.Unmarshal(input.Request.StageConfig, &stageCfg); err != nil {
			lp.Errorf("Failed while unmarshalling stage config (%v)", err)
			return sdk.StageStatusFailure, nil
		}
	}

	targets := filterStageTargets(buildStageTargets(lp, dts, cfg.Spec.Input.MultiTargets), stageCfg.MultiTargets)
	return runOnTargets(ctx, lp, targets, func(ctx context.Context, dt *sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig], mt *kubeconfig.KubernetesMultiTarget) sdk.StageStatus {
		lp.Infof("Start primary rollout for target %s", dt.Name)
		return p.primaryRollout(ctx, input, dt, mt, stageCfg)
	})
}

func (p *Plugin) primaryRollout(
	ctx context.Context,
	input *sdk.ExecuteStageInput[kubeconfig.KubernetesApplicationSpec],
	dt *sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig],
	multiTarget *kubeconfig.KubernetesMultiTarget,
	stageCfg kubeconfig.K8sPrimaryRolloutStageOptions,
) sdk.StageStatus {
	lp := input.Client.LogPersister()

	cfg, err := input.Request.TargetDeploymentSource.AppConfig()
	if err != nil {
		lp.Errorf("Failed while loading application config (%v)", err)
		return sdk.StageStatusFailure
	}

	var (
		appCfg         = cfg.Spec
		variantLabel   = appCfg.VariantLabel.Key
		primaryVariant = appCfg.VariantLabel.PrimaryValue
	)

	toolRegistry := toolregistry.NewRegistry(input.Client.ToolRegistry())
	loader := provider.NewLoader(toolRegistry)

	lp.Infof("Loading manifests at commit %s for handling", input.Request.TargetDeploymentSource.CommitHash)
	manifests, err := p.loadManifests(ctx, &input.Request.Deployment, cfg.Spec, &input.Request.TargetDeploymentSource, loader, input.Logger, multiTarget)
	if err != nil {
		lp.Errorf("Failed while loading manifests (%v)", err)
		return sdk.StageStatusFailure
	}
	lp.Successf("Successfully loaded %d manifests", len(manifests))

	if len(manifests) == 0 {
		lp.Error("This application has no Kubernetes manifests to handle")
		return sdk.StageStatusFailure
	}

	// With Istio, the VirtualService is managed by the traffic routing stage.
	// Applying it here would reset the current traffic split.
	var trafficRoutingManifests []provider.Manifest
	if kubeconfig.DetermineKubernetesTrafficRoutingMethod(appCfg.TrafficRouting) == kubeconfig.KubernetesTrafficRoutingMethodIstio {
		manifests, trafficRoutingManifests, err = splitIstioVirtualService(appCfg, manifests, dt.Name, lp)
		if err != nil {
			lp.Errorf("Failed while finding traffic routing manifest (%v)", err)
			return sdk.StageStatusFailure
		}
	}

	// Generate the manifests for applying.
	lp.Info("Start generating manifests for PRIMARY variant")
	primaryManifests, err := generatePrimaryManifests(appCfg, manifests, stageCfg, variantLabel, primaryVariant)
	if err != nil {
		lp.Errorf("Unable to generate manifests for PRIMARY variant (%v)", err)
		return sdk.StageStatusFailure
	}
	lp.Successf("Successfully generated %d manifests for PRIMARY variant", len(primaryManifests))

	addVariantLabelsAndAnnotations(primaryManifests, variantLabel, primaryVariant)

	if err := annotateConfigHash(primaryManifests); err != nil {
		lp.Errorf("Unable to set %q annotation into the workload manifest (%v)", provider.AnnotationConfigHash, err)
		return sdk.StageStatusFailure
	}

	deployTargetConfig := dt.Config

	// Resolve kubectl version: multiTarget > spec > deployTarget
	kubectlVersion := cmp.Or(appCfg.Input.KubectlVersion, deployTargetConfig.KubectlVersion)
	if multiTarget != nil {
		kubectlVersion = cmp.Or(multiTarget.KubectlVersion, kubectlVersion)
	}

	kubectlPath, err := toolRegistry.Kubectl(ctx, kubectlVersion)
	if err != nil {
		lp.Errorf("Failed while getting kubectl tool (%v)", err)
		return sdk.StageStatusFailure
	}

	kubectl := provider.NewKubectl(kubectlPath)
	applier := provider.NewApplier(kubectl, appCfg.Input, deployTargetConfig, input.Logger)

	lp.Info("Start rolling out PRIMARY variant...")
	if err := applyManifests(ctx, applier, primaryManifests, appCfg.Input.Namespace, lp); err != nil {
		lp.Errorf("Failed while applying manifests (%v)", err)
		return sdk.StageStatusFailure
	}

	if !stageCfg.Prune {
		lp.Info("Resource GC was skipped because prune was not configured")
		return sdk.StageStatusSuccess
	}

	// Wait for all applied manifests to be stable.
	// In theory, we don't need to wait for them to be stable before going to the next step
	// but waiting for a while reduces the number of Kubernetes changes in a short time.
	lp.Info("Waiting for the applied manifests to be stable")
	select {
	case <-time.After(15 * time.Second):
		break
	case <-ctx.Done():
		break
	}

	// Find the running resources that are not defined in Git.
	lp.Info("Start finding all running PRIMARY resources but no longer defined in Git")
	namespacedLiveResources, clusterScopedLiveResources, err := provider.GetLiveResources(ctx, kubectl, deployTargetConfig.KubeConfigPath, input.Request.Deployment.ApplicationID, fmt.Sprintf("%s=%s", variantLabel, primaryVariant))
	if err != nil {
		lp.Errorf("Failed while getting live resources (%v)", err)
		return sdk.StageStatusFailure
	}

	if len(namespacedLiveResources)+len(clusterScopedLiveResources) == 0 {
		lp.Info("There is no data about live resource so no resource will be removed")
		return sdk.StageStatusSuccess
	}

	lp.Successf("Successfully loaded %d live resources", len(namespacedLiveResources)+len(clusterScopedLiveResources))

	// The VirtualService was not applied above but it is still defined in Git, so keep it.
	definedManifests := slices.Concat(primaryManifests, trafficRoutingManifests)
	removeKeys := provider.FindRemoveResources(definedManifests, namespacedLiveResources, clusterScopedLiveResources, provider.ResolveDefaultNamespace(deployTargetConfig.KubeConfigPath))
	if len(removeKeys) == 0 {
		lp.Info("There are no live resources should be removed")
		return sdk.StageStatusSuccess
	}

	lp.Infof("Start pruning %d resources", len(removeKeys))
	deletedCount, err := deleteResources(ctx, lp, applier, removeKeys)
	if err != nil {
		lp.Errorf("Failed to delete some resources, %d/%d resources were deleted (%v)", deletedCount, len(removeKeys), err)
		return sdk.StageStatusFailure
	}
	lp.Successf("Successfully deleted %d resources", deletedCount)

	return sdk.StageStatusSuccess
}

// splitIstioVirtualService separates the VirtualService used for traffic routing from the other manifests.
// It picks the same one as the traffic routing stage.
func splitIstioVirtualService(appCfg *kubeconfig.KubernetesApplicationSpec, manifests []provider.Manifest, target string, lp sdk.StageLogPersister) (others, virtualService []provider.Manifest, err error) {
	vsRef := appCfg.Service
	if istioCfg := appCfg.TrafficRouting.Istio; istioCfg != nil && istioCfg.VirtualService.Name != "" {
		vsRef = istioCfg.VirtualService
	}

	virtualServices, err := findIstioVirtualServiceManifests(manifests, vsRef)
	if err != nil {
		return nil, nil, err
	}
	if len(virtualServices) == 0 {
		return nil, nil, fmt.Errorf("unable to find any VirtualService manifest")
	}
	if len(virtualServices) > 1 {
		lp.Infof("Found %d VirtualService manifests on target %s, using the first one", len(virtualServices), target)
	}

	others = make([]provider.Manifest, 0, len(manifests)-1)
	for _, m := range manifests {
		if m.Key() != virtualServices[0].Key() {
			others = append(others, m)
		}
	}
	return others, virtualServices[:1], nil
}

// generatePrimaryManifests generates manifests for the PRIMARY variant.
// It deep-copies the input manifests, adds the variant label to workload selectors
// if requested, and generates a variant Service manifest if requested.
func generatePrimaryManifests(appCfg *kubeconfig.KubernetesApplicationSpec, manifests []provider.Manifest, stageCfg kubeconfig.K8sPrimaryRolloutStageOptions, variantLabel, variant string) ([]provider.Manifest, error) {
	suffix := variant
	if stageCfg.Suffix != "" {
		suffix = stageCfg.Suffix
	}

	primaryManifests := provider.DeepCopyManifests(manifests)

	// Add the variant label to workload selectors if requested.
	if stageCfg.AddVariantLabelToSelector {
		workloads := findWorkloadManifests(primaryManifests, nil)
		for _, m := range workloads {
			if err := ensureVariantSelectorInWorkload(m, variantLabel, variant); err != nil {
				return nil, fmt.Errorf("unable to check/set %q in selector of workload %s (%w)", variantLabel+": "+variant, m.Key().ReadableString(), err)
			}
		}
	}

	// Generate Service manifests for the PRIMARY variant if requested.
	if stageCfg.CreateService {
		serviceName := appCfg.Service.Name
		services := findManifests(provider.KindService, serviceName, primaryManifests)
		if len(services) == 0 {
			return nil, fmt.Errorf("unable to find any service for PRIMARY variant")
		}
		// Deep-copy the services to avoid mutating the shared primaryManifests slice entries.
		services = provider.DeepCopyManifests(services)

		generatedServices, err := generateVariantServiceManifests(services, variantLabel, variant, suffix)
		if err != nil {
			return nil, fmt.Errorf("failed to generate service manifests: %w", err)
		}
		primaryManifests = append(primaryManifests, generatedServices...)
	}

	return primaryManifests, nil
}
