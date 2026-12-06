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
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFunctionManifest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		yaml    string
		want    FunctionManifest
		wantErr bool
	}{
		{
			name: "valid image manifest",
			yaml: `apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: my-fn
  role: arn:aws:iam::123456789012:role/lambda-role
  image: 123456789012.dkr.ecr.us-east-1.amazonaws.com/my-fn:v1.0.0
  memory: 512
  timeout: 30
  architectures:
    - name: arm64
  ephemeralStorage:
    size: 1024
  vpcConfig:
    securityGroupIds:
      - sg-123
    subnetIds:
      - subnet-1
  environments:
    ENV: prod
  tags:
    team: core
`,
			want: FunctionManifest{
				APIVersion: VersionV1Beta1,
				Kind:       FunctionManifestKind,
				Spec: FunctionManifestSpec{
					Name:          "my-fn",
					Role:          "arn:aws:iam::123456789012:role/lambda-role",
					ImageURI:      "123456789012.dkr.ecr.us-east-1.amazonaws.com/my-fn:v1.0.0",
					Memory:        512,
					Timeout:       30,
					Architectures: []Architecture{{Name: "arm64"}},
					EphemeralStorage: &EphemeralStorage{
						Size: 1024,
					},
					VPCConfig: &VPCConfig{
						SecurityGroupIDs: []string{"sg-123"},
						SubnetIDs:        []string{"subnet-1"},
					},
					Environments: map[string]string{"ENV": "prod"},
					Tags:         map[string]string{"team": "core"},
				},
			},
		},
		{
			name: "valid s3 manifest",
			yaml: `apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: my-s3-fn
  role: arn:aws:iam::123456789012:role/lambda-role
  s3Bucket: my-bucket
  s3Key: app.zip
  s3ObjectVersion: ver1
  handler: main
  runtime: provided.al2023
  memory: 128
  timeout: 15
`,
			want: FunctionManifest{
				APIVersion: VersionV1Beta1,
				Kind:       FunctionManifestKind,
				Spec: FunctionManifestSpec{
					Name:            "my-s3-fn",
					Role:            "arn:aws:iam::123456789012:role/lambda-role",
					S3Bucket:        "my-bucket",
					S3Key:           "app.zip",
					S3ObjectVersion: "ver1",
					Handler:         "main",
					Runtime:         "provided.al2023",
					Memory:          128,
					Timeout:         15,
				},
			},
		},
		{
			name: "invalid architecture",
			yaml: `apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: my-fn
  role: role
  image: img:v1
  architectures:
    - name: mips64
  memory: 128
  timeout: 10
`,
			wantErr: true,
		},
		{
			name: "missing handler for zip source",
			yaml: `apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: my-fn
  role: role
  s3Bucket: my-bucket
  s3Key: app.zip
  runtime: python3.12
  memory: 128
  timeout: 10
`,
			wantErr: true,
		},
		{
			name: "invalid ephemeral storage size",
			yaml: `apiVersion: pipecd.dev/v1beta1
kind: LambdaFunction
spec:
  name: my-fn
  role: role
  image: img:v1
  ephemeralStorage:
    size: 128
  memory: 128
  timeout: 10
`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseFunctionManifest([]byte(tc.yaml))
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestFindArtifactVersions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		fm      FunctionManifest
		want    []sdk.ArtifactVersion
		wantErr bool
	}{
		{
			name: "container image with registry port and tag",
			fm: FunctionManifest{
				Spec: FunctionManifestSpec{
					ImageURI: "localhost:5000/org/my-lambda:v1.2.3",
				},
			},
			want: []sdk.ArtifactVersion{
				{
					Name:    "my-lambda",
					Version: "v1.2.3",
					URL:     "localhost:5000/org/my-lambda:v1.2.3",
				},
			},
		},
		{
			name: "container image pinned with digest",
			fm: FunctionManifest{
				Spec: FunctionManifestSpec{
					ImageURI: "123456789012.dkr.ecr.us-east-1.amazonaws.com/my-lambda:v1.2.3@sha256:abcdef",
				},
			},
			want: []sdk.ArtifactVersion{
				{
					Name:    "my-lambda",
					Version: "sha256:abcdef",
					URL:     "123456789012.dkr.ecr.us-east-1.amazonaws.com/my-lambda:v1.2.3@sha256:abcdef",
				},
			},
		},
		{
			name: "s3 object",
			fm: FunctionManifest{
				Spec: FunctionManifestSpec{
					S3Bucket:        "artifacts",
					S3Key:           "fn.zip",
					S3ObjectVersion: "v42",
				},
			},
			want: []sdk.ArtifactVersion{
				{
					Name:    "fn.zip",
					Version: "v42",
					URL:     "https://console.aws.amazon.com/s3/object/artifacts?prefix=fn.zip",
				},
			},
		},
		{
			name: "git source github",
			fm: FunctionManifest{
				Spec: FunctionManifestSpec{
					SourceCode: SourceCode{
						Git: "https://github.com/pipe-cd/examples.git",
						Ref: "abc1234",
					},
				},
			},
			want: []sdk.ArtifactVersion{
				{
					Name:    "pipe-cd/examples",
					Version: "abc1234",
					URL:     "https://github.com/pipe-cd/examples/commit/abc1234",
				},
			},
		},
		{
			name: "git source scp format",
			fm: FunctionManifest{
				Spec: FunctionManifestSpec{
					SourceCode: SourceCode{
						Git: "git@gitlab.com:group/repo.git",
						Ref: "deadbeef",
					},
				},
			},
			want: []sdk.ArtifactVersion{
				{
					Name:    "group/repo",
					Version: "deadbeef",
					URL:     "https://gitlab.com/group/repo/commit/deadbeef",
				},
			},
		},
		{
			name:    "no artifact info",
			fm:      FunctionManifest{},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := FindArtifactVersions(tc.fm)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestConvertToManifest(t *testing.T) {
	t.Parallel()

	out := &lambda.GetFunctionOutput{
		Configuration: &types.FunctionConfiguration{
			FunctionName:  aws.String("demo-fn"),
			Role:          aws.String("arn:aws:iam::123:role/r"),
			Handler:       aws.String("index.handler"),
			Runtime:       types.RuntimeNodejs20x,
			MemorySize:    aws.Int32(256),
			Timeout:       aws.Int32(10),
			Architectures: []types.Architecture{types.ArchitectureX8664},
			EphemeralStorage: &types.EphemeralStorage{
				Size: aws.Int32(512),
			},
			Environment: &types.EnvironmentResponse{
				Variables: map[string]string{"FOO": "bar"},
			},
			VpcConfig: &types.VpcConfigResponse{
				SecurityGroupIds: []string{"sg-1"},
				SubnetIds:        []string{"subnet-1"},
			},
			Layers: []types.Layer{
				{Arn: aws.String("arn:aws:lambda:us-east-1:123:layer:l:1")},
			},
		},
		Code: &types.FunctionCodeLocation{
			ImageUri: aws.String("123.dkr.ecr.us-east-1.amazonaws.com/demo:v1"),
		},
		Tags: map[string]string{"env": "prod"},
	}

	got := ConvertToManifest(out)
	assert.Equal(t, VersionV1Beta1, got.APIVersion)
	assert.Equal(t, FunctionManifestKind, got.Kind)
	assert.Equal(t, "demo-fn", got.Spec.Name)
	assert.Equal(t, "123.dkr.ecr.us-east-1.amazonaws.com/demo:v1", got.Spec.ImageURI)
	assert.Equal(t, []Architecture{{Name: "x86_64"}}, got.Spec.Architectures)
	assert.Equal(t, []string{"arn:aws:lambda:us-east-1:123:layer:l:1"}, got.Spec.Layers)
	assert.Equal(t, map[string]string{"env": "prod"}, got.Spec.Tags)
}
