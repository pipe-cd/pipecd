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

package toolregistry

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	service "github.com/pipe-cd/pipecd/pkg/plugin/pipedservice"
)

type fakePluginServiceClient struct {
	service.PluginServiceClient
	installToolFunc func(ctx context.Context, in *service.InstallToolRequest, opts ...grpc.CallOption) (*service.InstallToolResponse, error)
}

func (f *fakePluginServiceClient) InstallTool(ctx context.Context, in *service.InstallToolRequest, opts ...grpc.CallOption) (*service.InstallToolResponse, error) {
	return f.installToolFunc(ctx, in, opts...)
}

func TestNewToolRegistry(t *testing.T) {
	t.Parallel()

	client := &fakePluginServiceClient{}
	r := NewToolRegistry(client)
	require.NotNil(t, r)
	assert.Same(t, client, r.client)
}

func TestToolRegistry_InstallTool(t *testing.T) {
	t.Parallel()

	type ctxKey struct{}
	baseCtx := context.WithValue(context.Background(), ctxKey{}, "req-1")
	expectedErr := errors.New("failed to install tool")

	testcases := []struct {
		name         string
		toolName     string
		version      string
		script       string
		resp         *service.InstallToolResponse
		err          error
		expectedPath string
		wantErr      error
	}{
		{
			name:     "success returns installed path",
			toolName: "terraform",
			version:  "1.9.0",
			script:   "curl -sSL https://example.com/install.sh | sh",
			resp: &service.InstallToolResponse{
				InstalledPath: "/tmp/tools/terraform-1.9.0",
			},
			expectedPath: "/tmp/tools/terraform-1.9.0",
		},
		{
			name:         "nil response returns empty path without error",
			toolName:     "kubectl",
			version:      "1.31.0",
			script:       "echo install",
			resp:         nil,
			expectedPath: "",
		},
		{
			name:     "client error returns empty path and error",
			toolName: "helm",
			version:  "3.16.0",
			script:   "exit 1",
			resp: &service.InstallToolResponse{
				InstalledPath: "/should/not/be/returned",
			},
			err:          expectedErr,
			expectedPath: "",
			wantErr:      expectedErr,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var (
				gotCtx context.Context
				gotReq *service.InstallToolRequest
			)
			client := &fakePluginServiceClient{
				installToolFunc: func(ctx context.Context, in *service.InstallToolRequest, _ ...grpc.CallOption) (*service.InstallToolResponse, error) {
					gotCtx = ctx
					gotReq = in
					return tc.resp, tc.err
				},
			}

			r := NewToolRegistry(client)
			path, err := r.InstallTool(baseCtx, tc.toolName, tc.version, tc.script)

			require.NotNil(t, gotCtx)
			assert.Equal(t, "req-1", gotCtx.Value(ctxKey{}))
			require.NotNil(t, gotReq)
			assert.Equal(t, tc.toolName, gotReq.GetName())
			assert.Equal(t, tc.version, gotReq.GetVersion())
			assert.Equal(t, tc.script, gotReq.GetInstallScript())

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.expectedPath, path)
		})
	}
}
