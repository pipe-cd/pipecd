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

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/apiservice"
	"github.com/pipe-cd/pipecd/pkg/model"
)

type fakeAPIClient struct {
	apiservice.APIServiceClient

	getPiped func(context.Context, *apiservice.GetPipedRequest, ...grpc.CallOption) (*apiservice.GetPipedResponse, error)
}

func (f *fakeAPIClient) GetPiped(ctx context.Context, req *apiservice.GetPipedRequest, opts ...grpc.CallOption) (*apiservice.GetPipedResponse, error) {
	return f.getPiped(ctx, req, opts...)
}

func (f *fakeAPIClient) Close() error {
	return nil
}

func TestFetchPipedsReturnsErrorWhenAnyPipedFetchFails(t *testing.T) {
	cli := &fakeAPIClient{
		getPiped: func(_ context.Context, req *apiservice.GetPipedRequest, _ ...grpc.CallOption) (*apiservice.GetPipedResponse, error) {
			if req.PipedId == "piped-2" {
				return nil, errors.New("piped not found")
			}
			return &apiservice.GetPipedResponse{Piped: &model.Piped{Id: req.PipedId}}, nil
		},
	}
	apps := []*model.Application{
		{Id: "app-1", PipedId: "piped-1"},
		{Id: "app-2", PipedId: "piped-2"},
	}

	_, err := fetchPipeds(context.Background(), cli, apps)
	require.Error(t, err)
}
