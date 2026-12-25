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

package client

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/atomic"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/apiservice"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestWaitDeploymentStatusesSucceeds(t *testing.T) {
	const deploymentID = "deployment-id"

	cli := &fakeAPIClient{
		getDeployment: func(context.Context, *apiservice.GetDeploymentRequest, ...grpc.CallOption) (*apiservice.GetDeploymentResponse, error) {
			return &apiservice.GetDeploymentResponse{
				Deployment: &model.Deployment{
					Id:     deploymentID,
					Status: model.DeploymentStatus_DEPLOYMENT_SUCCESS,
				},
			}, nil
		},
	}

	err := WaitDeploymentStatuses(
		context.Background(),
		cli,
		deploymentID,
		[]model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_SUCCESS},
		time.Hour,
		time.Hour,
		zap.NewNop(),
	)
	require.NoError(t, err)
}

func TestWaitDeploymentStatusesSucceedsAfterStatusTransition(t *testing.T) {
	const deploymentID = "deployment-id"
	calls := 0

	cli := &fakeAPIClient{
		getDeployment: func(context.Context, *apiservice.GetDeploymentRequest, ...grpc.CallOption) (*apiservice.GetDeploymentResponse, error) {
			calls++
			s := model.DeploymentStatus_DEPLOYMENT_RUNNING
			if calls >= 3 {
				s = model.DeploymentStatus_DEPLOYMENT_SUCCESS
			}
			return &apiservice.GetDeploymentResponse{
				Deployment: &model.Deployment{
					Id:     deploymentID,
					Status: s,
				},
			}, nil
		},
	}

	err := WaitDeploymentStatuses(
		context.Background(),
		cli,
		deploymentID,
		[]model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_SUCCESS},
		time.Millisecond,
		time.Second,
		zap.NewNop(),
	)
	require.NoError(t, err)
	require.GreaterOrEqual(t, calls, 3)
}

func TestWaitDeploymentStatusesRejectsInvalidCheckInterval(t *testing.T) {
	tests := []struct {
		name          string
		checkInterval time.Duration
	}{
		{name: "zero", checkInterval: 0},
		{name: "negative", checkInterval: -time.Second},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			cli := &fakeAPIClient{
				getDeployment: func(context.Context, *apiservice.GetDeploymentRequest, ...grpc.CallOption) (*apiservice.GetDeploymentResponse, error) {
					calls++
					return &apiservice.GetDeploymentResponse{
						Deployment: &model.Deployment{Status: model.DeploymentStatus_DEPLOYMENT_SUCCESS},
					}, nil
				},
			}
			err := WaitDeploymentStatuses(
				context.Background(),
				cli,
				"deployment-id",
				[]model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_SUCCESS},
				tc.checkInterval,
				time.Second,
				zap.NewNop(),
			)
			require.Error(t, err)
			require.Contains(t, err.Error(), "check-interval")
			require.Zero(t, calls)
		})
	}
}

func TestWaitDeploymentStatusesReturnsNotFound(t *testing.T) {
	const deploymentID = "missing-deployment"

	cli := &fakeAPIClient{
		getDeployment: func(context.Context, *apiservice.GetDeploymentRequest, ...grpc.CallOption) (*apiservice.GetDeploymentResponse, error) {
			return nil, status.Error(codes.NotFound, "Deployment is not found")
		},
	}

	err := WaitDeploymentStatuses(
		context.Background(),
		cli,
		deploymentID,
		[]model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_SUCCESS},
		time.Hour,
		time.Hour,
		zap.NewNop(),
	)
	require.Error(t, err)
	require.Equal(t, codes.NotFound, status.Code(err))
	require.Contains(t, err.Error(), deploymentID)
}

func TestWaitDeploymentStatusesRetriesUnavailableUntilTimeout(t *testing.T) {
	calls := 0
	cli := &fakeAPIClient{
		getDeployment: func(context.Context, *apiservice.GetDeploymentRequest, ...grpc.CallOption) (*apiservice.GetDeploymentResponse, error) {
			calls++
			return nil, status.Error(codes.Unavailable, "service unavailable")
		},
	}

	err := WaitDeploymentStatuses(
		context.Background(),
		cli,
		"deployment-id",
		[]model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_SUCCESS},
		time.Millisecond,
		50*time.Millisecond,
		zap.NewNop(),
	)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.GreaterOrEqual(t, calls, 2)
}

func TestWaitDeploymentStatusesStopsOnUnrequestedCompletedStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		deploymentID string
		waitFor      []model.DeploymentStatus
		sequence     []*model.Deployment
		wantErr      string
		notWantErr   string
		wantCalls    int32
	}{
		{
			name:         "already failed with status reason fails immediately",
			deploymentID: "dep-failed",
			waitFor:      []model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_SUCCESS},
			sequence: []*model.Deployment{
				{
					Id:           "dep-failed",
					Status:       model.DeploymentStatus_DEPLOYMENT_FAILURE,
					StatusReason: "Failed while executing stage K8S_PRIMARY_ROLLOUT",
				},
			},
			wantErr:   `deployment "dep-failed" has already completed with status DEPLOYMENT_FAILURE, so it will never reach any of the waiting statuses (reason: Failed while executing stage K8S_PRIMARY_ROLLOUT)`,
			wantCalls: 1,
		},
		{
			name:         "already cancelled without status reason fails immediately",
			deploymentID: "dep-cancelled",
			waitFor:      []model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_SUCCESS},
			sequence: []*model.Deployment{
				{
					Id:     "dep-cancelled",
					Status: model.DeploymentStatus_DEPLOYMENT_CANCELLED,
				},
			},
			wantErr:    `deployment "dep-cancelled" has already completed with status DEPLOYMENT_CANCELLED, so it will never reach any of the waiting statuses`,
			notWantErr: "(reason:",
			wantCalls:  1,
		},
		{
			name:         "already succeeded when waiting for failure fails immediately",
			deploymentID: "dep-succeeded",
			waitFor:      []model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_FAILURE},
			sequence: []*model.Deployment{
				{
					Id:     "dep-succeeded",
					Status: model.DeploymentStatus_DEPLOYMENT_SUCCESS,
				},
			},
			wantErr:   `deployment "dep-succeeded" has already completed with status DEPLOYMENT_SUCCESS, so it will never reach any of the waiting statuses`,
			wantCalls: 1,
		},
		{
			name:         "transitions during polling then reaches unrequested failure",
			deploymentID: "dep-transition-fail",
			waitFor:      []model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_SUCCESS},
			sequence: []*model.Deployment{
				{Id: "dep-transition-fail", Status: model.DeploymentStatus_DEPLOYMENT_PENDING},
				{Id: "dep-transition-fail", Status: model.DeploymentStatus_DEPLOYMENT_RUNNING},
				{
					Id:           "dep-transition-fail",
					Status:       model.DeploymentStatus_DEPLOYMENT_FAILURE,
					StatusReason: "Health check timed out",
				},
			},
			wantErr:   `deployment "dep-transition-fail" has already completed with status DEPLOYMENT_FAILURE, so it will never reach any of the waiting statuses (reason: Health check timed out)`,
			wantCalls: 3,
		},
		{
			name:         "succeeds when reaching one of the requested completed statuses",
			deploymentID: "dep-expected-failure",
			waitFor: []model.DeploymentStatus{
				model.DeploymentStatus_DEPLOYMENT_SUCCESS,
				model.DeploymentStatus_DEPLOYMENT_FAILURE,
			},
			sequence: []*model.Deployment{
				{Id: "dep-expected-failure", Status: model.DeploymentStatus_DEPLOYMENT_RUNNING},
				{Id: "dep-expected-failure", Status: model.DeploymentStatus_DEPLOYMENT_FAILURE},
			},
			wantCalls: 2,
		},
		{
			name:         "retries empty deployment response until status is received",
			deploymentID: "dep-empty-then-ok",
			waitFor:      []model.DeploymentStatus{model.DeploymentStatus_DEPLOYMENT_SUCCESS},
			sequence: []*model.Deployment{
				nil,
				{Id: "dep-empty-then-ok", Status: model.DeploymentStatus_DEPLOYMENT_SUCCESS},
			},
			wantCalls: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32
			cli := &fakeAPIClient{
				getDeployment: func(context.Context, *apiservice.GetDeploymentRequest, ...grpc.CallOption) (*apiservice.GetDeploymentResponse, error) {
					idx := int(calls.Inc()) - 1
					if idx >= len(tc.sequence) {
						idx = len(tc.sequence) - 1
					}
					return &apiservice.GetDeploymentResponse{
						Deployment: tc.sequence[idx],
					}, nil
				},
			}

			// For single-call cases checkInterval exceeds timeout so only the immediate check runs;
			// polling cases use a 1ms interval and 200ms timeout to fail quickly before expiry.
			checkInterval := time.Millisecond
			timeout := 200 * time.Millisecond
			if tc.wantCalls == 1 {
				checkInterval = time.Hour
			}

			err := WaitDeploymentStatuses(
				context.Background(),
				cli,
				tc.deploymentID,
				tc.waitFor,
				checkInterval,
				timeout,
				zap.NewNop(),
			)

			assert.Equal(t, tc.wantCalls, calls.Load())
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.NotErrorIs(t, err, context.DeadlineExceeded)
			assert.EqualError(t, err, tc.wantErr)
			if tc.notWantErr != "" {
				assert.NotContains(t, err.Error(), tc.notWantErr)
			}
		})
	}
}
