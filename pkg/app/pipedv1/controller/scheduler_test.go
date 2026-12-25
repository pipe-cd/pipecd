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

package controller

import (
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/deploysource"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin"
	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	config "github.com/pipe-cd/pipecd/pkg/configv1"
	"github.com/pipe-cd/pipecd/pkg/git"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestDetermineStageStatus(t *testing.T) {
	testcases := []struct {
		name     string
		sig      StopSignalType
		ori      model.StageStatus
		got      model.StageStatus
		expected model.StageStatus
	}{
		{
			name:     "No stop signal, should get got status",
			sig:      StopSignalNone,
			ori:      model.StageStatus_STAGE_RUNNING,
			got:      model.StageStatus_STAGE_SUCCESS,
			expected: model.StageStatus_STAGE_SUCCESS,
		}, {
			name:     "Terminated signal given, should get original status",
			sig:      StopSignalTerminate,
			ori:      model.StageStatus_STAGE_RUNNING,
			got:      model.StageStatus_STAGE_SKIPPED,
			expected: model.StageStatus_STAGE_RUNNING,
		}, {
			name:     "Timeout signal given, should get failed status",
			sig:      StopSignalTimeout,
			ori:      model.StageStatus_STAGE_RUNNING,
			got:      model.StageStatus_STAGE_RUNNING,
			expected: model.StageStatus_STAGE_FAILURE,
		}, {
			name:     "Cancel signal given, should get cancelled status",
			sig:      StopSignalCancel,
			ori:      model.StageStatus_STAGE_RUNNING,
			got:      model.StageStatus_STAGE_RUNNING,
			expected: model.StageStatus_STAGE_CANCELLED,
		}, {
			name:     "Unknown signal type given, should get failed status",
			sig:      StopSignalType("unknown"),
			ori:      model.StageStatus_STAGE_RUNNING,
			got:      model.StageStatus_STAGE_RUNNING,
			expected: model.StageStatus_STAGE_FAILURE,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got := determineStageStatus(tc.sig, tc.ori, tc.got)
			assert.Equal(t, tc.expected, got)
		})
	}
}

type fakeAPIClient struct {
	apiClient
}

func (f *fakeAPIClient) ReportStageStatusChanged(ctx context.Context, req *pipedservice.ReportStageStatusChangedRequest, opts ...grpc.CallOption) (*pipedservice.ReportStageStatusChangedResponse, error) {
	return nil, nil
}

func (f *fakeAPIClient) ReportDeploymentCompleted(ctx context.Context, req *pipedservice.ReportDeploymentCompletedRequest, opts ...grpc.CallOption) (*pipedservice.ReportDeploymentCompletedResponse, error) {
	return &pipedservice.ReportDeploymentCompletedResponse{}, nil
}

type fakeMetadataStore struct {
	shared map[string]string
}

func (f *fakeMetadataStore) SharedGet(key string) (string, bool) {
	v, ok := f.shared[key]
	return v, ok
}

func (f *fakeMetadataStore) StageGet(stageID, key string) (string, bool) {
	return "", false
}

type fakeNotifier struct {
	events []model.NotificationEvent
}

func (f *fakeNotifier) Notify(event model.NotificationEvent) {
	f.events = append(f.events, event)
}

func TestExecuteStage(t *testing.T) {
	logger := zaptest.NewLogger(t)

	testcases := []struct {
		name              string
		deployment        *model.Deployment
		stageStatuses     map[string]model.StageStatus
		applicationConfig *config.GenericApplicationSpec
		expected          model.StageStatus
	}{
		{
			name: "stage not started yet, everything go right",
			deployment: &model.Deployment{
				Stages: []*model.PipelineStage{
					{
						Id:     "stage-id",
						Name:   "stage-name",
						Index:  0,
						Status: model.StageStatus_STAGE_NOT_STARTED_YET,
					},
				},
			},
			stageStatuses: map[string]model.StageStatus{
				"stage-id": model.StageStatus_STAGE_NOT_STARTED_YET,
			},
			expected: model.StageStatus_STAGE_SUCCESS,
		},
		{
			name: "stage which can not be handled by the current scheduler, should be set as failed",
			deployment: &model.Deployment{
				Stages: []*model.PipelineStage{
					{
						Id:     "stage-id",
						Name:   "stage-name-not-found",
						Status: model.StageStatus_STAGE_NOT_STARTED_YET,
					},
				},
			},
			stageStatuses: map[string]model.StageStatus{
				"stage-id": model.StageStatus_STAGE_NOT_STARTED_YET,
			},
			expected: model.StageStatus_STAGE_FAILURE,
		},
		{
			name: "stage without config, should be success",
			deployment: &model.Deployment{
				Trigger: &model.DeploymentTrigger{
					SyncStrategy: model.SyncStrategy_QUICK_SYNC,
				},
				Stages: []*model.PipelineStage{
					{
						Id:     "stage-id",
						Name:   "stage-name",
						Index:  0,
						Status: model.StageStatus_STAGE_NOT_STARTED_YET,
					},
				},
			},
			stageStatuses: map[string]model.StageStatus{
				"stage-id": model.StageStatus_STAGE_NOT_STARTED_YET,
			},
			applicationConfig: &config.GenericApplicationSpec{
				Pipeline: &config.DeploymentPipeline{
					Stages: []config.PipelineStage{},
				},
			},
			expected: model.StageStatus_STAGE_SUCCESS,
		},
	}

	sig, handler := NewStopSignal()
	defer handler.Terminate()

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := &scheduler{
				apiClient:  &fakeAPIClient{},
				targetDSP:  &fakeDeploySourceProvider{},
				runningDSP: &fakeDeploySourceProvider{},
				pluginRegistry: func() plugin.PluginRegistry {
					pr, err := plugin.NewPluginRegistry(context.TODO(), []plugin.Plugin{
						{
							Name: "stage-name",
							Cli: &fakePlugin{
								pipelineStages: []*model.PipelineStage{
									{
										Id:   "stage-id",
										Name: "stage-name",
									},
								},
								stageStatusMap: map[string]model.StageStatus{
									"stage-id": model.StageStatus_STAGE_SUCCESS,
								},
							},
						},
					})
					require.NoError(t, err)

					return pr
				}(),
				genericApplicationConfig: &config.GenericApplicationSpec{
					Pipeline: &config.DeploymentPipeline{
						Stages: []config.PipelineStage{
							{Name: "stage-name"},
						},
					},
				},
				deployment:    tc.deployment,
				stageStatuses: tc.stageStatuses,
				logger:        logger,
				nowFunc:       time.Now,
			}

			if tc.applicationConfig != nil {
				s.genericApplicationConfig = tc.applicationConfig
			}

			finalStatus := s.executeStage(sig, s.deployment.Stages[0])
			assert.Equal(t, tc.expected, finalStatus)
		})
	}
}

type fakeDeploySourceProvider struct {
	deploysource.Provider
}

func (f *fakeDeploySourceProvider) Get(ctx context.Context, logWriter io.Writer) (*deploysource.DeploySource, error) {
	return &deploysource.DeploySource{}, nil
}

func (f *fakeDeploySourceProvider) Revision() string {
	return "rev-1"
}

func TestExecuteStage_SignalTerminated(t *testing.T) {
	logger := zaptest.NewLogger(t)
	sig, handler := NewStopSignal()

	s := &scheduler{
		apiClient:  &fakeAPIClient{},
		targetDSP:  &fakeDeploySourceProvider{},
		runningDSP: &fakeDeploySourceProvider{},
		pluginRegistry: func() plugin.PluginRegistry {
			pr, err := plugin.NewPluginRegistry(context.TODO(), []plugin.Plugin{
				{
					Name: "stage-name",
					Cli: &fakePlugin{
						pipelineStages: []*model.PipelineStage{
							{
								Id:   "stage-id",
								Name: "stage-name",
							},
						},
						stageStatusMap: map[string]model.StageStatus{
							"stage-id": model.StageStatus_STAGE_SUCCESS,
						},
					},
				},
			})
			require.NoError(t, err)

			return pr
		}(),
		genericApplicationConfig: &config.GenericApplicationSpec{
			Pipeline: &config.DeploymentPipeline{
				Stages: []config.PipelineStage{
					{Name: "stage-name"},
				},
			},
		},
		deployment: &model.Deployment{
			Stages: []*model.PipelineStage{
				{
					Id:     "stage-id",
					Name:   "stage-name",
					Index:  0,
					Status: model.StageStatus_STAGE_NOT_STARTED_YET,
				},
			},
		},
		stageStatuses: map[string]model.StageStatus{},
		logger:        logger,
		nowFunc:       time.Now,
	}

	handler.Terminate()
	finalStatus := s.executeStage(sig, s.deployment.Stages[0])
	assert.Equal(t, model.StageStatus_STAGE_FAILURE, finalStatus)
}

func TestExecuteStage_SignalCancelled(t *testing.T) {
	logger := zaptest.NewLogger(t)
	sig, handler := NewStopSignal()

	s := &scheduler{
		apiClient:  &fakeAPIClient{},
		targetDSP:  &fakeDeploySourceProvider{},
		runningDSP: &fakeDeploySourceProvider{},
		pluginRegistry: func() plugin.PluginRegistry {
			pr, err := plugin.NewPluginRegistry(context.TODO(), []plugin.Plugin{
				{
					Name: "stage-name",
					Cli: &fakePlugin{
						pipelineStages: []*model.PipelineStage{
							{
								Id:   "stage-id",
								Name: "stage-name",
							},
						},
						stageStatusMap: map[string]model.StageStatus{
							"stage-id": model.StageStatus_STAGE_SUCCESS,
						},
					},
				},
			})
			require.NoError(t, err)

			return pr
		}(),
		genericApplicationConfig: &config.GenericApplicationSpec{
			Pipeline: &config.DeploymentPipeline{
				Stages: []config.PipelineStage{
					{Name: "stage-name"},
				},
			},
		},
		deployment: &model.Deployment{
			Stages: []*model.PipelineStage{
				{
					Id:     "stage-id",
					Name:   "stage-name",
					Index:  0,
					Status: model.StageStatus_STAGE_NOT_STARTED_YET,
				},
			},
		},
		stageStatuses: map[string]model.StageStatus{},
		logger:        logger,
		nowFunc:       time.Now,
	}

	handler.Cancel()
	finalStatus := s.executeStage(sig, s.deployment.Stages[0])
	assert.Equal(t, model.StageStatus_STAGE_CANCELLED, finalStatus)
}

func TestReportDeploymentCompleted_MentionsMatchEvent(t *testing.T) {
	noti := &config.DeploymentNotification{
		Mentions: []config.NotificationMention{
			{Event: "DEPLOYMENT_SUCCEEDED", SlackUsers: []string{"user-success"}},
			{Event: "DEPLOYMENT_FAILED", SlackUsers: []string{"user-failed"}},
			{Event: "DEPLOYMENT_CANCELLED", SlackUsers: []string{"user-cancelled"}},
		},
	}
	raw, err := json.Marshal(noti)
	require.NoError(t, err)

	testcases := []struct {
		status    model.DeploymentStatus
		wantEvent model.NotificationEventType
		wantUsers []string
	}{
		{model.DeploymentStatus_DEPLOYMENT_SUCCESS, model.NotificationEventType_EVENT_DEPLOYMENT_SUCCEEDED, []string{"user-success"}},
		{model.DeploymentStatus_DEPLOYMENT_FAILURE, model.NotificationEventType_EVENT_DEPLOYMENT_FAILED, []string{"user-failed"}},
		{model.DeploymentStatus_DEPLOYMENT_CANCELLED, model.NotificationEventType_EVENT_DEPLOYMENT_CANCELLED, []string{"user-cancelled"}},
	}

	for _, tc := range testcases {
		t.Run(tc.status.String(), func(t *testing.T) {
			notifier := &fakeNotifier{}
			s := &scheduler{
				deployment: &model.Deployment{Id: "deployment-id"},
				apiClient:  &fakeAPIClient{},
				notifier:   notifier,
				metadataStore: &fakeMetadataStore{
					shared: map[string]string{model.MetadataKeyDeploymentNotification: string(raw)},
				},
				stageStatuses: map[string]model.StageStatus{},
				logger:        zaptest.NewLogger(t),
				nowFunc:       time.Now,
			}

			require.NoError(t, s.reportDeploymentCompleted(context.Background(), tc.status, "some reason", ""))
			require.Len(t, notifier.events, 1)

			event := notifier.events[0]
			assert.Equal(t, tc.wantEvent, event.Type)

			var gotUsers []string
			switch md := event.Metadata.(type) {
			case *model.NotificationEventDeploymentSucceeded:
				gotUsers = md.MentionedAccounts
			case *model.NotificationEventDeploymentFailed:
				gotUsers = md.MentionedAccounts
			case *model.NotificationEventDeploymentCancelled:
				gotUsers = md.MentionedAccounts
			default:
				t.Fatalf("unexpected notification metadata type %T", event.Metadata)
			}
			assert.Equal(t, tc.wantUsers, gotUsers)
		})
	}
}

type fakeReportStageStatusAPIClient struct {
	apiClient
	reqs []*pipedservice.ReportStageStatusChangedRequest
}

func (f *fakeReportStageStatusAPIClient) ReportStageStatusChanged(_ context.Context, req *pipedservice.ReportStageStatusChangedRequest, _ ...grpc.CallOption) (*pipedservice.ReportStageStatusChangedResponse, error) {
	f.reqs = append(f.reqs, req)
	return &pipedservice.ReportStageStatusChangedResponse{}, nil
}

func TestReportStageStatus(t *testing.T) {
	t.Parallel()

	now := time.Unix(1700000000, 0)
	testcases := []struct {
		name        string
		status      model.StageStatus
		reason      string
		expectedReq *pipedservice.ReportStageStatusChangedRequest
	}{
		{
			name:   "stage skipped with status reason",
			status: model.StageStatus_STAGE_SKIPPED,
			reason: stageSkippedReason,
			expectedReq: &pipedservice.ReportStageStatusChangedRequest{
				DeploymentId: "deployment-1",
				StageId:      "stage-1",
				Status:       model.StageStatus_STAGE_SKIPPED,
				StatusReason: stageSkippedReason,
				Requires:     []string{"stage-0"},
				CompletedAt:  now.Unix(),
			},
		},
		{
			name:   "stage running with empty status reason",
			status: model.StageStatus_STAGE_RUNNING,
			reason: "",
			expectedReq: &pipedservice.ReportStageStatusChangedRequest{
				DeploymentId: "deployment-1",
				StageId:      "stage-1",
				Status:       model.StageStatus_STAGE_RUNNING,
				StatusReason: "",
				Requires:     []string{"stage-0"},
				CompletedAt:  now.Unix(),
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := &fakeReportStageStatusAPIClient{}
			s := &scheduler{
				deployment:    &model.Deployment{Id: "deployment-1"},
				stageStatuses: make(map[string]model.StageStatus),
				apiClient:     client,
				nowFunc:       func() time.Time { return now },
			}

			err := s.reportStageStatus(context.Background(), "stage-1", tc.status, []string{"stage-0"}, tc.reason)
			require.NoError(t, err)
			require.Len(t, client.reqs, 1)
			assert.Equal(t, tc.expectedReq, client.reqs[0])
			assert.Equal(t, tc.status, s.stageStatuses["stage-1"])
		})
	}
}

type fakeSkipGitRepo struct {
	git.Repo
	commit git.Commit
}

func (r *fakeSkipGitRepo) Clean() error {
	return nil
}

func (r *fakeSkipGitRepo) GetCommitForRev(_ context.Context, _ string) (git.Commit, error) {
	return r.commit, nil
}

type fakeSkipGitClient struct {
	repo git.Repo
}

func (c *fakeSkipGitClient) Clone(_ context.Context, _, _, _, _ string) (git.Repo, error) {
	return c.repo, nil
}

func TestExecuteStage_SkippedByConfig(t *testing.T) {
	t.Parallel()

	client := &fakeReportStageStatusAPIClient{}
	sig, handler := NewStopSignal()
	defer handler.Terminate()

	s := &scheduler{
		apiClient:  client,
		gitClient:  &fakeSkipGitClient{repo: &fakeSkipGitRepo{commit: git.Commit{Message: "[skip] chore: docs"}}},
		targetDSP:  &fakeDeploySourceProvider{},
		runningDSP: &fakeDeploySourceProvider{},
		genericApplicationConfig: &config.GenericApplicationSpec{
			Pipeline: &config.DeploymentPipeline{
				Stages: []config.PipelineStage{
					{
						Name: "stage-name",
						SkipOn: config.SkipOptions{
							CommitMessagePrefixes: []string{"[skip]"},
						},
					},
				},
			},
		},
		deployment: &model.Deployment{
			Id: "deployment-1",
			GitPath: &model.ApplicationGitPath{
				Repo: &model.ApplicationGitRepository{
					Id:     "repo-1",
					Remote: "https://example.com/repo.git",
					Branch: "main",
				},
			},
			Stages: []*model.PipelineStage{
				{
					Id:       "stage-1",
					Name:     "stage-name",
					Index:    0,
					Status:   model.StageStatus_STAGE_NOT_STARTED_YET,
					Requires: []string{"stage-0"},
				},
			},
		},
		stageStatuses: map[string]model.StageStatus{
			"stage-1": model.StageStatus_STAGE_NOT_STARTED_YET,
		},
		logger:  zaptest.NewLogger(t),
		nowFunc: time.Now,
	}

	finalStatus := s.executeStage(sig, s.deployment.Stages[0])
	assert.Equal(t, model.StageStatus_STAGE_SKIPPED, finalStatus)

	require.Len(t, client.reqs, 2)
	for _, req := range client.reqs {
		assert.Equal(t, model.StageStatus_STAGE_SKIPPED, req.Status)
		assert.Equal(t, stageSkippedReason, req.StatusReason)
	}
}
