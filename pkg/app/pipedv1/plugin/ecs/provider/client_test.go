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
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/ecs/config"
)

type httpClientFunc func(*http.Request) (*http.Response, error)

func (f httpClientFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestClientRunTask(t *testing.T) {
	t.Parallel()

	const (
		family     = "example"
		taskDefARN = "arn:aws:ecs:us-east-1:123456789012:task-definition/example:7"
		clusterARN = "arn:aws:ecs:us-east-1:123456789012:cluster/example"
	)

	t.Run("sends task definition ARN including revision", func(t *testing.T) {
		t.Parallel()

		var reqBody []byte
		ecsClient := ecs.New(ecs.Options{
			Region:      "us-east-1",
			Credentials: aws.AnonymousCredentials{},
			HTTPClient: httpClientFunc(func(req *http.Request) (*http.Response, error) {
				var err error
				reqBody, err = io.ReadAll(req.Body)
				require.NoError(t, err)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/x-amz-json-1.1"}},
					Body:       io.NopCloser(strings.NewReader(`{"tasks":[]}`)),
				}, nil
			}),
		})

		c := &client{ecsClient: ecsClient}
		err := c.RunTask(
			t.Context(),
			types.TaskDefinition{
				Family:            aws.String(family),
				TaskDefinitionArn: aws.String(taskDefARN),
			},
			clusterARN,
			string(types.LaunchTypeFargate),
			&appconfig.ECSVpcConfiguration{},
			nil,
		)
		require.NoError(t, err)

		var payload struct {
			TaskDefinition string `json:"taskDefinition"`
		}
		require.NoError(t, json.Unmarshal(reqBody, &payload))
		assert.Equal(t, taskDefARN, payload.TaskDefinition)
	})

	t.Run("returns error when task definition ARN is nil", func(t *testing.T) {
		t.Parallel()

		called := false
		ecsClient := ecs.New(ecs.Options{
			Region:      "us-east-1",
			Credentials: aws.AnonymousCredentials{},
			HTTPClient: httpClientFunc(func(_ *http.Request) (*http.Response, error) {
				called = true
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/x-amz-json-1.1"}},
					Body:       io.NopCloser(strings.NewReader(`{"tasks":[]}`)),
				}, nil
			}),
		})

		c := &client{ecsClient: ecsClient}
		err := c.RunTask(
			t.Context(),
			types.TaskDefinition{
				Family: aws.String(family),
			},
			clusterARN,
			string(types.LaunchTypeFargate),
			&appconfig.ECSVpcConfiguration{},
			nil,
		)
		require.ErrorContains(t, err, "no task definition provided")
		assert.False(t, called)
	})
}
