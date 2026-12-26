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
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap/zaptest"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	config "github.com/pipe-cd/pipecd/pkg/configv1"
	"github.com/pipe-cd/pipecd/pkg/git"
	"github.com/pipe-cd/pipecd/pkg/git/gittest"
	"github.com/pipe-cd/pipecd/pkg/model"
)

// fakeCommandAPIClient counts the created deployments.
type fakeCommandAPIClient struct {
	apiClient
	deployments int
}

func (c *fakeCommandAPIClient) CreateDeployment(context.Context, *pipedservice.CreateDeploymentRequest, ...grpc.CallOption) (*pipedservice.CreateDeploymentResponse, error) {
	c.deployments++
	return &pipedservice.CreateDeploymentResponse{}, nil
}

func (c *fakeCommandAPIClient) ReportApplicationMostRecentDeployment(context.Context, *pipedservice.ReportApplicationMostRecentDeploymentRequest, ...grpc.CallOption) (*pipedservice.ReportApplicationMostRecentDeploymentResponse, error) {
	return &pipedservice.ReportApplicationMostRecentDeploymentResponse{}, nil
}

type fakeCommandApplicationLister struct {
	app *model.Application
}

func (l *fakeCommandApplicationLister) Get(id string) (*model.Application, bool) {
	return l.app, id == l.app.Id
}

func (l *fakeCommandApplicationLister) List() []*model.Application {
	return []*model.Application{l.app}
}

// fakeCommandLister returns a command until it is reported, as the command store does.
type fakeCommandLister struct {
	command  *model.Command
	statuses []model.CommandStatus
}

func (l *fakeCommandLister) ListApplicationCommands() []model.ReportableCommand {
	if len(l.statuses) > 0 {
		return nil
	}
	return []model.ReportableCommand{{
		Command: l.command,
		Report: func(_ context.Context, status model.CommandStatus, _ map[string]string, _ []byte) error {
			l.statuses = append(l.statuses, status)
			return nil
		},
	}}
}

type fakeCommandNotifier struct{}

func (fakeCommandNotifier) Notify(model.NotificationEvent) {}

func TestCheckCandidates_Command(t *testing.T) {
	t.Parallel()

	var (
		syncCommand = &model.Command{
			Id:              "command-id",
			ApplicationId:   "app-id",
			Commander:       "user",
			Type:            model.Command_SYNC_APPLICATION,
			SyncApplication: &model.Command_SyncApplication{ApplicationId: "app-id"},
		}
		chainSyncCommand = &model.Command{
			Id:                   "command-id",
			ApplicationId:        "app-id",
			Commander:            "user",
			Type:                 model.Command_CHAIN_SYNC_APPLICATION,
			ChainSyncApplication: &model.Command_ChainSyncApplication{ApplicationId: "app-id", DeploymentChainId: "chain-id"},
		}
	)

	testcases := []struct {
		name            string
		trigger         string
		command         *model.Command
		wantStatus      model.CommandStatus
		wantDeployments int
	}{
		{
			name:            "sync command",
			command:         syncCommand,
			wantStatus:      model.CommandStatus_COMMAND_SUCCEEDED,
			wantDeployments: 1,
		},
		{
			name:       "sync command, onCommand is disabled",
			trigger:    "{onCommand: {disabled: true}}",
			command:    syncCommand,
			wantStatus: model.CommandStatus_COMMAND_FAILED,
		},
		{
			name:            "chain sync command",
			trigger:         "{onChain: {disabled: false}}",
			command:         chainSyncCommand,
			wantStatus:      model.CommandStatus_COMMAND_SUCCEEDED,
			wantDeployments: 1,
		},
		{
			name:       "chain sync command, onChain is disabled by default",
			command:    chainSyncCommand,
			wantStatus: model.CommandStatus_COMMAND_FAILED,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			cfg := "apiVersion: pipecd.dev/v1beta1\nkind: Application\nspec:\n  name: app\n"
			if tc.trigger != "" {
				cfg += "  trigger: " + tc.trigger + "\n"
			}
			require.NoError(t, os.WriteFile(filepath.Join(dir, "app.pipecd.yaml"), []byte(cfg), 0o600))

			repo := gittest.NewMockRepo(gomock.NewController(t))
			repo.EXPECT().GetClonedBranch().Return("main").AnyTimes()
			repo.EXPECT().Pull(gomock.Any(), "main").Return(nil).AnyTimes()
			repo.EXPECT().GetLatestCommit(gomock.Any()).Return(git.Commit{Hash: "head"}, nil).AnyTimes()
			repo.EXPECT().GetPath().Return(dir).AnyTimes()

			var (
				client   = &fakeCommandAPIClient{}
				commands = &fakeCommandLister{command: tc.command}
				apps     = &fakeCommandApplicationLister{app: &model.Application{
					Id:   "app-id",
					Name: "app",
					GitPath: &model.ApplicationGitPath{
						Repo:           &model.ApplicationGitRepository{Id: "repo-id", Remote: "https://github.com/example/repo.git"},
						ConfigFilename: "app.pipecd.yaml",
					},
				}}
			)
			trigger, err := NewTrigger(client, nil, apps, commands, fakeCommandNotifier{}, &config.PipedSpec{}, time.Second, zaptest.NewLogger(t))
			require.NoError(t, err)
			trigger.gitRepos["repo-id"] = repo

			require.NoError(t, trigger.checkCandidates(t.Context(), trigger.listCommandCandidates()))

			assert.Equal(t, []model.CommandStatus{tc.wantStatus}, commands.statuses)
			assert.Equal(t, tc.wantDeployments, client.deployments)
			assert.Empty(t, trigger.listCommandCandidates(), "the command must not be checked again")
		})
	}
}
