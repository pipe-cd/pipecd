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

package store

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes/provider"
)

func TestGetApplicationResources(t *testing.T) {
	dtr := newDeployTargetResources("target-1")

	app1 := dtr.getApplicationResources("app-1")
	require.NotNil(t, app1)
	assert.Equal(t, "target-1", app1.deployTarget)

	// Fetching the same appID returns the same instance
	app1Again := dtr.getApplicationResources("app-1")
	assert.Same(t, app1, app1Again)

	// Fetching a different appID returns a distinct instance
	app2 := dtr.getApplicationResources("app-2")
	require.NotNil(t, app2)
	assert.NotSame(t, app1, app2)
}

func TestGetApplicationResources_Concurrent(t *testing.T) {
	dtr := newDeployTargetResources("target-concurrent")

	var wg sync.WaitGroup
	workers := 100

	for i := range workers {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			appID := fmt.Sprintf("app-%d", workerID%10)
			app := dtr.getApplicationResources(appID)
			assert.NotNil(t, app)
		}(i)
	}

	wg.Wait()

	// Verify all 10 application entries exist in the map
	dtr.mu.RLock()
	defer dtr.mu.RUnlock()
	assert.Len(t, dtr.applications, 10)
}

func TestDeployTargetResources_multipleAPIVersions(t *testing.T) {
	t.Parallel()

	const appID = "app-1"

	// hpa returns the same HorizontalPodAutoscaler as it is served in the given API version.
	// The original API version is the one it was defined with in Git.
	hpa := func(t *testing.T, apiVersion, original string, maxReplicas int) provider.Manifest {
		t.Helper()
		metric := "targetCPUUtilizationPercentage: 80"
		if apiVersion != "autoscaling/v1" {
			metric = "metrics: [{type: Resource, resource: {name: cpu, target: {type: Utilization, averageUtilization: 80}}}]"
		}
		manifests, err := provider.ParseManifests(fmt.Sprintf(`
apiVersion: %s
kind: HorizontalPodAutoscaler
metadata:
  name: web
  uid: hpa-uid
  annotations:
    pipecd.dev/managed-by: piped
    pipecd.dev/application: %s
    pipecd.dev/original-api-version: %s
spec:
  maxReplicas: %d
  %s
`, apiVersion, appID, original, maxReplicas, metric))
		require.NoError(t, err)
		require.Len(t, manifests, 1)
		return manifests[0]
	}

	testcases := []struct {
		name     string
		original string
		// The API versions in the order in which their events are received.
		order    []string
		expected string
	}{
		{
			name:     "defined as v2, v1 is received last",
			original: "autoscaling/v2",
			order:    []string{"autoscaling/v2", "autoscaling/v1"},
			expected: "autoscaling/v2",
		},
		{
			name:     "defined as v2, v2 is received last",
			original: "autoscaling/v2",
			order:    []string{"autoscaling/v1", "autoscaling/v2"},
			expected: "autoscaling/v2",
		},
		{
			name:     "defined as v1, v2 is received last",
			original: "autoscaling/v1",
			order:    []string{"autoscaling/v1", "autoscaling/v2"},
			expected: "autoscaling/v1",
		},
		{
			name:     "defined as v1, v1 is received last",
			original: "autoscaling/v1",
			order:    []string{"autoscaling/v2", "autoscaling/v1"},
			expected: "autoscaling/v1",
		},
		{
			name:     "defined in a version that is no longer served",
			original: "autoscaling/v2beta2",
			order:    []string{"autoscaling/v2", "autoscaling/v1"},
			expected: "autoscaling/v2",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dtr := newDeployTargetResources("target-1")
			app := dtr.getApplicationResources(appID)
			requireOne := func(expected provider.Manifest) {
				t.Helper()
				require.Equal(t, []provider.Manifest{expected}, app.getManagedResources())
				require.Equal(t, []provider.Manifest{expected}, app.livestate())
			}

			for _, v := range tc.order {
				dtr.onAdd(hpa(t, v, tc.original, 5))
			}
			dtr.initialize()
			requireOne(hpa(t, tc.expected, tc.original, 5))

			for _, v := range tc.order {
				dtr.onUpdate(hpa(t, v, tc.original, 5), hpa(t, v, tc.original, 10))
			}
			requireOne(hpa(t, tc.expected, tc.original, 10))

			for _, v := range tc.order {
				dtr.onDelete(hpa(t, v, tc.original, 10))
			}
			assert.Empty(t, app.getManagedResources())
			assert.Empty(t, app.livestate())
		})
	}
}

func TestDeployTargetResources_changeOriginalAPIVersion(t *testing.T) {
	t.Parallel()

	const (
		appID = "app-1"
		v1    = "autoscaling/v1"
		v2    = "autoscaling/v2"
	)

	hpa := func(apiVersion, original string) provider.Manifest {
		return provider.FromUnstructured(&unstructured.Unstructured{Object: map[string]any{
			"apiVersion": apiVersion,
			"kind":       "HorizontalPodAutoscaler",
			"metadata": map[string]any{
				"name": "web",
				"uid":  "hpa-uid",
				"annotations": map[string]any{
					provider.LabelManagedBy:          provider.ManagedByPiped,
					provider.LabelApplication:        appID,
					provider.LabelOriginalAPIVersion: original,
				},
			},
		}})
	}

	// The events of the API versions are received independently, so any of them can be the first one.
	for _, order := range [][]string{{v1, v2}, {v2, v1}} {
		t.Run(order[0]+" is received first", func(t *testing.T) {
			t.Parallel()

			dtr := newDeployTargetResources("target-1")
			for _, v := range order {
				dtr.onAdd(hpa(v, v1))
			}
			dtr.initialize()
			for _, v := range order {
				dtr.onUpdate(hpa(v, v1), hpa(v, v2))
			}

			require.Equal(t, []provider.Manifest{hpa(v2, v2)}, dtr.getApplicationResources(appID).getManagedResources())
		})
	}
}
