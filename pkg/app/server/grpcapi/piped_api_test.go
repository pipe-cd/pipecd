// Copyright 2024 The PipeCD Authors.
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

package grpcapi

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"

	"github.com/pipe-cd/pipecd/pkg/app/server/commandstore"
	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	"github.com/pipe-cd/pipecd/pkg/cache"
	"github.com/pipe-cd/pipecd/pkg/cache/cachetest"
	"github.com/pipe-cd/pipecd/pkg/datastore"
	"github.com/pipe-cd/pipecd/pkg/datastore/datastoretest"
	"github.com/pipe-cd/pipecd/pkg/model"
	"github.com/pipe-cd/pipecd/pkg/rpc/rpcauth"
)

func TestValidateAppBelongsToPiped(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := t.Context()

	tests := []struct {
		name             string
		appID            string
		pipedID          string
		appPipedCache    cache.Cache
		applicationStore datastore.ApplicationStore
		wantErr          bool
	}{
		{
			name:    "valid with cached value",
			appID:   "appID",
			pipedID: "pipedID",
			appPipedCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("appID").Return("pipedID", nil)
				return c
			}(),
			wantErr: false,
		},
		{
			name:    "invalid with cached value",
			appID:   "appID",
			pipedID: "wrong",
			appPipedCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("appID").Return("pipedID", nil)
				return c
			}(),
			wantErr: true,
		},
		{
			name:    "valid with stored value",
			appID:   "appID",
			pipedID: "pipedID",
			appPipedCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("appID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("appID", "pipedID").Return(nil)
				return c
			}(),
			applicationStore: func() datastore.ApplicationStore {
				s := datastoretest.NewMockApplicationStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "appID").Return(&model.Application{PipedId: "pipedID"}, nil)
				return s
			}(),
			wantErr: false,
		},
		{
			name:    "invalid with stored value",
			appID:   "appID",
			pipedID: "wrong",
			appPipedCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("appID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("appID", "pipedID").Return(nil)
				return c
			}(),
			applicationStore: func() datastore.ApplicationStore {
				s := datastoretest.NewMockApplicationStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "appID").Return(&model.Application{PipedId: "pipedID"}, nil)
				return s
			}(),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &PipedAPI{
				appPipedCache:    tt.appPipedCache,
				applicationStore: tt.applicationStore,
			}
			err := api.validateAppBelongsToPiped(ctx, tt.appID, tt.pipedID)
			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
}

func TestValidateDeploymentBelongsToPiped(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := t.Context()

	tests := []struct {
		name                 string
		deploymentID         string
		pipedID              string
		deploymentPipedCache cache.Cache
		deploymentStore      datastore.DeploymentStore
		wantErr              bool
	}{
		{
			name:         "valid with cached value",
			deploymentID: "deploymentID",
			pipedID:      "pipedID",
			deploymentPipedCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("deploymentID").Return("pipedID", nil)
				return c
			}(),
			wantErr: false,
		},
		{
			name:         "invalid with cached value",
			deploymentID: "deploymentID",
			pipedID:      "wrong",
			deploymentPipedCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("deploymentID").Return("pipedID", nil)
				return c
			}(),
			wantErr: true,
		},
		{
			name:         "valid with stored value",
			deploymentID: "deploymentID",
			pipedID:      "pipedID",
			deploymentPipedCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("deploymentID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("deploymentID", "pipedID").Return(nil)
				return c
			}(),
			deploymentStore: func() datastore.DeploymentStore {
				s := datastoretest.NewMockDeploymentStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "deploymentID").Return(&model.Deployment{PipedId: "pipedID"}, nil)
				return s
			}(),
			wantErr: false,
		},
		{
			name:         "invalid with stored value",
			deploymentID: "deploymentID",
			pipedID:      "wrong",
			deploymentPipedCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("deploymentID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("deploymentID", "pipedID").Return(nil)
				return c
			}(),
			deploymentStore: func() datastore.DeploymentStore {
				s := datastoretest.NewMockDeploymentStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "deploymentID").Return(&model.Deployment{PipedId: "pipedID"}, nil)
				return s
			}(),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &PipedAPI{
				deploymentPipedCache: tt.deploymentPipedCache,
				deploymentStore:      tt.deploymentStore,
			}
			err := api.validateDeploymentBelongsToPiped(ctx, tt.deploymentID, tt.pipedID)
			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
}

type fakePipedTokenVerifier struct{}

func (fakePipedTokenVerifier) Verify(_ context.Context, _, _, _ string) error {
	return nil
}

type fakeDeploymentChainStore struct {
	pipedAPIDeploymentChainStore
	chain *model.DeploymentChain
}

func (s *fakeDeploymentChainStore) Add(_ context.Context, dc *model.DeploymentChain) error {
	s.chain = dc
	return nil
}

type fakeCommandStore struct {
	commandstore.Store
	commands []*model.Command
}

func (s *fakeCommandStore) AddCommand(_ context.Context, cmd *model.Command) error {
	s.commands = append(s.commands, cmd)
	return nil
}

func TestCreateDeploymentChain(t *testing.T) {
	t.Parallel()

	appB := &model.Application{Id: "app-b", Name: "app-b"}
	appC := &model.Application{Id: "app-c", Name: "app-c"}

	tests := []struct {
		name string
		// The applications found for each matcher.
		matchedApps [][]*model.Application
		// The application names of each block.
		wantBlocks [][]string
		// The block index of the command sent to each application.
		wantCommands map[string]uint32
	}{
		{
			name:         "all applications are found",
			matchedApps:  [][]*model.Application{{appB}, {appC}},
			wantBlocks:   [][]string{{"app-a"}, {"app-b"}, {"app-c"}},
			wantCommands: map[string]uint32{"app-b": 1, "app-c": 2},
		},
		{
			name:         "no application is found for the matcher in the middle",
			matchedApps:  [][]*model.Application{{}, {appC}},
			wantBlocks:   [][]string{{"app-a"}, {"app-c"}},
			wantCommands: map[string]uint32{"app-c": 1},
		},
		{
			name:         "no applications are found",
			matchedApps:  [][]*model.Application{{}, {}},
			wantBlocks:   [][]string{{"app-a"}},
			wantCommands: map[string]uint32{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)

			appPipedCache := cachetest.NewMockCache(ctrl)
			appPipedCache.EXPECT().Get("app-a").Return("piped-id", nil)

			appStore := datastoretest.NewMockApplicationStore(ctrl)
			for _, apps := range tt.matchedApps {
				appStore.EXPECT().List(gomock.Any(), gomock.Any()).Return(apps, "", nil)
			}

			deploymentStore := datastoretest.NewMockDeploymentStore(ctrl)
			deploymentStore.EXPECT().Add(gomock.Any(), gomock.Any()).Return(nil)

			chainStore := &fakeDeploymentChainStore{}
			commandStore := &fakeCommandStore{}
			api := &PipedAPI{
				applicationStore:     appStore,
				deploymentStore:      deploymentStore,
				deploymentChainStore: chainStore,
				commandStore:         commandStore,
				appPipedCache:        appPipedCache,
				logger:               zap.NewNop(),
			}

			ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs(
				"authorization", "PIPED-TOKEN "+rpcauth.MakePipedToken("project-id", "piped-id", "piped-key"),
			))
			interceptor := rpcauth.PipedTokenUnaryServerInterceptor(fakePipedTokenVerifier{}, zap.NewNop())
			_, err := interceptor(ctx, nil, nil, func(ctx context.Context, _ any) (any, error) {
				return api.CreateDeploymentChain(ctx, &pipedservice.CreateDeploymentChainRequest{
					FirstDeployment: &model.Deployment{Id: "deployment-a", ApplicationId: "app-a", ApplicationName: "app-a"},
					Matchers: []*pipedservice.CreateDeploymentChainRequest_ApplicationMatcher{
						{Name: "app-b"},
						{Name: "app-c"},
					},
				})
			})
			require.NoError(t, err)

			blocks := make([][]string, 0, len(chainStore.chain.Blocks))
			for _, b := range chainStore.chain.Blocks {
				names := make([]string, 0, len(b.Nodes))
				for _, n := range b.Nodes {
					names = append(names, n.ApplicationRef.ApplicationName)
				}
				blocks = append(blocks, names)
			}
			assert.Equal(t, tt.wantBlocks, blocks)

			commands := make(map[string]uint32, len(commandStore.commands))
			for _, c := range commandStore.commands {
				commands[c.ApplicationId] = c.ChainSyncApplication.BlockIndex
			}
			assert.Equal(t, tt.wantCommands, commands)
		})
	}
}
