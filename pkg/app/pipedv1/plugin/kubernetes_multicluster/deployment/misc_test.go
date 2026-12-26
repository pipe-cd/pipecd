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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/provider"
)

func TestCheckVariantSelectorInWorkload(t *testing.T) {
	t.Parallel()

	const (
		variantLabel   = "pipecd.dev/variant"
		primaryVariant = "primary"
	)
	testcases := []struct {
		name     string
		manifest string
	}{
		{
			name: "missing variant in selector",
			manifest: `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
  template:
    metadata:
      labels:
        app: simple
`,
		},
		{
			name: "missing variant in template labels",
			manifest: `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
      pipecd.dev/variant: primary
  template:
    metadata:
      labels:
        app: simple
`,
		},
		{
			name: "wrong variant in selector",
			manifest: `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
      pipecd.dev/variant: canary
  template:
    metadata:
      labels:
        app: simple
`,
		},
		{
			name: "wrong variant in template labels",
			manifest: `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
      pipecd.dev/variant: primary
  template:
    metadata:
      labels:
        app: simple
        pipecd.dev/variant: canary
`,
		},
		{
			name: "ok",
			manifest: `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
      pipecd.dev/variant: primary
  template:
    metadata:
      labels:
        app: simple
        pipecd.dev/variant: primary
`,
		},
	}

	expected := `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
      pipecd.dev/variant: primary
  template:
    metadata:
      labels:
        app: simple
        pipecd.dev/variant: primary
`
	generatedManifests, err := provider.ParseManifests(expected)
	require.NoError(t, err)
	require.Equal(t, 1, len(generatedManifests))

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			manifests, err := provider.ParseManifests(tc.manifest)
			require.NoError(t, err)
			require.Equal(t, 1, len(manifests))

			err = ensureVariantSelectorInWorkload(manifests[0], variantLabel, primaryVariant)
			assert.NoError(t, err)
			assert.Equal(t, generatedManifests[0], manifests[0])
		})
	}

}

func TestGenerateVariantServiceManifests(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name       string
		inputYAML  string
		variant    string
		expectYAML string
	}{
		{
			name: "fields that a ClusterIP service cannot have",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: my-service
  annotations:
    service.beta.kubernetes.io/load-balancer-source-ranges: 10.0.0.0/8
    example.com/team: web
spec:
  selector:
    app: my-app
  type: LoadBalancer
  loadBalancerClass: example.com/internal
  allocateLoadBalancerNodePorts: true
  externalTrafficPolicy: Local
  healthCheckNodePort: 32000
  clusterIP: 10.0.0.50
  clusterIPs:
    - 10.0.0.50
  ports:
    - name: http
      port: 80
      targetPort: 8080
      nodePort: 30080
    - name: https
      port: 443
      targetPort: 8443
      nodePort: 30443
`,
			variant: "canary",
			expectYAML: `
apiVersion: v1
kind: Service
metadata:
  name: my-service-canary
  annotations:
    example.com/team: web
    pipecd.dev/resource-key: :Service::my-service-canary
spec:
  selector:
    app: my-app
    pipecd.dev/variant: canary
  type: ClusterIP
  ports:
    - name: http
      port: 80
      targetPort: 8080
    - name: https
      port: 443
      targetPort: 8443
`,
		},
		{
			name: "headless service stays headless",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: my-service
spec:
  selector:
    app: my-app
  clusterIP: None
  ports:
    - port: 80
`,
			variant: "baseline",
			expectYAML: `
apiVersion: v1
kind: Service
metadata:
  name: my-service-baseline
  annotations:
    pipecd.dev/resource-key: :Service::my-service-baseline
spec:
  selector:
    app: my-app
    pipecd.dev/variant: baseline
  type: ClusterIP
  clusterIP: None
  ports:
    - port: 80
`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			services, err := provider.ParseManifests(tc.inputYAML)
			require.NoError(t, err)
			got, err := generateVariantServiceManifests(services, "pipecd.dev/variant", tc.variant, tc.variant)
			require.NoError(t, err)
			expects, err := provider.ParseManifests(tc.expectYAML)
			require.NoError(t, err)
			require.Equal(t, len(expects), len(got))

			for i := range expects {
				var wantSvc, gotSvc corev1.Service
				require.NoError(t, expects[i].ConvertToStructuredObject(&wantSvc))
				require.NoError(t, got[i].ConvertToStructuredObject(&gotSvc))
				assert.Equal(t, wantSvc, gotSvc)
			}
		})
	}
}

func TestAddVariantLabelsAndAnnotations(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name         string
		inputYAML    string
		variantLabel string
		variant      string
		wantLabels   map[string]string
		wantAnnots   map[string]string
	}{
		{
			name: "single manifest",
			inputYAML: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
`,
			variantLabel: "pipecd.dev/variant",
			variant:      "primary",
			wantLabels:   map[string]string{"pipecd.dev/variant": "primary"},
			wantAnnots:   map[string]string{"pipecd.dev/variant": "primary"},
		},
		{
			name: "multiple manifests",
			inputYAML: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: config1
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: config2
`,
			variantLabel: "custom/label",
			variant:      "canary",
			wantLabels:   map[string]string{"custom/label": "canary"},
			wantAnnots:   map[string]string{"custom/label": "canary"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			manifests, err := provider.ParseManifests(tc.inputYAML)
			require.NoError(t, err)
			require.NotEmpty(t, manifests)

			addVariantLabelsAndAnnotations(manifests, tc.variantLabel, tc.variant)

			for _, m := range manifests {
				labelsMap, _, err := m.NestedMap("metadata", "labels")
				require.NoError(t, err)
				labels := map[string]string{}
				for k, v := range labelsMap {
					if strVal, ok := v.(string); ok {
						labels[k] = strVal
					}
				}
				for k, v := range tc.wantLabels {
					assert.Equal(t, v, labels[k], "label %q should be %q", k, v)
				}
				annots := m.GetAnnotations()
				for k, v := range tc.wantAnnots {
					assert.Equal(t, v, annots[k], "annotation %q should be %q", k, v)
				}
			}
		})
	}
}

func TestGenerateVariantWorkloadManifestsImagePullSecrets(t *testing.T) {
	t.Parallel()

	manifests, err := provider.ParseManifests(`
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  replicas: 2
  selector:
    matchLabels:
      app: simple
  template:
    metadata:
      labels:
        app: simple
    spec:
      imagePullSecrets:
      - name: registry-credentials
      - name: shared-registry-credentials
      containers:
      - name: helloworld
        image: registry.example.com/helloworld:v1.0.0
---
apiVersion: v1
kind: Secret
metadata:
  name: registry-credentials
type: kubernetes.io/dockerconfigjson
data:
  .dockerconfigjson: e30=
`)
	require.NoError(t, err)
	require.Len(t, manifests, 2)

	generated, err := generateVariantWorkloadManifests(manifests[:1], nil, manifests[1:], "pipecd.dev/variant", "canary-variant", "canary", nil)
	require.NoError(t, err)
	require.Len(t, generated, 1)

	d := &appsv1.Deployment{}
	require.NoError(t, generated[0].ConvertToStructuredObject(d))
	// registry-credentials is in the manifests, so the variant gets its own copy
	// and must pull images with it. shared-registry-credentials is not, so it stays.
	assert.Equal(t, []corev1.LocalObjectReference{
		{Name: "registry-credentials-canary"},
		{Name: "shared-registry-credentials"},
	}, d.Spec.Template.Spec.ImagePullSecrets)
}

func TestFilterStageTargets(t *testing.T) {
	t.Parallel()

	makeTC := func(name string) stageTarget {
		return stageTarget{
			deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{Name: name},
		}
	}

	all := []stageTarget{makeTC("us"), makeTC("eu"), makeTC("ap")}

	tests := []struct {
		name         string
		stageTargets []string
		wantNames    []string
	}{
		{
			name:         "empty filter returns all targets",
			stageTargets: nil,
			wantNames:    []string{"us", "eu", "ap"},
		},
		{
			name:         "single target selected",
			stageTargets: []string{"us"},
			wantNames:    []string{"us"},
		},
		{
			name:         "multiple targets selected",
			stageTargets: []string{"us", "ap"},
			wantNames:    []string{"us", "ap"},
		},
		{
			name:         "unknown target name is silently ignored",
			stageTargets: []string{"unknown"},
			wantNames:    []string{},
		},
		{
			name:         "mix of known and unknown names",
			stageTargets: []string{"eu", "unknown"},
			wantNames:    []string{"eu"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := filterStageTargets(all, tt.stageTargets)
			names := make([]string, len(got))
			for i, tc := range got {
				names[i] = tc.deployTarget.Name
			}
			assert.Equal(t, tt.wantNames, names)
		})
	}
}
