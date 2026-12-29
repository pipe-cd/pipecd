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

package provider

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestResourceKey_normalizeNamespace(t *testing.T) {
	tests := []struct {
		name        string
		resourceKey ResourceKey
		expected    ResourceKey
	}{
		{
			name: "default namespace",
			resourceKey: ResourceKey{
				groupKind: schema.GroupKind{Group: "apps", Kind: "Deployment"},
				namespace: DefaultNamespace,
				name:      "test-deployment",
			},
			expected: ResourceKey{
				groupKind: schema.GroupKind{Group: "apps", Kind: "Deployment"},
				namespace: "",
				name:      "test-deployment",
			},
		},
		{
			name: "non-default namespace",
			resourceKey: ResourceKey{
				groupKind: schema.GroupKind{Group: "apps", Kind: "Deployment"},
				namespace: "custom-namespace",
				name:      "test-deployment",
			},
			expected: ResourceKey{
				groupKind: schema.GroupKind{Group: "apps", Kind: "Deployment"},
				namespace: "custom-namespace",
				name:      "test-deployment",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := tt.resourceKey.normalizeNamespace()
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestFindRemoveResources(t *testing.T) {
	tests := []struct {
		name                           string
		manifestsYAML                  string
		namespacedLiveResourcesYAML    string
		clusterScopedLiveResourcesYAML string
		expectedRemoveKeys             []ResourceKey
	}{
		{
			name: "find remove resources",
			manifestsYAML: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-configmap
  namespace: default
  annotations:
    "pipecd.dev/managed-by": "piped"
---
apiVersion: v1
kind: Secret
metadata:
  name: test-secret
  namespace: default
  annotations:
    "pipecd.dev/managed-by": "piped"
`,
			namespacedLiveResourcesYAML: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-configmap
  namespace: default
  annotations:
    "pipecd.dev/managed-by": "piped"
---
apiVersion: v1
kind: Secret
metadata:
  name: test-secret
  namespace: default
  annotations:
    "pipecd.dev/managed-by": "piped"
---
apiVersion: v1
kind: Secret
metadata:
  name: old-secret
  namespace: default
  annotations:
    "pipecd.dev/managed-by": "piped"
`,
			clusterScopedLiveResourcesYAML: `
apiVersion: v1
kind: Namespace
metadata:
  name: test-namespace
  annotations:
    "pipecd.dev/managed-by": "piped"
`,
			expectedRemoveKeys: []ResourceKey{
				{
					groupKind: schema.GroupKind{Group: "", Kind: "Secret"},
					namespace: "default",
					name:      "old-secret",
				},
				{
					groupKind: schema.GroupKind{Group: "", Kind: "Namespace"},
					namespace: "",
					name:      "test-namespace",
				},
			},
		},
		{
			name: "resources not managed by piped",
			manifestsYAML: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-configmap
  namespace: default
`,
			namespacedLiveResourcesYAML: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-configmap
  namespace: default
`,
			clusterScopedLiveResourcesYAML: `
apiVersion: v1
kind: Namespace
metadata:
  name: test-namespace
`,
			expectedRemoveKeys: []ResourceKey{},
		},
		{
			name: "mixed managed and unmanaged resources",
			manifestsYAML: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-configmap
  namespace: default
  annotations:
    "pipecd.dev/managed-by": "piped"
`,
			namespacedLiveResourcesYAML: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-configmap
  namespace: default
  annotations:
    "pipecd.dev/managed-by": "piped"
---
apiVersion: v1
kind: Secret
metadata:
  name: unmanaged-secret
  namespace: default
`,
			clusterScopedLiveResourcesYAML: `
apiVersion: v1
kind: Namespace
metadata:
  name: unmanaged-namespace
`,
			expectedRemoveKeys: []ResourceKey{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manifests := mustParseManifests(t, tt.manifestsYAML)

			namespacedLiveResources := mustParseManifests(t, tt.namespacedLiveResourcesYAML)

			clusterScopedLiveResources := mustParseManifests(t, tt.clusterScopedLiveResourcesYAML)

			removeKeys := FindRemoveResources(manifests, namespacedLiveResources, clusterScopedLiveResources)
			assert.ElementsMatch(t, tt.expectedRemoveKeys, removeKeys)
		})
	}
}

func TestFindRollbackRemoveResources(t *testing.T) {
	t.Parallel()

	newClusterRole := func(name, namespace string, annotations map[string]string, ownerRefs []any) Manifest {
		metadata := map[string]any{
			"name": name,
		}
		if namespace != "" {
			metadata["namespace"] = namespace
		}
		if len(annotations) > 0 {
			annos := make(map[string]any, len(annotations))
			for k, v := range annotations {
				annos[k] = v
			}
			metadata["annotations"] = annos
		}
		if len(ownerRefs) > 0 {
			metadata["ownerReferences"] = ownerRefs
		}
		return Manifest{
			body: &unstructured.Unstructured{
				Object: map[string]any{
					"apiVersion": "rbac.authorization.k8s.io/v1",
					"kind":       "ClusterRole",
					"metadata":   metadata,
				},
			},
		}
	}

	managedAnnos := map[string]string{LabelManagedBy: ManagedByPiped}
	otherAnnos := map[string]string{LabelManagedBy: "other"}
	ownerRefs := []any{
		map[string]any{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"name":       "owner-deploy",
			"uid":        "owner-uid",
		},
	}
	clusterRoleKey := func(name string) ResourceKey {
		return ResourceKey{
			groupKind: schema.GroupKind{Group: "rbac.authorization.k8s.io", Kind: "ClusterRole"},
			namespace: "",
			name:      name,
		}
	}

	tests := []struct {
		name                       string
		runningManifests           []Manifest
		targetManifests            []Manifest
		clusterScopedLiveResources []Manifest
		defaultNamespace           string
		want                       []ResourceKey
	}{
		{
			name:             "removes only target-only cluster-scoped resource",
			runningManifests: []Manifest{newClusterRole("running-role", "", nil, nil)},
			targetManifests: []Manifest{
				newClusterRole("running-role", "", nil, nil),
				newClusterRole("target-only-role", "", nil, nil),
			},
			clusterScopedLiveResources: []Manifest{
				newClusterRole("running-role", "", managedAnnos, nil),
				newClusterRole("target-only-role", "", managedAnnos, nil),
				newClusterRole("unrelated-role", "", managedAnnos, nil),
			},
			want: []ResourceKey{clusterRoleKey("target-only-role")},
		},
		{
			name:             "preserves running cluster-scoped resource absent from target",
			runningManifests: []Manifest{newClusterRole("running-only-role", "", nil, nil)},
			targetManifests:  nil,
			clusterScopedLiveResources: []Manifest{
				newClusterRole("running-only-role", "", managedAnnos, nil),
			},
			want: []ResourceKey{},
		},
		{
			name:             "excludes unmanaged cluster-scoped resources",
			runningManifests: nil,
			targetManifests: []Manifest{
				newClusterRole("unmanaged-role", "", nil, nil),
				newClusterRole("other-managed-role", "", nil, nil),
			},
			clusterScopedLiveResources: []Manifest{
				newClusterRole("unmanaged-role", "", nil, nil),
				newClusterRole("other-managed-role", "", otherAnnos, nil),
			},
			want: []ResourceKey{},
		},
		{
			name:             "excludes owner-controlled cluster-scoped resources",
			runningManifests: nil,
			targetManifests:  []Manifest{newClusterRole("owned-role", "", nil, nil)},
			clusterScopedLiveResources: []Manifest{
				newClusterRole("owned-role", "", managedAnnos, ownerRefs),
			},
			want: []ResourceKey{},
		},
		{
			name:             "strips configured namespace when matching cluster-scoped live resources",
			runningManifests: []Manifest{newClusterRole("running-role", "custom-ns", nil, nil)},
			targetManifests: []Manifest{
				newClusterRole("running-role", "custom-ns", nil, nil),
				newClusterRole("target-only-role", "custom-ns", nil, nil),
			},
			clusterScopedLiveResources: []Manifest{
				newClusterRole("running-role", "", managedAnnos, nil),
				newClusterRole("target-only-role", "", managedAnnos, nil),
			},
			defaultNamespace: "custom-ns",
			want:             []ResourceKey{clusterRoleKey("target-only-role")},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := FindRollbackRemoveResources(
				tc.runningManifests,
				tc.targetManifests,
				nil,
				tc.clusterScopedLiveResources,
				tc.defaultNamespace,
			)
			assert.Equal(t, tc.want, got)
		})
	}
}
