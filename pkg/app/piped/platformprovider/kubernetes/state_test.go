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

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestDetermineIngressHealth(t *testing.T) {
	tests := []struct {
		name       string
		ingress    []interface{}
		wantStatus model.KubernetesResourceState_HealthStatus
		wantDesc   string
	}{
		{
			name:       "pending",
			wantStatus: model.KubernetesResourceState_OTHER,
			wantDesc:   "Ingress points for the load-balancer are in progress",
		},
		{
			name:       "IP assigned",
			ingress:    []interface{}{map[string]interface{}{"ip": "192.0.2.1"}},
			wantStatus: model.KubernetesResourceState_HEALTHY,
		},
		{
			name:       "hostname assigned",
			ingress:    []interface{}{map[string]interface{}{"hostname": "example.com"}},
			wantStatus: model.KubernetesResourceState_HEALTHY,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := &unstructured.Unstructured{Object: map[string]interface{}{
				"apiVersion": "networking.k8s.io/v1",
				"kind":       "Ingress",
				"status": map[string]interface{}{
					"loadBalancer": map[string]interface{}{"ingress": tt.ingress},
				},
			}}
			status, desc := determineIngressHealth(obj)
			if status != tt.wantStatus || desc != tt.wantDesc {
				t.Errorf("determineIngressHealth() = (%v, %q), want (%v, %q)", status, desc, tt.wantStatus, tt.wantDesc)
			}
		})
	}
}

func TestDetermineDeploymentHealth_ProgressDeadlineExceeded(t *testing.T) {
	t.Parallel()

	obj := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "apps/v1",
		"kind":       "Deployment",
		"metadata": map[string]interface{}{
			"name":       "demo",
			"generation": int64(2),
		},
		"spec": map[string]interface{}{
			"replicas": int64(2),
		},
		"status": map[string]interface{}{
			"observedGeneration": int64(2),
			"replicas":           int64(2),
			"updatedReplicas":    int64(2),
			"availableReplicas":  int64(2),
			"conditions": []interface{}{
				map[string]interface{}{
					"type":   "Progressing",
					"reason": "ProgressDeadlineExceeded",
				},
			},
		},
	}}

	status, desc := determineDeploymentHealth(obj)
	if status != model.KubernetesResourceState_OTHER {
		t.Fatalf("status = %v, want %v", status, model.KubernetesResourceState_OTHER)
	}
	wantDesc := `Deployment "demo" exceeded its progress deadline`
	if desc != wantDesc {
		t.Fatalf("desc = %q, want %q", desc, wantDesc)
	}
}

func TestDetermineStatefulSetHealth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		strategy   map[string]interface{}
		replicas   int64
		statusMap  map[string]interface{}
		wantStatus model.KubernetesResourceState_HealthStatus
		wantDesc   string
	}{
		{
			name: "rolling update with nil partition and mismatched revision",
			strategy: map[string]interface{}{
				"type":          "RollingUpdate",
				"rollingUpdate": map[string]interface{}{},
			},
			replicas: 2,
			statusMap: map[string]interface{}{
				"observedGeneration": int64(1),
				"readyReplicas":      int64(2),
				"updatedReplicas":    int64(1),
				"updateRevision":     "rev2",
				"currentRevision":    "rev1",
			},
			wantStatus: model.KubernetesResourceState_OTHER,
			wantDesc:   "Waiting for statefulset rolling update to complete 1 pods at revision rev2",
		},
		{
			name: "rolling update with zero partition and mismatched revision",
			strategy: map[string]interface{}{
				"type": "RollingUpdate",
				"rollingUpdate": map[string]interface{}{
					"partition": int64(0),
				},
			},
			replicas: 2,
			statusMap: map[string]interface{}{
				"observedGeneration": int64(1),
				"readyReplicas":      int64(2),
				"updatedReplicas":    int64(1),
				"updateRevision":     "rev2",
				"currentRevision":    "rev1",
			},
			wantStatus: model.KubernetesResourceState_OTHER,
			wantDesc:   "Waiting for statefulset rolling update to complete 1 pods at revision rev2",
		},
		{
			name: "partitioned rollout in progress",
			strategy: map[string]interface{}{
				"type": "RollingUpdate",
				"rollingUpdate": map[string]interface{}{
					"partition": int64(2),
				},
			},
			replicas: 5,
			statusMap: map[string]interface{}{
				"observedGeneration": int64(1),
				"readyReplicas":      int64(5),
				"updatedReplicas":    int64(2),
				"updateRevision":     "rev2",
				"currentRevision":    "rev1",
			},
			wantStatus: model.KubernetesResourceState_OTHER,
			wantDesc:   "Waiting for partitioned roll out to finish because 2 out of 3 new pods have been updated",
		},
		{
			name: "partitioned rollout completed",
			strategy: map[string]interface{}{
				"type": "RollingUpdate",
				"rollingUpdate": map[string]interface{}{
					"partition": int64(2),
				},
			},
			replicas: 5,
			statusMap: map[string]interface{}{
				"observedGeneration": int64(1),
				"readyReplicas":      int64(5),
				"updatedReplicas":    int64(3),
				"updateRevision":     "rev2",
				"currentRevision":    "rev1",
			},
			wantStatus: model.KubernetesResourceState_HEALTHY,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			obj := &unstructured.Unstructured{Object: map[string]interface{}{
				"apiVersion": "apps/v1",
				"kind":       "StatefulSet",
				"metadata": map[string]interface{}{
					"name":       "sts",
					"generation": int64(1),
				},
				"spec": map[string]interface{}{
					"replicas":       tt.replicas,
					"updateStrategy": tt.strategy,
				},
				"status": tt.statusMap,
			}}
			status, desc := determineStatefulSetHealth(obj)
			if status != tt.wantStatus || desc != tt.wantDesc {
				t.Fatalf("determineStatefulSetHealth() = (%v, %q), want (%v, %q)", status, desc, tt.wantStatus, tt.wantDesc)
			}
		})
	}
}
