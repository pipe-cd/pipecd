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
	"os"
	"os/exec"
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

type stubEventLister struct {
	events map[string]*model.Event
}

func (l *stubEventLister) ListNotHandled(name string, _ map[string]string, _ int64, _ int) []*model.Event {
	return []*model.Event{l.events[name]}
}

type stubAPIClient struct {
	apiClient
	events   map[string]*model.Event
	statuses map[string]model.EventStatus
}

func (c *stubAPIClient) GetLatestEvent(_ context.Context, req *pipedservice.GetLatestEventRequest, _ ...grpc.CallOption) (*pipedservice.GetLatestEventResponse, error) {
	return &pipedservice.GetLatestEventResponse{Event: c.events[req.Name]}, nil
}

func (c *stubAPIClient) ReportEventStatuses(_ context.Context, req *pipedservice.ReportEventStatusesRequest, _ ...grpc.CallOption) (*pipedservice.ReportEventStatusesResponse, error) {
	for _, e := range req.Events {
		c.statuses[e.Id] = e.Status
	}
	return &pipedservice.ReportEventStatusesResponse{}, nil
}

func TestExecute_FailedEventIsNotCommittedWithNextEvent(t *testing.T) {
	t.Parallel()

	const (
		initialValues = "image: v1\nsidecar: v1\n"
		newImage      = "image: v2\nsidecar: v1\n"
		newSidecar    = "image: v1\nsidecar: v2\n"
	)

	eventConfig := func(app, event string, replacements ...config.EventWatcherReplacement) eventWatcherConfig {
		return eventWatcherConfig{
			GitPath: app,
			Configs: []config.EventWatcherConfig{{
				Matcher: config.EventWatcherMatcher{Name: event},
				Handler: config.EventWatcherHandler{
					Type:   config.EventWatcherHandlerTypeGitUpdate,
					Config: config.EventWatcherHandlerConfig{Replacements: replacements},
				},
			}},
		}
	}

	testcases := []struct {
		name string
		// The first event always fails and the second one always succeeds.
		configs   []eventWatcherConfig
		wantFiles map[string]string
	}{
		{
			name: "the second field does not exist",
			configs: []eventWatcherConfig{
				eventConfig("web", "failed",
					config.EventWatcherReplacement{File: "values.yaml", YAMLField: "$.image"},
					config.EventWatcherReplacement{File: "values.yaml", YAMLField: "$.missing"},
				),
				eventConfig("api", "succeeded",
					config.EventWatcherReplacement{File: "values.yaml", YAMLField: "$.image"},
				),
			},
			wantFiles: map[string]string{
				"web/values.yaml": initialValues,
				"api/values.yaml": newImage,
			},
		},
		{
			name: "the second file does not exist",
			configs: []eventWatcherConfig{
				eventConfig("web", "failed",
					config.EventWatcherReplacement{File: "values.yaml", Regex: "image: (.*)"},
					config.EventWatcherReplacement{File: "missing.yaml", Regex: "image: (.*)"},
				),
				eventConfig("api", "succeeded",
					config.EventWatcherReplacement{File: "values.yaml", Regex: "image: (.*)"},
				),
			},
			wantFiles: map[string]string{
				"web/values.yaml": initialValues,
				"api/values.yaml": newImage,
			},
		},
		{
			name: "the file is also updated through a symlink",
			configs: []eventWatcherConfig{
				eventConfig("web", "failed",
					config.EventWatcherReplacement{File: "values.yaml", YAMLField: "$.image"},
					config.EventWatcherReplacement{File: "link.yaml", YAMLField: "$.sidecar"},
					config.EventWatcherReplacement{File: "values.yaml", YAMLField: "$.missing"},
				),
				eventConfig("api", "succeeded",
					config.EventWatcherReplacement{File: "values.yaml", YAMLField: "$.image"},
				),
			},
			wantFiles: map[string]string{
				"web/values.yaml": initialValues,
				"api/values.yaml": newImage,
			},
		},
		{
			name: "the next event updates the same file",
			configs: []eventWatcherConfig{
				eventConfig("web", "failed",
					config.EventWatcherReplacement{File: "values.yaml", YAMLField: "$.image"},
					config.EventWatcherReplacement{File: "values.yaml", YAMLField: "$.missing"},
				),
				eventConfig("web", "succeeded",
					config.EventWatcherReplacement{File: "values.yaml", YAMLField: "$.sidecar"},
				),
			},
			wantFiles: map[string]string{
				"web/values.yaml": newSidecar,
				"api/values.yaml": initialValues,
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			dir := t.TempDir()
			remote := filepath.Join(dir, "remote.git")
			source := filepath.Join(dir, "source")

			runGit := func(args ...string) string {
				out, err := exec.CommandContext(ctx, "git", args...).CombinedOutput()
				require.NoError(t, err, string(out))
				return string(out)
			}

			// Prepare a remote repository with two applications.
			runGit("init", "--bare", "--initial-branch=main", remote)
			runGit("init", "--initial-branch=main", source)
			for _, app := range []string{"web", "api"} {
				require.NoError(t, os.Mkdir(filepath.Join(source, app), 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(source, app, "values.yaml"), []byte(initialValues), 0o600))
				require.NoError(t, os.Symlink("values.yaml", filepath.Join(source, app, "link.yaml")))
			}
			runGit("-C", source, "add", ".")
			runGit("-C", source, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-m", "Initial commit")
			runGit("-C", source, "push", remote, "main")

			gitClient, err := git.NewClient(git.WithUserName("test"), git.WithEmail("test@example.com"))
			require.NoError(t, err)
			t.Cleanup(func() { gitClient.Clean() })
			repo, err := gitClient.Clone(ctx, "repo-id", remote, "main", filepath.Join(dir, "clone"))
			require.NoError(t, err)

			now := time.Now().Unix()
			events := map[string]*model.Event{
				"failed":    {Id: "failed", Name: "failed", Data: "v2", CreatedAt: now},
				"succeeded": {Id: "succeeded", Name: "succeeded", Data: "v2", CreatedAt: now},
			}
			apiClient := &stubAPIClient{events: events, statuses: make(map[string]model.EventStatus)}
			w := &watcher{
				eventLister: &stubEventLister{events: events},
				apiClient:   apiClient,
				logger:      zap.NewNop(),
				workingDir:  dir,
			}
			require.NoError(t, w.execute(ctx, repo, "repo-id", tc.configs))

			assert.Equal(t, map[string]model.EventStatus{
				"failed":    model.EventStatus_EVENT_FAILURE,
				"succeeded": model.EventStatus_EVENT_SUCCESS,
			}, apiClient.statuses)
			for file, want := range tc.wantFiles {
				assert.Equal(t, want, runGit("-C", remote, "show", "main:"+file), file)
			}
		})
	}
}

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
