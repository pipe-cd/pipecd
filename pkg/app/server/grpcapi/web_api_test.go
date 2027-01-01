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
	"fmt"
	"sort"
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

type pagedEventStore struct {
	events       []*model.Event
	pageCursors  []string
	pages        [][]*model.Event
	calls        int
	maxCalls     int
	usePageSlice bool
}

func (s *pagedEventStore) List(_ context.Context, opts datastore.ListOptions) ([]*model.Event, string, error) {
	s.calls++
	if s.maxCalls > 0 && s.calls > s.maxCalls {
		return nil, "", fmt.Errorf("exceeded max store calls (%d)", s.maxCalls)
	}
	if s.usePageSlice {
		idx := s.calls - 1
		if idx >= len(s.pages) {
			return nil, "", nil
		}
		var cursor string
		if idx < len(s.pageCursors) {
			cursor = s.pageCursors[idx]
		}
		return s.pages[idx], cursor, nil
	}

	var minUpdatedAt int64
	for _, f := range opts.Filters {
		if f.Field == "UpdatedAt" && f.Operator == datastore.OperatorGreaterThanOrEqual {
			minUpdatedAt = f.Value.(int64)
		}
	}

	// Match WebAPI.ListEvents ordering: UpdatedAt DESC, Id ASC.
	sorted := make([]*model.Event, len(s.events))
	copy(sorted, s.events)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].UpdatedAt != sorted[j].UpdatedAt {
			return sorted[i].UpdatedAt > sorted[j].UpdatedAt
		}
		return sorted[i].Id < sorted[j].Id
	})

	var hasCursor bool
	var curUpdatedAt int64
	var curID string
	if opts.Cursor != "" {
		raw, err := base64.StdEncoding.DecodeString(opts.Cursor)
		if err != nil {
			return nil, "", err
		}
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, "", err
		}
		ts, ok := obj["UpdatedAt"].(float64)
		if !ok {
			return nil, "", errors.New("missing UpdatedAt in cursor")
		}
		id, ok := obj["Id"].(string)
		if !ok {
			return nil, "", errors.New("missing Id in cursor")
		}
		hasCursor = true
		curUpdatedAt = int64(ts)
		curID = id
	}

	var out []*model.Event
	for _, e := range sorted {
		if e.UpdatedAt < minUpdatedAt {
			continue
		}
		if hasCursor {
			if e.UpdatedAt > curUpdatedAt {
				continue
			}
			if e.UpdatedAt == curUpdatedAt && e.Id <= curID {
				continue
			}
		}
		out = append(out, e)
		if opts.Limit > 0 && len(out) == opts.Limit {
			break
		}
	}
	if len(out) == 0 {
		return nil, "", nil
	}
	last := out[len(out)-1]
	b, err := json.Marshal(map[string]any{
		"UpdatedAt": last.UpdatedAt,
		"Id":        last.Id,
	})
	if err != nil {
		return nil, "", err
	}
	return out, base64.StdEncoding.EncodeToString(b), nil
}

func testEvent(id string, updatedAt int64, match bool) *model.Event {
	env := "dev"
	if match {
		env = "prod"
	}
	return &model.Event{
		Id:        id,
		ProjectId: "project-1",
		UpdatedAt: updatedAt,
		Labels:    map[string]string{"env": env},
	}
}

func eventIDs(events []*model.Event) []string {
	ids := make([]string, len(events))
	for i, e := range events {
		ids[i] = e.Id
	}
	return ids
}

func callListEvents(t *testing.T, store webAPIEventStore, req *webservice.ListEventsRequest) (*webservice.ListEventsResponse, error) {
	t.Helper()
	ctrl := gomock.NewController(t)
	verifier := jwttest.NewMockVerifier(ctrl)
	verifier.EXPECT().Verify("test-token").Return(&jwt.Claims{
		Role: model.Role{
			ProjectId:        "project-1",
			ProjectRbacRoles: []string{model.BuiltinRBACRoleAdmin.String()},
		},
	}, nil)

	api := &WebAPI{
		eventStore: store,
		logger:     zap.NewNop(),
	}
	authorizer := webservice.NewRBACAuthorizer(t.Context(), nil, map[string]config.ControlPlaneProject{
		"project-1": {},
	}, zap.NewNop())
	interceptor := rpcauth.JWTUnaryServerInterceptor(verifier, authorizer, zap.NewNop())
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("cookie", "token=test-token"))
	result, err := interceptor(ctx, req, &grpc.UnaryServerInfo{
		FullMethod: "/grpc.service.webservice.WebService/ListEvents",
	}, func(ctx context.Context, req any) (any, error) {
		return api.ListEvents(ctx, req.(*webservice.ListEventsRequest))
	})
	if err != nil {
		return nil, err
	}
	return result.(*webservice.ListEventsResponse), nil
}

func decodeEventCursorForTest(t *testing.T, cursor string) (int64, string) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(cursor)
	require.NoError(t, err)
	var obj map[string]any
	require.NoError(t, json.Unmarshal(raw, &obj))
	ts, ok := obj["UpdatedAt"].(float64)
	require.True(t, ok, "cursor missing UpdatedAt: %v", obj)
	id, ok := obj["Id"].(string)
	require.True(t, ok, "cursor missing Id: %v", obj)
	return int64(ts), id
}

func TestWebAPI_ListEventsWithLabels(t *testing.T) {
	t.Parallel()

	reqWithLabels := func(pageSize int32, cursor string) *webservice.ListEventsRequest {
		return &webservice.ListEventsRequest{
			Options: &webservice.ListEventsRequest_Options{
				Labels: map[string]string{"env": "prod"},
			},
			PageSize:         pageSize,
			Cursor:           cursor,
			PageMinUpdatedAt: 100,
		}
	}

	t.Run("dense matches fit on first page without extra query", func(t *testing.T) {
		t.Parallel()
		store := &pagedEventStore{
			events: []*model.Event{
				testEvent("e1", 300, true),
				testEvent("e2", 290, true),
				testEvent("e3", 280, true),
			},
		}
		resp, err := callListEvents(t, store, reqWithLabels(2, ""))
		require.NoError(t, err)
		assert.Equal(t, []string{"e1", "e2"}, eventIDs(resp.Events))
		assert.Equal(t, 1, store.calls)
		ts, id := decodeEventCursorForTest(t, resp.Cursor)
		assert.Equal(t, int64(290), ts)
		assert.Equal(t, "e2", id)
	})

	t.Run("mid-page overflow caps page size and continues without duplicates or drops", func(t *testing.T) {
		t.Parallel()
		store := &pagedEventStore{
			events: []*model.Event{
				testEvent("e1", 500, true),
				testEvent("e2", 490, false),
				testEvent("e3", 480, false),
				testEvent("e4", 470, true),
				testEvent("e5", 460, true),
				testEvent("e6", 450, true),
				testEvent("e7", 440, true),
			},
		}
		var got []string
		cursor := ""
		for range 5 {
			resp, err := callListEvents(t, store, reqWithLabels(3, cursor))
			require.NoError(t, err)
			assert.LessOrEqual(t, len(resp.Events), 3)
			if len(resp.Events) == 0 {
				break
			}
			got = append(got, eventIDs(resp.Events)...)
			if len(resp.Events) < 3 || resp.Cursor == "" {
				break
			}
			cursor = resp.Cursor
		}
		assert.Equal(t, []string{"e1", "e4", "e5", "e6", "e7"}, got)
	})

	t.Run("exact page limit at end of follow-up page keeps datastore cursor", func(t *testing.T) {
		t.Parallel()
		store := &pagedEventStore{
			usePageSlice: true,
			pages: [][]*model.Event{
				{testEvent("e1", 500, true), testEvent("e2", 490, false)},
				{testEvent("e3", 480, false), testEvent("e4", 470, true)},
			},
			pageCursors: []string{"c1", "c2"},
		}
		resp, err := callListEvents(t, store, reqWithLabels(2, ""))
		require.NoError(t, err)
		assert.Equal(t, []string{"e1", "e4"}, eventIDs(resp.Events))
		assert.Equal(t, "c2", resp.Cursor)
		assert.Equal(t, 2, store.calls)
	})

	t.Run("mid-page overflow with trailing non-match points cursor at last returned event", func(t *testing.T) {
		t.Parallel()
		store := &pagedEventStore{
			usePageSlice: true,
			pages: [][]*model.Event{
				{testEvent("e1", 500, true), testEvent("e2", 490, false), testEvent("e3", 480, false)},
				{testEvent("e4", 470, true), testEvent("e5", 460, true), testEvent("e6", 450, false)},
			},
			pageCursors: []string{"c1", "c2"},
		}
		resp, err := callListEvents(t, store, reqWithLabels(3, ""))
		require.NoError(t, err)
		assert.Equal(t, []string{"e1", "e4", "e5"}, eventIDs(resp.Events))
		ts, id := decodeEventCursorForTest(t, resp.Cursor)
		assert.Equal(t, int64(460), ts)
		assert.Equal(t, "e5", id)
	})

	t.Run("sparse matches across multiple pages return full page", func(t *testing.T) {
		t.Parallel()
		store := &pagedEventStore{
			events: []*model.Event{
				testEvent("e1", 600, true),
				testEvent("e2", 590, false),
				testEvent("e3", 580, false),
				testEvent("e4", 570, false),
				testEvent("e5", 560, false),
				testEvent("e6", 550, true),
			},
		}
		resp, err := callListEvents(t, store, reqWithLabels(2, ""))
		require.NoError(t, err)
		assert.Equal(t, []string{"e1", "e6"}, eventIDs(resp.Events))
		assert.Equal(t, 3, store.calls)
	})

	t.Run("zero matches stop when datastore returns a short page", func(t *testing.T) {
		t.Parallel()
		store := &pagedEventStore{
			events: []*model.Event{
				testEvent("e1", 500, false),
				testEvent("e2", 490, false),
				testEvent("e3", 480, false),
			},
		}
		resp, err := callListEvents(t, store, reqWithLabels(2, ""))
		require.NoError(t, err)
		assert.NotNil(t, resp.Events)
		assert.Empty(t, resp.Events)
		assert.Equal(t, 2, store.calls)
	})

	t.Run("stops when datastore returns empty cursor on full page", func(t *testing.T) {
		t.Parallel()
		store := &pagedEventStore{
			usePageSlice: true,
			maxCalls:     3,
			pages: [][]*model.Event{
				{testEvent("e1", 500, false), testEvent("e2", 490, false)},
				{testEvent("e3", 480, false), testEvent("e4", 470, false)},
			},
			pageCursors: []string{"", "c2"},
		}
		resp, err := callListEvents(t, store, reqWithLabels(2, ""))
		require.NoError(t, err)
		assert.Empty(t, resp.Events)
		assert.Equal(t, "", resp.Cursor)
		assert.Equal(t, 1, store.calls)
	})

	t.Run("mid-page limit at page_min_updated_at tie preserves remaining tied events", func(t *testing.T) {
		t.Parallel()
		store := &pagedEventStore{
			events: []*model.Event{
				testEvent("e1", 200, true),
				testEvent("e2", 150, false),
				testEvent("e3", 100, true),
				testEvent("e4", 100, true),
			},
		}
		first, err := callListEvents(t, store, reqWithLabels(2, ""))
		require.NoError(t, err)
		assert.Equal(t, []string{"e1", "e3"}, eventIDs(first.Events))
		ts, id := decodeEventCursorForTest(t, first.Cursor)
		assert.Equal(t, int64(100), ts)
		assert.Equal(t, "e3", id)

		second, err := callListEvents(t, store, reqWithLabels(2, first.Cursor))
		require.NoError(t, err)
		assert.Equal(t, []string{"e4"}, eventIDs(second.Events))
	})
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
