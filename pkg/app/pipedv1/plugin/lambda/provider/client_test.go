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

package provider

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type fakeLambdaAPI struct {
	getFunctionFn                 func(ctx context.Context, params *lambda.GetFunctionInput) (*lambda.GetFunctionOutput, error)
	createFunctionFn              func(ctx context.Context, params *lambda.CreateFunctionInput) (*lambda.CreateFunctionOutput, error)
	updateFunctionConfigurationFn func(ctx context.Context, params *lambda.UpdateFunctionConfigurationInput) (*lambda.UpdateFunctionConfigurationOutput, error)
	updateFunctionCodeFn          func(ctx context.Context, params *lambda.UpdateFunctionCodeInput) (*lambda.UpdateFunctionCodeOutput, error)
	publishVersionFn              func(ctx context.Context, params *lambda.PublishVersionInput) (*lambda.PublishVersionOutput, error)
	listFunctionsFn               func(ctx context.Context, params *lambda.ListFunctionsInput) (*lambda.ListFunctionsOutput, error)
	getAliasFn                    func(ctx context.Context, params *lambda.GetAliasInput) (*lambda.GetAliasOutput, error)
	createAliasFn                 func(ctx context.Context, params *lambda.CreateAliasInput) (*lambda.CreateAliasOutput, error)
	updateAliasFn                 func(ctx context.Context, params *lambda.UpdateAliasInput) (*lambda.UpdateAliasOutput, error)
	tagResourceFn                 func(ctx context.Context, params *lambda.TagResourceInput) (*lambda.TagResourceOutput, error)
	untagResourceFn               func(ctx context.Context, params *lambda.UntagResourceInput) (*lambda.UntagResourceOutput, error)
}

func (f *fakeLambdaAPI) GetFunction(ctx context.Context, params *lambda.GetFunctionInput, _ ...func(*lambda.Options)) (*lambda.GetFunctionOutput, error) {
	return f.getFunctionFn(ctx, params)
}
func (f *fakeLambdaAPI) CreateFunction(ctx context.Context, params *lambda.CreateFunctionInput, _ ...func(*lambda.Options)) (*lambda.CreateFunctionOutput, error) {
	return f.createFunctionFn(ctx, params)
}
func (f *fakeLambdaAPI) UpdateFunctionConfiguration(ctx context.Context, params *lambda.UpdateFunctionConfigurationInput, _ ...func(*lambda.Options)) (*lambda.UpdateFunctionConfigurationOutput, error) {
	return f.updateFunctionConfigurationFn(ctx, params)
}
func (f *fakeLambdaAPI) UpdateFunctionCode(ctx context.Context, params *lambda.UpdateFunctionCodeInput, _ ...func(*lambda.Options)) (*lambda.UpdateFunctionCodeOutput, error) {
	return f.updateFunctionCodeFn(ctx, params)
}
func (f *fakeLambdaAPI) PublishVersion(ctx context.Context, params *lambda.PublishVersionInput, _ ...func(*lambda.Options)) (*lambda.PublishVersionOutput, error) {
	return f.publishVersionFn(ctx, params)
}
func (f *fakeLambdaAPI) ListFunctions(ctx context.Context, params *lambda.ListFunctionsInput, _ ...func(*lambda.Options)) (*lambda.ListFunctionsOutput, error) {
	return f.listFunctionsFn(ctx, params)
}
func (f *fakeLambdaAPI) GetAlias(ctx context.Context, params *lambda.GetAliasInput, _ ...func(*lambda.Options)) (*lambda.GetAliasOutput, error) {
	return f.getAliasFn(ctx, params)
}
func (f *fakeLambdaAPI) CreateAlias(ctx context.Context, params *lambda.CreateAliasInput, _ ...func(*lambda.Options)) (*lambda.CreateAliasOutput, error) {
	return f.createAliasFn(ctx, params)
}
func (f *fakeLambdaAPI) UpdateAlias(ctx context.Context, params *lambda.UpdateAliasInput, _ ...func(*lambda.Options)) (*lambda.UpdateAliasOutput, error) {
	return f.updateAliasFn(ctx, params)
}
func (f *fakeLambdaAPI) TagResource(ctx context.Context, params *lambda.TagResourceInput, _ ...func(*lambda.Options)) (*lambda.TagResourceOutput, error) {
	return f.tagResourceFn(ctx, params)
}
func (f *fakeLambdaAPI) UntagResource(ctx context.Context, params *lambda.UntagResourceInput, _ ...func(*lambda.Options)) (*lambda.UntagResourceOutput, error) {
	return f.untagResourceFn(ctx, params)
}

func TestClient_IsFunctionExist(t *testing.T) {
	t.Parallel()

	t.Run("exists", func(t *testing.T) {
		c := &client{
			client: &fakeLambdaAPI{
				getFunctionFn: func(_ context.Context, _ *lambda.GetFunctionInput) (*lambda.GetFunctionOutput, error) {
					return &lambda.GetFunctionOutput{}, nil
				},
			},
			logger: zap.NewNop(),
		}
		ok, err := c.IsFunctionExist(context.Background(), "fn")
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("not found", func(t *testing.T) {
		c := &client{
			client: &fakeLambdaAPI{
				getFunctionFn: func(_ context.Context, _ *lambda.GetFunctionInput) (*lambda.GetFunctionOutput, error) {
					return nil, &types.ResourceNotFoundException{}
				},
			},
			logger: zap.NewNop(),
		}
		ok, err := c.IsFunctionExist(context.Background(), "fn")
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("unexpected error", func(t *testing.T) {
		wantErr := errors.New("access denied")
		c := &client{
			client: &fakeLambdaAPI{
				getFunctionFn: func(_ context.Context, _ *lambda.GetFunctionInput) (*lambda.GetFunctionOutput, error) {
					return nil, wantErr
				},
			},
			logger: zap.NewNop(),
		}
		ok, err := c.IsFunctionExist(context.Background(), "fn")
		require.ErrorIs(t, err, wantErr)
		assert.False(t, ok)
	})
}

func TestClient_TrafficConfig(t *testing.T) {
	t.Parallel()

	fm := FunctionManifest{Spec: FunctionManifestSpec{Name: "my-fn"}}

	t.Run("alias not found returns ErrNotFound", func(t *testing.T) {
		c := &client{
			client: &fakeLambdaAPI{
				getAliasFn: func(_ context.Context, _ *lambda.GetAliasInput) (*lambda.GetAliasOutput, error) {
					return nil, &types.ResourceNotFoundException{}
				},
			},
			logger: zap.NewNop(),
		}
		_, err := c.GetTrafficConfig(context.Background(), fm)
		require.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("single primary version", func(t *testing.T) {
		c := &client{
			client: &fakeLambdaAPI{
				getAliasFn: func(_ context.Context, _ *lambda.GetAliasInput) (*lambda.GetAliasOutput, error) {
					return &lambda.GetAliasOutput{
						FunctionVersion: aws.String("3"),
					}, nil
				},
			},
			logger: zap.NewNop(),
		}
		got, err := c.GetTrafficConfig(context.Background(), fm)
		require.NoError(t, err)
		assert.Equal(t, RoutingTrafficConfig{
			TrafficPrimaryVersionKeyName: {Version: "3", Percent: 100},
		}, got)
	})

	t.Run("primary and secondary split", func(t *testing.T) {
		c := &client{
			client: &fakeLambdaAPI{
				getAliasFn: func(_ context.Context, _ *lambda.GetAliasInput) (*lambda.GetAliasOutput, error) {
					return &lambda.GetAliasOutput{
						FunctionVersion: aws.String("4"),
						RoutingConfig: &types.AliasRoutingConfiguration{
							AdditionalVersionWeights: map[string]float64{
								"3": 0.25,
							},
						},
					}, nil
				},
			},
			logger: zap.NewNop(),
		}
		got, err := c.GetTrafficConfig(context.Background(), fm)
		require.NoError(t, err)
		assert.Equal(t, RoutingTrafficConfig{
			TrafficPrimaryVersionKeyName:   {Version: "4", Percent: 75},
			TrafficSecondaryVersionKeyName: {Version: "3", Percent: 25},
		}, got)
	})

	t.Run("update alias encodes secondary weight fraction", func(t *testing.T) {
		var captured *lambda.UpdateAliasInput
		c := &client{
			client: &fakeLambdaAPI{
				updateAliasFn: func(_ context.Context, params *lambda.UpdateAliasInput) (*lambda.UpdateAliasOutput, error) {
					captured = params
					return &lambda.UpdateAliasOutput{}, nil
				},
			},
			logger: zap.NewNop(),
		}
		err := c.UpdateTrafficConfig(context.Background(), fm, RoutingTrafficConfig{
			TrafficPrimaryVersionKeyName:   {Version: "5", Percent: 80},
			TrafficSecondaryVersionKeyName: {Version: "4", Percent: 20},
		})
		require.NoError(t, err)
		require.NotNil(t, captured)
		assert.Equal(t, "5", aws.ToString(captured.FunctionVersion))
		assert.InDelta(t, 0.20, captured.RoutingConfig.AdditionalVersionWeights["4"], 0.0001)
	})
}

func TestClient_UpdateFunctionConfigurationRetriesAndUpdatesTags(t *testing.T) {
	t.Parallel()

	var configAttempts int
	var taggedAdded, taggedUpdated, untaggedKeys []string

	api := &fakeLambdaAPI{
		updateFunctionConfigurationFn: func(_ context.Context, _ *lambda.UpdateFunctionConfigurationInput) (*lambda.UpdateFunctionConfigurationOutput, error) {
			configAttempts++
			if configAttempts == 1 {
				return nil, &types.ResourceConflictException{}
			}
			return &lambda.UpdateFunctionConfigurationOutput{}, nil
		},
		getFunctionFn: func(_ context.Context, _ *lambda.GetFunctionInput) (*lambda.GetFunctionOutput, error) {
			return &lambda.GetFunctionOutput{
				Configuration: &types.FunctionConfiguration{
					FunctionArn:      aws.String("arn:aws:lambda:us-east-1:123:function:my-fn"),
					LastUpdateStatus: types.LastUpdateStatusSuccessful,
				},
				Tags: map[string]string{
					"old":     "remove-me",
					"changed": "v1",
					"keep":    "same",
				},
			}, nil
		},
		updateFunctionCodeFn: func(_ context.Context, _ *lambda.UpdateFunctionCodeInput) (*lambda.UpdateFunctionCodeOutput, error) {
			return &lambda.UpdateFunctionCodeOutput{}, nil
		},
		tagResourceFn: func(_ context.Context, params *lambda.TagResourceInput) (*lambda.TagResourceOutput, error) {
			for k := range params.Tags {
				if k == "new" {
					taggedAdded = append(taggedAdded, k)
				}
				if k == "changed" {
					taggedUpdated = append(taggedUpdated, k)
				}
			}
			return &lambda.TagResourceOutput{}, nil
		},
		untagResourceFn: func(_ context.Context, params *lambda.UntagResourceInput) (*lambda.UntagResourceOutput, error) {
			untaggedKeys = append(untaggedKeys, params.TagKeys...)
			return &lambda.UntagResourceOutput{}, nil
		},
	}

	c := &client{
		client:        api,
		logger:        zap.NewNop(),
		retryInterval: time.Millisecond,
	}

	fm := FunctionManifest{
		Spec: FunctionManifestSpec{
			Name:     "my-fn",
			Role:     "role",
			ImageURI: "img:v1",
			Memory:   128,
			Timeout:  10,
			Tags: map[string]string{
				"changed": "v2",
				"keep":    "same",
				"new":     "added",
			},
		},
	}

	require.NoError(t, c.UpdateFunction(context.Background(), fm))
	assert.Equal(t, 2, configAttempts)
	assert.Equal(t, []string{"new"}, taggedAdded)
	assert.Equal(t, []string{"changed"}, taggedUpdated)
	assert.ElementsMatch(t, []string{"changed", "old"}, untaggedKeys)
}

func TestClient_UpdateFunctionConfigurationClearsLayersAndVPC(t *testing.T) {
	t.Parallel()

	var captured *lambda.UpdateFunctionConfigurationInput
	api := &fakeLambdaAPI{
		updateFunctionConfigurationFn: func(_ context.Context, params *lambda.UpdateFunctionConfigurationInput) (*lambda.UpdateFunctionConfigurationOutput, error) {
			captured = params
			return &lambda.UpdateFunctionConfigurationOutput{}, nil
		},
		getFunctionFn: func(_ context.Context, _ *lambda.GetFunctionInput) (*lambda.GetFunctionOutput, error) {
			return &lambda.GetFunctionOutput{
				Configuration: &types.FunctionConfiguration{
					FunctionArn:      aws.String("arn:aws:lambda:us-east-1:123:function:zip-fn"),
					LastUpdateStatus: types.LastUpdateStatusSuccessful,
				},
			}, nil
		},
	}

	c := &client{
		client:        api,
		logger:        zap.NewNop(),
		retryInterval: time.Millisecond,
	}

	fm := FunctionManifest{
		Spec: FunctionManifestSpec{
			Name:     "zip-fn",
			Role:     "role",
			S3Bucket: "bucket",
			S3Key:    "fn.zip",
			Handler:  "main",
			Runtime:  "provided.al2023",
			Memory:   128,
			Timeout:  10,
		},
	}

	require.NoError(t, c.updateFunctionConfiguration(context.Background(), fm))
	require.NotNil(t, captured)
	require.NotNil(t, captured.Layers)
	assert.Empty(t, captured.Layers)
	require.NotNil(t, captured.VpcConfig)
	require.NotNil(t, captured.VpcConfig.SecurityGroupIds)
	require.NotNil(t, captured.VpcConfig.SubnetIds)
	assert.Empty(t, captured.VpcConfig.SecurityGroupIds)
	assert.Empty(t, captured.VpcConfig.SubnetIds)
}

func TestBuildAWSConfig_WebIdentityProvider(t *testing.T) {
	t.Parallel()

	cfg, err := buildAWSConfig(context.Background(), "us-east-1", "", "", "arn:aws:iam::123456789012:role/test", "/tmp/token")
	require.NoError(t, err)
	assert.NotNil(t, cfg.Credentials)
	assert.IsType(t, &aws.CredentialsCache{}, cfg.Credentials)
}
