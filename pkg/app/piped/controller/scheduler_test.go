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
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap/zaptest"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/piped/executor"
	"github.com/pipe-cd/pipecd/pkg/app/piped/logpersister"
	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	"github.com/pipe-cd/pipecd/pkg/config"
	"github.com/pipe-cd/pipecd/pkg/git"
	"github.com/pipe-cd/pipecd/pkg/model"
)

const testSchedulerAppConfig = `apiVersion: pipecd.dev/v1beta1
kind: KubernetesApp
spec:
  name: scheduler-test
  pipeline:
    stages:
      - name: K8S_CANARY_ROLLOUT
`

type fakeSchedulerGitRepo struct {
	git.Repo
}

func (r *fakeSchedulerGitRepo) Checkout(ctx context.Context, commitish string) error {
	return nil
}

type fakeSchedulerGitClient struct{}

func (c *fakeSchedulerGitClient) Clone(ctx context.Context, repoID, remote, branch, destination string) (git.Repo, error) {
	if err := os.MkdirAll(destination, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(destination, "app.pipecd.yaml")
	if err := os.WriteFile(path, []byte(testSchedulerAppConfig), 0600); err != nil {
		return nil, err
	}
	return &fakeSchedulerGitRepo{}, nil
}

type fakeSchedulerAPIClient struct {
	apiClient

	mu        sync.Mutex
	completed bool
}

func (c *fakeSchedulerAPIClient) ReportDeploymentStatusChanged(ctx context.Context, req *pipedservice.ReportDeploymentStatusChangedRequest, opts ...grpc.CallOption) (*pipedservice.ReportDeploymentStatusChangedResponse, error) {
	return &pipedservice.ReportDeploymentStatusChangedResponse{}, nil
}

func (c *fakeSchedulerAPIClient) ReportDeploymentCompleted(ctx context.Context, req *pipedservice.ReportDeploymentCompletedRequest, opts ...grpc.CallOption) (*pipedservice.ReportDeploymentCompletedResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.completed = true
	return &pipedservice.ReportDeploymentCompletedResponse{}, nil
}

func (c *fakeSchedulerAPIClient) ReportStageStatusChanged(ctx context.Context, req *pipedservice.ReportStageStatusChangedRequest, opts ...grpc.CallOption) (*pipedservice.ReportStageStatusChangedResponse, error) {
	return &pipedservice.ReportStageStatusChangedResponse{}, nil
}

func (c *fakeSchedulerAPIClient) ReportApplicationMostRecentDeployment(ctx context.Context, req *pipedservice.ReportApplicationMostRecentDeploymentRequest, opts ...grpc.CallOption) (*pipedservice.ReportApplicationMostRecentDeploymentResponse, error) {
	return &pipedservice.ReportApplicationMostRecentDeploymentResponse{}, nil
}

func (c *fakeSchedulerAPIClient) SaveDeploymentMetadata(ctx context.Context, req *pipedservice.SaveDeploymentMetadataRequest, opts ...grpc.CallOption) (*pipedservice.SaveDeploymentMetadataResponse, error) {
	return &pipedservice.SaveDeploymentMetadataResponse{}, nil
}

func (c *fakeSchedulerAPIClient) SaveStageMetadata(ctx context.Context, req *pipedservice.SaveStageMetadataRequest, opts ...grpc.CallOption) (*pipedservice.SaveStageMetadataResponse, error) {
	return &pipedservice.SaveStageMetadataResponse{}, nil
}

func (c *fakeSchedulerAPIClient) wasCompleted() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.completed
}

type fakeSchedulerCommandLister struct{}

func (l *fakeSchedulerCommandLister) ListDeploymentCommands() []model.ReportableCommand { return nil }
func (l *fakeSchedulerCommandLister) ListStageCommands(deploymentID, stageID string) []model.ReportableCommand {
	return nil
}

type fakeSchedulerApplicationLister struct {
	app *model.Application
}

func (l *fakeSchedulerApplicationLister) Get(id string) (*model.Application, bool) {
	return l.app, true
}

type fakeSchedulerNotifier struct{}

func (n *fakeSchedulerNotifier) Notify(event model.NotificationEvent) {}

type fakeStageLogPersister struct {
	logpersister.StageLogPersister
}

func (p *fakeStageLogPersister) Write(log []byte) (int, error)   { return len(log), nil }
func (p *fakeStageLogPersister) Info(log string)                 {}
func (p *fakeStageLogPersister) Infof(format string, a ...any)   {}
func (p *fakeStageLogPersister) Success(log string)              {}
func (p *fakeStageLogPersister) Successf(format string, a ...any) {}
func (p *fakeStageLogPersister) Error(log string)                {}
func (p *fakeStageLogPersister) Errorf(format string, a ...any)  {}
func (p *fakeStageLogPersister) Complete(timeout time.Duration) error {
	return nil
}

type fakeLogPersister struct{}

func (p *fakeLogPersister) Run(ctx context.Context) error { return nil }
func (p *fakeLogPersister) StageLogPersister(deploymentID, stageID string) logpersister.StageLogPersister {
	return &fakeStageLogPersister{}
}

type fakeExecutor struct {
	fn func(sig executor.StopSignal) model.StageStatus
}

func (e *fakeExecutor) Execute(sig executor.StopSignal) model.StageStatus {
	return e.fn(sig)
}

type fakeExecutorRegistry struct {
	exec     executor.Executor
	rollback executor.Executor
}

func (r *fakeExecutorRegistry) Executor(stage model.Stage, in executor.Input) (executor.Executor, bool) {
	return r.exec, r.exec != nil
}

func (r *fakeExecutorRegistry) RollbackExecutor(kind model.ApplicationKind, in executor.Input) (executor.Executor, bool) {
	return r.rollback, r.rollback != nil
}

func newTestPipedDeployment() *model.Deployment {
	return &model.Deployment{
		Id:               "deployment-id",
		ApplicationId:    "app-id",
		ProjectId:        "project-id",
		Kind:             model.ApplicationKind_KUBERNETES,
		PlatformProvider: "kubernetes-default",
		Status:           model.DeploymentStatus_DEPLOYMENT_PLANNED,
		GitPath: &model.ApplicationGitPath{
			Repo: &model.ApplicationGitRepository{
				Id:     "repo-id",
				Remote: "remote",
				Branch: "branch",
			},
			ConfigFilename: "app.pipecd.yaml",
		},
		Trigger: &model.DeploymentTrigger{
			Commit: &model.Commit{Hash: "commit-hash"},
		},
		Stages: []*model.PipelineStage{
			{
				Id:      "stage-1",
				Name:    model.StageK8sCanaryRollout.String(),
				Index:   0,
				Visible: true,
				Status:  model.StageStatus_STAGE_NOT_STARTED_YET,
			},
		},
	}
}

func newTestPipedScheduler(t *testing.T, d *model.Deployment, api *fakeSchedulerAPIClient, reg *fakeExecutorRegistry) *scheduler {
	t.Helper()
	pipedCfg := &config.PipedSpec{
		PlatformProviders: []config.PipedPlatformProvider{
			{Name: "kubernetes-default", Type: model.PlatformProviderKubernetes},
		},
	}
	app := &model.Application{
		Id:               "app-id",
		PlatformProvider: "kubernetes-default",
	}
	s := newScheduler(
		d,
		t.TempDir(),
		api,
		&fakeSchedulerGitClient{},
		&fakeSchedulerCommandLister{},
		&fakeSchedulerApplicationLister{app: app},
		nil,
		nil,
		&fakeLogPersister{},
		&fakeSchedulerNotifier{},
		nil,
		pipedCfg,
		nil,
		zaptest.NewLogger(t),
		noop.NewTracerProvider(),
	)
	s.executorRegistry = reg
	return s
}

func TestSchedulerTerminatedMidStage_DoneDeploymentStatus(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	stageStarted := make(chan struct{})
	api := &fakeSchedulerAPIClient{}
	reg := &fakeExecutorRegistry{
		exec: &fakeExecutor{
			fn: func(sig executor.StopSignal) model.StageStatus {
				close(stageStarted)
				<-sig.Context().Done()
				return model.StageStatus_STAGE_FAILURE
			},
		},
	}

	s := newTestPipedScheduler(t, newTestPipedDeployment(), api, reg)
	done := make(chan error, 1)
	go func() {
		done <- s.Run(ctx)
	}()

	select {
	case <-stageStarted:
	case err := <-done:
		require.FailNowf(t, "scheduler finished before stage started", "err: %v", err)
	}
	cancel()
	require.NoError(t, <-done)

	assert.Equal(t, model.DeploymentStatus_DEPLOYMENT_RUNNING, s.DoneDeploymentStatus())
	assert.False(t, s.DoneDeploymentStatus().IsCompleted())
	assert.False(t, api.wasCompleted())
}

func TestSchedulerTerminatedMidRollback_DoneDeploymentStatus(t *testing.T) {
	t.Parallel()

	d := newTestPipedDeployment()
	d.Stages = append(d.Stages, &model.PipelineStage{
		Id:      "rollback-1",
		Name:    model.StageRollback.String(),
		Visible: false,
		Status:  model.StageStatus_STAGE_NOT_STARTED_YET,
	})

	ctx, cancel := context.WithCancel(context.Background())
	rollbackStarted := make(chan struct{})
	api := &fakeSchedulerAPIClient{}
	reg := &fakeExecutorRegistry{
		exec: &fakeExecutor{
			fn: func(sig executor.StopSignal) model.StageStatus {
				return model.StageStatus_STAGE_FAILURE
			},
		},
		rollback: &fakeExecutor{
			fn: func(sig executor.StopSignal) model.StageStatus {
				close(rollbackStarted)
				<-sig.Context().Done()
				return model.StageStatus_STAGE_FAILURE
			},
		},
	}

	s := newTestPipedScheduler(t, d, api, reg)
	done := make(chan error, 1)
	go func() {
		done <- s.Run(ctx)
	}()

	select {
	case <-rollbackStarted:
	case err := <-done:
		require.FailNowf(t, "scheduler finished before rollback started", "err: %v", err)
	}
	cancel()
	require.NoError(t, <-done)

	assert.Equal(t, model.DeploymentStatus_DEPLOYMENT_ROLLING_BACK, s.DoneDeploymentStatus())
	assert.False(t, s.DoneDeploymentStatus().IsCompleted())
	assert.False(t, api.wasCompleted())
}

func TestSchedulerCompletedAllStages_DoneDeploymentStatus(t *testing.T) {
	t.Parallel()

	api := &fakeSchedulerAPIClient{}
	reg := &fakeExecutorRegistry{
		exec: &fakeExecutor{
			fn: func(sig executor.StopSignal) model.StageStatus {
				return model.StageStatus_STAGE_SUCCESS
			},
		},
	}

	s := newTestPipedScheduler(t, newTestPipedDeployment(), api, reg)
	require.NoError(t, s.Run(context.Background()))

	assert.Equal(t, model.DeploymentStatus_DEPLOYMENT_SUCCESS, s.DoneDeploymentStatus())
	assert.True(t, api.wasCompleted())
}
