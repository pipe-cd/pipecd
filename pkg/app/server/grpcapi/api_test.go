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
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/apiservice"
	"github.com/pipe-cd/pipecd/pkg/app/server/stagelogstore"
	"github.com/pipe-cd/pipecd/pkg/cache"
	"github.com/pipe-cd/pipecd/pkg/cache/cachetest"
	"github.com/pipe-cd/pipecd/pkg/datastore"
	"github.com/pipe-cd/pipecd/pkg/datastore/datastoretest"
	"github.com/pipe-cd/pipecd/pkg/model"
	"github.com/pipe-cd/pipecd/pkg/rpc/rpcauth"
)

func TestRequireAPIKey(t *testing.T) {
	testcases := []struct {
		name        string
		key         *model.APIKey
		requireRole model.APIKey_Role
		expectedKey *model.APIKey
		expectedErr string
	}{
		{
			name: "ok: using READ_ONLY to read",
			key: &model.APIKey{
				Role: model.APIKey_READ_ONLY,
			},
			requireRole: model.APIKey_READ_ONLY,
			expectedKey: &model.APIKey{
				Role: model.APIKey_READ_ONLY,
			},
		},
		{
			name: "ok: using READ_WRITE to read",
			key: &model.APIKey{
				Role: model.APIKey_READ_WRITE,
			},
			requireRole: model.APIKey_READ_ONLY,
			expectedKey: &model.APIKey{
				Role: model.APIKey_READ_WRITE,
			},
		},
		{
			name: "ok: using READ_WRITE to write",
			key: &model.APIKey{
				Role: model.APIKey_READ_WRITE,
			},
			requireRole: model.APIKey_READ_WRITE,
			expectedKey: &model.APIKey{
				Role: model.APIKey_READ_WRITE,
			},
		},
		{
			name: "invalid: using READ_ONLY to write",
			key: &model.APIKey{
				Role: model.APIKey_READ_ONLY,
			},
			requireRole: model.APIKey_READ_WRITE,
			expectedErr: "rpc error: code = PermissionDenied desc = Permission denied",
		},
		{
			name: "invalid: invalid role",
			key: &model.APIKey{
				Role: -1,
			},
			requireRole: model.APIKey_READ_ONLY,
			expectedErr: "rpc error: code = PermissionDenied desc = Invalid role",
		},
		{
			name:        "invalid: api key was not included",
			requireRole: model.APIKey_READ_ONLY,
			expectedErr: "rpc error: code = Unauthenticated desc = Unauthenticated",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.TODO()
			if tc.key != nil {
				ctx = rpcauth.ContextWithAPIKey(ctx, tc.key)
			}
			key, err := requireAPIKey(ctx, tc.requireRole, zap.NewNop())
			assert.Equal(t, tc.expectedKey, key)
			if err != nil {
				assert.Equal(t, tc.expectedErr, err.Error())
			} else {
				assert.Equal(t, tc.expectedErr, "")
			}
		})
	}
}

func TestListApplicationsCursor(t *testing.T) {
	const storeCursor = "next-page-cursor"

	testcases := []struct {
		name           string
		req            *apiservice.ListApplicationsRequest
		storedApps     []*model.Application
		expectedCursor string
	}{
		{
			name: "cursor is returned when no label filter is given",
			req:  &apiservice.ListApplicationsRequest{Limit: 1},
			storedApps: []*model.Application{
				{Id: "app-1", ProjectId: "project-id"},
			},
			expectedCursor: storeCursor,
		},
		{
			name: "cursor is returned when a label filter is given",
			req: &apiservice.ListApplicationsRequest{
				Limit:  1,
				Labels: map[string]string{"env": "prod"},
			},
			storedApps: []*model.Application{
				{Id: "app-1", ProjectId: "project-id", Labels: map[string]string{"env": "prod"}},
			},
			expectedCursor: storeCursor,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			store := datastoretest.NewMockApplicationStore(ctrl)
			store.EXPECT().
				List(gomock.Any(), gomock.Any()).
				DoAndReturn(func(context.Context, datastore.ListOptions) ([]*model.Application, string, error) {
					return tc.storedApps, storeCursor, nil
				}).
				AnyTimes()

			api := &API{
				applicationStore: store,
				logger:           zap.NewNop(),
			}
			ctx := rpcauth.ContextWithAPIKey(context.TODO(), &model.APIKey{
				ProjectId: "project-id",
				Role:      model.APIKey_READ_ONLY,
			})

			resp, err := api.ListApplications(ctx, tc.req)
			assert.NoError(t, err)
			assert.Equal(t, tc.expectedCursor, resp.Cursor)
			assert.Len(t, resp.Applications, len(tc.storedApps))
		})
	}
}

func TestListApplicationsFilterDeleted(t *testing.T) {
	testcases := []struct {
		name           string
		req            *apiservice.ListApplicationsRequest
		pages          [][]*model.Application
		expectedAppIDs []string
	}{
		{
			name: "deleted applications are filtered out",
			req:  &apiservice.ListApplicationsRequest{Limit: 10},
			pages: [][]*model.Application{
				{
					{Id: "app-1", ProjectId: "project-id", Deleted: false},
					{Id: "app-2", ProjectId: "project-id", Deleted: true},
					{Id: "app-3", ProjectId: "project-id", Deleted: false},
				},
			},
			expectedAppIDs: []string{"app-1", "app-3"},
		},
		{
			name: "pagination continues when page contains only deleted apps",
			req:  &apiservice.ListApplicationsRequest{Limit: 2},
			pages: [][]*model.Application{
				// First page: all deleted
				{
					{Id: "app-1", ProjectId: "project-id", Deleted: true},
					{Id: "app-2", ProjectId: "project-id", Deleted: true},
				},
				// Second page: mix of deleted and non-deleted
				{
					{Id: "app-3", ProjectId: "project-id", Deleted: false},
					{Id: "app-4", ProjectId: "project-id", Deleted: true},
				},
				// Third page: non-deleted
				{
					{Id: "app-5", ProjectId: "project-id", Deleted: false},
				},
			},
			expectedAppIDs: []string{"app-3", "app-5"},
		},
		{
			name: "the number of returned applications does not exceed the limit",
			req:  &apiservice.ListApplicationsRequest{Limit: 3},
			pages: [][]*model.Application{
				// First page: one of them is deleted, so an additional query is needed.
				{
					{Id: "app-1", ProjectId: "project-id", Deleted: false},
					{Id: "app-2", ProjectId: "project-id", Deleted: true},
					{Id: "app-3", ProjectId: "project-id", Deleted: false},
				},
				// Second page: only the remaining one should be taken.
				{
					{Id: "app-4", ProjectId: "project-id", Deleted: false},
					{Id: "app-5", ProjectId: "project-id", Deleted: false},
					{Id: "app-6", ProjectId: "project-id", Deleted: false},
				},
			},
			expectedAppIDs: []string{"app-1", "app-3", "app-4"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			pageIndex := 0
			store := datastoretest.NewMockApplicationStore(ctrl)
			store.EXPECT().
				List(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, opts datastore.ListOptions) ([]*model.Application, string, error) {
					if pageIndex >= len(tc.pages) {
						return nil, "", nil
					}
					apps := tc.pages[pageIndex]
					pageIndex++
					// Mimic the datastore behavior of returning at most the requested number of rows.
					if opts.Limit > 0 && len(apps) > opts.Limit {
						apps = apps[:opts.Limit]
					}
					cursor := ""
					if pageIndex < len(tc.pages) {
						cursor = "next-cursor"
					}
					return apps, cursor, nil
				}).
				AnyTimes()

			api := &API{
				applicationStore: store,
				logger:           zap.NewNop(),
			}
			ctx := rpcauth.ContextWithAPIKey(context.TODO(), &model.APIKey{
				ProjectId: "project-id",
				Role:      model.APIKey_READ_ONLY,
			})

			resp, err := api.ListApplications(ctx, tc.req)
			assert.NoError(t, err)

			gotIDs := make([]string, len(resp.Applications))
			for i, app := range resp.Applications {
				gotIDs[i] = app.Id
			}
			assert.ElementsMatch(t, tc.expectedAppIDs, gotIDs)
		})
	}
}

func TestListPipeds(t *testing.T) {
	onlineStat, err := json.Marshal(&model.PipedStat{Timestamp: time.Now().Unix()})
	assert.NoError(t, err)

	testcases := []struct {
		name           string
		req            *apiservice.ListPipedsRequest
		expectedStatus map[string]model.Piped_ConnectionStatus
	}{
		{
			name: "status is left unset when not requested",
			req:  &apiservice.ListPipedsRequest{},
			expectedStatus: map[string]model.Piped_ConnectionStatus{
				"piped-1": model.Piped_UNKNOWN,
				"piped-2": model.Piped_UNKNOWN,
			},
		},
		{
			name: "status is filled in from piped stats when requested",
			req:  &apiservice.ListPipedsRequest{WithStatus: true},
			expectedStatus: map[string]model.Piped_ConnectionStatus{
				"piped-1": model.Piped_ONLINE,
				"piped-2": model.Piped_OFFLINE,
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			store := datastoretest.NewMockPipedStore(ctrl)
			store.EXPECT().
				List(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, opts datastore.ListOptions) ([]*model.Piped, error) {
					// Only pipeds of the API key's project must be listed.
					assert.Equal(t, []datastore.ListFilter{
						{Field: "ProjectId", Operator: datastore.OperatorEqual, Value: "project-id"},
					}, opts.Filters)
					return []*model.Piped{
						{Id: "piped-1", ProjectId: "project-id", Keys: []*model.PipedKey{{Hash: "secret"}}},
						{Id: "piped-2", ProjectId: "project-id"},
					}, nil
				})

			statCache := cachetest.NewMockCache(ctrl)
			statCache.EXPECT().Get("piped-1").Return(onlineStat, nil).AnyTimes()
			statCache.EXPECT().Get("piped-2").Return(nil, cache.ErrNotFound).AnyTimes()

			api := &API{
				pipedStore:     store,
				pipedStatCache: statCache,
				logger:         zap.NewNop(),
			}
			ctx := rpcauth.ContextWithAPIKey(context.TODO(), &model.APIKey{
				ProjectId: "project-id",
				Role:      model.APIKey_READ_ONLY,
			})

			resp, err := api.ListPipeds(ctx, tc.req)
			assert.NoError(t, err)
			assert.Len(t, resp.Pipeds, 2)
			for _, p := range resp.Pipeds {
				assert.Equal(t, tc.expectedStatus[p.Id], p.Status, p.Id)
				for _, k := range p.Keys {
					assert.NotEqual(t, "secret", k.Hash, "piped key hash must be redacted")
				}
			}
		})
	}
}

func TestListDeploymentsFilters(t *testing.T) {
	testcases := []struct {
		name            string
		req             *apiservice.ListDeploymentsRequest
		expectedFilters []string
		expectedErr     string
	}{
		{
			name:            "ok: no optional filter is given",
			req:             &apiservice.ListDeploymentsRequest{Limit: 10},
			expectedFilters: []string{"ProjectId"},
		},
		{
			name: "ok: a valid status is used as a filter",
			req: &apiservice.ListDeploymentsRequest{
				Statuses: []string{model.DeploymentStatus_DEPLOYMENT_SUCCESS.String()},
				Limit:    10,
			},
			expectedFilters: []string{"ProjectId", "Status"},
		},
		{
			name: "ok: statuses holding only empty values adds no status filter",
			req: &apiservice.ListDeploymentsRequest{
				Statuses: []string{""},
				Limit:    10,
			},
			expectedFilters: []string{"ProjectId"},
		},
		{
			name: "ok: kinds holding only empty values adds no kind filter",
			req: &apiservice.ListDeploymentsRequest{
				Kinds: []string{"", ""},
				Limit: 10,
			},
			expectedFilters: []string{"ProjectId"},
		},
		{
			name: "invalid: unknown deployment status",
			req: &apiservice.ListDeploymentsRequest{
				Statuses: []string{"NOT_A_STATUS"},
				Limit:    10,
			},
			expectedErr: "rpc error: code = InvalidArgument desc = NOT_A_STATUS is invalid deployment status",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			var gotFilters []string
			store := datastoretest.NewMockDeploymentStore(ctrl)
			store.EXPECT().
				List(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, opts datastore.ListOptions) ([]*model.Deployment, string, error) {
					for _, f := range opts.Filters {
						gotFilters = append(gotFilters, f.Field)
					}
					return nil, "", nil
				}).
				AnyTimes()

			api := &API{
				deploymentStore: store,
				logger:          zap.NewNop(),
			}
			ctx := rpcauth.ContextWithAPIKey(context.TODO(), &model.APIKey{
				ProjectId: "project-id",
				Role:      model.APIKey_READ_ONLY,
			})

			_, err := api.ListDeployments(ctx, tc.req)
			if tc.expectedErr != "" {
				assert.EqualError(t, err, tc.expectedErr)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.expectedFilters, gotFilters)
		})
	}
}

type fakeStageLogStore struct {
	stagelogstore.Store
	logs    map[string][]*model.LogBlock
	fetched []string
}

func (f *fakeStageLogStore) FetchLogs(_ context.Context, _, stageID string, _ int32, _ int64) ([]*model.LogBlock, bool, error) {
	f.fetched = append(f.fetched, stageID)
	blocks, ok := f.logs[stageID]
	if !ok {
		return nil, false, stagelogstore.ErrNotFound
	}
	return blocks, true, nil
}

func TestListStageLogs(t *testing.T) {
	testcases := []struct {
		name            string
		req             *apiservice.ListStageLogsRequest
		projectID       string
		expected        map[string][]int64
		expectedFetched []string
		expectedErr     string
	}{
		{
			name:            "ok: all logs of all stages are returned by default",
			req:             &apiservice.ListStageLogsRequest{DeploymentId: "deployment-id"},
			projectID:       "project-id",
			expected:        map[string][]int64{"stage-1": {1, 2, 3}, "stage-2": {1}, "stage-3": {}},
			expectedFetched: []string{"stage-1", "stage-2", "stage-3", "rollback"},
		},
		{
			name:            "ok: only the requested stage is fetched",
			req:             &apiservice.ListStageLogsRequest{DeploymentId: "deployment-id", StageId: "stage-2"},
			projectID:       "project-id",
			expected:        map[string][]int64{"stage-2": {1}},
			expectedFetched: []string{"stage-2"},
		},
		{
			name:            "ok: tail is applied to each stage",
			req:             &apiservice.ListStageLogsRequest{DeploymentId: "deployment-id", Tail: 2},
			projectID:       "project-id",
			expected:        map[string][]int64{"stage-1": {2, 3}, "stage-2": {1}, "stage-3": {}},
			expectedFetched: []string{"stage-1", "stage-2", "stage-3", "rollback"},
		},
		{
			name:            "ok: tail equal to the number of blocks returns all of them",
			req:             &apiservice.ListStageLogsRequest{DeploymentId: "deployment-id", StageId: "stage-1", Tail: 3},
			projectID:       "project-id",
			expected:        map[string][]int64{"stage-1": {1, 2, 3}},
			expectedFetched: []string{"stage-1"},
		},
		{
			name:            "ok: stage and tail are combined",
			req:             &apiservice.ListStageLogsRequest{DeploymentId: "deployment-id", StageId: "stage-1", Tail: 1},
			projectID:       "project-id",
			expected:        map[string][]int64{"stage-1": {3}},
			expectedFetched: []string{"stage-1"},
		},
		{
			name:        "invalid: unknown stage",
			req:         &apiservice.ListStageLogsRequest{DeploymentId: "deployment-id", StageId: "unknown"},
			projectID:   "project-id",
			expectedErr: "rpc error: code = NotFound desc = Requested stage does not exist in the deployment",
		},
		{
			name:        "invalid: deployment of another project",
			req:         &apiservice.ListStageLogsRequest{DeploymentId: "deployment-id", StageId: "stage-1"},
			projectID:   "another-project-id",
			expectedErr: "rpc error: code = InvalidArgument desc = Requested deployment does not belong to your project",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			store := datastoretest.NewMockDeploymentStore(ctrl)
			store.EXPECT().Get(gomock.Any(), "deployment-id").Return(&model.Deployment{
				Id:        "deployment-id",
				ProjectId: "project-id",
				Stages: []*model.PipelineStage{
					{Id: "stage-1", Name: "K8S_CANARY_ROLLOUT"},
					{Id: "stage-2", Name: "K8S_PRIMARY_ROLLOUT"},
					{Id: "stage-3", Name: "K8S_CANARY_CLEAN"},
					{Id: "rollback", Name: model.StageRollback.String()},
				},
			}, nil)
			logStore := &fakeStageLogStore{
				logs: map[string][]*model.LogBlock{
					"stage-1": {{Index: 1}, {Index: 2}, {Index: 3}},
					"stage-2": {{Index: 1}},
				},
			}

			api := &API{
				deploymentStore: store,
				stageLogStore:   logStore,
				logger:          zap.NewNop(),
			}
			ctx := rpcauth.ContextWithAPIKey(context.TODO(), &model.APIKey{
				ProjectId: tc.projectID,
				Role:      model.APIKey_READ_ONLY,
			})

			resp, err := api.ListStageLogs(ctx, tc.req)
			assert.Equal(t, tc.expectedFetched, logStore.fetched)
			if tc.expectedErr != "" {
				assert.EqualError(t, err, tc.expectedErr)
				return
			}
			assert.NoError(t, err)

			got := make(map[string][]int64, len(resp.StageLogs))
			for id, l := range resp.StageLogs {
				got[id] = make([]int64, 0, len(l.Blocks))
				for _, b := range l.Blocks {
					got[id] = append(got[id], b.Index)
				}
			}
			assert.Equal(t, tc.expected, got)
		})
	}
}
