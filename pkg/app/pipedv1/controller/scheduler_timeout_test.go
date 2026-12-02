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

package controller

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/atomic"
	"go.uber.org/zap/zaptest"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin"
	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	"github.com/pipe-cd/pipecd/pkg/git"
	"github.com/pipe-cd/pipecd/pkg/model"
	pluginapi "github.com/pipe-cd/pipecd/pkg/plugin/api/v1alpha1"
	"github.com/pipe-cd/pipecd/pkg/plugin/api/v1alpha1/deployment"
)

// The first pipeline stage has a timeout shorter than the time the stage takes.
const stageTimeoutAppConfig = `apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: stage-timeout
  pipeline:
    stages:
      - name: stage-name
        timeout: 100ms
`

type stageTimeoutGitClient struct{}

func (c *stageTimeoutGitClient) Clone(ctx context.Context, repoID, remote, branch, destination string) (git.Repo, error) {
	if err := os.MkdirAll(destination, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(destination, "app.pipecd.yaml")
	if err := os.WriteFile(path, []byte(stageTimeoutAppConfig), 0600); err != nil {
		return nil, err
	}
	return &stageTimeoutGitRepo{}, nil
}

type stageTimeoutGitRepo struct {
	git.Repo
}

func (r *stageTimeoutGitRepo) Checkout(ctx context.Context, commitish string) error {
	return nil
}

type stageTimeoutAPIClient struct {
	apiClient
}

func (c *stageTimeoutAPIClient) ReportDeploymentStatusChanged(ctx context.Context, req *pipedservice.ReportDeploymentStatusChangedRequest, opts ...grpc.CallOption) (*pipedservice.ReportDeploymentStatusChangedResponse, error) {
	return &pipedservice.ReportDeploymentStatusChangedResponse{}, nil
}

func (c *stageTimeoutAPIClient) ReportDeploymentCompleted(ctx context.Context, req *pipedservice.ReportDeploymentCompletedRequest, opts ...grpc.CallOption) (*pipedservice.ReportDeploymentCompletedResponse, error) {
	return &pipedservice.ReportDeploymentCompletedResponse{}, nil
}

func (c *stageTimeoutAPIClient) ReportStageStatusChanged(ctx context.Context, req *pipedservice.ReportStageStatusChangedRequest, opts ...grpc.CallOption) (*pipedservice.ReportStageStatusChangedResponse, error) {
	return &pipedservice.ReportStageStatusChangedResponse{}, nil
}

func (c *stageTimeoutAPIClient) ReportApplicationMostRecentDeployment(ctx context.Context, req *pipedservice.ReportApplicationMostRecentDeploymentRequest, opts ...grpc.CallOption) (*pipedservice.ReportApplicationMostRecentDeploymentResponse, error) {
	return &pipedservice.ReportApplicationMostRecentDeploymentResponse{}, nil
}

type stageTimeoutNotifier struct{}

func (n *stageTimeoutNotifier) Notify(event model.NotificationEvent) {}

type stageTimeoutCommandReporter struct{}

func (r *stageTimeoutCommandReporter) ReportStageCommandsHandled(ctx context.Context, deploymentID, stageID string) error {
	return nil
}

type stageTimeoutMetadataStore struct{}

func (s *stageTimeoutMetadataStore) SharedGet(key string) (string, bool) { return "", false }

func (s *stageTimeoutMetadataStore) StageGet(stageID, key string) (string, bool) { return "", false }

// slowStagePlugin takes longer than the timeout of the first pipeline stage
// to execute a stage, and records whether the stage was stopped before finishing.
type slowStagePlugin struct {
	pluginapi.PluginClient
	stopped atomic.Bool
}

func (p *slowStagePlugin) Close() error { return nil }

func (p *slowStagePlugin) FetchDefinedStages(ctx context.Context, req *deployment.FetchDefinedStagesRequest, opts ...grpc.CallOption) (*deployment.FetchDefinedStagesResponse, error) {
	return &deployment.FetchDefinedStagesResponse{Stages: []string{"stage-name"}}, nil
}

func (p *slowStagePlugin) ExecuteStage(ctx context.Context, req *deployment.ExecuteStageRequest, opts ...grpc.CallOption) (*deployment.ExecuteStageResponse, error) {
	select {
	case <-ctx.Done():
		p.stopped.Store(true)
		return nil, ctx.Err()
	case <-time.After(500 * time.Millisecond):
		return &deployment.ExecuteStageResponse{Status: model.StageStatus_STAGE_SUCCESS}, nil
	}
}

func TestSchedulerStageTimeout(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name         string
		syncStrategy model.SyncStrategy
		wantStopped  bool
	}{
		{
			name:         "pipeline sync stage uses the timeout of its pipeline stage",
			syncStrategy: model.SyncStrategy_PIPELINE,
			wantStopped:  true,
		},
		{
			name:         "quick sync stage does not use the timeout of the pipeline stage with the same index",
			syncStrategy: model.SyncStrategy_QUICK_SYNC,
			wantStopped:  false,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			d := &model.Deployment{
				Id:            "deployment-id",
				ApplicationId: "app-id",
				ProjectId:     "project-id",
				Status:        model.DeploymentStatus_DEPLOYMENT_PLANNED,
				GitPath: &model.ApplicationGitPath{
					Repo: &model.ApplicationGitRepository{
						Id:     "repo-id",
						Remote: "remote",
						Branch: "branch",
					},
					ConfigFilename: "app.pipecd.yaml",
				},
				Trigger: &model.DeploymentTrigger{
					Commit:       &model.Commit{Hash: "commit-hash"},
					SyncStrategy: tc.syncStrategy,
				},
				Stages: []*model.PipelineStage{
					{
						Id:     "stage-1",
						Name:   "stage-name",
						Index:  0,
						Status: model.StageStatus_STAGE_NOT_STARTED_YET,
					},
				},
			}

			p := &slowStagePlugin{}
			pr, err := plugin.NewPluginRegistry(context.TODO(), []plugin.Plugin{
				{Name: "stage-name", Cli: p},
			})
			require.NoError(t, err)

			s := newScheduler(
				d,
				t.TempDir(),
				&stageTimeoutAPIClient{},
				&stageTimeoutGitClient{},
				pr,
				&stageTimeoutNotifier{},
				nil,
				&stageTimeoutCommandReporter{},
				&stageTimeoutMetadataStore{},
				zaptest.NewLogger(t),
				noop.NewTracerProvider(),
			)

			require.NoError(t, s.Run(context.Background()))
			assert.Equal(t, tc.wantStopped, p.stopped.Load())
			if tc.wantStopped {
				// A timed out stage does not complete, so the deployment must not succeed.
				assert.NotEqual(t, model.DeploymentStatus_DEPLOYMENT_SUCCESS, s.DoneDeploymentStatus())
			} else {
				assert.Equal(t, model.DeploymentStatus_DEPLOYMENT_SUCCESS, s.DoneDeploymentStatus())
			}
		})
	}
}
