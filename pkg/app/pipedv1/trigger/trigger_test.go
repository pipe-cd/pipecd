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

package trigger

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	"github.com/pipe-cd/pipecd/pkg/cache/memorycache"
	"github.com/pipe-cd/pipecd/pkg/git"
	"github.com/pipe-cd/pipecd/pkg/git/gittest"
	"github.com/pipe-cd/pipecd/pkg/model"
)

type fakeAPIClient struct {
	// Embedded to satisfy the interface. Methods that are not overridden
	// below are not expected to be called and would panic.
	apiClient

	createDeploymentCalls int
	// createDeploymentErrs is returned one by one for each CreateDeployment call.
	// The call succeeds once the list is exhausted.
	createDeploymentErrs []error
}

func (c *fakeAPIClient) CreateDeployment(context.Context, *pipedservice.CreateDeploymentRequest, ...grpc.CallOption) (*pipedservice.CreateDeploymentResponse, error) {
	c.createDeploymentCalls++
	if c.createDeploymentCalls <= len(c.createDeploymentErrs) {
		if err := c.createDeploymentErrs[c.createDeploymentCalls-1]; err != nil {
			return nil, err
		}
	}
	return &pipedservice.CreateDeploymentResponse{}, nil
}

func (c *fakeAPIClient) ReportApplicationMostRecentDeployment(context.Context, *pipedservice.ReportApplicationMostRecentDeploymentRequest, ...grpc.CallOption) (*pipedservice.ReportApplicationMostRecentDeploymentResponse, error) {
	return &pipedservice.ReportApplicationMostRecentDeploymentResponse{}, nil
}

type fakeNotifier struct{}

func (fakeNotifier) Notify(model.NotificationEvent) {}

const (
	testRepoID     = "repo-1"
	testPrevCommit = "c1"
	testHeadCommit = "c2"
)

func newTestTrigger(t *testing.T, appConfig string, changedFiles []string, api *fakeAPIClient) (*Trigger, *model.Application) {
	t.Helper()

	repoDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repoDir, "app/demo"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repoDir, "app/demo/app.pipecd.yaml"), []byte(appConfig), 0o644))

	repo := gittest.NewMockRepo(gomock.NewController(t))
	repo.EXPECT().Pull(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	repo.EXPECT().GetClonedBranch().Return("master").AnyTimes()
	repo.EXPECT().GetPath().Return(repoDir).AnyTimes()
	repo.EXPECT().GetLatestCommit(gomock.Any()).Return(git.Commit{Hash: testHeadCommit}, nil).AnyTimes()
	repo.EXPECT().ChangedFiles(gomock.Any(), testPrevCommit, testHeadCommit).Return(changedFiles, nil).AnyTimes()

	cache, err := memorycache.NewLRUCache(10)
	require.NoError(t, err)

	app := &model.Application{
		Id:   "app-1",
		Name: "demo",
		GitPath: &model.ApplicationGitPath{
			Repo:           &model.ApplicationGitRepository{Id: testRepoID, Remote: "git@github.com:org/repo.git"},
			Path:           "app/demo",
			ConfigFilename: "app.pipecd.yaml",
		},
	}

	tr := &Trigger{
		apiClient:   api,
		notifier:    fakeNotifier{},
		commitStore: &lastTriggeredCommitStore{apiClient: api, cache: cache},
		gitRepos:    map[string]git.Repo{testRepoID: repo},
		logger:      zap.NewNop(),
	}
	// The most recent deployment of the application was triggered by the previous commit.
	require.NoError(t, tr.commitStore.Put(app.Id, testPrevCommit))

	return tr, app
}

func TestCheckRepoCandidates_LastTriggeredCommit(t *testing.T) {
	t.Parallel()

	const (
		defaultConfig = `apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: demo
`
		onCommandDisabledConfig = `apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: demo
  trigger:
    onCommand:
      disabled: true
`
	)
	var (
		touched    = []string{"app/demo/deployment.yaml"}
		notTouched = []string{"app/other/deployment.yaml"}
		commit     = func(app *model.Application) candidate {
			return candidate{application: app, kind: model.TriggerKind_ON_COMMIT}
		}
		command = func(app *model.Application) candidate {
			return candidate{application: app, kind: model.TriggerKind_ON_COMMAND}
		}
		outOfSync = func(app *model.Application) candidate {
			return candidate{application: app, kind: model.TriggerKind_ON_OUT_OF_SYNC}
		}
	)

	testcases := []struct {
		name         string
		appConfig    string
		changedFiles []string
		// createDeploymentErrs are the errors returned by the control plane on each CreateDeployment call.
		createDeploymentErrs []error
		// ticks are the candidates checked on each iteration, in order.
		ticks [][]func(*model.Application) candidate
		// wantCreateDeploymentCalls is the expected number of CreateDeployment calls after all ticks.
		wantCreateDeploymentCalls int
		wantLastTriggeredCommit   string
	}{
		{
			name:                      "a triggered deployment records the head commit",
			appConfig:                 defaultConfig,
			changedFiles:              touched,
			ticks:                     [][]func(*model.Application) candidate{{commit}},
			wantCreateDeploymentCalls: 1,
			wantLastTriggeredCommit:   testHeadCommit,
		},
		{
			name:                      "a commit that does not touch the application records the head commit",
			appConfig:                 defaultConfig,
			changedFiles:              notTouched,
			ticks:                     [][]func(*model.Application) candidate{{commit}},
			wantCreateDeploymentCalls: 0,
			wantLastTriggeredCommit:   testHeadCommit,
		},
		{
			name:                      "a failed trigger is retried on the next tick",
			appConfig:                 defaultConfig,
			changedFiles:              touched,
			createDeploymentErrs:      []error{errors.New("transient error")},
			ticks:                     [][]func(*model.Application) candidate{{commit}, {commit}},
			wantCreateDeploymentCalls: 2,
			wantLastTriggeredCommit:   testHeadCommit,
		},
		{
			name:                 "a failed trigger is retried on the next tick even if the application is out of sync",
			appConfig:            defaultConfig,
			changedFiles:         touched,
			createDeploymentErrs: []error{errors.New("transient error")},
			ticks: [][]func(*model.Application) candidate{
				{commit, outOfSync},
				{commit, outOfSync},
			},
			wantCreateDeploymentCalls: 2,
			wantLastTriggeredCommit:   testHeadCommit,
		},
		{
			name:                      "a command ignored by onCommand.disabled does not hide the pending commit",
			appConfig:                 onCommandDisabledConfig,
			changedFiles:              touched,
			ticks:                     [][]func(*model.Application) candidate{{command}, {commit}},
			wantCreateDeploymentCalls: 1,
			wantLastTriggeredCommit:   testHeadCommit,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			api := &fakeAPIClient{createDeploymentErrs: tc.createDeploymentErrs}
			tr, app := newTestTrigger(t, tc.appConfig, tc.changedFiles, api)

			for _, tick := range tc.ticks {
				cs := make([]candidate, 0, len(tick))
				for _, newCandidate := range tick {
					cs = append(cs, newCandidate(app))
				}
				require.NoError(t, tr.checkRepoCandidates(context.Background(), testRepoID, cs))
			}

			assert.Equal(t, tc.wantCreateDeploymentCalls, api.createDeploymentCalls)

			got, err := tr.commitStore.Get(context.Background(), app.Id)
			require.NoError(t, err)
			assert.Equal(t, tc.wantLastTriggeredCommit, got)
		})
	}
}
