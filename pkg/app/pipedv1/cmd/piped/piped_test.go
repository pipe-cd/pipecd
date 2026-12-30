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

package piped

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	config "github.com/pipe-cd/pipecd/pkg/configv1"
)

type fakePipedServiceClient struct {
	pipedservice.Client
	calls int
	fn    func(ctx context.Context, req *pipedservice.ReportPipedMetaRequest) (*pipedservice.ReportPipedMetaResponse, error)
}

func (c *fakePipedServiceClient) ReportPipedMeta(ctx context.Context, req *pipedservice.ReportPipedMetaRequest, _ ...grpc.CallOption) (*pipedservice.ReportPipedMetaResponse, error) {
	c.calls++
	return c.fn(ctx, req)
}

func TestSendPipedMeta(t *testing.T) {
	t.Parallel()

	wantErr := status.Error(codes.Unavailable, "control plane unavailable")

	t.Run("retries transient error and populates piped metadata", func(t *testing.T) {
		t.Parallel()

		core, logs := observer.New(zap.WarnLevel)
		var client *fakePipedServiceClient
		client = &fakePipedServiceClient{
			fn: func(_ context.Context, _ *pipedservice.ReportPipedMetaRequest) (*pipedservice.ReportPipedMetaResponse, error) {
				if client.calls == 1 {
					return nil, wantErr
				}
				return &pipedservice.ReportPipedMetaResponse{
					Name:       "test-piped",
					WebBaseUrl: "https://pipecd.example.com",
				}, nil
			},
		}
		cfg := &config.PipedSpec{}

		err := (&piped{}).sendPipedMeta(context.Background(), client, cfg, zap.New(core))
		require.NoError(t, err)
		assert.Equal(t, 2, client.calls)
		assert.Equal(t, "test-piped", cfg.Name)
		assert.Equal(t, "https://pipecd.example.com", cfg.WebAddress)
		require.Len(t, logs.All(), 1)
		assert.Equal(t, wantErr.Error(), logs.All()[0].ContextMap()["error"])
	})

	t.Run("returns error and logs it when retries stop after failure", func(t *testing.T) {
		t.Parallel()

		core, logs := observer.New(zap.WarnLevel)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		client := &fakePipedServiceClient{
			fn: func(_ context.Context, _ *pipedservice.ReportPipedMetaRequest) (*pipedservice.ReportPipedMetaResponse, error) {
				cancel()
				return nil, wantErr
			},
		}
		cfg := &config.PipedSpec{}

		err := (&piped{}).sendPipedMeta(ctx, client, cfg, zap.New(core))
		require.ErrorIs(t, err, wantErr)
		assert.Equal(t, 1, client.calls)
		assert.Empty(t, cfg.Name)
		assert.Empty(t, cfg.WebAddress)
		require.Len(t, logs.All(), 1)
		assert.Equal(t, wantErr.Error(), logs.All()[0].ContextMap()["error"])
	})
}
