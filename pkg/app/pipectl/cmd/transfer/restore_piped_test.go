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

package transfer

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/apiservice"
	"github.com/pipe-cd/pipecd/pkg/model"
)

// fakePipedClient fails the second RegisterPiped call. Only RegisterPiped is
// implemented; the embedded interface is nil, so any other call fails loudly.
type fakePipedClient struct {
	apiservice.Client

	calls int
}

func (f *fakePipedClient) RegisterPiped(_ context.Context, _ *apiservice.RegisterPipedRequest, _ ...grpc.CallOption) (*apiservice.RegisterPipedResponse, error) {
	f.calls++
	if f.calls == 2 {
		return nil, errors.New("register failed")
	}
	return &apiservice.RegisterPipedResponse{Id: "new-1", Key: "key-1"}, nil
}

func TestRegisterPipedsKeepsMappingsWhenLaterPipedFails(t *testing.T) {
	t.Parallel()

	cli := &fakePipedClient{}
	pipeds := []*model.Piped{
		{Id: "old-1", Name: "piped-1"},
		{Id: "old-2", Name: "piped-2"},
		{Id: "old-3", Name: "piped-3"},
	}

	mappings, idMap, err := registerPipeds(context.Background(), cli, pipeds, zap.NewNop())

	require.Error(t, err)
	require.Len(t, mappings, 1)
	assert.Equal(t, "old-1", mappings[0].OldPipedID)
	assert.Equal(t, "new-1", mappings[0].NewPipedID)
	assert.Equal(t, "key-1", mappings[0].NewKey)
	assert.Equal(t, map[string]string{"old-1": "new-1"}, idMap)
	assert.Equal(t, 2, cli.calls, "should stop after the first failure")
}
