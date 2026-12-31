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

// Package livestatereporter provides a piped component
// that reports the changes as well as full snapshot about live state of registered applications.
package livestatereporter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin"
	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	config "github.com/pipe-cd/pipecd/pkg/configv1"
	"github.com/pipe-cd/pipecd/pkg/git"
	"github.com/pipe-cd/pipecd/pkg/model"
	pluginapi "github.com/pipe-cd/pipecd/pkg/plugin/api/v1alpha1"
	"github.com/pipe-cd/pipecd/pkg/plugin/api/v1alpha1/deployment"
	"github.com/pipe-cd/pipecd/pkg/plugin/api/v1alpha1/livestate"
)

type fakeAPIClient struct {
	apiClient
}

func (f *fakeAPIClient) ReportApplicationLiveState(ctx context.Context, req *pipedservice.ReportApplicationLiveStateRequest, opts ...grpc.CallOption) (*pipedservice.ReportApplicationLiveStateResponse, error) {
	return &pipedservice.ReportApplicationLiveStateResponse{}, nil
}

func (f *fakeAPIClient) ReportApplicationSyncState(ctx context.Context, req *pipedservice.ReportApplicationSyncStateRequest, opts ...grpc.CallOption) (*pipedservice.ReportApplicationSyncStateResponse, error) {
	return &pipedservice.ReportApplicationSyncStateResponse{}, nil
}

// TODO: make lib for fakePlugin to use in other tests
type fakePlugin struct {
	pluginapi.PluginClient
	name           string
	syncStrategy   *deployment.DetermineStrategyResponse
	quickStages    []*model.PipelineStage
	pipelineStages []*model.PipelineStage
	rollbackStages []*model.PipelineStage
}

func (p *fakePlugin) Close() error { return nil }
func (p *fakePlugin) BuildQuickSyncStages(ctx context.Context, req *deployment.BuildQuickSyncStagesRequest, opts ...grpc.CallOption) (*deployment.BuildQuickSyncStagesResponse, error) {
	if req.Rollback {
		return &deployment.BuildQuickSyncStagesResponse{
			Stages: append(p.quickStages, p.rollbackStages...),
		}, nil
	}
	return &deployment.BuildQuickSyncStagesResponse{
		Stages: p.quickStages,
	}, nil
}
func (p *fakePlugin) BuildPipelineSyncStages(ctx context.Context, req *deployment.BuildPipelineSyncStagesRequest, opts ...grpc.CallOption) (*deployment.BuildPipelineSyncStagesResponse, error) {
	getIndex := func(stageName string) int32 {
		for _, s := range req.Stages {
			if s.Name == stageName {
				return s.Index
			}
		}
		return -1
	}

	for _, s := range p.pipelineStages {
		s.Index = getIndex(s.Name)
	}

	if req.Rollback {
		return &deployment.BuildPipelineSyncStagesResponse{
			Stages: append(p.pipelineStages, p.rollbackStages...),
		}, nil
	}
	return &deployment.BuildPipelineSyncStagesResponse{
		Stages: p.pipelineStages,
	}, nil
}
func (p *fakePlugin) DetermineStrategy(ctx context.Context, req *deployment.DetermineStrategyRequest, opts ...grpc.CallOption) (*deployment.DetermineStrategyResponse, error) {
	return p.syncStrategy, nil
}
func (p *fakePlugin) DetermineVersions(ctx context.Context, req *deployment.DetermineVersionsRequest, opts ...grpc.CallOption) (*deployment.DetermineVersionsResponse, error) {
	return &deployment.DetermineVersionsResponse{
		Versions: []*model.ArtifactVersion{},
	}, nil
}
func (p *fakePlugin) FetchDefinedStages(ctx context.Context, req *deployment.FetchDefinedStagesRequest, opts ...grpc.CallOption) (*deployment.FetchDefinedStagesResponse, error) {
	stages := make([]string, 0, len(p.quickStages)+len(p.pipelineStages)+len(p.rollbackStages))

	for _, s := range p.quickStages {
		stages = append(stages, s.Name)
	}
	for _, s := range p.pipelineStages {
		stages = append(stages, s.Name)
	}
	for _, s := range p.rollbackStages {
		stages = append(stages, s.Name)
	}
	return &deployment.FetchDefinedStagesResponse{
		Stages: stages,
	}, nil
}
func (p *fakePlugin) GetLivestate(ctx context.Context, in *livestate.GetLivestateRequest, opts ...grpc.CallOption) (*livestate.GetLivestateResponse, error) {
	return &livestate.GetLivestateResponse{
		ApplicationLiveState: &model.ApplicationLiveState{},
		SyncState:            &model.ApplicationSyncState{},
	}, nil
}
func (p *fakePlugin) Name() string {
	return p.name
}

type fakeAPILister struct {
	applicationLister
	apps []*model.Application
}

func (f *fakeAPILister) List() []*model.Application {
	return f.apps
}

func Test_reporter_flushSnapshots(t *testing.T) {
	// NOTE: This test only checks no panic

	gitClient, err := git.NewClient()
	require.NoError(t, err)

	pr := &reporter{
		snapshotFlushInterval: 1 * time.Minute,
		appLister: &fakeAPILister{
			apps: []*model.Application{
				{
					Id:   "app-id",
					Name: "app-name",
					GitPath: &model.ApplicationGitPath{
						Repo: &model.ApplicationGitRepository{
							Id:     "repo-id",
							Remote: "https://github.com/pipe-cd/examples.git",
							Branch: "master",
						},
						Path:           "kubernetes/canary",
						ConfigFilename: "app.pipecd.yaml",
					},
				},
			},
		},
		apiClient: &fakeAPIClient{},
		repoMap:   make(map[string]git.Repo, 0),
		pluginRegistry: func() plugin.PluginRegistry {
			r, err := plugin.NewPluginRegistry(
				context.Background(),
				[]plugin.Plugin{
					{
						Name: "k8s",
						Cli: &fakePlugin{
							pipelineStages: []*model.PipelineStage{
								{
									Name: "K8S_CANARY_ROLLOUT",
								},
								{
									Name: "K8S_CANARY_CLEAN",
								},
								{
									Name: "K8S_PRIMARY_ROLLOUT",
								},
							},
						},
					},
					{
						Name: "wait",
						Cli: &fakePlugin{
							pipelineStages: []*model.PipelineStage{
								{
									Name: "WAIT",
								},
							},
						},
					},
				},
			)

			require.NoError(t, err)
			return r
		}(),
		gitClient: gitClient,
		pipedConfig: &config.PipedSpec{
			Repositories: []config.PipedRepository{
				{
					RepoID: "repo-id",
					Remote: "https://github.com/pipe-cd/examples.git",
					Branch: "master",
				},
			},
		},
		secretDecrypter: nil,
		workingDir:      t.TempDir(),
		logger:          zaptest.NewLogger(t),
	}

	pr.flushSnapshots(context.Background())
}

// repoRoot returns the root of the pipecd repository, which contains the examples/ directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	require.True(t, ok)
	// This file is at pkg/app/pipedv1/livestatereporter/livestatereporter_test.go,
	// so the repo root is 4 directories up.
	return filepath.Join(filepath.Dir(filename), "..", "..", "..", "..")
}

func Test_reporter_flush(t *testing.T) {
	workingDir := t.TempDir()

	const (
		repoID     = "repo-id"
		appPath    = "examples/v1/kubernetes/canary"
		configFile = "app.pipecd.yaml"
	)

	// Use the pipecd repo root as the remote — it contains the examples/ directory
	// which is synced to the pipe-cd/examples repository.
	remote := repoRoot(t)

	gitClient, err := git.NewClient()
	require.NoError(t, err)

	cfgRepo := config.PipedRepository{
		RepoID: repoID,
		Remote: remote,
		Branch: "",
	}

	repo, err := gitClient.Clone(context.Background(), cfgRepo.RepoID, cfgRepo.Remote, cfgRepo.Branch, fmt.Sprintf("%s/%s", workingDir, cfgRepo.RepoID))
	require.NoError(t, err)

	pr := &reporter{
		snapshotFlushInterval: 1 * time.Minute,
		apiClient:             &fakeAPIClient{},
		pluginRegistry: func() plugin.PluginRegistry {
			r, err := plugin.NewPluginRegistry(
				context.Background(),
				[]plugin.Plugin{
					{
						Name: "k8s",
						Cli: &fakePlugin{
							pipelineStages: []*model.PipelineStage{
								{
									Name: "K8S_CANARY_ROLLOUT",
								},
								{
									Name: "K8S_CANARY_CLEAN",
								},
								{
									Name: "K8S_PRIMARY_ROLLOUT",
								},
							},
						},
					},
					{
						Name: "wait",
						Cli: &fakePlugin{
							pipelineStages: []*model.PipelineStage{
								{
									Name: "WAIT",
								},
							},
						},
					},
				},
			)

			require.NoError(t, err)
			return r
		}(),
		gitClient: gitClient,
		pipedConfig: &config.PipedSpec{
			Repositories: []config.PipedRepository{
				{
					RepoID: repoID,
					Remote: remote,
					Branch: "",
				},
			},
		},
		secretDecrypter: nil,
		workingDir:      workingDir,
		logger:          zaptest.NewLogger(t),
	}

	app := &model.Application{
		Id:   "app-id",
		Name: "app-name",
		GitPath: &model.ApplicationGitPath{
			Repo: &model.ApplicationGitRepository{
				Id:     repoID,
				Remote: remote,
				Branch: "",
			},
			Path:           appPath,
			ConfigFilename: configFile,
		},
	}

	err = pr.flush(context.Background(), app, repo)
	assert.NoError(t, err)
	matches, err := filepath.Glob(filepath.Join(workingDir, "app-*"))
	require.NoError(t, err)
	assert.Empty(t, matches)
}

type failingLivestatePlugin struct {
	fakePlugin
	err error
}

func (p *failingLivestatePlugin) GetLivestate(ctx context.Context, in *livestate.GetLivestateRequest, opts ...grpc.CallOption) (*livestate.GetLivestateResponse, error) {
	return nil, p.err
}

type failingAPIClient struct {
	fakeAPIClient
	reportLiveStateErr error
	reportSyncStateErr error
}

func (f *failingAPIClient) ReportApplicationLiveState(ctx context.Context, req *pipedservice.ReportApplicationLiveStateRequest, opts ...grpc.CallOption) (*pipedservice.ReportApplicationLiveStateResponse, error) {
	if f.reportLiveStateErr != nil {
		return nil, f.reportLiveStateErr
	}
	return &pipedservice.ReportApplicationLiveStateResponse{}, nil
}

func (f *failingAPIClient) ReportApplicationSyncState(ctx context.Context, req *pipedservice.ReportApplicationSyncStateRequest, opts ...grpc.CallOption) (*pipedservice.ReportApplicationSyncStateResponse, error) {
	if f.reportSyncStateErr != nil {
		return nil, f.reportSyncStateErr
	}
	return &pipedservice.ReportApplicationSyncStateResponse{}, nil
}

func Test_reporter_flush_RemovesTempDirOnError(t *testing.T) {
	const (
		repoID     = "repo-id"
		appPath    = "examples/v1/kubernetes/canary"
		configFile = "app.pipecd.yaml"
	)

	remote := repoRoot(t)
	gitClient, err := git.NewClient()
	require.NoError(t, err)

	repo, err := gitClient.Clone(context.Background(), repoID, remote, "", filepath.Join(t.TempDir(), repoID))
	require.NoError(t, err)

	newRegistry := func(t *testing.T, k8sCli pluginapi.PluginClient) plugin.PluginRegistry {
		t.Helper()
		r, err := plugin.NewPluginRegistry(
			context.Background(),
			[]plugin.Plugin{
				{Name: "k8s", Cli: k8sCli},
				{
					Name: "wait",
					Cli: &fakePlugin{
						pipelineStages: []*model.PipelineStage{{Name: "WAIT"}},
					},
				},
			},
		)
		require.NoError(t, err)
		return r
	}

	k8sStages := []*model.PipelineStage{
		{Name: "K8S_CANARY_ROLLOUT"},
		{Name: "K8S_CANARY_CLEAN"},
		{Name: "K8S_PRIMARY_ROLLOUT"},
	}
	boom := errors.New("boom")

	tests := []struct {
		name      string
		appPath   string
		apiClient apiClient
		k8sCli    pluginapi.PluginClient
		wantErr   error
	}{
		{
			name:      "deploy source error",
			appPath:   "does/not/exist",
			apiClient: &fakeAPIClient{},
			k8sCli:    &fakePlugin{pipelineStages: k8sStages},
			wantErr:   os.ErrNotExist,
		},
		{
			name:      "plugin get livestate error",
			appPath:   appPath,
			apiClient: &fakeAPIClient{},
			k8sCli: &failingLivestatePlugin{
				fakePlugin: fakePlugin{pipelineStages: k8sStages},
				err:        boom,
			},
			wantErr: boom,
		},
		{
			name:      "report live state error",
			appPath:   appPath,
			apiClient: &failingAPIClient{reportLiveStateErr: boom},
			k8sCli:    &fakePlugin{pipelineStages: k8sStages},
			wantErr:   boom,
		},
		{
			name:      "report sync state error",
			appPath:   appPath,
			apiClient: &failingAPIClient{reportSyncStateErr: boom},
			k8sCli:    &fakePlugin{pipelineStages: k8sStages},
			wantErr:   boom,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			workingDir := t.TempDir()
			pr := &reporter{
				snapshotFlushInterval: 1 * time.Minute,
				apiClient:             tc.apiClient,
				pluginRegistry:        newRegistry(t, tc.k8sCli),
				gitClient:             gitClient,
				pipedConfig: &config.PipedSpec{
					Repositories: []config.PipedRepository{{RepoID: repoID, Remote: remote}},
				},
				workingDir: workingDir,
				logger:     zaptest.NewLogger(t),
			}
			app := &model.Application{
				Id:   "app-id",
				Name: "app-name",
				GitPath: &model.ApplicationGitPath{
					Repo:           &model.ApplicationGitRepository{Id: repoID, Remote: remote},
					Path:           tc.appPath,
					ConfigFilename: configFile,
				},
			}

			err := pr.flush(context.Background(), app, repo)
			require.ErrorIs(t, err, tc.wantErr)

			entries, err := os.ReadDir(workingDir)
			require.NoError(t, err)
			assert.Empty(t, entries)
		})
	}
}

func Benchmark_reporter_flushSnapshots(b *testing.B) {
	gitClient, err := git.NewClient()
	require.NoError(b, err)

	pr := &reporter{
		snapshotFlushInterval: 1 * time.Minute,
		appLister: &fakeAPILister{
			apps: func() []*model.Application {
				apps := make([]*model.Application, 0, 100)
				for range 100 {
					apps = append(apps, &model.Application{
						Id:   "app-id",
						Name: "app-name",
						GitPath: &model.ApplicationGitPath{
							Repo: &model.ApplicationGitRepository{
								Id:     "repo-id",
								Remote: "https://github.com/pipe-cd/examples.git",
								Branch: "master",
							},
							Path:           "kubernetes/canary",
							ConfigFilename: "app.pipecd.yaml",
						},
					})
				}

				return apps
			}(),
		},
		apiClient: &fakeAPIClient{},
		pluginRegistry: func() plugin.PluginRegistry {
			r, err := plugin.NewPluginRegistry(
				context.Background(),
				[]plugin.Plugin{
					{
						Name: "k8s",
						Cli: &fakePlugin{
							pipelineStages: []*model.PipelineStage{
								{
									Name: "K8S_CANARY_ROLLOUT",
								},
								{
									Name: "K8S_CANARY_CLEAN",
								},
								{
									Name: "K8S_PRIMARY_ROLLOUT",
								},
							},
						},
					},
					{
						Name: "wait",
						Cli: &fakePlugin{
							pipelineStages: []*model.PipelineStage{
								{
									Name: "WAIT",
								},
							},
						},
					},
				},
			)

			require.NoError(b, err)
			return r
		}(),
		gitClient: gitClient,
		repoMap:   make(map[string]git.Repo, 0),
		pipedConfig: &config.PipedSpec{
			Repositories: []config.PipedRepository{
				{
					RepoID: "repo-id",
					Remote: "https://github.com/pipe-cd/examples.git",
					Branch: "master",
				},
			},
		},
		secretDecrypter: nil,
		workingDir:      b.TempDir(),
		logger:          zaptest.NewLogger(b),
	}

	for range b.N {
		pr.flushSnapshots(context.Background())
	}
}
