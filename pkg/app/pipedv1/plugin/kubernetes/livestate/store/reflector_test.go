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

package store

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes/provider"
)

func TestResourceMatcher_matchGVK(t *testing.T) {
	tests := []struct {
		name     string
		config   kubeconfig.KubernetesAppStateInformer
		gvk      schema.GroupVersionKind
		expected bool
	}{
		{
			name: "exclude by APIVersion only",
			config: kubeconfig.KubernetesAppStateInformer{
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected: false,
		},
		{
			name: "exclude by APIVersion and Kind",
			config: kubeconfig.KubernetesAppStateInformer{
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1", Kind: "Deployment"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected: false,
		},
		{
			name: "exclude doesn't match different Kind",
			config: kubeconfig.KubernetesAppStateInformer{
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1", Kind: "Deployment"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "StatefulSet"},
			expected: true, // Should fall back to whitelist check
		},
		{
			name: "include by APIVersion only",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "custom.io/v1alpha1"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "custom.io", Version: "v1alpha1", Kind: "CustomResource"},
			expected: true,
		},
		{
			name: "include by APIVersion and Kind",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "custom.io/v1alpha1", Kind: "CustomResource"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "custom.io", Version: "v1alpha1", Kind: "CustomResource"},
			expected: true,
		},
		{
			name: "include doesn't match different Kind",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "custom.io/v1alpha1", Kind: "CustomResource"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "custom.io", Version: "v1alpha1", Kind: "AnotherResource"},
			expected: false, // Not in whitelist either
		},
		{
			name:     "whitelisted resource - core v1 Pod",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Pod"},
			expected: true,
		},
		{
			name:     "whitelisted resource - apps/v1 Deployment",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected: true,
		},
		{
			name:     "non-whitelisted Kind",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "UnknownKind"},
			expected: false,
		},
		{
			name:     "non-whitelisted Group",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "unknown.io", Version: "v1", Kind: "Pod"},
			expected: false,
		},
		{
			name:     "non-whitelisted Version",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v3", Kind: "Deployment"},
			expected: false,
		},
		{
			name: "exclude takes precedence over include",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1"},
				},
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1", Kind: "Deployment"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected: false,
		},
		{
			name: "include different Kind in same APIVersion",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1"},
				},
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1", Kind: "Deployment"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "StatefulSet"},
			expected: true, // Included by APIVersion, not excluded by specific Kind
		},
		{
			name:     "v1beta1 version is whitelisted",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "extensions", Version: "v1beta1", Kind: "Ingress"},
			expected: true,
		},
		{
			name:     "v1beta2 version is whitelisted",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "autoscaling", Version: "v1beta2", Kind: "HorizontalPodAutoscaler"},
			expected: true,
		},
		{
			name:     "v2 version is whitelisted",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "autoscaling", Version: "v2", Kind: "HorizontalPodAutoscaler"},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matcher := newResourceMatcher(tt.config)
			result := matcher.matchGVK(tt.gvk)
			if result != tt.expected {
				t.Errorf("matchGVK() = %v, expected %v", result, tt.expected)
			}
		})
	}
}

func TestNewResourceMatcher(t *testing.T) {
	config := kubeconfig.KubernetesAppStateInformer{
		IncludeResources: []kubeconfig.KubernetesResourceMatcher{
			{APIVersion: "apps/v1"},
			{APIVersion: "custom.io/v1alpha1", Kind: "CustomResource"},
		},
		ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
			{APIVersion: "batch/v1"},
			{APIVersion: "apps/v1", Kind: "Deployment"},
		},
	}

	matcher := newResourceMatcher(config)

	// Test includes
	if _, ok := matcher.includes["apps/v1"]; !ok {
		t.Error("Expected 'apps/v1' to be in includes")
	}
	if _, ok := matcher.includes["custom.io/v1alpha1:CustomResource"]; !ok {
		t.Error("Expected 'custom.io/v1alpha1:CustomResource' to be in includes")
	}

	// Test excludes
	if _, ok := matcher.excludes["batch/v1"]; !ok {
		t.Error("Expected 'batch/v1' to be in excludes")
	}
	if _, ok := matcher.excludes["apps/v1:Deployment"]; !ok {
		t.Error("Expected 'apps/v1:Deployment' to be in excludes")
	}

	// Test counts
	if len(matcher.includes) != 2 {
		t.Errorf("Expected 2 includes, got %d", len(matcher.includes))
	}
	if len(matcher.excludes) != 2 {
		t.Errorf("Expected 2 excludes, got %d", len(matcher.excludes))
	}
}

func TestReflector_multipleAPIVersions(t *testing.T) {
	t.Parallel()

	const (
		appID   = "app-1"
		v1      = "autoscaling/v1"
		v2      = "autoscaling/v2"
		v2beta2 = "autoscaling/v2beta2"
	)

	// hpa returns the same HorizontalPodAutoscaler as it is served in the given API version.
	// The original API version is the one it was defined with in Git. It is empty for an object
	// that was created by a controller.
	hpa := func(apiVersion, original string, maxReplicas int64) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": apiVersion,
			"kind":       "HorizontalPodAutoscaler",
			"spec":       map[string]any{"maxReplicas": maxReplicas},
		}}
		u.SetName("web")
		u.SetUID("hpa-uid")
		if original == "" {
			u.SetOwnerReferences([]metav1.OwnerReference{{UID: "owner-uid"}})
			return u
		}
		u.SetAnnotations(map[string]string{
			provider.LabelManagedBy:          provider.ManagedByPiped,
			provider.LabelApplication:        appID,
			provider.LabelOriginalAPIVersion: original,
		})
		return u
	}
	owner := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "keda.sh/v1alpha1", "kind": "ScaledObject"}}
	owner.SetName("web")
	owner.SetUID("owner-uid")
	owner.SetAnnotations(map[string]string{provider.LabelApplication: appID})

	newReflector := func() (*reflector, *deployTargetResources) {
		dtr := newDeployTargetResources("target-1")
		r := &reflector{resourceEventHandler: dtr, logger: zap.NewNop()}
		r.setWatchingAPIVersions([]schema.GroupVersionKind{
			schema.FromAPIVersionAndKind(v2, "HorizontalPodAutoscaler"),
			schema.FromAPIVersionAndKind(v1, "HorizontalPodAutoscaler"),
			schema.FromAPIVersionAndKind("keda.sh/v1alpha1", "ScaledObject"),
		})
		return r, dtr
	}
	livestate := func(dtr *deployTargetResources) []provider.Manifest {
		return slices.DeleteFunc(dtr.getApplicationResources(appID).livestate(), func(m provider.Manifest) bool {
			return m.UID() != "hpa-uid"
		})
	}

	testcases := []struct {
		name     string
		original string
		expected string
	}{
		{name: "defined as v2", original: v2, expected: v2},
		{name: "defined as v1", original: v1, expected: v1},
		{name: "defined in a version that is not served", original: v2beta2, expected: v2},
		{name: "created by a controller", original: "", expected: v2},
	}

	for _, tc := range testcases {
		// The events of the API versions are received independently, so any of them can be the last one.
		for _, order := range [][]string{{v1, v2}, {v2, v1}} {
			t.Run(tc.name+", "+order[1]+" is received last", func(t *testing.T) {
				t.Parallel()

				r, dtr := newReflector()
				for _, v := range order {
					r.OnAdd(hpa(v, tc.original, 5), true)
				}
				r.OnAdd(owner, true)
				dtr.initialize()
				require.Equal(t, []provider.Manifest{provider.FromUnstructured(hpa(tc.expected, tc.original, 5))}, livestate(dtr))

				for _, v := range order {
					r.OnUpdate(hpa(v, tc.original, 5), hpa(v, tc.original, 10))
				}
				require.Equal(t, []provider.Manifest{provider.FromUnstructured(hpa(tc.expected, tc.original, 10))}, livestate(dtr))

				for _, v := range order {
					r.OnDelete(hpa(v, tc.original, 10))
				}
				assert.Empty(t, livestate(dtr))
			})
		}
	}

	for _, order := range [][]string{{v1, v2}, {v2, v1}} {
		t.Run("changed from v1 to v2, "+order[1]+" is received last", func(t *testing.T) {
			t.Parallel()

			r, dtr := newReflector()
			for _, v := range order {
				r.OnAdd(hpa(v, v1, 5), true)
			}
			dtr.initialize()
			for _, v := range order {
				r.OnUpdate(hpa(v, v1, 5), hpa(v, v2, 5))
			}
			require.Equal(t, []provider.Manifest{provider.FromUnstructured(hpa(v2, v2, 5))}, livestate(dtr))

			for _, v := range order {
				r.OnDelete(hpa(v, v2, 5))
			}
			assert.Empty(t, livestate(dtr))
		})
	}
}
