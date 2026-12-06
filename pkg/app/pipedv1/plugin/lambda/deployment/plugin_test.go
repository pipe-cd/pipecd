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
	"context"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
)

func setupDeploymentSource(t *testing.T, fnYAML string, commit string) sdk.DeploymentSource[lambdaconfig.ApplicationSpec] {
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
	return sdk.DeploymentSource[lambdaconfig.ApplicationSpec]{
		ApplicationDirectory: dir,
		CommitHash:           commit,
		ApplicationConfig:    cfg,
	}
}

func TestPlugin_FetchDefinedStages(t *testing.T) {
	t.Parallel()
	p := &Plugin{}
	assert.Equal(t, []string{StageLambdaSync, StageLambdaCanaryRollout, StageLambdaPromote, StageLambdaRollback}, p.FetchDefinedStages())
}

func TestPlugin_DetermineVersionsAndStrategy(t *testing.T) {
	t.Parallel()

	runningDS := setupDeploymentSource(t, `apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: demo-fn
  role: arn:aws:iam::123:role/r
  image: 123.dkr.ecr.us-east-1.amazonaws.com/demo:v1
  memory: 256
  timeout: 15
`, "commit-1")
	targetDS := setupDeploymentSource(t, `apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: demo-fn
  role: arn:aws:iam::123:role/r
  image: 123.dkr.ecr.us-east-1.amazonaws.com/demo:v2
  memory: 256
  timeout: 15
`, "commit-2")

	p := &Plugin{}

	verResp, err := p.DetermineVersions(context.Background(), &lambdaconfig.PluginConfig{}, &sdk.DetermineVersionsInput[lambdaconfig.ApplicationSpec]{
		Request: sdk.DetermineVersionsRequest[lambdaconfig.ApplicationSpec]{
			DeploymentSource: targetDS,
		},
		Logger: zap.NewNop(),
	})
	require.NoError(t, err)
	assert.Equal(t, []sdk.ArtifactVersion{
		{Name: "demo", Version: "v2", URL: "123.dkr.ecr.us-east-1.amazonaws.com/demo:v2"},
	}, verResp.Versions)

	stratResp, err := p.DetermineStrategy(context.Background(), &lambdaconfig.PluginConfig{}, &sdk.DetermineStrategyInput[lambdaconfig.ApplicationSpec]{
		Request: sdk.DetermineStrategyRequest[lambdaconfig.ApplicationSpec]{
			RunningDeploymentSource: runningDS,
			TargetDeploymentSource:  targetDS,
		},
		Logger: zap.NewNop(),
	})
	require.NoError(t, err)
	assert.Equal(t, sdk.SyncStrategyPipelineSync, stratResp.Strategy)
}
