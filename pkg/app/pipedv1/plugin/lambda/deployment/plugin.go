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

package deployment

import (
	"context"
	"errors"
	"io"
	"time"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"go.uber.org/zap"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

var _ sdk.DeploymentPlugin[lambdaconfig.PluginConfig, lambdaconfig.DeployTargetConfig, lambdaconfig.ApplicationSpec] = (*Plugin)(nil)

// ErrUnsupportedStage is returned when an unknown stage name is requested.
var ErrUnsupportedStage = errors.New("unsupported stage")

// Plugin implements sdk.DeploymentPlugin for AWS Lambda.
type Plugin struct {
	clientFactory func(name string, cfg lambdaconfig.DeployTargetConfig, logger *zap.Logger) (provider.Client, error)
	prepareZip    func(ctx context.Context, src provider.SourceCode) (io.Reader, error)
	retryAttempts int
	retryInterval time.Duration
}

func (p *Plugin) getClient(dt *sdk.DeployTarget[lambdaconfig.DeployTargetConfig], logger *zap.Logger) (provider.Client, error) {
	if p.clientFactory != nil {
		return p.clientFactory(dt.Name, dt.Config, logger)
	}
	return provider.DefaultRegistry().Client(dt.Name, dt.Config, logger)
}

func (p *Plugin) getPrepareZip() func(ctx context.Context, src provider.SourceCode) (io.Reader, error) {
	if p.prepareZip != nil {
		return p.prepareZip
	}
	return provider.PrepareZipFromSource
}

func (p *Plugin) getRetryConfig() (int, time.Duration) {
	attempts := p.retryAttempts
	if attempts <= 0 {
		attempts = provider.RequestRetryTime
	}
	interval := p.retryInterval
	if interval <= 0 {
		interval = provider.RetryIntervalDuration
	}
	return attempts, interval
}

// FetchDefinedStages returns the list of stages supported by the Lambda plugin.
func (p *Plugin) FetchDefinedStages() []string {
	return allStages
}

// BuildQuickSyncStages builds the stage list for a quick-sync Lambda deployment.
func (p *Plugin) BuildQuickSyncStages(
	_ context.Context,
	_ *lambdaconfig.PluginConfig,
	input *sdk.BuildQuickSyncStagesInput,
) (*sdk.BuildQuickSyncStagesResponse, error) {
	return &sdk.BuildQuickSyncStagesResponse{
		Stages: buildQuickSyncPipeline(input.Request.Rollback),
	}, nil
}

// BuildPipelineSyncStages builds the stage list for a pipeline-sync Lambda deployment.
func (p *Plugin) BuildPipelineSyncStages(
	_ context.Context,
	_ *lambdaconfig.PluginConfig,
	input *sdk.BuildPipelineSyncStagesInput,
) (*sdk.BuildPipelineSyncStagesResponse, error) {
	stages, err := buildPipelineStages(input)
	if err != nil {
		return nil, err
	}
	return &sdk.BuildPipelineSyncStagesResponse{
		Stages: stages,
	}, nil
}

// ExecuteStage runs the requested Lambda deployment stage.
func (p *Plugin) ExecuteStage(
	ctx context.Context,
	_ *lambdaconfig.PluginConfig,
	deployTargets []*sdk.DeployTarget[lambdaconfig.DeployTargetConfig],
	input *sdk.ExecuteStageInput[lambdaconfig.ApplicationSpec],
) (*sdk.ExecuteStageResponse, error) {
	lp := input.Client.LogPersister()
	if len(deployTargets) == 0 {
		lp.Error("No deploy target configured for Lambda plugin")
		return &sdk.ExecuteStageResponse{Status: sdk.StageStatusFailure}, nil
	}

	dt := deployTargets[0]
	switch input.Request.StageName {
	case StageLambdaSync:
		return &sdk.ExecuteStageResponse{Status: p.executeSyncStage(ctx, input, dt)}, nil
	case StageLambdaCanaryRollout:
		return &sdk.ExecuteStageResponse{Status: p.executeCanaryRolloutStage(ctx, input, dt)}, nil
	case StageLambdaPromote:
		return &sdk.ExecuteStageResponse{Status: p.executePromoteStage(ctx, input, dt)}, nil
	case StageLambdaRollback:
		return &sdk.ExecuteStageResponse{Status: p.executeRollbackStage(ctx, input, dt)}, nil
	default:
		return nil, ErrUnsupportedStage
	}
}

// DetermineVersions extracts deployable artifact versions from the target function manifest.
func (p *Plugin) DetermineVersions(
	_ context.Context,
	_ *lambdaconfig.PluginConfig,
	input *sdk.DetermineVersionsInput[lambdaconfig.ApplicationSpec],
) (*sdk.DetermineVersionsResponse, error) {
	appCfg, err := input.Request.DeploymentSource.AppConfig()
	if err != nil {
		input.Logger.Error("failed to load application config", zap.Error(err))
		return nil, err
	}

	fm, err := provider.LoadFunctionManifest(
		input.Request.DeploymentSource.ApplicationDirectory,
		appCfg.Spec.Input.FunctionManifestFile,
	)
	if err != nil {
		input.Logger.Error("failed to load lambda function manifest", zap.Error(err))
		return nil, err
	}

	versions, err := determineVersions(fm)
	if err != nil {
		input.Logger.Error("failed to determine lambda versions", zap.Error(err))
		return nil, err
	}

	return &sdk.DetermineVersionsResponse{
		Versions: versions,
	}, nil
}

// DetermineStrategy selects PipelineSync when the function artifact changes, and QuickSync otherwise.
func (p *Plugin) DetermineStrategy(
	_ context.Context,
	_ *lambdaconfig.PluginConfig,
	input *sdk.DetermineStrategyInput[lambdaconfig.ApplicationSpec],
) (*sdk.DetermineStrategyResponse, error) {
	targetCfg, err := input.Request.TargetDeploymentSource.AppConfig()
	if err != nil {
		input.Logger.Error("failed to load target application config", zap.Error(err))
		return nil, err
	}

	targetFM, err := provider.LoadFunctionManifest(
		input.Request.TargetDeploymentSource.ApplicationDirectory,
		targetCfg.Spec.Input.FunctionManifestFile,
	)
	if err != nil {
		input.Logger.Error("failed to load target lambda function manifest", zap.Error(err))
		return nil, err
	}

	if input.Request.RunningDeploymentSource.ApplicationDirectory == "" {
		return &sdk.DetermineStrategyResponse{
			Strategy: sdk.SyncStrategyPipelineSync,
			Summary:  "Sync with the specified pipeline (no running deployment source)",
		}, nil
	}

	runningCfg, err := input.Request.RunningDeploymentSource.AppConfig()
	if err != nil {
		input.Logger.Warn("failed to load running application config, falling back to pipeline sync", zap.Error(err))
		return &sdk.DetermineStrategyResponse{
			Strategy: sdk.SyncStrategyPipelineSync,
			Summary:  "Sync with the specified pipeline (unable to load running application config)",
		}, nil
	}

	runningFM, err := provider.LoadFunctionManifest(
		input.Request.RunningDeploymentSource.ApplicationDirectory,
		runningCfg.Spec.Input.FunctionManifestFile,
	)
	if err != nil {
		input.Logger.Warn("failed to load running lambda function manifest, falling back to pipeline sync", zap.Error(err))
		return &sdk.DetermineStrategyResponse{
			Strategy: sdk.SyncStrategyPipelineSync,
			Summary:  "Sync with the specified pipeline (unable to load running function manifest)",
		}, nil
	}

	return determineStrategy(runningFM, targetFM), nil
}
