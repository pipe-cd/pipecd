// Copyright 2026 The PipeCD Authors.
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

package kubernetes

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	provider "github.com/pipe-cd/pipecd/pkg/app/piped/platformprovider/kubernetes"
	"github.com/pipe-cd/pipecd/pkg/config"
	"github.com/pipe-cd/pipecd/pkg/diff"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func newTestStore() *store {
	return &store{
		pipedConfig: &config.PipedSpec{PipedID: "piped-1"},
		apps:        make(map[string]*appNodes),
		resources:   make(map[string]appResource),
		iterators:   make(map[int]int, 1),
		logger:      zap.NewNop(),
	}
}

func makeUnstructuredDeployment(uid string, annotations map[string]string) *unstructured.Unstructured {
	meta := map[string]any{
		"uid":       uid,
		"namespace": "default",
		"name":      "simple",
	}
	if annotations != nil {
		ann := make(map[string]any, len(annotations))
		for k, v := range annotations {
			ann[k] = v
		}
		meta["annotations"] = ann
	}
	return &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"metadata":   meta,
		},
	}
}

func TestStore_OnUpdateResource_DeletedPipeCDAnnotations(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name               string
		newAnnotations     map[string]string
		wantManifestCount  int
		wantLiveStateCount int
		wantEventType      model.KubernetesResourceStateEvent_Type
	}{
		{
			name: "application annotation deleted",
			newAnnotations: map[string]string{
				provider.LabelManagedBy:          provider.ManagedByPiped,
				provider.LabelPiped:              "piped-1",
				provider.LabelOriginalAPIVersion: "apps/v1",
			},
			wantManifestCount:  0,
			wantLiveStateCount: 0,
			wantEventType:      model.KubernetesResourceStateEvent_DELETED,
		},
		{
			name: "original-api-version annotation deleted",
			newAnnotations: map[string]string{
				provider.LabelManagedBy:   provider.ManagedByPiped,
				provider.LabelPiped:       "piped-1",
				provider.LabelApplication: "app-1",
			},
			wantManifestCount:  0,
			wantLiveStateCount: 0,
			wantEventType:      model.KubernetesResourceStateEvent_DELETED,
		},
		{
			name:               "all PipeCD annotations deleted",
			newAnnotations:     map[string]string{},
			wantManifestCount:  0,
			wantLiveStateCount: 0,
			wantEventType:      model.KubernetesResourceStateEvent_DELETED,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := newTestStore()
			it := s.newEventIterator()

			oldObj := makeUnstructuredDeployment("uid-1", map[string]string{
				provider.LabelManagedBy:          provider.ManagedByPiped,
				provider.LabelPiped:              "piped-1",
				provider.LabelApplication:        "app-1",
				provider.LabelOriginalAPIVersion: "apps/v1",
			})
			s.onAddResource(oldObj)

			// Drain initial add event.
			initialEvents := it.Next(10)
			require.Len(t, initialEvents, 1)
			require.Equal(t, model.KubernetesResourceStateEvent_ADD_OR_UPDATED, initialEvents[0].Type)

			// Simulate head manifest from Git (without PipeCD annotations) and confirm initially in sync.
			headManifest := provider.MakeManifest(
				provider.ResourceKey{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "default", Name: "simple"},
				makeUnstructuredDeployment("", nil),
			)
			initialDiff, err := provider.DiffList(
				s.GetAppLiveManifests("app-1"),
				[]provider.Manifest{headManifest},
				zap.NewNop(),
				diff.WithEquateEmpty(),
				diff.WithIgnoreAddingMapKeys(),
				diff.WithCompareNumberAndNumericString(),
			)
			require.NoError(t, err)
			require.True(t, initialDiff.NoChange())

			// Delete annotation(s) on the live object.
			newObj := makeUnstructuredDeployment("uid-1", tc.newAnnotations)
			s.onUpdateResource(oldObj, newObj)

			assert.Len(t, s.GetAppLiveManifests("app-1"), tc.wantManifestCount)
			liveState, ok := s.getAppLiveState("app-1")
			require.True(t, ok)
			assert.Len(t, liveState.Resources, tc.wantLiveStateCount)

			events := it.Next(10)
			require.Len(t, events, 1)
			assert.Equal(t, tc.wantEventType, events[0].Type)

			// Drift detector should now report out-of-sync because the managed resource lost its PipeCD annotations.
			afterDiff, err := provider.DiffList(
				s.GetAppLiveManifests("app-1"),
				[]provider.Manifest{headManifest},
				zap.NewNop(),
				diff.WithEquateEmpty(),
				diff.WithIgnoreAddingMapKeys(),
				diff.WithCompareNumberAndNumericString(),
			)
			require.NoError(t, err)
			assert.False(t, afterDiff.NoChange())
		})
	}
}

func TestStore_OnUpdateResource_ReassignedApplication(t *testing.T) {
	t.Parallel()

	s := newTestStore()
	it := s.newEventIterator()

	oldObj := makeUnstructuredDeployment("uid-1", map[string]string{
		provider.LabelApplication:        "app-1",
		provider.LabelOriginalAPIVersion: "apps/v1",
	})
	s.onAddResource(oldObj)
	require.Len(t, it.Next(10), 1)

	newObj := makeUnstructuredDeployment("uid-1", map[string]string{
		provider.LabelApplication:        "app-2",
		provider.LabelOriginalAPIVersion: "apps/v1",
	})
	s.onUpdateResource(oldObj, newObj)

	assert.Empty(t, s.GetAppLiveManifests("app-1"))
	assert.Len(t, s.GetAppLiveManifests("app-2"), 1)

	events := it.Next(10)
	require.Len(t, events, 2)
	assert.Equal(t, model.KubernetesResourceStateEvent_DELETED, events[0].Type)
	assert.Equal(t, "app-1", events[0].ApplicationId)
	assert.Equal(t, model.KubernetesResourceStateEvent_ADD_OR_UPDATED, events[1].Type)
	assert.Equal(t, "app-2", events[1].ApplicationId)
}

func TestStore_OnUpdateResource_MultiAPIVersionInformer(t *testing.T) {
	t.Parallel()

	s := newTestStore()

	v1Obj := makeUnstructuredDeployment("uid-1", map[string]string{
		provider.LabelApplication:        "app-1",
		provider.LabelOriginalAPIVersion: "apps/v1",
	})
	s.onAddResource(v1Obj)
	require.Len(t, s.GetAppLiveManifests("app-1"), 1)

	// Secondary informer delivers the same object under a different APIVersion while
	// original-api-version is still "apps/v1": must not remove or overwrite the apps/v1 entry.
	betaOld := v1Obj.DeepCopy()
	betaOld.SetAPIVersion("extensions/v1beta1")
	betaNew := v1Obj.DeepCopy()
	betaNew.SetAPIVersion("extensions/v1beta1")
	s.onUpdateResource(betaOld, betaNew)

	live := s.GetAppLiveManifests("app-1")
	require.Len(t, live, 1)
	assert.Equal(t, "apps/v1", live[0].Key.APIVersion)

	// If original-api-version is deleted, even an update from the secondary informer removes it.
	betaDeleted := makeUnstructuredDeployment("uid-1", map[string]string{
		provider.LabelApplication: "app-1",
	})
	betaDeleted.SetAPIVersion("extensions/v1beta1")
	s.onUpdateResource(betaNew, betaDeleted)

	assert.Empty(t, s.GetAppLiveManifests("app-1"))
}

func TestStore_OnUpdateResource_DependedResourceRetainsAppID(t *testing.T) {
	t.Parallel()

	s := newTestStore()

	deploy := makeUnstructuredDeployment("uid-deploy", map[string]string{
		provider.LabelApplication:        "app-1",
		provider.LabelOriginalAPIVersion: "apps/v1",
	})
	s.onAddResource(deploy)

	podOld := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "v1",
			"kind":       "Pod",
			"metadata": map[string]any{
				"uid":       "uid-pod",
				"namespace": "default",
				"name":      "simple-pod",
				"ownerReferences": []any{
					map[string]any{
						"apiVersion": "apps/v1",
						"kind":       "Deployment",
						"name":       "simple",
						"uid":        "uid-deploy",
					},
				},
			},
			"status": map[string]any{"phase": "Pending"},
		},
	}
	s.onAddResource(podOld)

	podNew := podOld.DeepCopy()
	require.NoError(t, unstructured.SetNestedField(podNew.Object, "Running", "status", "phase"))
	s.onUpdateResource(podOld, podNew)

	liveState, ok := s.getAppLiveState("app-1")
	require.True(t, ok)
	assert.Len(t, liveState.Resources, 2)
}

func TestStore_OnUpdateResource_DeletedUserAnnotationDetectedByDiffList(t *testing.T) {
	t.Parallel()

	s := newTestStore()

	oldObj := makeUnstructuredDeployment("uid-1", map[string]string{
		provider.LabelApplication:        "app-1",
		provider.LabelOriginalAPIVersion: "apps/v1",
		"example.com/custom":             "keep-me",
	})
	s.onAddResource(oldObj)

	newObj := makeUnstructuredDeployment("uid-1", map[string]string{
		provider.LabelApplication:        "app-1",
		provider.LabelOriginalAPIVersion: "apps/v1",
	})
	s.onUpdateResource(oldObj, newObj)

	headManifest := provider.MakeManifest(
		provider.ResourceKey{APIVersion: "apps/v1", Kind: "Deployment", Namespace: "default", Name: "simple"},
		makeUnstructuredDeployment("", map[string]string{
			"example.com/custom": "keep-me",
		}),
	)
	result, err := provider.DiffList(
		s.GetAppLiveManifests("app-1"),
		[]provider.Manifest{headManifest},
		zap.NewNop(),
		diff.WithEquateEmpty(),
		diff.WithIgnoreAddingMapKeys(),
		diff.WithCompareNumberAndNumericString(),
	)
	require.NoError(t, err)
	assert.False(t, result.NoChange())
	assert.Len(t, result.Changes, 1)
}
