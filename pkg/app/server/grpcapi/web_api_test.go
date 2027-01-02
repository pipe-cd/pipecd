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
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/webservice"
	"github.com/pipe-cd/pipecd/pkg/cache"
	"github.com/pipe-cd/pipecd/pkg/cache/cachetest"
	"github.com/pipe-cd/pipecd/pkg/config"
	"github.com/pipe-cd/pipecd/pkg/datastore"
	"github.com/pipe-cd/pipecd/pkg/datastore/datastoretest"
	"github.com/pipe-cd/pipecd/pkg/jwt"
	"github.com/pipe-cd/pipecd/pkg/jwt/jwttest"
	"github.com/pipe-cd/pipecd/pkg/model"
	"github.com/pipe-cd/pipecd/pkg/rpc/rpcauth"
)

type listEventsStoreStub struct {
	events []*model.Event
	cursor string
}

func (s listEventsStoreStub) List(context.Context, datastore.ListOptions) ([]*model.Event, string, error) {
	return s.events, s.cursor, nil
}

func TestListEventsWithoutOptions(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		events []*model.Event
	}{
		{name: "empty events"},
		{name: "nonempty events", events: []*model.Event{{Id: "event-1"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			verifier := jwttest.NewMockVerifier(ctrl)
			verifier.EXPECT().Verify("test-token").Return(&jwt.Claims{
				Role: model.Role{
					ProjectId:        "project-1",
					ProjectRbacRoles: []string{model.BuiltinRBACRoleAdmin.String()},
				},
			}, nil)

			api := &WebAPI{
				eventStore: listEventsStoreStub{events: tc.events, cursor: "next"},
				logger:     zap.NewNop(),
			}
			authorizer := webservice.NewRBACAuthorizer(t.Context(), nil, map[string]config.ControlPlaneProject{
				"project-1": {},
			}, zap.NewNop())
			interceptor := rpcauth.JWTUnaryServerInterceptor(verifier, authorizer, zap.NewNop())
			ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("cookie", "token=test-token"))
			result, err := interceptor(ctx, &webservice.ListEventsRequest{}, &grpc.UnaryServerInfo{
				FullMethod: "/grpc.service.webservice.WebService/ListEvents",
			}, func(ctx context.Context, req any) (any, error) {
				return api.ListEvents(ctx, req.(*webservice.ListEventsRequest))
			})
			require.NoError(t, err)
			response, ok := result.(*webservice.ListEventsResponse)
			require.True(t, ok)
			assert.Equal(t, tc.events, response.Events)
			assert.Equal(t, "next", response.Cursor)
		})
	}
}

func TestValidateAppBelongsToProject(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := t.Context()

	tests := []struct {
		name             string
		appID            string
		projectID        string
		appProjectCache  cache.Cache
		applicationStore datastore.ApplicationStore
		wantErr          bool
	}{
		{
			name:      "valid with cached value",
			appID:     "appID",
			projectID: "projectID",
			appProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("appID").Return("projectID", nil)
				return c
			}(),
			wantErr: false,
		},
		{
			name:      "invalid with cached value",
			appID:     "appID",
			projectID: "wrong",
			appProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("appID").Return("projectID", nil)
				return c
			}(),
			wantErr: true,
		},
		{
			name:      "valid with stored value",
			appID:     "appID",
			projectID: "projectID",
			appProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("appID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("appID", "projectID").Return(nil)
				return c
			}(),
			applicationStore: func() datastore.ApplicationStore {
				s := datastoretest.NewMockApplicationStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "appID").Return(&model.Application{ProjectId: "projectID"}, nil)
				return s
			}(),
			wantErr: false,
		},
		{
			name:      "invalid with stored value",
			appID:     "appID",
			projectID: "wrong",
			appProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("appID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("appID", "projectID").Return(nil)
				return c
			}(),
			applicationStore: func() datastore.ApplicationStore {
				s := datastoretest.NewMockApplicationStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "appID").Return(&model.Application{ProjectId: "projectID"}, nil)
				return s
			}(),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &WebAPI{
				appProjectCache:  tt.appProjectCache,
				applicationStore: tt.applicationStore,
			}
			err := api.validateAppBelongsToProject(ctx, tt.appID, tt.projectID)
			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
}

func TestValidateDeploymentBelongsToProject(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := t.Context()

	tests := []struct {
		name                   string
		deploymentID           string
		projectID              string
		deploymentProjectCache cache.Cache
		deploymentStore        datastore.DeploymentStore
		wantErr                bool
	}{
		{
			name:         "valid with cached value",
			deploymentID: "deploymentID",
			projectID:    "projectID",
			deploymentProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("deploymentID").Return("projectID", nil)
				return c
			}(),
			wantErr: false,
		},
		{
			name:         "invalid with cached value",
			deploymentID: "deploymentID",
			projectID:    "wrong",
			deploymentProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("deploymentID").Return("projectID", nil)
				return c
			}(),
			wantErr: true,
		},
		{
			name:         "valid with stored value",
			deploymentID: "deploymentID",
			projectID:    "projectID",
			deploymentProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("deploymentID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("deploymentID", "projectID").Return(nil)
				return c
			}(),
			deploymentStore: func() datastore.DeploymentStore {
				s := datastoretest.NewMockDeploymentStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "deploymentID").Return(&model.Deployment{ProjectId: "projectID"}, nil)
				return s
			}(),
			wantErr: false,
		},
		{
			name:         "invalid with stored value",
			deploymentID: "deploymentID",
			projectID:    "wrong",
			deploymentProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("deploymentID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("deploymentID", "projectID").Return(nil)
				return c
			}(),
			deploymentStore: func() datastore.DeploymentStore {
				s := datastoretest.NewMockDeploymentStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "deploymentID").Return(&model.Deployment{ProjectId: "projectID"}, nil)
				return s
			}(),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &WebAPI{
				deploymentProjectCache: tt.deploymentProjectCache,
				deploymentStore:        tt.deploymentStore,
			}
			err := api.validateDeploymentBelongsToProject(ctx, tt.deploymentID, tt.projectID)
			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
}

func TestValidatePipedBelongsToProject(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := t.Context()

	tests := []struct {
		name              string
		pipedID           string
		projectID         string
		pipedProjectCache cache.Cache
		pipedStore        datastore.PipedStore
		wantErr           bool
	}{
		{
			name:      "valid with cached value",
			pipedID:   "pipedID",
			projectID: "projectID",
			pipedProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("pipedID").Return("projectID", nil)
				return c
			}(),
			wantErr: false,
		},
		{
			name:      "invalid with cached value",
			pipedID:   "pipedID",
			projectID: "wrong",
			pipedProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("pipedID").Return("projectID", nil)
				return c
			}(),
			wantErr: true,
		},
		{
			name:      "valid with stored value",
			pipedID:   "pipedID",
			projectID: "projectID",
			pipedProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("pipedID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("pipedID", "projectID").Return(nil)
				return c
			}(),
			pipedStore: func() datastore.PipedStore {
				s := datastoretest.NewMockPipedStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "pipedID").Return(&model.Piped{ProjectId: "projectID"}, nil)
				return s
			}(),
			wantErr: false,
		},
		{
			name:      "invalid with stored value",
			pipedID:   "pipedID",
			projectID: "wrong",
			pipedProjectCache: func() cache.Cache {
				c := cachetest.NewMockCache(ctrl)
				c.EXPECT().
					Get("pipedID").Return("", errors.New("not found"))
				c.EXPECT().
					Put("pipedID", "projectID").Return(nil)
				return c
			}(),
			pipedStore: func() datastore.PipedStore {
				s := datastoretest.NewMockPipedStore(ctrl)
				s.EXPECT().
					Get(gomock.Any(), "pipedID").Return(&model.Piped{ProjectId: "projectID"}, nil)
				return s
			}(),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &WebAPI{
				pipedProjectCache: tt.pipedProjectCache,
				pipedStore:        tt.pipedStore,
			}
			err := api.validatePipedBelongsToProject(ctx, tt.pipedID, tt.projectID)
			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
}

func TestValidateApprover(t *testing.T) {
	tests := []struct {
		name      string
		stages    []*model.PipelineStage
		commander string
		stageID   string
		wantErr   bool
	}{
		{
			name: "valid if a commander is included in approvers",
			stages: []*model.PipelineStage{
				{
					Id: "stage-id",
					AuthorizedOperators: []string{
						"user1",
						"user2",
					},
				},
			},
			commander: "user1",
			stageID:   "stage-id",
			wantErr:   false,
		},
		{
			name: "valid if a commander match approvers",
			stages: []*model.PipelineStage{
				{
					Id: "stage-id",
					AuthorizedOperators: []string{
						"user1",
					},
				},
			},
			commander: "user1",
			stageID:   "stage-id",
			wantErr:   false,
		},
		{
			name: "invalid if a commander isn't included in approvers",
			stages: []*model.PipelineStage{
				{
					Id: "stage-id",
					AuthorizedOperators: []string{
						"user2",
						"user3",
					},
				},
			},
			commander: "user1",
			stageID:   "stage-id",
			wantErr:   true,
		},
		{
			name: "valid if the AuthorizedOperators is empty",
			stages: []*model.PipelineStage{
				{
					Id: "stage-id",
				},
			},
			commander: "user1",
			stageID:   "stage-id",
			wantErr:   false,
		},
		{
			name: "invalid if a commander isn't included in approvers metadata for pipedv0 compatibility",
			stages: []*model.PipelineStage{
				{
					Id: "stage-id",
					Metadata: map[string]string{
						"Approvers": "user2,user3",
					},
				},
			},
			commander: "user1",
			stageID:   "stage-id",
			wantErr:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateApprover(tt.stages, tt.commander, tt.stageID)
			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
}

type testAPIKeyStore struct {
	keys []*model.APIKey
}

func (s *testAPIKeyStore) Add(context.Context, *model.APIKey) error {
	return nil
}

func (s *testAPIKeyStore) List(context.Context, datastore.ListOptions) ([]*model.APIKey, error) {
	return s.keys, nil
}

func (s *testAPIKeyStore) Disable(context.Context, string, string) error {
	return nil
}

func testAPIKey(id string, lastUsedAt int64) *model.APIKey {
	return &model.APIKey{
		Id:         id,
		ProjectId:  "project-id",
		KeyHash:    "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy",
		LastUsedAt: lastUsedAt,
	}
}

// listAPIKeysContext returns a context with claims, because rpcauth keeps the claims key unexported.
func listAPIKeysContext(t *testing.T) context.Context {
	t.Helper()

	verifier := jwttest.NewMockVerifier(gomock.NewController(t))
	verifier.EXPECT().
		Verify("token").Return(&jwt.Claims{
		Role: model.Role{
			ProjectId:        "project-id",
			ProjectRbacRoles: []string{model.BuiltinRBACRoleAdmin.String()},
		},
	}, nil)

	var handlerCtx context.Context
	interceptor := rpcauth.JWTUnaryServerInterceptor(
		verifier,
		webservice.NewRBACAuthorizer(t.Context(), nil, map[string]config.ControlPlaneProject{"project-id": {}}, zap.NewNop()),
		zap.NewNop(),
	)
	in := metadata.NewIncomingContext(t.Context(), metadata.MD{
		"cookie": []string{jwt.SignedTokenKey + "=token"},
	})
	_, err := interceptor(in, nil, &grpc.UnaryServerInfo{FullMethod: "/grpc.service.webservice.WebService/ListAPIKeys"}, func(ctx context.Context, _ any) (any, error) {
		handlerCtx = ctx
		return nil, nil
	})
	require.NoError(t, err)

	return handlerCtx
}

func TestListAPIKeysRedactsKeyHash(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	type cacheEntry struct {
		value any
		err   error
	}

	tests := []struct {
		name   string
		keys   []*model.APIKey
		cached map[string]cacheEntry
		want   []int64
	}{
		{
			name:   "no last-used entry",
			keys:   []*model.APIKey{testAPIKey("key-id", 0)},
			cached: map[string]cacheEntry{"key-id": {err: cache.ErrNotFound}},
			want:   []int64{0},
		},
		{
			name:   "cached last-used timestamp",
			keys:   []*model.APIKey{testAPIKey("key-id", 0)},
			cached: map[string]cacheEntry{"key-id": {value: []byte("1765664000")}},
			want:   []int64{1765664000},
		},
		{
			name:   "unparsable cached last-used timestamp",
			keys:   []*model.APIKey{testAPIKey("key-id", 0)},
			cached: map[string]cacheEntry{"key-id": {value: []byte("unknown")}},
			want:   []int64{0},
		},
		{
			name: "unused, unparsable and cached keys in one response",
			keys: []*model.APIKey{
				testAPIKey("key-1", 0),
				testAPIKey("key-2", 0),
				testAPIKey("key-3", 0),
			},
			cached: map[string]cacheEntry{
				"key-1": {err: cache.ErrNotFound},
				"key-2": {value: []byte("unknown")},
				"key-3": {value: []byte("1765664000")},
			},
			want: []int64{0, 0, 1765664000},
		},
		{
			name:   "stored last-used time newer than the cache",
			keys:   []*model.APIKey{testAPIKey("key-id", 1765665000)},
			cached: map[string]cacheEntry{"key-id": {value: []byte("1765664000")}},
			want:   []int64{1765665000},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lastUsedStore := cachetest.NewMockCache(ctrl)
			for id, entry := range tt.cached {
				lastUsedStore.EXPECT().
					Get(id).Return(entry.value, entry.err)
			}

			api := &WebAPI{
				apiKeyStore:         &testAPIKeyStore{keys: tt.keys},
				apiKeyLastUsedStore: lastUsedStore,
				logger:              zap.NewNop(),
			}

			resp, err := api.ListAPIKeys(listAPIKeysContext(t), &webservice.ListAPIKeysRequest{})
			require.NoError(t, err)
			require.Len(t, resp.Keys, len(tt.keys))
			for i := range resp.Keys {
				assert.Equal(t, "redacted", resp.Keys[i].KeyHash)
				assert.Equal(t, tt.want[i], resp.Keys[i].LastUsedAt)
			}
		})
	}
}
