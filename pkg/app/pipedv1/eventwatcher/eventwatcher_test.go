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
	"os/exec"
	"path/filepath"
	"strings"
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

func TestCommitFilesDoesNotTruncateUnsupportedReplacementFiles(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		replacement config.EventWatcherReplacement
		wantError   string
	}{
		{
			name: "JSON field",
			replacement: config.EventWatcherReplacement{
				File:      "version.json",
				JSONField: "$.image",
			},
			wantError: "replacement has an unsupported jsonField",
		},
		{
			name: "HCL field",
			replacement: config.EventWatcherReplacement{
				File:     "version.hcl",
				HCLField: "image",
			},
			wantError: "replacement has an unsupported HCLField",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, tc.replacement.File)
			original := []byte("must not be truncated\n")
			assert.NoError(t, os.WriteFile(path, original, 0o600))

			ctrl := gomock.NewController(t)
			repo := gittest.NewMockRepo(ctrl)
			w := &watcher{}
			_, err := w.commitFiles(
				context.Background(),
				&model.Event{Data: "new-value"},
				"image-update",
				"",
				"",
				[]config.EventWatcherReplacement{tc.replacement},
				repo,
				repo,
				false,
			)
			assert.EqualError(t, err, tc.wantError)

			actual, readErr := os.ReadFile(path)
			assert.NoError(t, readErr)
			assert.Equal(t, original, actual)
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
	events []*model.Event
}

func (f *fakeEventLister) ListNotHandled(name string, labels map[string]string, minCreatedAt int64, limit int) []*model.Event {
	var out []*model.Event
	for _, e := range f.events {
		if e.Name == name && e.CreatedAt >= minCreatedAt {
			out = append(out, e)
		}
	}
	return out
}

type fakeAPIClient struct {
	latest    map[string]*model.Event
	reported  []*pipedservice.ReportEventStatusesRequest_Event
	reportErr error
}

func (f *fakeAPIClient) GetLatestEvent(_ context.Context, req *pipedservice.GetLatestEventRequest, _ ...grpc.CallOption) (*pipedservice.GetLatestEventResponse, error) {
	return &pipedservice.GetLatestEventResponse{Event: f.latest[req.Name]}, nil
}

func (f *fakeAPIClient) ReportEventStatuses(_ context.Context, req *pipedservice.ReportEventStatusesRequest, _ ...grpc.CallOption) (*pipedservice.ReportEventStatusesResponse, error) {
	if f.reportErr != nil {
		return nil, f.reportErr
	}
	f.reported = append(f.reported, req.Events...)
	return &pipedservice.ReportEventStatusesResponse{}, nil
}

func (f *fakeAPIClient) ListApplications(context.Context, *pipedservice.ListApplicationsRequest, ...grpc.CallOption) (*pipedservice.ListApplicationsResponse, error) {
	return &pipedservice.ListApplicationsResponse{}, nil
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v failed: %s", args, string(out))
	return strings.TrimSpace(string(out))
}

func newTestGitRepo(t *testing.T, files map[string]string) (git.Repo, string, string) {
	t.Helper()
	ctx := context.Background()
	remoteDir := filepath.Join(t.TempDir(), "remote.git")
	seedDir := filepath.Join(t.TempDir(), "seed")

	runGit(t, "", "init", "--bare", "--initial-branch=main", remoteDir)
	runGit(t, "", "init", "--initial-branch=main", seedDir)
	runGit(t, seedDir, "config", "user.name", "Test User")
	runGit(t, seedDir, "config", "user.email", "test@example.com")

	for relPath, content := range files {
		fullPath := filepath.Join(seedDir, relPath)
		require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
		require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o600))
	}
	runGit(t, seedDir, "add", ".")
	runGit(t, seedDir, "commit", "-m", "initial commit")
	runGit(t, seedDir, "remote", "add", "origin", remoteDir)
	runGit(t, seedDir, "push", "origin", "main")
	initialCommit := runGit(t, remoteDir, "rev-parse", "main")

	client, err := git.NewClient(
		git.WithUserName("Test User"),
		git.WithEmail("test@example.com"),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Clean() })

	repo, err := client.Clone(ctx, "repo-1", remoteDir, "main", filepath.Join(t.TempDir(), "clone"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Clean() })

	return repo, remoteDir, initialCommit
}

func TestExecuteSkipsPushWhenFilesAlreadyUpToDate(t *testing.T) {
	t.Parallel()

	repo, remoteDir, initialCommit := newTestGitRepo(t, map[string]string{
		"app/values.yaml": "foo: 1\n",
	})
	now := time.Now().Unix()
	event := &model.Event{
		Id:        "evt-1",
		Name:      "update-foo",
		Data:      "1",
		CreatedAt: now,
	}
	api := &fakeAPIClient{latest: map[string]*model.Event{"update-foo": event}}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{event}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.execute(context.Background(), repo, "repo-1", []eventWatcherConfig{
		{
			GitPath: "app",
			Configs: []config.EventWatcherConfig{
				{
					Matcher: config.EventWatcherMatcher{Name: "update-foo"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{
									File:      "values.yaml",
									YAMLField: "$.foo",
								},
							},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)

	require.Len(t, api.reported, 1)
	assert.Equal(t, "evt-1", api.reported[0].Id)
	assert.Equal(t, model.EventStatus_EVENT_SUCCESS, api.reported[0].Status)
	assert.Equal(t, "Nothing to commit", api.reported[0].StatusDescription)

	milestone, ok := w.executionMilestoneMap.Load("repo-1")
	require.True(t, ok)
	assert.Equal(t, now, milestone)
	assert.Equal(t, initialCommit, runGit(t, remoteDir, "rev-parse", "main"))
}

func TestExecuteMixedNoChangeAndUpdateEvents(t *testing.T) {
	t.Parallel()

	repo, remoteDir, initialCommit := newTestGitRepo(t, map[string]string{
		"app/values.yaml": "foo: 1\nbar: 1\n",
	})
	now := time.Now().Unix()
	noChangeEvent := &model.Event{
		Id:        "evt-no-change",
		Name:      "update-foo",
		Data:      "1",
		CreatedAt: now - 2,
	}
	updateEvent := &model.Event{
		Id:        "evt-update",
		Name:      "update-bar",
		Data:      "2",
		CreatedAt: now - 1,
	}
	api := &fakeAPIClient{
		latest: map[string]*model.Event{
			"update-foo": noChangeEvent,
			"update-bar": updateEvent,
		},
	}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{noChangeEvent, updateEvent}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.execute(context.Background(), repo, "repo-1", []eventWatcherConfig{
		{
			GitPath: "app",
			Configs: []config.EventWatcherConfig{
				{
					Matcher: config.EventWatcherMatcher{Name: "update-foo"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{
									File:      "values.yaml",
									YAMLField: "$.foo",
								},
							},
						},
					},
				},
				{
					Matcher: config.EventWatcherMatcher{Name: "update-bar"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{
									File:      "values.yaml",
									YAMLField: "$.bar",
								},
							},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)

	require.Len(t, api.reported, 2)
	byID := make(map[string]*pipedservice.ReportEventStatusesRequest_Event, 2)
	for _, ev := range api.reported {
		byID[ev.Id] = ev
	}
	assert.Equal(t, model.EventStatus_EVENT_SUCCESS, byID["evt-no-change"].Status)
	assert.Equal(t, "Nothing to commit", byID["evt-no-change"].StatusDescription)
	assert.Equal(t, model.EventStatus_EVENT_SUCCESS, byID["evt-update"].Status)
	assert.Equal(t, `Successfully updated 1 files in the "repo-1" repository`, byID["evt-update"].StatusDescription)

	milestone, ok := w.executionMilestoneMap.Load("repo-1")
	require.True(t, ok)
	assert.Equal(t, now-1, milestone)
	assert.NotEqual(t, initialCommit, runGit(t, remoteDir, "rev-parse", "main"))
	assert.Equal(t, "foo: 1\nbar: 2", runGit(t, remoteDir, "show", "main:app/values.yaml"))
}

func TestUpdateValuesSkipsPushWhenFilesAlreadyUpToDate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "values.yaml"), []byte("foo: 1\n"), 0o600))

	ctrl := gomock.NewController(t)
	tmpRepo := gittest.NewMockRepo(ctrl)
	tmpRepo.EXPECT().GetPath().Return(dir)
	tmpRepo.EXPECT().Clean().Return(nil)
	tmpRepo.EXPECT().Push(gomock.Any(), gomock.Any()).Times(0)

	repo := gittest.NewMockRepo(ctrl)
	repo.EXPECT().CopyToModify(gomock.Any()).Return(tmpRepo, nil)
	repo.EXPECT().GetPath().Return(dir)

	now := time.Now().Unix()
	event := &model.Event{
		Id:        "evt-1",
		Name:      "update-foo",
		Data:      "1",
		CreatedAt: now,
	}
	api := &fakeAPIClient{latest: map[string]*model.Event{"update-foo": event}}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{event}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.updateValues(context.Background(), repo, "repo-1", []config.EventWatcherEvent{
		{
			Name: "update-foo",
			Replacements: []config.EventWatcherReplacement{
				{
					File:      "values.yaml",
					YAMLField: "$.foo",
				},
			},
		},
	}, "")
	require.NoError(t, err)

	require.Len(t, api.reported, 1)
	assert.Equal(t, "evt-1", api.reported[0].Id)
	assert.Equal(t, model.EventStatus_EVENT_SUCCESS, api.reported[0].Status)
	assert.Equal(t, "Nothing to commit", api.reported[0].StatusDescription)

	milestone, ok := w.milestoneMap.Load("repo-1")
	require.True(t, ok)
	assert.Equal(t, now, milestone)
}

type pushFailRepo struct {
	git.Repo
	pushErr error
}

func (r *pushFailRepo) Push(context.Context, string) error {
	return r.pushErr
}

type copyWithPushFailRepo struct {
	git.Repo
	pushErr error
}

func (r *copyWithPushFailRepo) CopyToModify(dest string) (git.Repo, error) {
	copied, err := r.Repo.CopyToModify(dest)
	if err != nil {
		return nil, err
	}
	return &pushFailRepo{Repo: copied, pushErr: r.pushErr}, nil
}

func TestExecutePRHandlerDoesNotHideNonPRHandlerUpdate(t *testing.T) {
	t.Parallel()

	repo, remoteDir, _ := newTestGitRepo(t, map[string]string{
		"app/values.yaml": "foo: 1\n",
	})
	now := time.Now().Unix()
	prEvent := &model.Event{
		Id:        "evt-pr",
		Name:      "update-foo-pr",
		Data:      "2",
		CreatedAt: now - 2,
	}
	mainEvent := &model.Event{
		Id:        "evt-main",
		Name:      "update-foo-main",
		Data:      "2",
		CreatedAt: now - 1,
	}
	api := &fakeAPIClient{
		latest: map[string]*model.Event{
			"update-foo-pr":   prEvent,
			"update-foo-main": mainEvent,
		},
	}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{prEvent, mainEvent}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.execute(context.Background(), repo, "repo-1", []eventWatcherConfig{
		{
			GitPath: "app",
			Configs: []config.EventWatcherConfig{
				{
					Matcher: config.EventWatcherMatcher{Name: "update-foo-pr"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							MakePullRequest: true,
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.foo"},
							},
						},
					},
				},
				{
					Matcher: config.EventWatcherMatcher{Name: "update-foo-main"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.foo"},
							},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)

	byID := make(map[string]*pipedservice.ReportEventStatusesRequest_Event, len(api.reported))
	for _, ev := range api.reported {
		byID[ev.Id] = ev
	}
	require.Contains(t, byID, "evt-pr")
	require.Contains(t, byID, "evt-main")
	assert.Equal(t, model.EventStatus_EVENT_SUCCESS, byID["evt-pr"].Status)
	assert.Equal(t, `Successfully updated 1 files in the "repo-1" repository`, byID["evt-pr"].StatusDescription)
	assert.Equal(t, model.EventStatus_EVENT_SUCCESS, byID["evt-main"].Status)
	assert.Equal(t, `Successfully updated 1 files in the "repo-1" repository`, byID["evt-main"].StatusDescription)

	assert.Equal(t, "foo: 2", runGit(t, remoteDir, "show", "main:app/values.yaml"))
	branches := runGit(t, remoteDir, "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	branchList := strings.Split(branches, "\n")
	require.Len(t, branchList, 2)
}

func TestExecuteNonPRHandlerDoesNotHidePRHandlerUpdate(t *testing.T) {
	t.Parallel()

	repo, remoteDir, _ := newTestGitRepo(t, map[string]string{
		"app/values.yaml": "foo: 1\n",
	})
	now := time.Now().Unix()
	mainEvent := &model.Event{
		Id:        "evt-main",
		Name:      "update-foo-main",
		Data:      "2",
		CreatedAt: now - 2,
	}
	prEvent := &model.Event{
		Id:        "evt-pr",
		Name:      "update-foo-pr",
		Data:      "2",
		CreatedAt: now - 1,
	}
	api := &fakeAPIClient{
		latest: map[string]*model.Event{
			"update-foo-main": mainEvent,
			"update-foo-pr":   prEvent,
		},
	}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{mainEvent, prEvent}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.execute(context.Background(), repo, "repo-1", []eventWatcherConfig{
		{
			GitPath: "app",
			Configs: []config.EventWatcherConfig{
				{
					Matcher: config.EventWatcherMatcher{Name: "update-foo-main"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.foo"},
							},
						},
					},
				},
				{
					Matcher: config.EventWatcherMatcher{Name: "update-foo-pr"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							MakePullRequest: true,
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.foo"},
							},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)

	byID := make(map[string]*pipedservice.ReportEventStatusesRequest_Event, len(api.reported))
	for _, ev := range api.reported {
		byID[ev.Id] = ev
	}
	require.Contains(t, byID, "evt-main")
	require.Contains(t, byID, "evt-pr")
	assert.Equal(t, model.EventStatus_EVENT_SUCCESS, byID["evt-main"].Status)
	assert.Equal(t, `Successfully updated 1 files in the "repo-1" repository`, byID["evt-main"].StatusDescription)
	assert.Equal(t, model.EventStatus_EVENT_SUCCESS, byID["evt-pr"].Status)
	assert.Equal(t, `Successfully updated 1 files in the "repo-1" repository`, byID["evt-pr"].StatusDescription)

	assert.Equal(t, "foo: 2", runGit(t, remoteDir, "show", "main:app/values.yaml"))
	branches := runGit(t, remoteDir, "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	require.Len(t, strings.Split(branches, "\n"), 2)
}

func TestExecuteDependentNoChangeEventTiedToPushOutcome(t *testing.T) {
	t.Parallel()

	baseRepo, _, _ := newTestGitRepo(t, map[string]string{
		"app/values.yaml": "foo: 1\n",
	})
	repo := &copyWithPushFailRepo{Repo: baseRepo, pushErr: errors.New("push rejected")}
	now := time.Now().Unix()
	eventA := &model.Event{
		Id:        "evt-a",
		Name:      "update-foo-a",
		Data:      "2",
		CreatedAt: now - 2,
	}
	eventB := &model.Event{
		Id:        "evt-b",
		Name:      "update-foo-b",
		Data:      "2",
		CreatedAt: now - 1,
	}
	api := &fakeAPIClient{
		latest: map[string]*model.Event{
			"update-foo-a": eventA,
			"update-foo-b": eventB,
		},
	}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{eventA, eventB}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.execute(context.Background(), repo, "repo-1", []eventWatcherConfig{
		{
			GitPath: "app",
			Configs: []config.EventWatcherConfig{
				{
					Matcher: config.EventWatcherMatcher{Name: "update-foo-a"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.foo"},
							},
						},
					},
				},
				{
					Matcher: config.EventWatcherMatcher{Name: "update-foo-b"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.foo"},
							},
						},
					},
				},
			},
		},
	})
	require.Error(t, err)

	byID := make(map[string]*pipedservice.ReportEventStatusesRequest_Event, len(api.reported))
	for _, ev := range api.reported {
		byID[ev.Id] = ev
	}
	require.Len(t, byID, 2)
	assert.Equal(t, model.EventStatus_EVENT_FAILURE, byID["evt-a"].Status)
	assert.Equal(t, model.EventStatus_EVENT_FAILURE, byID["evt-b"].Status)
}

func TestUpdateValuesDependentNoChangeEventTiedToPushOutcome(t *testing.T) {
	t.Parallel()

	baseRepo, _, _ := newTestGitRepo(t, map[string]string{
		"values.yaml": "foo: 1\n",
	})
	repo := &copyWithPushFailRepo{Repo: baseRepo, pushErr: errors.New("push rejected")}
	now := time.Now().Unix()
	eventA := &model.Event{
		Id:        "evt-a",
		Name:      "update-foo-a",
		Data:      "2",
		CreatedAt: now - 2,
	}
	eventB := &model.Event{
		Id:        "evt-b",
		Name:      "update-foo-b",
		Data:      "2",
		CreatedAt: now - 1,
	}
	api := &fakeAPIClient{
		latest: map[string]*model.Event{
			"update-foo-a": eventA,
			"update-foo-b": eventB,
		},
	}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{eventA, eventB}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.updateValues(context.Background(), repo, "repo-1", []config.EventWatcherEvent{
		{
			Name: "update-foo-a",
			Replacements: []config.EventWatcherReplacement{
				{File: "values.yaml", YAMLField: "$.foo"},
			},
		},
		{
			Name: "update-foo-b",
			Replacements: []config.EventWatcherReplacement{
				{File: "values.yaml", YAMLField: "$.foo"},
			},
		},
	}, "")
	require.Error(t, err)

	byID := make(map[string]*pipedservice.ReportEventStatusesRequest_Event, len(api.reported))
	for _, ev := range api.reported {
		byID[ev.Id] = ev
	}
	require.Len(t, byID, 2)
	assert.Equal(t, model.EventStatus_EVENT_FAILURE, byID["evt-a"].Status)
	assert.Equal(t, model.EventStatus_EVENT_FAILURE, byID["evt-b"].Status)
}

func TestExecuteMixedConfigsSameEventIDDefersReportOnBranchNotFresh(t *testing.T) {
	t.Parallel()

	baseRepo, _, _ := newTestGitRepo(t, map[string]string{
		"app/values.yaml": "foo: 2\nbar: 1\n",
	})
	repo := &copyWithPushFailRepo{Repo: baseRepo, pushErr: git.ErrBranchNotFresh}
	now := time.Now().Unix()
	sharedEvent := &model.Event{
		Id:        "evt-shared",
		Name:      "update-shared",
		Data:      "2",
		CreatedAt: now,
	}
	api := &fakeAPIClient{
		latest: map[string]*model.Event{"update-shared": sharedEvent},
	}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{sharedEvent}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.execute(context.Background(), repo, "repo-1", []eventWatcherConfig{
		{
			GitPath: "app",
			Configs: []config.EventWatcherConfig{
				{
					Matcher: config.EventWatcherMatcher{Name: "update-shared"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.foo"},
							},
						},
					},
				},
				{
					Matcher: config.EventWatcherMatcher{Name: "update-shared"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.bar"},
							},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)
	assert.Empty(t, api.reported)
	_, ok := w.executionMilestoneMap.Load("repo-1")
	assert.False(t, ok)
}

func TestUpdateValuesMixedConfigsSameEventIDDefersReportOnBranchNotFresh(t *testing.T) {
	t.Parallel()

	baseRepo, _, _ := newTestGitRepo(t, map[string]string{
		"values.yaml": "foo: 2\nbar: 1\n",
	})
	repo := &copyWithPushFailRepo{Repo: baseRepo, pushErr: git.ErrBranchNotFresh}
	now := time.Now().Unix()
	sharedEvent := &model.Event{
		Id:        "evt-shared",
		Name:      "update-shared",
		Data:      "2",
		CreatedAt: now,
	}
	api := &fakeAPIClient{
		latest: map[string]*model.Event{"update-shared": sharedEvent},
	}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{sharedEvent}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.updateValues(context.Background(), repo, "repo-1", []config.EventWatcherEvent{
		{
			Name: "update-shared",
			Replacements: []config.EventWatcherReplacement{
				{File: "values.yaml", YAMLField: "$.foo"},
			},
		},
		{
			Name: "update-shared",
			Replacements: []config.EventWatcherReplacement{
				{File: "values.yaml", YAMLField: "$.bar"},
			},
		},
	}, "")
	require.NoError(t, err)
	assert.Empty(t, api.reported)
	_, ok := w.milestoneMap.Load("repo-1")
	assert.False(t, ok)
}

func TestExecuteReturnsReportErrorBeforePushing(t *testing.T) {
	t.Parallel()

	repo, remoteDir, initialCommit := newTestGitRepo(t, map[string]string{
		"app/values.yaml": "foo: 1\nbar: 1\n",
	})
	now := time.Now().Unix()
	noChangeEvent := &model.Event{
		Id:        "evt-no-change",
		Name:      "update-foo",
		Data:      "1",
		CreatedAt: now - 2,
	}
	updateEvent := &model.Event{
		Id:        "evt-update",
		Name:      "update-bar",
		Data:      "2",
		CreatedAt: now - 1,
	}
	api := &fakeAPIClient{
		latest: map[string]*model.Event{
			"update-foo": noChangeEvent,
			"update-bar": updateEvent,
		},
		reportErr: errors.New("report failed"),
	}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{noChangeEvent, updateEvent}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.execute(context.Background(), repo, "repo-1", []eventWatcherConfig{
		{
			GitPath: "app",
			Configs: []config.EventWatcherConfig{
				{
					Matcher: config.EventWatcherMatcher{Name: "update-foo"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.foo"},
							},
						},
					},
				},
				{
					Matcher: config.EventWatcherMatcher{Name: "update-bar"},
					Handler: config.EventWatcherHandler{
						Type: config.EventWatcherHandlerTypeGitUpdate,
						Config: config.EventWatcherHandlerConfig{
							Replacements: []config.EventWatcherReplacement{
								{File: "values.yaml", YAMLField: "$.bar"},
							},
						},
					},
				},
			},
		},
	})
	require.ErrorContains(t, err, "report failed")
	assert.Equal(t, initialCommit, runGit(t, remoteDir, "rev-parse", "main"))
	_, ok := w.executionMilestoneMap.Load("repo-1")
	assert.False(t, ok)
}

func TestUpdateValuesReturnsReportErrorBeforePushing(t *testing.T) {
	t.Parallel()

	repo, remoteDir, initialCommit := newTestGitRepo(t, map[string]string{
		"values.yaml": "foo: 1\nbar: 1\n",
	})
	now := time.Now().Unix()
	noChangeEvent := &model.Event{
		Id:        "evt-no-change",
		Name:      "update-foo",
		Data:      "1",
		CreatedAt: now - 2,
	}
	updateEvent := &model.Event{
		Id:        "evt-update",
		Name:      "update-bar",
		Data:      "2",
		CreatedAt: now - 1,
	}
	api := &fakeAPIClient{
		latest: map[string]*model.Event{
			"update-foo": noChangeEvent,
			"update-bar": updateEvent,
		},
		reportErr: errors.New("report failed"),
	}
	w := &watcher{
		eventLister: &fakeEventLister{events: []*model.Event{noChangeEvent, updateEvent}},
		apiClient:   api,
		logger:      zap.NewNop(),
		workingDir:  t.TempDir(),
	}

	err := w.updateValues(context.Background(), repo, "repo-1", []config.EventWatcherEvent{
		{
			Name: "update-foo",
			Replacements: []config.EventWatcherReplacement{
				{File: "values.yaml", YAMLField: "$.foo"},
			},
		},
		{
			Name: "update-bar",
			Replacements: []config.EventWatcherReplacement{
				{File: "values.yaml", YAMLField: "$.bar"},
			},
		},
	}, "")
	require.ErrorContains(t, err, "report failed")
	assert.Equal(t, initialCommit, runGit(t, remoteDir, "rev-parse", "main"))
	_, ok := w.milestoneMap.Load("repo-1")
	assert.False(t, ok)
}
