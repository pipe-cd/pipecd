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

package deployment

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/provider"
)

func TestGeneratePrimaryManifests_AddVariantLabelToConfiguredWorkloads(t *testing.T) {
	t.Parallel()

	const manifestsYAML = `
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: chosen
spec:
  selector:
    matchLabels:
      app: chosen
  template:
    metadata:
      labels:
        app: chosen
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: helper
spec:
  selector:
    matchLabels:
      app: helper
  template:
    metadata:
      labels:
        app: helper
`

	tests := []struct {
		name      string
		workloads []kubeconfig.K8sResourceReference
		selected  string
	}{
		{
			name:      "configured StatefulSet",
			workloads: []kubeconfig.K8sResourceReference{{Kind: "StatefulSet", Name: "chosen"}},
			selected:  "chosen",
		},
		{
			name:     "default Deployments",
			selected: "helper",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			manifests, err := provider.ParseManifests(manifestsYAML)
			require.NoError(t, err)

			appCfg := &kubeconfig.KubernetesApplicationSpec{Workloads: tt.workloads}
			got, err := generatePrimaryManifests(appCfg, manifests, kubeconfig.K8sPrimaryRolloutStageOptions{
				AddVariantLabelToSelector: true,
			}, "pipecd.dev/variant", "primary")
			require.NoError(t, err)
			require.Len(t, got, 2)

			for _, manifest := range got {
				selector, found, err := manifest.NestedStringMap("spec", "selector", "matchLabels")
				require.NoError(t, err)
				require.True(t, found)

				templateLabels, found, err := manifest.NestedStringMap("spec", "template", "metadata", "labels")
				require.NoError(t, err)
				require.True(t, found)

				if manifest.Name() == tt.selected {
					assert.Equal(t, "primary", selector["pipecd.dev/variant"])
					assert.Equal(t, "primary", templateLabels["pipecd.dev/variant"])
				} else {
					assert.NotContains(t, selector, "pipecd.dev/variant")
					assert.NotContains(t, templateLabels, "pipecd.dev/variant")
				}
			}
		})
	}
}
