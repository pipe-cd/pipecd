// Copyright 2024 The PipeCD Authors.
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

package config

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/creasty/defaults"
	"github.com/pipe-cd/piped-plugin-sdk-go/unit"

	config "github.com/pipe-cd/pipecd/pkg/configv1"
)

// K8sResourceReference represents a reference to a Kubernetes resource.
// It is used to specify the resources which are treated as the workload of an application.
type K8sResourceReference struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// KubernetesApplicationSpec represents an application configuration for Kubernetes application.
type KubernetesApplicationSpec struct {
	// Input for Kubernetes deployment such as kubectl version, helm version, manifests filter...
	Input KubernetesDeploymentInput `json:"input"`

	// Configuration for quick sync.
	QuickSync K8sSyncStageOptions `json:"quickSync"`

	// Which resources should be considered as the Workload of application.
	// Empty means all Deployments.
	// e.g.
	// - kind: Deployment
	//   name: deployment-name
	// - kind: ReplicationController
	//   name: replication-controller-name
	Workloads []K8sResourceReference `json:"workloads"`

	// Which resource should be considered as the Service of application.
	// Empty means the first Service resource will be used.
	Service K8sResourceReference `json:"service"`

	// The label will be configured to variant manifests used to distinguish them.
	VariantLabel KubernetesVariantLabel `json:"variantLabel"`

	// Traffic routing configuration for this application.
	// If not set, the default PodSelector method is used.
	TrafficRouting *KubernetesTrafficRouting `json:"trafficRouting"`
}

func (s *KubernetesApplicationSpec) UnmarshalJSON(data []byte) error {
	type alias KubernetesApplicationSpec

	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}

	*s = KubernetesApplicationSpec(a)
	if err := defaults.Set(s); err != nil {
		return err
	}

	return nil
}

func (s *KubernetesApplicationSpec) Validate() error {
	if s.Input.HelmChart != nil && len(s.Input.KustomizeOptions) > 0 {
		return errors.New("helmChart and kustomizeOptions are mutually exclusive")
	}
	for i, mt := range s.Input.MultiTargets {
		if mt.Target.Name == "" {
			return fmt.Errorf("multiTargets[%d].target.name must not be empty", i)
		}
	}
	return nil
}

// KubernetesDeploymentInput represents needed input for triggering a Kubernetes deployment.
type KubernetesDeploymentInput struct {
	// List of manifest files in the application directory used to deploy.
	// Empty means all manifest files in the directory will be used.
	Manifests []string `json:"manifests,omitempty"`
	// Version of kubectl will be used.
	KubectlVersion string `json:"kubectlVersion,omitempty"`

	// Version of kustomize will be used.
	KustomizeVersion string `json:"kustomizeVersion,omitempty"`
	// List of options that should be used by Kustomize commands.
	KustomizeOptions map[string]string `json:"kustomizeOptions,omitempty"`

	// Version of helm will be used.
	HelmVersion string `json:"helmVersion,omitempty"`
	// Where to fetch helm chart.
	HelmChart *InputHelmChart `json:"helmChart,omitempty"`
	// Configurable parameters for helm commands.
	HelmOptions *InputHelmOptions `json:"helmOptions,omitempty"`

	// The namespace where manifests will be applied.
	Namespace string `json:"namespace,omitempty"`

	// Automatically create a new namespace if it does not exist.
	// Default is false.
	AutoCreateNamespace bool `json:"autoCreateNamespace,omitempty"`

	MultiTargets []KubernetesMultiTarget `json:"multiTargets,omitempty"`
}

type KubernetesVariantLabel struct {
	// The key of the label.
	// Default is pipecd.dev/variant.
	Key string `json:"key" default:"pipecd.dev/variant"`
	// The label value for PRIMARY variant.
	// Default is primary.
	PrimaryValue string `json:"primaryValue" default:"primary"`
	// The label value for CANARY variant.
	// Default is canary.
	CanaryValue string `json:"canaryValue" default:"canary"`
	// The label value for BASELINE variant.
	// Default is baseline.
	BaselineValue string `json:"baselineValue" default:"baseline"`
}

type KubernetesDeployTargetConfig struct {
	// The master URL of the kubernetes cluster.
	// Empty means in-cluster.
	MasterURL string `json:"masterURL,omitempty"`
	// The path to the kubeconfig file.
	// Empty means in-cluster.
	KubeConfigPath string `json:"kubeConfigPath,omitempty"`
	// Version of kubectl will be used.
	KubectlVersion string `json:"kubectlVersion"`
	// Configuration for application resource informer.
	AppStateInformer KubernetesAppStateInformer `json:"appStateInformer"`
}

// KubernetesAppStateInformer represents the configuration for application resource informer.
type KubernetesAppStateInformer struct {
	// Only watches the specified namespace.
	// Empty means watching all namespaces.
	Namespace string `json:"namespace,omitempty"`
	// List of resources that should be added to the watching targets.
	IncludeResources []KubernetesResourceMatcher `json:"includeResources,omitempty"`
	// List of resources that should be ignored from the watching targets.
	ExcludeResources []KubernetesResourceMatcher `json:"excludeResources,omitempty"`
}

// KubernetesResourceMatcher represents the matcher for a Kubernetes resource.
type KubernetesResourceMatcher struct {
	// The APIVersion of the kubernetes resource.
	APIVersion string `json:"apiVersion,omitempty"`
	// The kind name of the kubernetes resource.
	// Empty means all kinds are matching.
	Kind string `json:"kind,omitempty"`
}

// K8sSyncStageOptions contains all configurable values for a K8S_SYNC stage.
type K8sSyncStageOptions struct {
	// Whether the PRIMARY variant label should be added to manifests if they were missing.
	AddVariantLabelToSelector bool `json:"addVariantLabelToSelector"`
	// Whether the resources that are no longer defined in Git should be removed or not.
	Prune bool `json:"prune"`
	// Limit this stage to a subset of deploy targets by name.
	// Empty means the stage applies to all targets.
	MultiTargets []string `json:"multiTargets,omitempty"`
}

// FindDeployTarget finds the deploy target configuration by the given name.
func FindDeployTarget(cfg *config.PipedPlugin, name string) (KubernetesDeployTargetConfig, error) {
	if cfg == nil {
		return KubernetesDeployTargetConfig{}, errors.New("missing plugin configuration")
	}

	deployTarget := cfg.FindDeployTarget(name)
	if deployTarget == nil {
		return KubernetesDeployTargetConfig{}, errors.New("missing deploy target configuration")
	}

	var targetCfg KubernetesDeployTargetConfig

	if err := json.Unmarshal(deployTarget.Config, &targetCfg); err != nil { // TODO: not decode here but in the initialization of the plugin.
		return KubernetesDeployTargetConfig{}, fmt.Errorf("failed to unmarshal deploy target configuration: %w", err)
	}

	if err := defaults.Set(&targetCfg); err != nil {
		return KubernetesDeployTargetConfig{}, fmt.Errorf("failed to set default values for deploy target configuration: %w", err)
	}

	return targetCfg, nil
}

type KubernetesMultiTarget struct {
	Target           KubernetesMultiTargetDeployTarget `json:"target"`
	Manifests        []string                          `json:"manifests,omitempty"`
	KubectlVersion   string                            `json:"kubectlVersion,omitempty"`
	KustomizeDir     string                            `json:"kustomizeDir,omitempty"`
	KustomizeVersion string                            `json:"kustomizeVersion,omitempty"`
	KustomizeOptions map[string]string                 `json:"kustomizeOptions,omitempty"`
}

// KubectlVersionFor returns the kubectl version to use for the given deploy target:
// the multi-target's version when set, then the input's, then the deploy target config's.
func (in KubernetesDeploymentInput) KubectlVersionFor(dt KubernetesDeployTargetConfig, mt *KubernetesMultiTarget) string {
	if mt != nil && mt.KubectlVersion != "" {
		return mt.KubectlVersion
	}
	return cmp.Or(in.KubectlVersion, dt.KubectlVersion)
}

type KubernetesMultiTargetDeployTarget struct {
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels"`
}

// K8sCanaryRolloutStageOptions contains all configurable values for a K8S_CANARY_ROLLOUT stage.
type K8sCanaryRolloutStageOptions struct {
	// How many pods for CANARY workloads.
	// An integer value can be specified to indicate an absolute value of pod number.
	// Or a string suffixed by "%" to indicate a percentage value compared to the pod number of PRIMARY.
	// Default is 1 pod.
	Replicas unit.Replicas `json:"replicas"`
	// Suffix that should be used when naming the CANARY variant's resources.
	// Default is "canary".
	Suffix string `json:"suffix" default:"canary"`
	// Whether the CANARY service should be created.
	CreateService bool `json:"createService"`
	// List of patches used to customize manifests for CANARY variant.
	Patches []K8sResourcePatch `json:"patches"`
	// Limit this stage to a subset of deploy targets by name.
	// Empty means the stage applies to all targets.
	MultiTargets []string `json:"multiTargets,omitempty"`
}

func (o *K8sCanaryRolloutStageOptions) UnmarshalJSON(data []byte) error {
	type alias K8sCanaryRolloutStageOptions
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*o = K8sCanaryRolloutStageOptions(a)
	if err := defaults.Set(o); err != nil {
		return err
	}
	return nil
}

// K8sCanaryCleanStageOptions contains all configurable values for a K8S_CANARY_CLEAN stage.
type K8sCanaryCleanStageOptions struct {
	// Limit this stage to a subset of deploy targets by name.
	// Empty means the stage applies to all targets.
	MultiTargets []string `json:"multiTargets,omitempty"`
}

// K8sPrimaryRolloutStageOptions contains all configurable values for a K8S_PRIMARY_ROLLOUT stage.
type K8sPrimaryRolloutStageOptions struct {
	// Suffix that should be used when naming the PRIMARY variant's resources.
	// Default is "primary".
	Suffix string `json:"suffix" default:"primary"`
	// Whether the PRIMARY service should be created.
	CreateService bool `json:"createService"`
	// Whether the PRIMARY variant label should be added to manifests if they were missing.
	AddVariantLabelToSelector bool `json:"addVariantLabelToSelector"`
	// Whether the resources that are no longer defined in Git should be removed or not.
	Prune bool `json:"prune"`
	// Limit this stage to a subset of deploy targets by name.
	// Empty means the stage applies to all targets.
	MultiTargets []string `json:"multiTargets,omitempty"`
}

func (o *K8sPrimaryRolloutStageOptions) UnmarshalJSON(data []byte) error {
	type alias K8sPrimaryRolloutStageOptions
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*o = K8sPrimaryRolloutStageOptions(a)
	if err := defaults.Set(o); err != nil {
		return err
	}
	return nil
}

// K8sBaselineRolloutStageOptions contains all configurable values for a K8S_BASELINE_ROLLOUT stage.
type K8sBaselineRolloutStageOptions struct {
	// How many pods for BASELINE workloads.
	// An integer value can be specified to indicate an absolute value of pod number.
	// Or a string suffixed by "%" to indicate a percentage value compared to the pod number of PRIMARY.
	// Default is 1 pod.
	Replicas unit.Replicas `json:"replicas"`
	// Suffix that should be used when naming the BASELINE variant's resources.
	// Default is "baseline".
	Suffix string `json:"suffix" default:"baseline"`
	// Whether the BASELINE service should be created.
	CreateService bool `json:"createService"`
	// Limit this stage to a subset of deploy targets by name.
	// Empty means the stage applies to all targets.
	MultiTargets []string `json:"multiTargets,omitempty"`
}

func (o *K8sBaselineRolloutStageOptions) UnmarshalJSON(data []byte) error {
	type alias K8sBaselineRolloutStageOptions
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*o = K8sBaselineRolloutStageOptions(a)
	if err := defaults.Set(o); err != nil {
		return err
	}
	return nil
}

// K8sBaselineCleanStageOptions contains all configurable values for a K8S_BASELINE_CLEAN stage.
type K8sBaselineCleanStageOptions struct {
	// Limit this stage to a subset of deploy targets by name.
	// Empty means the stage applies to all targets.
	MultiTargets []string `json:"multiTargets,omitempty"`
}

// K8sResourcePatch represents a patch operation for a Kubernetes resource.
type K8sResourcePatch struct {
	// The target of the patch operation.
	Target K8sResourcePatchTarget `json:"target"`
	// The operations to be performed on the target.
	Ops []K8sResourcePatchOp `json:"ops"`
}

// K8sResourcePatchTarget represents the target of a patch operation for a Kubernetes resource.
type K8sResourcePatchTarget struct {
	// The reference to the Kubernetes resource.
	K8sResourceReference
	// In case you want to manipulate the YAML or JSON data specified in a field
	// of the manifest, specify that field's path. The string value of that field
	// will be used as input for the patch operations.
	// Otherwise, the whole manifest will be the target of patch operations.
	DocumentRoot string `json:"documentRoot"`
}

// K8sResourcePatchOpName represents the name of a patch operation for a Kubernetes resource.
type K8sResourcePatchOpName string

const (
	// K8sResourcePatchOpYAMLReplace is the name of the patch operation that replaces the target with a new YAML document.
	K8sResourcePatchOpYAMLReplace K8sResourcePatchOpName = "yaml-replace"
)

// K8sResourcePatchOp represents a patch operation for a Kubernetes resource.
type K8sResourcePatchOp struct {
	// The operation type.
	// Currently, only "yaml-replace" is supported.
	// Default is "yaml-replace".
	Op K8sResourcePatchOpName `json:"op" default:"yaml-replace"`
	// The path string pointing to the manipulated field.
	// E.g. "$.spec.foos[0].bar"
	Path string `json:"path"`
	// The value string whose content will be used as new value for the field.
	Value string `json:"value"`
}
