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
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/webservice"
	"github.com/pipe-cd/pipecd/pkg/cache"
	"github.com/pipe-cd/pipecd/pkg/cache/cachetest"
	"github.com/pipe-cd/pipecd/pkg/datastore"
	"github.com/pipe-cd/pipecd/pkg/datastore/datastoretest"
	"github.com/pipe-cd/pipecd/pkg/jwt"
	"github.com/pipe-cd/pipecd/pkg/model"
	"github.com/pipe-cd/pipecd/pkg/rpc/rpcauth"
)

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

type stubJWTVerifier struct {
	claims *jwt.Claims
}

func (v stubJWTVerifier) Verify(string) (*jwt.Claims, error) {
	return v.claims, nil
}

type allowAllAuthorizer struct{}

func (allowAllAuthorizer) Authorize(context.Context, string, model.Role) bool {
	return true
}

func contextWithProjectClaims(t *testing.T, projectID string) context.Context {
	t.Helper()
	interceptor := rpcauth.JWTUnaryServerInterceptor(
		stubJWTVerifier{claims: &jwt.Claims{Role: model.Role{ProjectId: projectID}}},
		allowAllAuthorizer{},
		zap.NewNop(),
	)
	inCtx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("cookie", jwt.SignedTokenKey+"=test"))
	var outCtx context.Context
	_, err := interceptor(inCtx, nil, &grpc.UnaryServerInfo{FullMethod: "/test"}, func(ctx context.Context, _ any) (any, error) {
		outCtx = ctx
		return nil, nil
	})
	require.NoError(t, err)
	return outCtx
}

func encodeTestDeploymentCursor(d *model.Deployment) string {
	b, _ := json.Marshal(map[string]any{
		"UpdatedAt": d.UpdatedAt,
		"Id":        d.Id,
	})
	return base64.StdEncoding.EncodeToString(b)
}

func decodeTestDeploymentCursor(t *testing.T, cursor string) (int64, string) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(cursor)
	require.NoError(t, err)
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m))
	updatedAt, ok := m["UpdatedAt"].(float64)
	require.True(t, ok, "cursor missing UpdatedAt")
	id, ok := m["Id"].(string)
	require.True(t, ok, "cursor missing Id")
	return int64(updatedAt), id
}

func testDeployment(id string, updatedAt int64, labels map[string]string) *model.Deployment {
	return &model.Deployment{
		Id:        id,
		ProjectId: "project-1",
		UpdatedAt: updatedAt,
		Labels:    labels,
	}
}

func deploymentIDs(ds []*model.Deployment) []string {
	ids := make([]string, 0, len(ds))
	for _, d := range ds {
		ids = append(ids, d.Id)
	}
	return ids
}

func TestWebAPI_ListDeploymentsWithLabels(t *testing.T) {
	t.Parallel()

	ctx := contextWithProjectClaims(t, "project-1")
	match := map[string]string{"env": "prod"}
	noMatch := map[string]string{"env": "dev"}

	newPagedStore := func(t *testing.T, all []*model.Deployment) (*datastoretest.MockDeploymentStore, *int) {
		t.Helper()
		ctrl := gomock.NewController(t)
		store := datastoretest.NewMockDeploymentStore(ctrl)
		calls := 0
		store.EXPECT().List(gomock.Any(), gomock.Any()).AnyTimes().DoAndReturn(
			func(_ context.Context, opts datastore.ListOptions) ([]*model.Deployment, string, error) {
				calls++
				start := 0
				if opts.Cursor != "" {
					cursorUpdatedAt, cursorID := decodeTestDeploymentCursor(t, opts.Cursor)
					start = len(all)
					for i, d := range all {
						if d.UpdatedAt < cursorUpdatedAt || (d.UpdatedAt == cursorUpdatedAt && d.Id > cursorID) {
							start = i
							break
						}
					}
				}
				if start >= len(all) {
					return []*model.Deployment{}, "", nil
				}
				end := len(all)
				if opts.Limit > 0 && start+opts.Limit < end {
					end = start + opts.Limit
				}
				page := all[start:end]
				return page, encodeTestDeploymentCursor(page[len(page)-1]), nil
			},
		)
		return store, &calls
	}

	t.Run("mid-page limit stops at pageSize and resumes without gaps or duplicates", func(t *testing.T) {
		t.Parallel()

		all := []*model.Deployment{
			testDeployment("d1", 106, match),
			testDeployment("d2", 105, noMatch),
			testDeployment("d3", 104, noMatch),
			testDeployment("d4", 103, match),
			testDeployment("d5", 102, match),
			testDeployment("d6", 101, match),
		}
		store, _ := newPagedStore(t, all)
		api := &WebAPI{deploymentStore: store, logger: zap.NewNop()}

		req := &webservice.ListDeploymentsRequest{
			Options:          &webservice.ListDeploymentsRequest_Options{Labels: match},
			PageSize:         3,
			PageMinUpdatedAt: 100,
		}
		page1, err := api.ListDeployments(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, []string{"d1", "d4", "d5"}, deploymentIDs(page1.Deployments))
		assert.Equal(t, encodeTestDeploymentCursor(all[4]), page1.Cursor)

		req.Cursor = page1.Cursor
		page2, err := api.ListDeployments(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, []string{"d6"}, deploymentIDs(page2.Deployments))
	})

	t.Run("mid-page limit at page_min_updated_at tie preserves remaining match", func(t *testing.T) {
		t.Parallel()

		all := []*model.Deployment{
			testDeployment("d1", 120, match),
			testDeployment("d2", 110, noMatch),
			testDeployment("d3", 100, match),
			testDeployment("d4", 100, match),
		}
		store, _ := newPagedStore(t, all)
		api := &WebAPI{deploymentStore: store, logger: zap.NewNop()}

		req := &webservice.ListDeploymentsRequest{
			Options:          &webservice.ListDeploymentsRequest_Options{Labels: match},
			PageSize:         2,
			PageMinUpdatedAt: 100,
		}
		page1, err := api.ListDeployments(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, []string{"d1", "d3"}, deploymentIDs(page1.Deployments))
		assert.Equal(t, encodeTestDeploymentCursor(all[2]), page1.Cursor)

		req.Cursor = page1.Cursor
		page2, err := api.ListDeployments(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, []string{"d4"}, deploymentIDs(page2.Deployments))
	})

	t.Run("pageSize match on last element of datastore page keeps datastore cursor verbatim", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		store := datastoretest.NewMockDeploymentStore(ctrl)
		gomock.InOrder(
			store.EXPECT().List(gomock.Any(), gomock.Any()).Return([]*model.Deployment{
				testDeployment("d1", 104, match),
				testDeployment("d2", 103, noMatch),
			}, "cursor-page-1", nil),
			store.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, opts datastore.ListOptions) ([]*model.Deployment, string, error) {
					assert.Equal(t, "cursor-page-1", opts.Cursor)
					return []*model.Deployment{
						testDeployment("d3", 102, noMatch),
						testDeployment("d4", 101, match),
					}, "cursor-page-2", nil
				},
			),
		)
		api := &WebAPI{deploymentStore: store, logger: zap.NewNop()}

		resp, err := api.ListDeployments(ctx, &webservice.ListDeploymentsRequest{
			Options:          &webservice.ListDeploymentsRequest_Options{Labels: match},
			PageSize:         2,
			PageMinUpdatedAt: 100,
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"d1", "d4"}, deploymentIDs(resp.Deployments))
		assert.Equal(t, "cursor-page-2", resp.Cursor)
	})

	t.Run("sparse matches ending on short page stop without an extra store query", func(t *testing.T) {
		t.Parallel()

		all := []*model.Deployment{
			testDeployment("d1", 105, match),
			testDeployment("d2", 104, noMatch),
			testDeployment("d3", 103, noMatch),
			testDeployment("d4", 102, noMatch),
			testDeployment("d5", 101, noMatch),
		}
		store, calls := newPagedStore(t, all)
		api := &WebAPI{deploymentStore: store, logger: zap.NewNop()}

		resp, err := api.ListDeployments(ctx, &webservice.ListDeploymentsRequest{
			Options:          &webservice.ListDeploymentsRequest_Options{Labels: match},
			PageSize:         2,
			PageMinUpdatedAt: 100,
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"d1"}, deploymentIDs(resp.Deployments))
		assert.Equal(t, encodeTestDeploymentCursor(all[4]), resp.Cursor)
		assert.Equal(t, 3, *calls)
	})

	t.Run("mid-page limit on short follow-up page preserves remaining match", func(t *testing.T) {
		t.Parallel()

		all := []*model.Deployment{
			testDeployment("d1", 105, match),
			testDeployment("d2", 104, match),
			testDeployment("d3", 103, noMatch),
			testDeployment("d4", 102, match),
			testDeployment("d5", 101, match),
		}
		store, _ := newPagedStore(t, all)
		api := &WebAPI{deploymentStore: store, logger: zap.NewNop()}

		req := &webservice.ListDeploymentsRequest{
			Options:          &webservice.ListDeploymentsRequest_Options{Labels: match},
			PageSize:         3,
			PageMinUpdatedAt: 100,
		}
		page1, err := api.ListDeployments(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, []string{"d1", "d2", "d4"}, deploymentIDs(page1.Deployments))
		assert.Equal(t, encodeTestDeploymentCursor(all[3]), page1.Cursor)

		req.Cursor = page1.Cursor
		page2, err := api.ListDeployments(ctx, req)
		require.NoError(t, err)
		assert.Equal(t, []string{"d5"}, deploymentIDs(page2.Deployments))
	})

	t.Run("full page with empty cursor terminates instead of looping", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		store := datastoretest.NewMockDeploymentStore(ctrl)
		store.EXPECT().List(gomock.Any(), gomock.Any()).Times(1).Return([]*model.Deployment{
			testDeployment("d1", 102, noMatch),
			testDeployment("d2", 101, noMatch),
		}, "", nil)
		api := &WebAPI{deploymentStore: store, logger: zap.NewNop()}

		resp, err := api.ListDeployments(ctx, &webservice.ListDeploymentsRequest{
			Options:          &webservice.ListDeploymentsRequest_Options{Labels: match},
			PageSize:         2,
			PageMinUpdatedAt: 100,
		})
		require.NoError(t, err)
		assert.Empty(t, resp.Deployments)
		assert.Empty(t, resp.Cursor)
	})

	t.Run("all matches on first page make a single store query", func(t *testing.T) {
		t.Parallel()

		all := []*model.Deployment{
			testDeployment("d1", 103, match),
			testDeployment("d2", 102, match),
			testDeployment("d3", 101, match),
		}
		store, calls := newPagedStore(t, all)
		api := &WebAPI{deploymentStore: store, logger: zap.NewNop()}

		resp, err := api.ListDeployments(ctx, &webservice.ListDeploymentsRequest{
			Options:          &webservice.ListDeploymentsRequest_Options{Labels: match},
			PageSize:         2,
			PageMinUpdatedAt: 100,
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"d1", "d2"}, deploymentIDs(resp.Deployments))
		assert.Equal(t, encodeTestDeploymentCursor(all[1]), resp.Cursor)
		assert.Equal(t, 1, *calls)
	})

	t.Run("zero pageSize returns all matching deployments from the single query", func(t *testing.T) {
		t.Parallel()

		all := []*model.Deployment{
			testDeployment("d1", 103, match),
			testDeployment("d2", 102, noMatch),
			testDeployment("d3", 101, match),
		}
		store, calls := newPagedStore(t, all)
		api := &WebAPI{deploymentStore: store, logger: zap.NewNop()}

		resp, err := api.ListDeployments(ctx, &webservice.ListDeploymentsRequest{
			Options:          &webservice.ListDeploymentsRequest_Options{Labels: match},
			PageSize:         0,
			PageMinUpdatedAt: 100,
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"d1", "d3"}, deploymentIDs(resp.Deployments))
		assert.Equal(t, 1, *calls)
	})

	t.Run("follow-up store error returns gRPC internal error", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		store := datastoretest.NewMockDeploymentStore(ctrl)
		gomock.InOrder(
			store.EXPECT().List(gomock.Any(), gomock.Any()).Return([]*model.Deployment{
				testDeployment("d1", 103, match),
				testDeployment("d2", 102, noMatch),
			}, "cursor-page-1", nil),
			store.EXPECT().List(gomock.Any(), gomock.Any()).Return(nil, "", errors.New("boom")),
		)
		api := &WebAPI{deploymentStore: store, logger: zap.NewNop()}

		resp, err := api.ListDeployments(ctx, &webservice.ListDeploymentsRequest{
			Options:          &webservice.ListDeploymentsRequest_Options{Labels: match},
			PageSize:         2,
			PageMinUpdatedAt: 100,
		})
		assert.Nil(t, resp)
		assert.Equal(t, codes.Internal, status.Code(err))
	})
}
