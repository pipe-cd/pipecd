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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin"
	"github.com/pipe-cd/pipecd/pkg/git"
	"github.com/pipe-cd/pipecd/pkg/model"
	pluginapi "github.com/pipe-cd/pipecd/pkg/plugin/api/v1alpha1"
	"github.com/pipe-cd/pipecd/pkg/plugin/api/v1alpha1/deployment"
)

type rollbackGitClient struct {
	timeout time.Duration
}

func (c *rollbackGitClient) Clone(_ context.Context, _, _, _, destination string) (git.Repo, error) {
	if err := os.MkdirAll(destination, 0700); err != nil {
		return nil, err
	}
	cfg := fmt.Sprintf(`apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: rollback
  timeout: %s
  pipeline:
    stages:
      - name: DEPLOY
`, c.timeout)
	return &cancelRaceGitRepo{}, os.WriteFile(filepath.Join(destination, "app.pipecd.yaml"), []byte(cfg), 0600)
}

// rollbackPlugin runs the function registered for each stage ID.
type rollbackPlugin struct {
	pluginapi.PluginClient
	stages map[string]func(ctx context.Context) model.StageStatus
}

func (p *rollbackPlugin) FetchDefinedStages(context.Context, *deployment.FetchDefinedStagesRequest, ...grpc.CallOption) (*deployment.FetchDefinedStagesResponse, error) {
	return &deployment.FetchDefinedStagesResponse{Stages: []string{"DEPLOY", "ROLLBACK"}}, nil
}

func (p *rollbackPlugin) ExecuteStage(ctx context.Context, req *deployment.ExecuteStageRequest, _ ...grpc.CallOption) (*deployment.ExecuteStageResponse, error) {
	return &deployment.ExecuteStageResponse{Status: p.stages[req.Input.Stage.Id](ctx)}, nil
}

func TestSchedulerStopRollback(t *testing.T) {
	t.Parallel()

	const (
		succeeded  = model.StageStatus_STAGE_SUCCESS
		cancelled  = model.StageStatus_STAGE_CANCELLED
		notStarted = model.StageStatus_STAGE_NOT_STARTED_YET
	)
	// Preparing the deploy source also counts toward the timeout, so leave enough time for slow machines.
	const shortTimeout = 3 * time.Second
	// The rollback always starts at this time.
	rollbackStartedAt := time.Unix(1000, 0)

	succeed := func(context.Context) model.StageStatus { return succeeded }
	fail := func(context.Context) model.StageStatus { return model.StageStatus_STAGE_FAILURE }
	hang := func(ctx context.Context) model.StageStatus {
		<-ctx.Done()
		return model.StageStatus_STAGE_FAILURE
	}

	type cancel struct {
		id        string
		createdAt int64
	}
	testcases := []struct {
		name      string
		timeout   time.Duration
		deploy    func(ctx context.Context) model.StageStatus
		rollback1 func(ctx context.Context) model.StageStatus
		// Cancel commands sent while each stage is running.
		cancelsInDeploy   []cancel
		cancelsInRollback []cancel
		// Cancel commands sent after rollback1 returned but before its stage is done.
		cancelsAfterRollback1 []cancel
		// Overrides the result of reporting a command. The attempt starts from 1.
		report func(ctx context.Context, attempt int) error

		wantStatus    model.DeploymentStatus
		wantRollback1 model.StageStatus
		wantRollback2 model.StageStatus
		// Commands reported as handled.
		wantHandled []string
	}{
		{
			name:          "timeout stops a stuck rollback stage but not the remaining ones",
			timeout:       shortTimeout,
			deploy:        fail,
			rollback1:     hang,
			wantStatus:    model.DeploymentStatus_DEPLOYMENT_FAILURE,
			wantRollback1: cancelled,
			wantRollback2: succeeded,
		},
		{
			name:          "rollback has a full timeout after the deployment timed out",
			timeout:       shortTimeout,
			deploy:        hang,
			rollback1:     func(ctx context.Context) model.StageStatus { return sleepStage(ctx, 50*time.Millisecond) },
			wantStatus:    model.DeploymentStatus_DEPLOYMENT_CANCELLED,
			wantRollback1: succeeded,
			wantRollback2: succeeded,
		},
		{
			name:              "cancel stops the rollback of a failed deployment",
			timeout:           time.Hour,
			deploy:            fail,
			rollback1:         hang,
			cancelsInRollback: []cancel{{"stop", 1001}},
			wantStatus:        model.DeploymentStatus_DEPLOYMENT_FAILURE,
			wantRollback1:     cancelled,
			wantRollback2:     notStarted,
			wantHandled:       []string{"stop"},
		},
		{
			name:              "a new cancel stops the rollback of a cancelled deployment",
			timeout:           time.Hour,
			deploy:            hang,
			rollback1:         hang,
			cancelsInDeploy:   []cancel{{"first", 999}},
			cancelsInRollback: []cancel{{"first", 999}, {"stop", 1001}},
			wantStatus:        model.DeploymentStatus_DEPLOYMENT_CANCELLED,
			wantRollback1:     cancelled,
			wantRollback2:     notStarted,
			wantHandled:       []string{"first", "stop"},
		},
		{
			name:              "cancels created before the rollback do not stop it",
			timeout:           time.Hour,
			deploy:            hang,
			rollback1:         func(ctx context.Context) model.StageStatus { return sleepStage(ctx, 100*time.Millisecond) },
			cancelsInDeploy:   []cancel{{"first", 998}},
			cancelsInRollback: []cancel{{"first", 998}, {"other-user", 1000}},
			wantStatus:        model.DeploymentStatus_DEPLOYMENT_CANCELLED,
			wantRollback1:     succeeded,
			wantRollback2:     succeeded,
			wantHandled:       []string{"first", "other-user"},
		},
		{
			name:                  "cancel sent while a timed out stage is stopping skips the remaining stages",
			timeout:               shortTimeout,
			deploy:                fail,
			rollback1:             hang,
			cancelsAfterRollback1: []cancel{{"stop", 1001}},
			wantStatus:            model.DeploymentStatus_DEPLOYMENT_FAILURE,
			wantRollback1:         cancelled,
			wantRollback2:         notStarted,
			wantHandled:           []string{"stop"},
		},
		{
			name:            "a stalled report does not block the rollback",
			timeout:         time.Hour,
			deploy:          hang,
			rollback1:       succeed,
			cancelsInDeploy: []cancel{{"first", 999}},
			report: func(ctx context.Context, _ int) error {
				<-ctx.Done()
				return ctx.Err()
			},
			wantStatus:    model.DeploymentStatus_DEPLOYMENT_CANCELLED,
			wantRollback1: succeeded,
			wantRollback2: succeeded,
		},
		{
			name:            "a failed report is retried",
			timeout:         time.Hour,
			deploy:          hang,
			rollback1:       succeed,
			cancelsInDeploy: []cancel{{"first", 999}},
			report: func(_ context.Context, attempt int) error {
				if attempt == 1 {
					return errors.New("control plane is unavailable")
				}
				return nil
			},
			wantStatus:    model.DeploymentStatus_DEPLOYMENT_CANCELLED,
			wantRollback1: succeeded,
			wantRollback2: succeeded,
			wantHandled:   []string{"first"},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			d := newCancelRaceDeployment()
			d.Trigger.SyncStrategy = model.SyncStrategy_PIPELINE
			d.Stages = []*model.PipelineStage{
				{Id: "deploy", Name: "DEPLOY"},
				{Id: "rollback-1", Name: "ROLLBACK", Rollback: true},
				{Id: "rollback-2", Name: "ROLLBACK", Rollback: true},
			}

			p := &rollbackPlugin{}
			pr, err := plugin.NewPluginRegistry(context.Background(), []plugin.Plugin{{Name: "plugin", Cli: p}})
			require.NoError(t, err)

			s := newScheduler(
				d,
				t.TempDir(),
				&cancelRaceAPIClient{},
				&rollbackGitClient{timeout: tc.timeout},
				pr,
				&cancelRaceNotifier{},
				nil,
				&cancelRaceCommandReporter{},
				&cancelRaceMetadataStore{},
				zap.NewNop(),
				noop.NewTracerProvider(),
			)
			s.nowFunc = func() time.Time { return rollbackStartedAt }

			var (
				mu       sync.Mutex
				attempts int
				handled  []string
			)
			// The controller sends every unhandled command on each sync, so send them all repeatedly.
			sendCancels := func(cancels []cancel) {
				for range 3 * len(cancels) {
					for _, c := range cancels {
						s.Cancel(model.ReportableCommand{
							Command: &model.Command{Id: c.id, CreatedAt: c.createdAt},
							Report: func(ctx context.Context, _ model.CommandStatus, _ map[string]string, _ []byte) error {
								mu.Lock()
								attempts++
								attempt := attempts
								mu.Unlock()
								if tc.report != nil {
									if err := tc.report(ctx, attempt); err != nil {
										return err
									}
								}
								mu.Lock()
								defer mu.Unlock()
								handled = append(handled, c.id)
								return nil
							},
						})
					}
					time.Sleep(5 * time.Millisecond)
				}
			}
			p.stages = map[string]func(ctx context.Context) model.StageStatus{
				"deploy": func(ctx context.Context) model.StageStatus {
					sendCancels(tc.cancelsInDeploy)
					return tc.deploy(ctx)
				},
				"rollback-1": func(ctx context.Context) model.StageStatus {
					sendCancels(tc.cancelsInRollback)
					status := tc.rollback1(ctx)
					sendCancels(tc.cancelsAfterRollback1)
					return status
				},
				"rollback-2": succeed,
			}

			// Terminate the scheduler instead of blocking the test forever if the rollback cannot be stopped.
			ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
			defer stop()
			require.NoError(t, s.Run(ctx))
			require.NoError(t, ctx.Err(), "the rollback was not stopped")

			assert.Equal(t, tc.wantStatus, s.DoneDeploymentStatus())
			assert.Equal(t, tc.wantRollback1, s.stageStatuses["rollback-1"])
			assert.Equal(t, tc.wantRollback2, s.stageStatuses["rollback-2"])
			// Some commands are reported in the background.
			assert.EventuallyWithT(t, func(c *assert.CollectT) {
				mu.Lock()
				defer mu.Unlock()
				assert.ElementsMatch(c, tc.wantHandled, handled)
			}, 10*time.Second, 10*time.Millisecond)
		})
	}
}

func TestSchedulerCancelSendsEachCommandOnce(t *testing.T) {
	t.Parallel()

	s := newScheduler(newCancelRaceDeployment(), "", nil, nil, nil, nil, nil, nil, nil, zap.NewNop(), noop.NewTracerProvider())
	first := model.ReportableCommand{Command: &model.Command{Id: "first"}}
	second := model.ReportableCommand{Command: &model.Command{Id: "second"}}

	// The second command does not fit until the first one is received. It must not block the controller.
	s.Cancel(first)
	s.Cancel(second)
	require.Len(t, s.cancelledCh, 1)
	assert.Equal(t, "first", (<-s.cancelledCh).Id)

	s.Cancel(first)
	s.Cancel(second)
	require.Len(t, s.cancelledCh, 1)
	assert.Equal(t, "second", (<-s.cancelledCh).Id)

	s.Cancel(first)
	s.Cancel(second)
	assert.Empty(t, s.cancelledCh)
}

func sleepStage(ctx context.Context, d time.Duration) model.StageStatus {
	select {
	case <-ctx.Done():
		return model.StageStatus_STAGE_FAILURE
	case <-time.After(d):
		return model.StageStatus_STAGE_SUCCESS
	}
}
