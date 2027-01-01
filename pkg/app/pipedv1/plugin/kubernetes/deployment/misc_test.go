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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes/provider"
)

func TestCheckVariantSelectorInWorkload(t *testing.T) {
	t.Parallel()

	const (
		variantLabel   = "pipecd.dev/variant"
		primaryVariant = "primary"
	)
	testcases := []struct {
		name      string
		manifest  string
		expectErr bool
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
			expectErr: true,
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
			expectErr: true,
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
			expectErr: true,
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
			expectErr: true,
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

			err = checkVariantSelectorInWorkload(manifests[0], variantLabel, primaryVariant)
			if tc.expectErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			err = ensureVariantSelectorInWorkload(manifests[0], variantLabel, primaryVariant)
			assert.NoError(t, err)
			assert.Equal(t, generatedManifests[0], manifests[0])
		})
	}

}

func TestGenerateVariantServiceManifests(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name         string
		inputYAML    string
		variantLabel string
		variant      string
		nameSuffix   string
		expectYAML   string
	}{
		{
			name: "basic service variant",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: my-service
spec:
  selector:
    app: my-app
  type: NodePort
  ports:
    - port: 80
      targetPort: 8080
  externalIPs:
    - 1.2.3.4
  loadBalancerIP: 5.6.7.8
  loadBalancerSourceRanges:
    - 0.0.0.0/0
`,
			variantLabel: "pipecd.dev/variant",
			variant:      "canary",
			nameSuffix:   "canary",
			expectYAML: `
apiVersion: v1
kind: Service
metadata:
  name: my-service-canary
  annotations:
    pipecd.dev/resource-key: :Service::my-service-canary
spec:
  selector:
    app: my-app
    pipecd.dev/variant: canary
  type: ClusterIP
  ports:
    - port: 80
      targetPort: 8080
`,
		},
		{
			name: "service with no selector",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: test-svc
spec:
  ports:
    - port: 443
      targetPort: 8443
`,
			variantLabel: "pipecd.dev/variant",
			variant:      "primary",
			nameSuffix:   "primary",
			expectYAML: `
apiVersion: v1
kind: Service
metadata:
  name: test-svc-primary
  annotations:
    pipecd.dev/resource-key: :Service::test-svc-primary
spec:
  selector:
    pipecd.dev/variant: primary
  type: ClusterIP
  ports:
    - port: 443
      targetPort: 8443
`,
		},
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
			variantLabel: "pipecd.dev/variant",
			variant:      "canary",
			nameSuffix:   "canary",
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
			variantLabel: "pipecd.dev/variant",
			variant:      "baseline",
			nameSuffix:   "baseline",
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
			got, err := generateVariantServiceManifests(services, tc.variantLabel, tc.variant, tc.nameSuffix)
			require.NoError(t, err)
			expects, err := provider.ParseManifests(tc.expectYAML)
			require.NoError(t, err)
			require.Equal(t, len(expects), len(got))

			for i := range expects {
				var wantSvc, gotSvc corev1.Service
				err := expects[i].ConvertToStructuredObject(&wantSvc)
				require.NoError(t, err)
				err = got[i].ConvertToStructuredObject(&gotSvc)
				require.NoError(t, err)

				assert.Equal(t, wantSvc, gotSvc)
			}
		})
	}
}

// TestGenerateVariantServiceManifests_acceptedByAPIServer creates the original Service
// and then its variant on a real API server, which validates the fields of each Service type.
func TestGenerateVariantServiceManifests_acceptedByAPIServer(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name      string
		inputYAML string
	}{
		{
			name: "NodePort with a fixed node port",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: node-port
spec:
  selector:
    app: my-app
  type: NodePort
  ports:
    - port: 80
      targetPort: 8080
      nodePort: 30080
`,
		},
		{
			name: "LoadBalancer",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: load-balancer
  annotations:
    service.beta.kubernetes.io/load-balancer-source-ranges: 10.0.0.0/8
spec:
  selector:
    app: my-app
  type: LoadBalancer
  loadBalancerClass: example.com/internal
  allocateLoadBalancerNodePorts: true
  externalTrafficPolicy: Local
  healthCheckNodePort: 32000
  ports:
    - port: 80
      targetPort: 8080
      nodePort: 30081
`,
		},
		{
			name: "fixed cluster IP",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: fixed-cluster-ip
spec:
  selector:
    app: my-app
  clusterIP: 10.0.0.10
  ports:
    - port: 80
      targetPort: 8080
`,
		},
		{
			name: "headless",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: headless
spec:
  selector:
    app: my-app
  clusterIP: None
  ports:
    - port: 80
      targetPort: 8080
`,
		},
	}

	client, err := kubernetes.NewForConfig(setupEnvTest(t))
	require.NoError(t, err)

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			originals, err := provider.ParseManifests(tc.inputYAML)
			require.NoError(t, err)
			variants, err := generateVariantServiceManifests(originals, "pipecd.dev/variant", "canary", "canary")
			require.NoError(t, err)

			for _, m := range append(originals, variants...) {
				service := &corev1.Service{}
				require.NoError(t, m.ConvertToStructuredObject(service))
				_, err := client.CoreV1().Services("default").Create(t.Context(), service, metav1.CreateOptions{})
				require.NoError(t, err, "failed to create %s", m.Name())
			}
		})
	}
}

func TestGenerateVariantWorkloadManifests(t *testing.T) {
	t.Parallel()

	const (
		variantLabel  = "pipecd.dev/variant"
		canaryVariant = "canary-variant"
	)
	testcases := []struct {
		name           string
		manifestsFile  string
		configmapsFile string
		secretsFile    string
	}{
		{
			name:          "No configmap and secret",
			manifestsFile: "testdata/variant_workload_manifests/no-config-deployments.yaml",
		},
		{
			name:           "Has configmap and secret",
			manifestsFile:  "testdata/variant_workload_manifests/deployments.yaml",
			configmapsFile: "testdata/variant_workload_manifests/configmaps.yaml",
			secretsFile:    "testdata/variant_workload_manifests/secrets.yaml",
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			manifests, err := provider.LoadManifestsFromYAMLFile(tc.manifestsFile)
			require.NoError(t, err)
			require.Equal(t, 2, len(manifests))

			var configmaps, secrets []provider.Manifest
			if tc.configmapsFile != "" {
				configmaps, err = provider.LoadManifestsFromYAMLFile(tc.configmapsFile)
				require.NoError(t, err)
			}
			if tc.secretsFile != "" {
				secrets, err = provider.LoadManifestsFromYAMLFile(tc.secretsFile)
				require.NoError(t, err)
			}

			calculator := func(r *int32) int32 {
				return *r - 1
			}
			generatedManifests, err := generateVariantWorkloadManifests(
				manifests[:1],
				configmaps,
				secrets,
				variantLabel,
				canaryVariant,
				"canary",
				calculator,
			)
			require.NoError(t, err)
			require.Equal(t, 1, len(generatedManifests))

			assert.Equal(t, manifests[1], generatedManifests[0])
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

func TestDuplicateManifests(t *testing.T) {
	yaml := `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  labels:
    foo: bar
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: another-config
  labels:
    bar: baz
`
	manifests := mustParseManifests(t, yaml)
	require.Len(t, manifests, 2)

	nameSuffix := "canary"
	copied := duplicateManifests(manifests, nameSuffix)
	require.Len(t, copied, 2)

	// Check that names are suffixed and originals are unchanged
	assert.Equal(t, "test-config", manifests[0].Name())
	assert.Equal(t, "another-config", manifests[1].Name())
	assert.Equal(t, "test-config-canary", copied[0].Name())
	assert.Equal(t, "another-config-canary", copied[1].Name())

	// Mutate copied and ensure original is not affected
	copied[0].AddLabels(map[string]string{"foo": "changed"})

	var origCfg, copiedCfg corev1.ConfigMap
	err := manifests[0].ConvertToStructuredObject(&origCfg)
	require.NoError(t, err)
	err = copied[0].ConvertToStructuredObject(&copiedCfg)
	require.NoError(t, err)

	assert.Equal(t, "bar", origCfg.Labels["foo"], "original label should remain unchanged")
	assert.Equal(t, "changed", copiedCfg.Labels["foo"], "copied label should be updated")
}
