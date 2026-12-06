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

package planpreview

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
)

func setupAppDir(t *testing.T, fnYAML string) (string, *sdk.ApplicationConfig[lambdaconfig.ApplicationSpec]) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app.pipecd.yaml"), []byte(`apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: lambda-app
  plugins:
    lambda:
      input:
        functionManifestFile: function.yaml
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "function.yaml"), []byte(fnYAML), 0o644))
	cfg := sdk.LoadApplicationConfigForTest[lambdaconfig.ApplicationSpec](t, filepath.Join(dir, "app.pipecd.yaml"), "lambda")
	return dir, cfg
}

func TestPlugin_GetPlanPreview(t *testing.T) {
	t.Parallel()

	runningDir, runningCfg := setupAppDir(t, `apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: demo-fn
  role: arn:aws:iam::123:role/r
  image: 123.dkr.ecr.us-east-1.amazonaws.com/demo:v1
  memory: 256
  timeout: 15
`)
	targetDir, targetCfg := setupAppDir(t, `apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: demo-fn
  role: arn:aws:iam::123:role/r
  image: 123.dkr.ecr.us-east-1.amazonaws.com/demo:v2
  memory: 512
  timeout: 15
`)

	dts := []*sdk.DeployTarget[lambdaconfig.DeployTargetConfig]{{Name: "aws-dev"}}
	p := &Plugin{}

	t.Run("detects manifest diff", func(t *testing.T) {
		resp, err := p.GetPlanPreview(context.Background(), &lambdaconfig.PluginConfig{}, dts, &sdk.GetPlanPreviewInput[lambdaconfig.ApplicationSpec]{
			Request: sdk.GetPlanPreviewRequest[lambdaconfig.ApplicationSpec]{
				RunningDeploymentSource: sdk.DeploymentSource[lambdaconfig.ApplicationSpec]{
					ApplicationDirectory: runningDir,
					CommitHash:           "commit-1",
					ApplicationConfig:    runningCfg,
				},
				TargetDeploymentSource: sdk.DeploymentSource[lambdaconfig.ApplicationSpec]{
					ApplicationDirectory: targetDir,
					CommitHash:           "commit-2",
					ApplicationConfig:    targetCfg,
				},
			},
		})
		require.NoError(t, err)
		require.Len(t, resp.Results, 1)
		assert.False(t, resp.Results[0].NoChange)
		assert.Equal(t, "diff", resp.Results[0].DiffLanguage)
		assert.Contains(t, string(resp.Results[0].Details), "-  memory: 256")
		assert.Contains(t, string(resp.Results[0].Details), "+  memory: 512")
	})

	t.Run("no changes detected when identical", func(t *testing.T) {
		resp, err := p.GetPlanPreview(context.Background(), &lambdaconfig.PluginConfig{}, dts, &sdk.GetPlanPreviewInput[lambdaconfig.ApplicationSpec]{
			Request: sdk.GetPlanPreviewRequest[lambdaconfig.ApplicationSpec]{
				RunningDeploymentSource: sdk.DeploymentSource[lambdaconfig.ApplicationSpec]{
					ApplicationDirectory: runningDir,
					CommitHash:           "commit-1",
					ApplicationConfig:    runningCfg,
				},
				TargetDeploymentSource: sdk.DeploymentSource[lambdaconfig.ApplicationSpec]{
					ApplicationDirectory: runningDir,
					CommitHash:           "commit-1",
					ApplicationConfig:    runningCfg,
				},
			},
		})
		require.NoError(t, err)
		require.Len(t, resp.Results, 1)
		assert.True(t, resp.Results[0].NoChange)
		assert.Equal(t, "No changes were detected", resp.Results[0].Summary)
	})
}
