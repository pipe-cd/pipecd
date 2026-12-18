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
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap/zaptest"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin"
	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	"github.com/pipe-cd/pipecd/pkg/model"
	pluginapi "github.com/pipe-cd/pipecd/pkg/plugin/api/v1alpha1"
	"github.com/pipe-cd/pipecd/pkg/plugin/api/v1alpha1/deployment"
)

type terminationStatusAPIClient struct {
	apiClient

	mu        sync.Mutex
	completed bool
}

func (c *terminationStatusAPIClient) ReportDeploymentStatusChanged(ctx context.Context, req *pipedservice.ReportDeploymentStatusChangedRequest, opts ...grpc.CallOption) (*pipedservice.ReportDeploymentStatusChangedResponse, error) {
	return &pipedservice.ReportDeploymentStatusChangedResponse{}, nil
}

func (c *terminationStatusAPIClient) ReportDeploymentCompleted(ctx context.Context, req *pipedservice.ReportDeploymentCompletedRequest, opts ...grpc.CallOption) (*pipedservice.ReportDeploymentCompletedResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.completed = true
	return &pipedservice.ReportDeploymentCompletedResponse{}, nil
}

func (c *terminationStatusAPIClient) ReportStageStatusChanged(ctx context.Context, req *pipedservice.ReportStageStatusChangedRequest, opts ...grpc.CallOption) (*pipedservice.ReportStageStatusChangedResponse, error) {
	return &pipedservice.ReportStageStatusChangedResponse{}, nil
}

func (c *terminationStatusAPIClient) ReportApplicationMostRecentDeployment(ctx context.Context, req *pipedservice.ReportApplicationMostRecentDeploymentRequest, opts ...grpc.CallOption) (*pipedservice.ReportApplicationMostRecentDeploymentResponse, error) {
	return &pipedservice.ReportApplicationMostRecentDeploymentResponse{}, nil
}

func (c *terminationStatusAPIClient) wasCompleted() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.completed
}

type terminationStatusPlugin struct {
	pluginapi.PluginClient
	executeFn func(ctx context.Context, req *deployment.ExecuteStageRequest) (*deployment.ExecuteStageResponse, error)
}

func (p *terminationStatusPlugin) Close() error { return nil }

func (p *terminationStatusPlugin) FetchDefinedStages(ctx context.Context, req *deployment.FetchDefinedStagesRequest, opts ...grpc.CallOption) (*deployment.FetchDefinedStagesResponse, error) {
	return &deployment.FetchDefinedStagesResponse{Stages: []string{"stage-name", "ROLLBACK"}}, nil
}

func (p *terminationStatusPlugin) ExecuteStage(ctx context.Context, req *deployment.ExecuteStageRequest, opts ...grpc.CallOption) (*deployment.ExecuteStageResponse, error) {
	return p.executeFn(ctx, req)
}

func newTerminationStatusScheduler(t *testing.T, d *model.Deployment, api *terminationStatusAPIClient, p *terminationStatusPlugin) *scheduler {
	t.Helper()
	pr, err := plugin.NewPluginRegistry(context.TODO(), []plugin.Plugin{
		{Name: "stage-name", Cli: p},
	})
	require.NoError(t, err)

	return newScheduler(
		d,
		t.TempDir(),
		api,
		&cancelRaceGitClient{},
		pr,
		&cancelRaceNotifier{},
		nil,
		&cancelRaceCommandReporter{},
		&cancelRaceMetadataStore{},
		zaptest.NewLogger(t),
		noop.NewTracerProvider(),
	)
}

// TestSchedulerTerminatedMidStage_DoneDeploymentStatus verifies that Run leaves
// DoneDeploymentStatus as RUNNING when a stage returns non-terminal status on
// termination. Returning STAGE_RUNNING directly isolates Run's termination path
// independently of executeStage's StopSignalTerminate handling (tracked in #7442).
func TestSchedulerTerminatedMidStage_DoneDeploymentStatus(t *testing.T) {
	t.Parallel()

	d := newCancelRaceDeployment()
	api := &terminationStatusAPIClient{}
	p := &terminationStatusPlugin{
		executeFn: func(ctx context.Context, req *deployment.ExecuteStageRequest) (*deployment.ExecuteStageResponse, error) {
			return &deployment.ExecuteStageResponse{Status: model.StageStatus_STAGE_RUNNING}, nil
		},
	}

	s := newTerminationStatusScheduler(t, d, api, p)
	require.NoError(t, s.Run(context.Background()))

	assert.Equal(t, model.DeploymentStatus_DEPLOYMENT_RUNNING, s.DoneDeploymentStatus())
	assert.False(t, s.DoneDeploymentStatus().IsCompleted())
	assert.False(t, api.wasCompleted())
}

func TestSchedulerTerminatedMidRollback_DoneDeploymentStatus(t *testing.T) {
	t.Parallel()

	d := newCancelRaceDeployment()
	d.Stages = []*model.PipelineStage{
		{
			Id:     "stage-1",
			Name:   "stage-name",
			Index:  0,
			Status: model.StageStatus_STAGE_NOT_STARTED_YET,
		},
		{
			Id:       "rollback-1",
			Name:     "ROLLBACK",
			Rollback: true,
			Status:   model.StageStatus_STAGE_NOT_STARTED_YET,
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	rollbackStarted := make(chan struct{})
	api := &terminationStatusAPIClient{}
	p := &terminationStatusPlugin{
		executeFn: func(stageCtx context.Context, req *deployment.ExecuteStageRequest) (*deployment.ExecuteStageResponse, error) {
			if req.Input.Stage.Rollback {
				close(rollbackStarted)
				<-stageCtx.Done()
				return &deployment.ExecuteStageResponse{Status: model.StageStatus_STAGE_RUNNING}, nil
			}
			return &deployment.ExecuteStageResponse{Status: model.StageStatus_STAGE_FAILURE}, nil
		},
	}

	s := newTerminationStatusScheduler(t, d, api, p)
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

	d := newCancelRaceDeployment()
	api := &terminationStatusAPIClient{}
	p := &terminationStatusPlugin{
		executeFn: func(ctx context.Context, req *deployment.ExecuteStageRequest) (*deployment.ExecuteStageResponse, error) {
			return &deployment.ExecuteStageResponse{Status: model.StageStatus_STAGE_SUCCESS}, nil
		},
	}

	s := newTerminationStatusScheduler(t, d, api, p)
	require.NoError(t, s.Run(context.Background()))

	assert.Equal(t, model.DeploymentStatus_DEPLOYMENT_SUCCESS, s.DoneDeploymentStatus())
	assert.True(t, api.wasCompleted())
}
