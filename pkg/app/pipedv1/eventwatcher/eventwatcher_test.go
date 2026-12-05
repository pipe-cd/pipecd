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

package eventwatcher

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	config "github.com/pipe-cd/pipecd/pkg/configv1"
	"github.com/pipe-cd/pipecd/pkg/git"
	"github.com/pipe-cd/pipecd/pkg/git/gittest"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestConvertStr(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name    string
		value   any
		want    string
		wantErr bool
	}{
		{
			name:    "string",
			value:   "value",
			want:    "value",
			wantErr: false,
		},
		{
			name:    "int",
			value:   1,
			want:    "1",
			wantErr: false,
		},
		{
			name:    "int64",
			value:   int64(1),
			want:    "1",
			wantErr: false,
		},
		{
			name:    "uint64",
			value:   uint64(1),
			want:    "1",
			wantErr: false,
		},
		{
			name:    "float64",
			value:   1.1,
			want:    "1.1",
			wantErr: false,
		},
		{
			name:    "bool",
			value:   true,
			want:    "true",
			wantErr: false,
		},
		{
			name:    "map",
			value:   make(map[string]any),
			want:    "",
			wantErr: true,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := convertStr(tc.value)
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestModifyYAML(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name         string
		path         string
		field        string
		newValue     string
		wantNewYml   []byte
		wantUpToDate bool
		wantErr      bool
	}{
		{
			name:         "different between defined one and given one",
			path:         "testdata/a.yaml",
			field:        "$.foo",
			newValue:     "2",
			wantNewYml:   []byte("foo: 2\n"),
			wantUpToDate: false,
			wantErr:      false,
		},
		{
			name:         "already up-to-date",
			path:         "testdata/a.yaml",
			field:        "$.foo",
			newValue:     "1",
			wantNewYml:   nil,
			wantUpToDate: true,
			wantErr:      false,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			gotNewYml, gotUpToDate, err := modifyYAML(tc.path, tc.field, tc.newValue)
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.wantNewYml, gotNewYml)
			assert.Equal(t, tc.wantUpToDate, gotUpToDate)
		})
	}
}

func TestModifyText(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name         string
		path         string
		regex        string
		newValue     string
		want         []byte
		wantUpToDate bool
		wantErr      bool
	}{
		{
			name:         "invalid regex given",
			path:         "testdata/with-template.yaml",
			regex:        "[",
			newValue:     "v0.2.0",
			want:         nil,
			wantUpToDate: false,
			wantErr:      true,
		},
		{
			name:         "no capturing group given",
			path:         "testdata/with-template.yaml",
			regex:        "image: gcr.io/pipecd/foo:v[0-9].[0-9].[0-9]",
			newValue:     "v0.2.0",
			want:         nil,
			wantUpToDate: false,
			wantErr:      true,
		},
		{
			name:         "invalid capturing group given",
			path:         "testdata/with-template.yaml",
			regex:        "image: gcr.io/pipecd/foo:([)",
			newValue:     "v0.2.0",
			want:         nil,
			wantUpToDate: false,
			wantErr:      true,
		},
		{
			name:         "the file doesn't match regex",
			path:         "testdata/with-template.yaml",
			regex:        "abcdefg",
			newValue:     "v0.1.0",
			want:         nil,
			wantUpToDate: false,
			wantErr:      true,
		},
		{
			name:         "the file is up-to-date",
			path:         "testdata/with-template.yaml",
			regex:        "image: gcr.io/pipecd/foo:(v[0-9].[0-9].[0-9])",
			newValue:     "v0.1.0",
			want:         nil,
			wantUpToDate: true,
			wantErr:      false,
		},
		{
			name:     "replace a part of text",
			path:     "testdata/with-template.yaml",
			regex:    "image: gcr.io/pipecd/foo:(v[0-9].[0-9].[0-9])",
			newValue: "v0.2.0",
			want: []byte(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: foo
spec:
  template:
    spec:
      containers:
      - name: foo
        image: gcr.io/pipecd/foo:v0.2.0
        ports:
        - containerPort: 9085
        env:
        - name: FOO
          value: {{ .encryptedSecrets.foo }}

---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: bar
spec:
  template:
    spec:
      containers:
      - name: bar
        image: gcr.io/pipecd/bar:v0.1.0
        ports:
        - containerPort: 9085
        env:
        - name: BAR
          value: {{ .encryptedSecrets.bar }}
`),
			wantUpToDate: false,
			wantErr:      false,
		},
		{
			name:     "replace text for semantic version",
			path:     "testdata/kustomization.yaml",
			regex:    "newTag: (v[0-9].[0-9].[0-9])",
			newValue: "v0.2.0",
			want: []byte(`images:
- name: gcr.io/pipecd/foo
  newTag: v0.2.0
`),
			wantUpToDate: false,
			wantErr:      false,
		},
		{
			name:     "replace text for non-semantic version (commit hash)",
			path:     "testdata/kustomization2.yaml",
			regex:    "newTag: ([0-9a-z]+)",
			newValue: "cba4321",
			want: []byte(`images:
- name: gcr.io/pipecd/foo
  newTag: cba4321
`),
		},
		{
			name:     "replace text for non-semantic version (sha256)",
			path:     "testdata/kustomization3.yaml",
			regex:    "newTag: sha256:([0-9a-z]+)",
			newValue: "cba4321",
			want: []byte(`images:
- name: gcr.io/pipecd/foo
  newTag: sha256:cba4321
`),
		},
		{
			name:     "capturing group after a nested group that does not match",
			path:     "testdata/kustomization.yaml",
			regex:    "newTag: (?:(x)|v)([0-9].[0-9].[0-9])",
			newValue: "0.2.0",
			want: []byte(`images:
- name: gcr.io/pipecd/foo
  newTag: v0.2.0
`),
		},
		{
			name:     "capturing group after a nested group that matches",
			path:     "testdata/kustomization.yaml",
			regex:    "newTag: (?:(v)|x)([0-9].[0-9].[0-9])",
			newValue: "0.2.0",
			want: []byte(`images:
- name: gcr.io/pipecd/foo
  newTag: v0.2.0
`),
		},
		{
			name:         "capturing group in an alternative that does not match",
			path:         "testdata/kustomization.yaml",
			regex:        "(x)|newTag: v0.1.0",
			newValue:     "v0.2.0",
			want:         nil,
			wantUpToDate: false,
			wantErr:      true,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got, gotUpToDate, err := modifyText(tc.path, tc.regex, tc.newValue)
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantUpToDate, gotUpToDate)
		})
	}
}

func TestGetBranchName(t *testing.T) {
	t.Parallel()
	testcases := []struct {
		name      string
		newBranch bool
		eventName string
		branch    string
		want      string
	}{
		{
			name:      "create new branch",
			newBranch: true,
			eventName: "event",
			branch:    "main",
		},
		{
			name:      "return existing branch",
			newBranch: false,
			eventName: "event",
			branch:    "main",
			want:      "main",
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := makeBranchName(tc.newBranch, tc.eventName, tc.branch)
			if tc.newBranch {
				assert.NotEqual(t, tc.branch, got)
			} else {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}

type fakeEventLister struct {
	eventsByName map[string][]*model.Event
}

func (f *fakeEventLister) ListNotHandled(name string, _ map[string]string, minCreatedAt int64, limit int) []*model.Event {
	var out []*model.Event
	for _, e := range f.eventsByName[name] {
		if e.CreatedAt < minCreatedAt || len(out) >= limit {
			continue
		}
		out = append(out, e)
	}
	return out
}

type fakeAPIClient struct {
	latestEvent    *model.Event
	reportedEvents []*pipedservice.ReportEventStatusesRequest_Event
	reportErr      error
}

func (f *fakeAPIClient) GetLatestEvent(_ context.Context, _ *pipedservice.GetLatestEventRequest, _ ...grpc.CallOption) (*pipedservice.GetLatestEventResponse, error) {
	ev := f.latestEvent
	if ev == nil {
		ev = &model.Event{}
	}
	return &pipedservice.GetLatestEventResponse{Event: ev}, nil
}

func (f *fakeAPIClient) ReportEventStatuses(_ context.Context, req *pipedservice.ReportEventStatusesRequest, _ ...grpc.CallOption) (*pipedservice.ReportEventStatusesResponse, error) {
	if f.reportErr != nil {
		return nil, f.reportErr
	}
	f.reportedEvents = append(f.reportedEvents, req.Events...)
	return &pipedservice.ReportEventStatusesResponse{}, nil
}

func (f *fakeAPIClient) ListApplications(_ context.Context, _ *pipedservice.ListApplicationsRequest, _ ...grpc.CallOption) (*pipedservice.ListApplicationsResponse, error) {
	return &pipedservice.ListApplicationsResponse{}, nil
}

func TestWatcherExecute(t *testing.T) {
	t.Parallel()

	now := time.Now().Unix()

	testcases := []struct {
		name             string
		files            map[string]string
		eventCfgs        []eventWatcherConfig
		eventsByName     map[string][]*model.Event
		reportErr        error
		setupMockRepo    func(tmpRepo *gittest.MockRepo)
		wantErr          bool
		wantMilestoneSet bool
		wantMilestone    int64
		wantStatusesByID map[string]model.EventStatus
		wantDescByID     map[string]string
	}{
		{
			name: "no changes skips commit and push and reports success",
			files: map[string]string{
				"app/a.yaml": "foo: \"1\"\n",
			},
			eventCfgs: []eventWatcherConfig{
				{
					GitPath: "app",
					Configs: []config.EventWatcherConfig{
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-nochange"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "a.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-nochange": {
					{Id: "id-1", Name: "ev-nochange", Data: "1", CreatedAt: now},
				},
			},
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().CommitChanges(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
				tmpRepo.EXPECT().Push(gomock.Any(), gomock.Any()).Times(0)
			},
			wantErr:          false,
			wantMilestoneSet: true,
			wantMilestone:    now,
			wantStatusesByID: map[string]model.EventStatus{
				"id-1": model.EventStatus_EVENT_SUCCESS,
			},
			wantDescByID: map[string]string{
				"id-1": "Nothing to commit",
			},
		},
		{
			name:  "commitFiles error reports failure without pushing empty branch",
			files: map[string]string{},
			eventCfgs: []eventWatcherConfig{
				{
					GitPath: "app",
					Configs: []config.EventWatcherConfig{
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-fail"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "missing.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-fail": {
					{Id: "id-fail", Name: "ev-fail", Data: "2", CreatedAt: now},
				},
			},
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().Push(gomock.Any(), gomock.Any()).Times(0)
			},
			wantErr:          false,
			wantMilestoneSet: false,
			wantStatusesByID: map[string]model.EventStatus{
				"id-fail": model.EventStatus_EVENT_FAILURE,
			},
		},
		{
			name: "mixed failure, no-change, and real update only pushes real branch",
			files: map[string]string{
				"app/a.yaml": "foo: \"1\"\n",
				"app/b.yaml": "bar: \"1\"\n",
			},
			eventCfgs: []eventWatcherConfig{
				{
					GitPath: "app",
					Configs: []config.EventWatcherConfig{
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-fail"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "missing.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-nochange"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "a.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-update"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "b.yaml", YAMLField: "$.bar"},
									},
								},
							},
						},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-fail":     {{Id: "id-fail", Name: "ev-fail", Data: "2", CreatedAt: now - 2}},
				"ev-nochange": {{Id: "id-nochange", Name: "ev-nochange", Data: "1", CreatedAt: now - 1}},
				"ev-update":   {{Id: "id-update", Name: "ev-update", Data: "2", CreatedAt: now}},
			},
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().GetClonedBranch().Return("main")
				tmpRepo.EXPECT().CommitChanges(gomock.Any(), "main", gomock.Any(), false, gomock.Any(), gomock.Any()).Return(nil)
				tmpRepo.EXPECT().Push(gomock.Any(), "main").Return(nil)
			},
			wantErr:          false,
			wantMilestoneSet: true,
			wantMilestone:    now,
			wantStatusesByID: map[string]model.EventStatus{
				"id-fail":     model.EventStatus_EVENT_FAILURE,
				"id-nochange": model.EventStatus_EVENT_SUCCESS,
				"id-update":   model.EventStatus_EVENT_SUCCESS,
			},
			wantDescByID: map[string]string{
				"id-nochange": "Nothing to commit",
			},
		},
		{
			name: "branch not fresh keeps execution milestone unset for retry",
			files: map[string]string{
				"app/a.yaml": "foo: \"1\"\n",
				"app/b.yaml": "bar: \"1\"\n",
			},
			eventCfgs: []eventWatcherConfig{
				{
					GitPath: "app",
					Configs: []config.EventWatcherConfig{
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-nochange"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "a.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-update"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "b.yaml", YAMLField: "$.bar"},
									},
								},
							},
						},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-nochange": {{Id: "id-nochange", Name: "ev-nochange", Data: "1", CreatedAt: now}},
				"ev-update":   {{Id: "id-update", Name: "ev-update", Data: "2", CreatedAt: now - 1}},
			},
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().GetClonedBranch().Return("main")
				tmpRepo.EXPECT().CommitChanges(gomock.Any(), "main", gomock.Any(), false, gomock.Any(), gomock.Any()).Return(nil)
				tmpRepo.EXPECT().Push(gomock.Any(), "main").Return(git.ErrBranchNotFresh).AnyTimes()
			},
			wantErr:          false,
			wantMilestoneSet: false,
			wantStatusesByID: map[string]model.EventStatus{
				"id-nochange": model.EventStatus_EVENT_SUCCESS,
			},
		},
		{
			name: "dependent no-change follows failing branch push while independent no-change succeeds",
			files: map[string]string{
				"app/a.yaml": "foo: \"1\"\n",
				"app/c.yaml": "baz: \"1\"\n",
			},
			eventCfgs: []eventWatcherConfig{
				{
					GitPath: "app",
					Configs: []config.EventWatcherConfig{
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-update"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "a.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-dep-nochange"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "a.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-indep-nochange"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "c.yaml", YAMLField: "$.baz"},
									},
								},
							},
						},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-update":         {{Id: "id-update", Name: "ev-update", Data: "2", CreatedAt: now - 2}},
				"ev-dep-nochange":   {{Id: "id-dep", Name: "ev-dep-nochange", Data: "2", CreatedAt: now - 1}},
				"ev-indep-nochange": {{Id: "id-indep", Name: "ev-indep-nochange", Data: "1", CreatedAt: now}},
			},
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().GetClonedBranch().Return("main")
				tmpRepo.EXPECT().CommitChanges(gomock.Any(), "main", gomock.Any(), false, gomock.Any(), gomock.Any()).Return(nil)
				tmpRepo.EXPECT().Push(gomock.Any(), "main").Return(errors.New("push rejected")).AnyTimes()
			},
			wantErr:          true,
			wantMilestoneSet: true,
			wantMilestone:    now,
			wantStatusesByID: map[string]model.EventStatus{
				"id-update": model.EventStatus_EVENT_FAILURE,
				"id-dep":    model.EventStatus_EVENT_FAILURE,
				"id-indep":  model.EventStatus_EVENT_SUCCESS,
			},
			wantDescByID: map[string]string{
				"id-indep": "Nothing to commit",
			},
		},
		{
			name: "dependent no-change is not reported when branch is not fresh",
			files: map[string]string{
				"app/a.yaml": "foo: \"1\"\n",
			},
			eventCfgs: []eventWatcherConfig{
				{
					GitPath: "app",
					Configs: []config.EventWatcherConfig{
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-update"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "a.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-dep-nochange"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "a.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-update":       {{Id: "id-update", Name: "ev-update", Data: "2", CreatedAt: now - 1}},
				"ev-dep-nochange": {{Id: "id-dep", Name: "ev-dep-nochange", Data: "2", CreatedAt: now}},
			},
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().GetClonedBranch().Return("main")
				tmpRepo.EXPECT().CommitChanges(gomock.Any(), "main", gomock.Any(), false, gomock.Any(), gomock.Any()).Return(nil)
				tmpRepo.EXPECT().Push(gomock.Any(), "main").Return(git.ErrBranchNotFresh).AnyTimes()
			},
			wantErr:          false,
			wantMilestoneSet: false,
			wantStatusesByID: map[string]model.EventStatus{},
		},
		{
			name: "ReportEventStatuses error propagates before advancing milestone",
			files: map[string]string{
				"app/a.yaml": "foo: \"1\"\n",
			},
			eventCfgs: []eventWatcherConfig{
				{
					GitPath: "app",
					Configs: []config.EventWatcherConfig{
						{
							Matcher: config.EventWatcherMatcher{Name: "ev-nochange"},
							Handler: config.EventWatcherHandler{
								Type: config.EventWatcherHandlerTypeGitUpdate,
								Config: config.EventWatcherHandlerConfig{
									Replacements: []config.EventWatcherReplacement{
										{File: "a.yaml", YAMLField: "$.foo"},
									},
								},
							},
						},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-nochange": {{Id: "id-1", Name: "ev-nochange", Data: "1", CreatedAt: now}},
			},
			reportErr: errors.New("api unavailable"),
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().Push(gomock.Any(), gomock.Any()).Times(0)
			},
			wantErr:          true,
			wantMilestoneSet: false,
			wantStatusesByID: map[string]model.EventStatus{},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			repoDir := t.TempDir()
			for relPath, content := range tc.files {
				fullPath := filepath.Join(repoDir, relPath)
				require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
				require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
			}

			srcRepo := gittest.NewMockRepo(ctrl)
			tmpRepo := gittest.NewMockRepo(ctrl)
			srcRepo.EXPECT().CopyToModify(gomock.Any()).Return(tmpRepo, nil)
			tmpRepo.EXPECT().GetPath().Return(repoDir).AnyTimes()
			tmpRepo.EXPECT().Clean().Return(nil)
			tc.setupMockRepo(tmpRepo)

			apiCli := &fakeAPIClient{reportErr: tc.reportErr}
			w := &watcher{
				eventLister: &fakeEventLister{eventsByName: tc.eventsByName},
				apiClient:   apiCli,
				logger:      zap.NewNop(),
				workingDir:  t.TempDir(),
			}

			err := w.execute(context.Background(), srcRepo, "repo-1", tc.eventCfgs)
			assert.Equal(t, tc.wantErr, err != nil)

			gotStatuses := make(map[string]model.EventStatus, len(apiCli.reportedEvents))
			gotDescs := make(map[string]string, len(apiCli.reportedEvents))
			for _, ev := range apiCli.reportedEvents {
				gotStatuses[ev.Id] = ev.Status
				gotDescs[ev.Id] = ev.StatusDescription
			}
			assert.Equal(t, tc.wantStatusesByID, gotStatuses)
			for id, wantDesc := range tc.wantDescByID {
				assert.Equal(t, wantDesc, gotDescs[id])
			}

			milestone, ok := w.executionMilestoneMap.Load("repo-1")
			assert.Equal(t, tc.wantMilestoneSet, ok)
			if tc.wantMilestoneSet {
				assert.Equal(t, tc.wantMilestone, milestone)
			}
		})
	}
}

func TestWatcherUpdateValues(t *testing.T) {
	t.Parallel()

	now := time.Now().Unix()

	testcases := []struct {
		name             string
		files            map[string]string
		eventCfgs        []config.EventWatcherEvent
		eventsByName     map[string][]*model.Event
		reportErr        error
		setupMockRepo    func(tmpRepo *gittest.MockRepo)
		wantErr          bool
		wantMilestoneSet bool
		wantMilestone    int64
		wantStatusesByID map[string]model.EventStatus
		wantDescByID     map[string]string
	}{
		{
			name: "no changes skips push and reports success",
			files: map[string]string{
				"a.yaml": "foo: \"1\"\n",
			},
			eventCfgs: []config.EventWatcherEvent{
				{
					Name: "ev-nochange",
					Replacements: []config.EventWatcherReplacement{
						{File: "a.yaml", YAMLField: "$.foo"},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-nochange": {{Id: "id-1", Name: "ev-nochange", Data: "1", CreatedAt: now}},
			},
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().CommitChanges(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
				tmpRepo.EXPECT().Push(gomock.Any(), gomock.Any()).Times(0)
			},
			wantMilestoneSet: true,
			wantMilestone:    now,
			wantStatusesByID: map[string]model.EventStatus{
				"id-1": model.EventStatus_EVENT_SUCCESS,
			},
			wantDescByID: map[string]string{
				"id-1": "Nothing to commit",
			},
		},
		{
			name:  "commitFiles error reports failure without push",
			files: map[string]string{},
			eventCfgs: []config.EventWatcherEvent{
				{
					Name: "ev-fail",
					Replacements: []config.EventWatcherReplacement{
						{File: "missing.yaml", YAMLField: "$.foo"},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-fail": {{Id: "id-fail", Name: "ev-fail", Data: "2", CreatedAt: now}},
			},
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().CommitChanges(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
				tmpRepo.EXPECT().Push(gomock.Any(), gomock.Any()).Times(0)
			},
			wantMilestoneSet: false,
			wantStatusesByID: map[string]model.EventStatus{
				"id-fail": model.EventStatus_EVENT_FAILURE,
			},
		},
		{
			name: "dependent no-change follows push failure",
			files: map[string]string{
				"a.yaml": "foo: \"1\"\n",
			},
			eventCfgs: []config.EventWatcherEvent{
				{
					Name: "ev-update",
					Replacements: []config.EventWatcherReplacement{
						{File: "a.yaml", YAMLField: "$.foo"},
					},
				},
				{
					Name: "ev-dep-nochange",
					Replacements: []config.EventWatcherReplacement{
						{File: "a.yaml", YAMLField: "$.foo"},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-update":       {{Id: "id-update", Name: "ev-update", Data: "2", CreatedAt: now - 1}},
				"ev-dep-nochange": {{Id: "id-dep", Name: "ev-dep-nochange", Data: "2", CreatedAt: now}},
			},
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().GetClonedBranch().Return("main").AnyTimes()
				tmpRepo.EXPECT().CommitChanges(gomock.Any(), "main", gomock.Any(), false, gomock.Any(), gomock.Any()).Return(nil)
				tmpRepo.EXPECT().Push(gomock.Any(), "main").Return(errors.New("push rejected")).AnyTimes()
			},
			wantErr:          true,
			wantMilestoneSet: true,
			wantMilestone:    now,
			wantStatusesByID: map[string]model.EventStatus{
				"id-update": model.EventStatus_EVENT_FAILURE,
				"id-dep":    model.EventStatus_EVENT_FAILURE,
			},
		},
		{
			name: "ReportEventStatuses error propagates before advancing milestone",
			files: map[string]string{
				"a.yaml": "foo: \"1\"\n",
			},
			eventCfgs: []config.EventWatcherEvent{
				{
					Name: "ev-nochange",
					Replacements: []config.EventWatcherReplacement{
						{File: "a.yaml", YAMLField: "$.foo"},
					},
				},
			},
			eventsByName: map[string][]*model.Event{
				"ev-nochange": {{Id: "id-1", Name: "ev-nochange", Data: "1", CreatedAt: now}},
			},
			reportErr: errors.New("api unavailable"),
			setupMockRepo: func(tmpRepo *gittest.MockRepo) {
				tmpRepo.EXPECT().CommitChanges(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
				tmpRepo.EXPECT().Push(gomock.Any(), gomock.Any()).Times(0)
			},
			wantErr:          true,
			wantMilestoneSet: false,
			wantStatusesByID: map[string]model.EventStatus{},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			repoDir := t.TempDir()
			for relPath, content := range tc.files {
				fullPath := filepath.Join(repoDir, relPath)
				require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
			}

			srcRepo := gittest.NewMockRepo(ctrl)
			tmpRepo := gittest.NewMockRepo(ctrl)
			srcRepo.EXPECT().CopyToModify(gomock.Any()).Return(tmpRepo, nil)
			tmpRepo.EXPECT().GetPath().Return(repoDir).AnyTimes()
			tmpRepo.EXPECT().Clean().Return(nil)
			tc.setupMockRepo(tmpRepo)

			apiCli := &fakeAPIClient{reportErr: tc.reportErr}
			w := &watcher{
				eventLister: &fakeEventLister{eventsByName: tc.eventsByName},
				apiClient:   apiCli,
				logger:      zap.NewNop(),
				workingDir:  t.TempDir(),
			}

			err := w.updateValues(context.Background(), srcRepo, "repo-1", tc.eventCfgs, "")
			assert.Equal(t, tc.wantErr, err != nil)

			gotStatuses := make(map[string]model.EventStatus, len(apiCli.reportedEvents))
			gotDescs := make(map[string]string, len(apiCli.reportedEvents))
			for _, ev := range apiCli.reportedEvents {
				gotStatuses[ev.Id] = ev.Status
				gotDescs[ev.Id] = ev.StatusDescription
			}
			assert.Equal(t, tc.wantStatusesByID, gotStatuses)
			for id, wantDesc := range tc.wantDescByID {
				assert.Equal(t, wantDesc, gotDescs[id])
			}

			milestone, ok := w.milestoneMap.Load("repo-1")
			assert.Equal(t, tc.wantMilestoneSet, ok)
			if tc.wantMilestoneSet {
				assert.Equal(t, tc.wantMilestone, milestone)
			}
		})
	}
}
