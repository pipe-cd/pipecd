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

package livestate

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/pipe-cd/piped-plugin-sdk-go/diff"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/provider"
)

func makeTestManifest(t *testing.T, yaml string) provider.Manifest {
	t.Helper()
	manifests, err := provider.ParseManifests(yaml)
	require.NoError(t, err)
	require.Len(t, manifests, 1)
	return manifests[0]
}

func makeTestDiffChange(t *testing.T, oldYAML, newYAML string) provider.DiffListChange {
	t.Helper()
	old := makeTestManifest(t, oldYAML)
	new := makeTestManifest(t, newYAML)

	oldData, err := old.MarshalJSON()
	require.NoError(t, err)
	oldUnstructured := unstructured.Unstructured{}
	err = oldUnstructured.UnmarshalJSON(oldData)
	require.NoError(t, err)

	newData, err := new.MarshalJSON()
	require.NoError(t, err)
	newUnstructured := unstructured.Unstructured{}
	err = newUnstructured.UnmarshalJSON(newData)
	require.NoError(t, err)

	result, err := diff.DiffUnstructureds(oldUnstructured, newUnstructured, old.Key().String(),
		diff.WithEquateEmpty(),
		diff.WithIgnoreAddingMapKeys(),
		diff.WithCompareNumberAndNumericString(),
	)
	require.NoError(t, err)

	return provider.DiffListChange{
		Old:  old,
		New:  new,
		Diff: result,
	}
}

func TestCalculateSyncState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		diffResult   *provider.DiffListResult
		commitHash   string
		deployTarget *sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]
		want         sdk.ApplicationSyncState
	}{
		{
			name: "all resources are in sync",
			diffResult: &provider.DiffListResult{
				Adds:    []provider.Manifest{},
				Deletes: []provider.Manifest{},
				Changes: []provider.DiffListChange{},
			},
			commitHash: "1234567",
			deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
				Name: "cluster1",
			},
			want: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateSynced,
				ShortReason: "",
				Reason:      "",
			},
		},
		{
			name: "changed one resource",
			diffResult: &provider.DiffListResult{
				Changes: []provider.DiffListChange{
					makeTestDiffChange(t, `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: test-deployment
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: test
  template:
    metadata:
      labels:
        app: test
    spec:
      containers:
      - name: app
        image: nginx:1.19
`, `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: test-deployment
  namespace: default
spec:
  replicas: 3
  selector:
    matchLabels:
      app: test
  template:
    metadata:
      labels:
        app: test
    spec:
      containers:
      - name: app
        image: nginx:1.20
`),
				},
			},
			commitHash: "1234567",
			deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
				Name: "cluster1",
			},
			want: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: "There are 1 manifests not synced (0 adds, 0 deletes, 1 changes)",
				Reason: `Diff between the defined state in Git at commit 1234567 and actual state in cluster: cluster1

--- Actual   (LiveState)
+++ Expected (Git)

# 1. name="test-deployment", kind="Deployment", namespace="default", apiGroup="apps"

  spec:
    #spec.replicas
-   replicas: 1
+   replicas: 3

    template:
      spec:
        containers:
          -
            #spec.template.spec.containers.0.image
-           image: nginx:1.19
+           image: nginx:1.20


`,
			},
		},
		{
			name: "changed two resources",
			diffResult: &provider.DiffListResult{
				Changes: []provider.DiffListChange{
					makeTestDiffChange(t, `
apiVersion: v1
kind: Service
metadata:
  name: test-service
  namespace: default
spec:
  ports:
  - port: 80
    targetPort: 8080
  selector:
    app: test
`, `
apiVersion: v1
kind: Service
metadata:
  name: test-service
  namespace: default
spec:
  ports:
  - port: 443
    targetPort: 8443
  selector:
    app: test
`),
					makeTestDiffChange(t, `
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: test-ingress
  namespace: default
spec:
  rules:
  - host: old.example.com
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: test-service
            port:
              number: 80
`, `
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: test-ingress
  namespace: default
spec:
  rules:
  - host: new.example.com
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: test-service
            port:
              number: 443
`),
				},
			},
			commitHash: "1234567",
			deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
				Name: "cluster1",
			},
			want: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: "There are 2 manifests not synced (0 adds, 0 deletes, 2 changes)",
				Reason: `Diff between the defined state in Git at commit 1234567 and actual state in cluster: cluster1

--- Actual   (LiveState)
+++ Expected (Git)

# 1. name="test-service", kind="Service", namespace="default", apiGroup=""

  spec:
    ports:
      -
        #spec.ports.0.port
-       port: 80
+       port: 443

        #spec.ports.0.targetPort
-       targetPort: 8080
+       targetPort: 8443


# 2. name="test-ingress", kind="Ingress", namespace="default", apiGroup="networking.k8s.io"

  spec:
    rules:
      -
        #spec.rules.0.host
-       host: old.example.com
+       host: new.example.com

        http:
          paths:
            - backend:
                service:
                  port:
                    #spec.rules.0.http.paths.0.backend.service.port.number
-                   number: 80
+                   number: 443


`,
			},
		},
		{
			name: "resource deletion and addition",
			diffResult: &provider.DiffListResult{
				Adds: []provider.Manifest{
					makeTestManifest(t, `
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: test-pvc
  namespace: default
spec:
  accessModes:
    - ReadWriteOnce
  resources:
    requests:
      storage: 1Gi
`),
				},
				Deletes: []provider.Manifest{
					makeTestManifest(t, `
apiVersion: v1
kind: Pod
metadata:
  name: test-pod
  namespace: default
spec:
  containers:
  - name: app
    image: nginx:1.19
`),
				},
			},
			commitHash: "1234567",
			deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
				Name: "cluster1",
			},
			want: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: "There are 2 manifests not synced (1 adds, 1 deletes, 0 changes)",
				Reason: `Diff between the defined state in Git at commit 1234567 and actual state in cluster: cluster1

--- Actual   (LiveState)
+++ Expected (Git)

- 1. name="test-pod", kind="Pod", namespace="default", apiGroup=""

+ 2. name="test-pvc", kind="PersistentVolumeClaim", namespace="default", apiGroup=""

`,
			},
		},
		{
			name: "config map data is masked",
			diffResult: &provider.DiffListResult{
				Changes: []provider.DiffListChange{
					makeTestDiffChange(t, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: old-value
`, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: new-value
`),
				},
			},
			commitHash: "1234567",
			deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
				Name: "cluster1",
			},
			want: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: "There are 1 manifests not synced (0 adds, 0 deletes, 1 changes)",
				Reason: `Diff between the defined state in Git at commit 1234567 and actual state in cluster: cluster1

--- Actual   (LiveState)
+++ Expected (Git)

# 1. name="test-config", kind="ConfigMap", namespace="default", apiGroup=""

  data:
    #data.key
-   key: *****
+   key: *****


`,
			},
		},
		{
			name: "secret data is masked",
			diffResult: &provider.DiffListResult{
				Changes: []provider.DiffListChange{
					makeTestDiffChange(t, `
apiVersion: v1
kind: Secret
metadata:
  name: test-secret
  namespace: default
data:
  username: YWRtaW4=
  password: c2VjcmV0
`, `
apiVersion: v1
kind: Secret
metadata:
  name: test-secret
  namespace: default
data:
  username: dXNlcg==
  password: bmV3c2VjcmV0
`),
				},
			},
			commitHash: "1234567",
			deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
				Name: "cluster1",
			},
			want: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: "There are 1 manifests not synced (0 adds, 0 deletes, 1 changes)",
				Reason: `Diff between the defined state in Git at commit 1234567 and actual state in cluster: cluster1

--- Actual   (LiveState)
+++ Expected (Git)

# 1. name="test-secret", kind="Secret", namespace="default", apiGroup=""

  data:
    #data.password
-   password: *****
+   password: *****

    #data.username
-   username: *****
+   username: *****


`,
			},
		},
		{
			name: "maximum three changes are shown",
			diffResult: &provider.DiffListResult{
				Changes: []provider.DiffListChange{
					makeTestDiffChange(t, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: config1
  namespace: default
data:
  key: value1
`, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: config1
  namespace: default
data:
  key: new-value1
`),
					makeTestDiffChange(t, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: config2
  namespace: default
data:
  key: value2
`, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: config2
  namespace: default
data:
  key: new-value2
`),
					makeTestDiffChange(t, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: config3
  namespace: default
data:
  key: value3
`, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: config3
  namespace: default
data:
  key: new-value3
`),
					makeTestDiffChange(t, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: config4
  namespace: default
data:
  key: value4
`, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: config4
  namespace: default
data:
  key: new-value4
`),
				},
			},
			commitHash: "1234567",
			deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
				Name: "cluster1",
			},
			want: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: "There are 4 manifests not synced (0 adds, 0 deletes, 4 changes)",
				Reason: `Diff between the defined state in Git at commit 1234567 and actual state in cluster: cluster1

--- Actual   (LiveState)
+++ Expected (Git)

# 1. name="config1", kind="ConfigMap", namespace="default", apiGroup=""

  data:
    #data.key
-   key: *****
+   key: *****


# 2. name="config2", kind="ConfigMap", namespace="default", apiGroup=""

  data:
    #data.key
-   key: *****
+   key: *****


# 3. name="config3", kind="ConfigMap", namespace="default", apiGroup=""

  data:
    #data.key
-   key: *****
+   key: *****


... (omitted 1 other changed manifests)
`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := calculateSyncState(tt.diffResult, tt.commitHash, tt.deployTarget)
			assert.Equal(t, tt.want, got)
		})
	}
}
func Test_calculateSyncStatus(t *testing.T) {
	t.Parallel()

	type args struct {
		states []sdk.ApplicationSyncState
	}
	tests := []struct {
		name string
		args args
		want sdk.ApplicationSyncStatus
	}{
		{
			name: "all states are Synced",
			args: args{
				states: []sdk.ApplicationSyncState{
					{Status: sdk.ApplicationSyncStateSynced},
					{Status: sdk.ApplicationSyncStateSynced},
				},
			},
			want: sdk.ApplicationSyncStateSynced,
		},
		{
			name: "one state is OutOfSync",
			args: args{
				states: []sdk.ApplicationSyncState{
					{Status: sdk.ApplicationSyncStateSynced},
					{Status: sdk.ApplicationSyncStateOutOfSync},
				},
			},
			want: sdk.ApplicationSyncStateOutOfSync,
		},
		{
			name: "one state is Unknown",
			args: args{
				states: []sdk.ApplicationSyncState{
					{Status: sdk.ApplicationSyncStateSynced},
					{Status: sdk.ApplicationSyncStateUnknown},
				},
			},
			want: sdk.ApplicationSyncStateUnknown,
		},
		{
			name: "one state is InvalidConfig",
			args: args{
				states: []sdk.ApplicationSyncState{
					{Status: sdk.ApplicationSyncStateSynced},
					{Status: sdk.ApplicationSyncStateInvalidConfig},
				},
			},
			want: sdk.ApplicationSyncStateInvalidConfig,
		},
		{
			name: "priority: InvalidConfig > Unknown > OutOfSync > Synced",
			args: args{
				states: []sdk.ApplicationSyncState{
					{Status: sdk.ApplicationSyncStateSynced},
					{Status: sdk.ApplicationSyncStateOutOfSync},
					{Status: sdk.ApplicationSyncStateUnknown},
					{Status: sdk.ApplicationSyncStateInvalidConfig},
				},
			},
			want: sdk.ApplicationSyncStateInvalidConfig,
		},
		{
			name: "priority: Unknown > OutOfSync > Synced",
			args: args{
				states: []sdk.ApplicationSyncState{
					{Status: sdk.ApplicationSyncStateSynced},
					{Status: sdk.ApplicationSyncStateOutOfSync},
					{Status: sdk.ApplicationSyncStateUnknown},
				},
			},
			want: sdk.ApplicationSyncStateUnknown,
		},
		{
			name: "priority: OutOfSync > Synced",
			args: args{
				states: []sdk.ApplicationSyncState{
					{Status: sdk.ApplicationSyncStateSynced},
					{Status: sdk.ApplicationSyncStateOutOfSync},
				},
			},
			want: sdk.ApplicationSyncStateOutOfSync,
		},
		{
			name: "empty states returns Synced",
			args: args{
				states: []sdk.ApplicationSyncState{},
			},
			want: sdk.ApplicationSyncStateSynced,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := calculateSyncStatus(tt.args.states)
			assert.Equal(t, tt.want, got)
		})
	}
}

type fakeLoader struct {
	manifests []provider.Manifest
}

func (l *fakeLoader) LoadManifests(_ context.Context, _ provider.LoaderInput) ([]provider.Manifest, error) {
	return l.manifests, nil
}

func TestSyncState_UnrelatedCommit(t *testing.T) {
	t.Parallel()

	const (
		deployedCommit = "c3fc924fcb8570b32a6078d2089af9c3e744a381"
		headCommit     = "e2274af3caed2f2fe23bf9c0ee7a8b830758c356"
	)

	// The live resource was deployed at deployedCommit, so it carries that commit hash.
	live := makeTestManifest(t, `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
  namespace: default
  labels:
    app: simple
    pipecd.dev/managed-by: piped
    pipecd.dev/piped: piped-id
    pipecd.dev/application: app-id
    pipecd.dev/commit-hash: `+deployedCommit+`
  annotations:
    pipecd.dev/managed-by: piped
    pipecd.dev/piped: piped-id
    pipecd.dev/application: app-id
    pipecd.dev/original-api-version: apps/v1
    pipecd.dev/resource-key: apps:Deployment::simple
    pipecd.dev/commit-hash: `+deployedCommit+`
spec:
  replicas: 2
`)

	// The manifest in Git has not been changed, but the repository has a newer commit.
	git := makeTestManifest(t, `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
  labels:
    app: simple
spec:
  replicas: 2
`)

	p := Plugin{}
	input := &sdk.GetLivestateInput[kubeconfig.KubernetesApplicationSpec]{
		Request: sdk.GetLivestateRequest[kubeconfig.KubernetesApplicationSpec]{
			PipedID:       "piped-id",
			ApplicationID: "app-id",
			DeploymentSource: sdk.DeploymentSource[kubeconfig.KubernetesApplicationSpec]{
				CommitHash: headCommit,
			},
		},
	}

	gitManifests, err := p.loadManifests(t.Context(), input, &kubeconfig.KubernetesApplicationSpec{}, &fakeLoader{manifests: []provider.Manifest{git}}, zaptest.NewLogger(t), nil)
	require.NoError(t, err)

	dt := &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{Name: "cluster1"}
	got, err := p.makeAppSyncState([]provider.Manifest{live}, gitManifests, dt, headCommit, zaptest.NewLogger(t))
	require.NoError(t, err)

	assert.Equal(t, sdk.ApplicationSyncStateSynced, got.Status, got.Reason)
}

func TestMakeAppSyncState_AppStateInformer(t *testing.T) {
	t.Parallel()

	const (
		deployment = `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  replicas: 2
`
		gitSecret = `
apiVersion: v1
kind: Secret
metadata:
  name: web-token
data:
  token: Z2l0
`
		// Rotated in the cluster.
		liveSecret = `
apiVersion: v1
kind: Secret
metadata:
  name: web-token
data:
  token: cm90YXRlZA==
`
		gitHPA = `
apiVersion: autoscaling/v1
kind: HorizontalPodAutoscaler
metadata:
  name: web
spec:
  maxReplicas: 5
`
		// The cluster returns the same resource in its preferred version.
		liveHPA = `
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: web
spec:
  maxReplicas: 5
`
	)

	matcher := func(apiVersion, kind string) []kubeconfig.KubernetesResourceMatcher {
		return []kubeconfig.KubernetesResourceMatcher{{APIVersion: apiVersion, Kind: kind}}
	}

	tests := []struct {
		name            string
		live            []string
		git             []string
		informer        kubeconfig.KubernetesAppStateInformer
		wantShortReason string
	}{
		{
			name:            "a changed resource is out of sync without AppStateInformer",
			live:            []string{deployment, liveSecret},
			git:             []string{deployment, gitSecret},
			wantShortReason: "There are 1 manifests not synced (0 adds, 0 deletes, 1 changes)",
		},
		{
			name:     "excluded resource",
			live:     []string{deployment, liveSecret},
			git:      []string{deployment, gitSecret},
			informer: kubeconfig.KubernetesAppStateInformer{ExcludeResources: matcher("v1", "Secret")},
		},
		{
			name:     "excluded resource that is only in Git",
			live:     []string{deployment},
			git:      []string{deployment, gitSecret},
			informer: kubeconfig.KubernetesAppStateInformer{ExcludeResources: matcher("v1", "Secret")},
		},
		{
			name:     "excluded resource that is only in the cluster",
			live:     []string{deployment, liveSecret},
			git:      []string{deployment},
			informer: kubeconfig.KubernetesAppStateInformer{ExcludeResources: matcher("v1", "Secret")},
		},
		{
			name:     "resource that is not included",
			live:     []string{deployment, liveSecret},
			git:      []string{deployment, gitSecret},
			informer: kubeconfig.KubernetesAppStateInformer{IncludeResources: matcher("apps/v1", "Deployment")},
		},
		{
			name:     "resource excluded by the API version of the cluster",
			live:     []string{deployment, liveHPA},
			git:      []string{deployment, gitHPA},
			informer: kubeconfig.KubernetesAppStateInformer{ExcludeResources: matcher("autoscaling/v2", "HorizontalPodAutoscaler")},
		},
		{
			name:            "missing resource included by the API version of the cluster is out of sync",
			live:            []string{deployment},
			git:             []string{deployment, gitHPA},
			informer:        kubeconfig.KubernetesAppStateInformer{IncludeResources: matcher("autoscaling/v2", "HorizontalPodAutoscaler")},
			wantShortReason: "There are 1 manifests not synced (1 adds, 0 deletes, 0 changes)",
		},
		{
			name:     "missing resource excluded by the API version of the cluster",
			live:     []string{deployment},
			git:      []string{deployment, gitHPA},
			informer: kubeconfig.KubernetesAppStateInformer{ExcludeResources: matcher("autoscaling/v2", "HorizontalPodAutoscaler")},
		},
		{
			name:     "missing resource of the same kind in another API group is not included",
			live:     []string{deployment},
			git:      []string{deployment, gitHPA},
			informer: kubeconfig.KubernetesAppStateInformer{IncludeResources: matcher("example.com/v1", "HorizontalPodAutoscaler")},
		},
		{
			name:            "watched resource that is missing in the cluster is out of sync",
			live:            []string{liveSecret},
			git:             []string{deployment, gitSecret},
			informer:        kubeconfig.KubernetesAppStateInformer{ExcludeResources: matcher("v1", "Secret")},
			wantShortReason: "There are 1 manifests not synced (1 adds, 0 deletes, 0 changes)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parse := func(yamls []string) []provider.Manifest {
				manifests := make([]provider.Manifest, 0, len(yamls))
				for _, y := range yamls {
					manifests = append(manifests, makeTestManifest(t, y))
				}
				return manifests
			}
			dt := &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
				Name:   "cluster1",
				Config: kubeconfig.KubernetesDeployTargetConfig{AppStateInformer: tt.informer},
			}

			got, err := Plugin{}.makeAppSyncState(parse(tt.live), parse(tt.git), dt, "0123456789", zaptest.NewLogger(t))
			require.NoError(t, err)

			wantStatus := sdk.ApplicationSyncStateSynced
			if tt.wantShortReason != "" {
				wantStatus = sdk.ApplicationSyncStateOutOfSync
			}
			assert.Equal(t, wantStatus, got.Status, got.Reason)
			assert.Equal(t, tt.wantShortReason, got.ShortReason)
		})
	}
}

// capturingLoader records the LoaderInput it receives so tests can assert on it.
type capturingLoader struct {
	capturedInput provider.LoaderInput
}

func (c *capturingLoader) LoadManifests(_ context.Context, input provider.LoaderInput) ([]provider.Manifest, error) {
	c.capturedInput = input
	return nil, nil
}

func TestLoadManifests_KustomizeOverrides(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		specInput   kubeconfig.KubernetesDeploymentInput
		multiTarget *kubeconfig.KubernetesMultiTarget
		wantVersion string
		wantOptions map[string]string
	}{
		{
			name: "top-level version and options used when multiTarget has none",
			specInput: kubeconfig.KubernetesDeploymentInput{
				KustomizeVersion: "5.3.0",
				KustomizeOptions: map[string]string{"flag": "val"},
			},
			multiTarget: &kubeconfig.KubernetesMultiTarget{},
			wantVersion: "5.3.0",
			wantOptions: map[string]string{"flag": "val"},
		},
		{
			name: "multiTarget version overrides top-level version",
			specInput: kubeconfig.KubernetesDeploymentInput{
				KustomizeVersion: "5.3.0",
			},
			multiTarget: &kubeconfig.KubernetesMultiTarget{
				KustomizeVersion: "5.4.3",
			},
			wantVersion: "5.4.3",
			wantOptions: nil,
		},
		{
			name: "multiTarget options override top-level options",
			specInput: kubeconfig.KubernetesDeploymentInput{
				KustomizeOptions: map[string]string{"original": "val"},
			},
			multiTarget: &kubeconfig.KubernetesMultiTarget{
				KustomizeOptions: map[string]string{"load-restrictor": "LoadRestrictionsNone"},
			},
			wantVersion: "",
			wantOptions: map[string]string{"load-restrictor": "LoadRestrictionsNone"},
		},
		{
			name: "multiTarget version and options both override top-level",
			specInput: kubeconfig.KubernetesDeploymentInput{
				KustomizeVersion: "5.3.0",
				KustomizeOptions: map[string]string{"flag": "val"},
			},
			multiTarget: &kubeconfig.KubernetesMultiTarget{
				KustomizeVersion: "5.4.3",
				KustomizeOptions: map[string]string{"enable-helm": ""},
			},
			wantVersion: "5.4.3",
			wantOptions: map[string]string{"enable-helm": ""},
		},
		{
			name: "empty multiTarget version falls back to top-level version",
			specInput: kubeconfig.KubernetesDeploymentInput{
				KustomizeVersion: "5.3.0",
			},
			multiTarget: &kubeconfig.KubernetesMultiTarget{
				KustomizeVersion: "",
			},
			wantVersion: "5.3.0",
		},
		{
			name: "nil multiTarget uses top-level values",
			specInput: kubeconfig.KubernetesDeploymentInput{
				KustomizeVersion: "5.3.0",
				KustomizeOptions: map[string]string{"key": "val"},
			},
			multiTarget: nil,
			wantVersion: "5.3.0",
			wantOptions: map[string]string{"key": "val"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cl := &capturingLoader{}
			p := &Plugin{}

			input := &sdk.GetLivestateInput[kubeconfig.KubernetesApplicationSpec]{}
			spec := &kubeconfig.KubernetesApplicationSpec{
				Input: tt.specInput,
			}

			_, err := p.loadManifests(context.Background(), input, spec, cl, zaptest.NewLogger(t), tt.multiTarget)
			require.NoError(t, err)

			assert.Equal(t, tt.wantVersion, cl.capturedInput.KustomizeVersion)
			assert.Equal(t, tt.wantOptions, cl.capturedInput.KustomizeOptions)
		})
	}
}
