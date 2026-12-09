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
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	"github.com/pipe-cd/pipecd/pkg/backoff"
	config "github.com/pipe-cd/pipecd/pkg/configv1"
)

type fakePipedMetaClient struct {
	pipedservice.Client
	calls     int
	failCount int
	err       error
	resp      *pipedservice.ReportPipedMetaResponse
}

func (c *fakePipedMetaClient) ReportPipedMeta(_ context.Context, _ *pipedservice.ReportPipedMetaRequest, _ ...grpc.CallOption) (*pipedservice.ReportPipedMetaResponse, error) {
	c.calls++
	if c.calls <= c.failCount {
		return nil, c.err
	}
	return c.resp, nil
}

func TestSendPipedMetaWithRetry(t *testing.T) {
	t.Parallel()

	errReport := errors.New("rpc unavailable")

	tests := []struct {
		name           string
		failCount      int
		initialWebAddr string
		resp           *pipedservice.ReportPipedMetaResponse
		wantCalls      int
		wantWarnings   int
		wantName       string
		wantWebAddr    string
		wantErr        error
	}{
		{
			name:      "succeeds on first attempt",
			failCount: 0,
			resp: &pipedservice.ReportPipedMetaResponse{
				Name:       "piped-prod",
				WebBaseUrl: "https://pipecd.example.com",
			},
			wantCalls:    1,
			wantWarnings: 0,
			wantName:     "piped-prod",
			wantWebAddr:  "https://pipecd.example.com",
		},
		{
			name:           "retries transient failures and preserves configured WebAddress",
			failCount:      2,
			initialWebAddr: "https://custom.example.com",
			resp: &pipedservice.ReportPipedMetaResponse{
				Name:       "piped-prod",
				WebBaseUrl: "https://pipecd.example.com",
			},
			wantCalls:    3,
			wantWarnings: 2,
			wantName:     "piped-prod",
			wantWebAddr:  "https://custom.example.com",
		},
		{
			name:         "exhausts retries and returns error without shadowing",
			failCount:    5,
			wantCalls:    5,
			wantWarnings: 5,
			wantErr:      errReport,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			core, recorded := observer.New(zapcore.WarnLevel)
			logger := zap.New(core)

			cfg := &config.PipedSpec{
				WebAddress: tt.initialWebAddr,
			}
			client := &fakePipedMetaClient{
				failCount: tt.failCount,
				err:       errReport,
				resp:      tt.resp,
			}

			p := &piped{}
			err := p.sendPipedMetaWithRetry(context.Background(), client, cfg, backoff.NewRetry(5, backoff.NewConstant(0)), logger)

			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.wantCalls, client.calls)
			assert.Equal(t, tt.wantName, cfg.Name)
			assert.Equal(t, tt.wantWebAddr, cfg.WebAddress)

			logs := recorded.All()
			require.Len(t, logs, tt.wantWarnings)
			for _, entry := range logs {
				assert.Equal(t, errReport.Error(), entry.ContextMap()["error"])
			}
		})
	}
}
