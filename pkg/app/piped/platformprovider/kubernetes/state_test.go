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
