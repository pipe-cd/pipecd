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
	"fmt"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/config"
)

const strategyTestService = `apiVersion: v1
kind: Service
metadata:
  name: simple
spec:
  selector:
    app: simple
  ports:
    - port: 80
`

func strategyTestDeployment(image string) string {
	return fmt.Sprintf(`apiVersion: apps/v1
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
    spec:
      containers:
        - name: simple
          image: %s
`, image)
}

// strategyTestSource writes the given files and an application config with the given plugin input
// to a new directory, and returns the deployment source of that directory.
func strategyTestSource(t *testing.T, commit, input string, files map[string]string) sdk.DeploymentSource[kubeconfig.KubernetesApplicationSpec] {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}

	cfgFile := filepath.Join(dir, "app.pipecd.yaml")
	require.NoError(t, os.WriteFile(cfgFile, []byte(fmt.Sprintf(`apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: simple
  plugins:
    kubernetes_multicluster:
      input: %s
`, input)), 0o644))

	return sdk.DeploymentSource[kubeconfig.KubernetesApplicationSpec]{
		ApplicationDirectory:      dir,
		CommitHash:                commit,
		ApplicationConfig:         sdk.LoadApplicationConfigForTest[kubeconfig.KubernetesApplicationSpec](t, cfgFile, "kubernetes_multicluster"),
		ApplicationConfigFilename: "app.pipecd.yaml",
	}
}

func TestPlugin_DetermineStrategy(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"v1.yaml": strategyTestDeployment("nginx:1"),
		"v2.yaml": strategyTestDeployment("nginx:2"),
	}

	testcases := []struct {
		name         string
		running      string
		runningFiles map[string]string
		target       string
		targetFiles  map[string]string
		want         *sdk.DetermineStrategyResponse
	}{
		{
			name:         "nothing changed",
			running:      `{manifests: [v1.yaml]}`,
			runningFiles: files,
			target:       `{manifests: [v1.yaml]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyQuickSync,
				Summary:  "Quick sync by applying all manifests",
			},
		},
		{
			name:         "the config selects another manifest file with a new image",
			running:      `{manifests: [v1.yaml]}`,
			runningFiles: files,
			target:       `{manifests: [v2.yaml]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyPipelineSync,
				Summary:  "Sync progressively because of updating image nginx from 1 to 2",
			},
		},
		{
			name:         "the config adds a manifest file that the running commit does not have",
			running:      `{manifests: [v1.yaml]}`,
			runningFiles: files,
			target:       `{manifests: [v1.yaml, service.yaml]}`,
			targetFiles:  map[string]string{"v1.yaml": files["v1.yaml"], "service.yaml": strategyTestService},
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyQuickSync,
				Summary:  "Quick sync by applying all manifests",
			},
		},
		{
			name:         "the config removes a manifest file that the target commit does not have",
			running:      `{manifests: [v1.yaml, service.yaml]}`,
			runningFiles: map[string]string{"v1.yaml": files["v1.yaml"], "service.yaml": strategyTestService},
			target:       `{manifests: [v2.yaml]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyPipelineSync,
				Summary:  "Sync progressively because of updating image nginx from 1 to 2",
			},
		},
		{
			name:         "nothing changed for the deploy targets",
			running:      `{multiTargets: [{target: {name: c1}, manifests: [v1.yaml]}, {target: {name: c2}, manifests: [v2.yaml]}]}`,
			runningFiles: files,
			target:       `{multiTargets: [{target: {name: c1}, manifests: [v1.yaml]}, {target: {name: c2}, manifests: [v2.yaml]}]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyQuickSync,
				Summary:  "Quick sync by applying all manifests",
			},
		},
		{
			name:         "one deploy target selects another manifest file with a new image",
			running:      `{multiTargets: [{target: {name: c1}, manifests: [v1.yaml]}, {target: {name: c2}, manifests: [v1.yaml]}]}`,
			runningFiles: files,
			target:       `{multiTargets: [{target: {name: c1}, manifests: [v1.yaml]}, {target: {name: c2}, manifests: [v2.yaml]}]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyPipelineSync,
				Summary:  "Sync progressively because of updating image nginx from 1 to 2",
			},
		},
		{
			name:         "the deploy targets are listed in another order",
			running:      `{multiTargets: [{target: {name: c1}, manifests: [v1.yaml]}, {target: {name: c2}, manifests: [v2.yaml]}]}`,
			runningFiles: files,
			target:       `{multiTargets: [{target: {name: c2}, manifests: [v2.yaml]}, {target: {name: c1}, manifests: [v1.yaml]}]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyQuickSync,
				Summary:  "Quick sync by applying all manifests",
			},
		},
		{
			name:         "a deploy target is added with a manifest file that the running commit does not have",
			running:      `{multiTargets: [{target: {name: c1}, manifests: [v1.yaml]}]}`,
			runningFiles: map[string]string{"v1.yaml": files["v1.yaml"]},
			target:       `{multiTargets: [{target: {name: c1}, manifests: [v1.yaml]}, {target: {name: c2}, manifests: [v2.yaml]}]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyQuickSync,
				Summary:  "Quick sync by applying all manifests",
			},
		},
		{
			name:         "a deploy target is added while the image of another one changes",
			running:      `{multiTargets: [{target: {name: c1}, manifests: [v1.yaml]}]}`,
			runningFiles: map[string]string{"v1.yaml": files["v1.yaml"]},
			target:       `{multiTargets: [{target: {name: c2}, manifests: [v1.yaml]}, {target: {name: c1}, manifests: [v2.yaml]}]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyPipelineSync,
				Summary:  "Sync progressively because of updating image nginx from 1 to 2",
			},
		},
		{
			name:         "multiTargets are introduced with a new image",
			running:      `{manifests: [v1.yaml]}`,
			runningFiles: files,
			target:       `{multiTargets: [{target: {name: c1}, manifests: [v2.yaml]}]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyPipelineSync,
				Summary:  "Sync progressively because of updating image nginx from 1 to 2",
			},
		},
		{
			name:         "multiTargets are removed with a new image",
			running:      `{multiTargets: [{target: {name: c1}, manifests: [v1.yaml]}]}`,
			runningFiles: files,
			target:       `{manifests: [v2.yaml]}`,
			targetFiles:  files,
			want: &sdk.DetermineStrategyResponse{
				Strategy: sdk.SyncStrategyPipelineSync,
				Summary:  "Sync progressively because of updating image nginx from 1 to 2",
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			input := &sdk.DetermineStrategyInput[kubeconfig.KubernetesApplicationSpec]{
				Request: sdk.DetermineStrategyRequest[kubeconfig.KubernetesApplicationSpec]{
					Deployment: sdk.Deployment{
						PipedID:         "piped-id",
						ApplicationID:   "app-id",
						ApplicationName: "simple",
					},
					RunningDeploymentSource: strategyTestSource(t, "running", tc.running, tc.runningFiles),
					TargetDeploymentSource:  strategyTestSource(t, "target", tc.target, tc.targetFiles),
				},
				Client: sdk.NewClient(nil, "kubernetes_multicluster", "", "", nil, nil),
				Logger: zaptest.NewLogger(t),
			}

			got, err := (&Plugin{}).DetermineStrategy(t.Context(), &kubeconfig.KubernetesPluginConfig{}, input)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
