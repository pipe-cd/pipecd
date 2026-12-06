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

package livestate

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

type mockClient struct {
	getFunctionFn      func(ctx context.Context, name string) (*lambda.GetFunctionOutput, error)
	getTrafficConfigFn func(ctx context.Context, fm provider.FunctionManifest) (provider.RoutingTrafficConfig, error)
}

func (m *mockClient) IsFunctionExist(context.Context, string) (bool, error) { return false, nil }
func (m *mockClient) CreateFunction(context.Context, provider.FunctionManifest) error {
	return nil
}
func (m *mockClient) CreateFunctionFromSource(context.Context, provider.FunctionManifest, io.Reader) error {
	return nil
}
func (m *mockClient) UpdateFunction(context.Context, provider.FunctionManifest) error { return nil }
func (m *mockClient) UpdateFunctionFromSource(context.Context, provider.FunctionManifest, io.Reader) error {
	return nil
}
func (m *mockClient) PublishFunction(context.Context, provider.FunctionManifest) (string, error) {
	return "", nil
}
func (m *mockClient) ListFunctions(context.Context) ([]types.FunctionConfiguration, error) {
	return nil, nil
}
func (m *mockClient) GetFunction(ctx context.Context, name string) (*lambda.GetFunctionOutput, error) {
	return m.getFunctionFn(ctx, name)
}
func (m *mockClient) GetTrafficConfig(ctx context.Context, fm provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
	return m.getTrafficConfigFn(ctx, fm)
}
func (m *mockClient) CreateTrafficConfig(context.Context, provider.FunctionManifest, string) error {
	return nil
}
func (m *mockClient) UpdateTrafficConfig(context.Context, provider.FunctionManifest, provider.RoutingTrafficConfig) error {
	return nil
}

func TestPlugin_GetLivestate(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.pipecd.yaml"), []byte(`apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: lambda-app
  plugins:
    lambda:
      input:
        functionManifestFile: function.yaml
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "function.yaml"), []byte(`apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: demo-fn
  role: arn:aws:iam::123:role/r
  image: 123.dkr.ecr.us-east-1.amazonaws.com/demo:v1
  memory: 256
  timeout: 15
`), 0o644))

	appCfg := sdk.LoadApplicationConfigForTest[lambdaconfig.ApplicationSpec](t, filepath.Join(tmpDir, "app.pipecd.yaml"), "lambda")
	dts := []*sdk.DeployTarget[lambdaconfig.DeployTargetConfig]{{Name: "aws-dev"}}
	input := &sdk.GetLivestateInput[lambdaconfig.ApplicationSpec]{
		Request: sdk.GetLivestateRequest[lambdaconfig.ApplicationSpec]{
			DeploymentSource: sdk.DeploymentSource[lambdaconfig.ApplicationSpec]{
				ApplicationDirectory: tmpDir,
				CommitHash:           "commit-123",
				ApplicationConfig:    appCfg,
			},
		},
		Logger: zap.NewNop(),
	}

	t.Run("synced function and alias", func(t *testing.T) {
		p := &Plugin{
			client: &mockClient{
				getFunctionFn: func(_ context.Context, _ string) (*lambda.GetFunctionOutput, error) {
					return &lambda.GetFunctionOutput{
						Configuration: &types.FunctionConfiguration{
							FunctionArn:  aws.String("arn:aws:lambda:us-east-1:123:function:demo-fn"),
							FunctionName: aws.String("demo-fn"),
							Role:         aws.String("arn:aws:iam::123:role/r"),
							MemorySize:   aws.Int32(256),
							Timeout:      aws.Int32(15),
							State:        types.StateActive,
						},
						Code: &types.FunctionCodeLocation{
							ImageUri: aws.String("123.dkr.ecr.us-east-1.amazonaws.com/demo:v1"),
						},
						Tags: map[string]string{
							provider.LabelCommitHash: "commit-123",
						},
					}, nil
				},
				getTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
					return provider.RoutingTrafficConfig{
						provider.TrafficPrimaryVersionKeyName: {Version: "3", Percent: 100},
					}, nil
				},
			},
		}

		resp, err := p.GetLivestate(context.Background(), &lambdaconfig.PluginConfig{}, dts, input)
		require.NoError(t, err)
		assert.Equal(t, sdk.ApplicationSyncStateSynced, resp.SyncState.Status)
		require.Len(t, resp.LiveState.Resources, 2)
		assert.Equal(t, resourceTypeFunction, resp.LiveState.Resources[0].ResourceType)
		assert.Equal(t, sdk.ResourceHealthStateHealthy, resp.LiveState.Resources[0].HealthStatus)
		assert.Equal(t, resourceTypeAlias, resp.LiveState.Resources[1].ResourceType)
	})

	t.Run("unrelated repository HEAD commit still reports Synced", func(t *testing.T) {
		p := &Plugin{
			client: &mockClient{
				getFunctionFn: func(_ context.Context, _ string) (*lambda.GetFunctionOutput, error) {
					return &lambda.GetFunctionOutput{
						Configuration: &types.FunctionConfiguration{
							FunctionArn:      aws.String("arn:aws:lambda:us-east-1:123:function:demo-fn"),
							FunctionName:     aws.String("demo-fn"),
							Role:             aws.String("arn:aws:iam::123:role/r"),
							MemorySize:       aws.Int32(256),
							Timeout:          aws.Int32(15),
							Architectures:    []types.Architecture{types.ArchitectureX8664},
							EphemeralStorage: &types.EphemeralStorage{Size: aws.Int32(512)},
							VpcConfig:        &types.VpcConfigResponse{},
							State:            types.StateActive,
						},
						Code: &types.FunctionCodeLocation{
							ImageUri: aws.String("123.dkr.ecr.us-east-1.amazonaws.com/demo:v1"),
						},
						Tags: map[string]string{
							provider.LabelCommitHash: "commit-old",
						},
					}, nil
				},
				getTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
					return provider.RoutingTrafficConfig{
						provider.TrafficPrimaryVersionKeyName: {Version: "3", Percent: 100},
					}, nil
				},
			},
		}

		resp, err := p.GetLivestate(context.Background(), &lambdaconfig.PluginConfig{}, dts, input)
		require.NoError(t, err)
		assert.Equal(t, sdk.ApplicationSyncStateSynced, resp.SyncState.Status)
	})

	t.Run("missing Service alias reports OutOfSync", func(t *testing.T) {
		p := &Plugin{
			client: &mockClient{
				getFunctionFn: func(_ context.Context, _ string) (*lambda.GetFunctionOutput, error) {
					return &lambda.GetFunctionOutput{
						Configuration: &types.FunctionConfiguration{
							FunctionArn:  aws.String("arn:aws:lambda:us-east-1:123:function:demo-fn"),
							FunctionName: aws.String("demo-fn"),
							Role:         aws.String("arn:aws:iam::123:role/r"),
							MemorySize:   aws.Int32(256),
							Timeout:      aws.Int32(15),
							State:        types.StateActive,
						},
						Code: &types.FunctionCodeLocation{
							ImageUri: aws.String("123.dkr.ecr.us-east-1.amazonaws.com/demo:v1"),
						},
					}, nil
				},
				getTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
					return nil, provider.ErrNotFound
				},
			},
		}

		resp, err := p.GetLivestate(context.Background(), &lambdaconfig.PluginConfig{}, dts, input)
		require.NoError(t, err)
		assert.Equal(t, sdk.ApplicationSyncStateOutOfSync, resp.SyncState.Status)
		assert.Contains(t, resp.SyncState.ShortReason, provider.DefaultAliasName)
	})

	t.Run("alias query error propagates error", func(t *testing.T) {
		wantErr := errors.New("access denied")
		p := &Plugin{
			client: &mockClient{
				getFunctionFn: func(_ context.Context, _ string) (*lambda.GetFunctionOutput, error) {
					return &lambda.GetFunctionOutput{
						Configuration: &types.FunctionConfiguration{
							FunctionArn:  aws.String("arn:aws:lambda:us-east-1:123:function:demo-fn"),
							FunctionName: aws.String("demo-fn"),
							State:        types.StateActive,
						},
					}, nil
				},
				getTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
					return nil, wantErr
				},
			},
		}

		_, err := p.GetLivestate(context.Background(), &lambdaconfig.PluginConfig{}, dts, input)
		require.ErrorIs(t, err, wantErr)
	})

	t.Run("VPC or architecture or user tag drift reports OutOfSync", func(t *testing.T) {
		p := &Plugin{
			client: &mockClient{
				getFunctionFn: func(_ context.Context, _ string) (*lambda.GetFunctionOutput, error) {
					return &lambda.GetFunctionOutput{
						Configuration: &types.FunctionConfiguration{
							FunctionArn:   aws.String("arn:aws:lambda:us-east-1:123:function:demo-fn"),
							FunctionName:  aws.String("demo-fn"),
							Role:          aws.String("arn:aws:iam::123:role/r"),
							MemorySize:    aws.Int32(256),
							Timeout:       aws.Int32(15),
							Architectures: []types.Architecture{types.ArchitectureArm64},
							State:         types.StateActive,
						},
						Code: &types.FunctionCodeLocation{
							ImageUri: aws.String("123.dkr.ecr.us-east-1.amazonaws.com/demo:v1"),
						},
					}, nil
				},
				getTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
					return provider.RoutingTrafficConfig{
						provider.TrafficPrimaryVersionKeyName: {Version: "3", Percent: 100},
					}, nil
				},
			},
		}

		resp, err := p.GetLivestate(context.Background(), &lambdaconfig.PluginConfig{}, dts, input)
		require.NoError(t, err)
		assert.Equal(t, sdk.ApplicationSyncStateOutOfSync, resp.SyncState.Status)
		assert.Equal(t, "architectures differ", resp.SyncState.Reason)
	})

	t.Run("function not found reports OutOfSync", func(t *testing.T) {
		p := &Plugin{
			client: &mockClient{
				getFunctionFn: func(_ context.Context, _ string) (*lambda.GetFunctionOutput, error) {
					return nil, provider.ErrNotFound
				},
			},
		}

		resp, err := p.GetLivestate(context.Background(), &lambdaconfig.PluginConfig{}, dts, input)
		require.NoError(t, err)
		assert.Equal(t, sdk.ApplicationSyncStateOutOfSync, resp.SyncState.Status)
	})
}
