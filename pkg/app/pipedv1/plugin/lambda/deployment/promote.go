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
	"encoding/json"
	"errors"
	"strconv"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"go.uber.org/zap"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

const promotePercentageMetadataKey = "promote-percentage"

func (p *Plugin) executePromoteStage(
	ctx context.Context,
	input *sdk.ExecuteStageInput[lambdaconfig.ApplicationSpec],
	dt *sdk.DeployTarget[lambdaconfig.DeployTargetConfig],
) sdk.StageStatus {
	lp := input.Client.LogPersister()

	if len(input.Request.StageConfig) == 0 {
		lp.Errorf("Malformed configuration for stage %s: missing stage options", input.Request.StageName)
		return sdk.StageStatusFailure
	}
	var options lambdaconfig.PromoteStageOptions
	if err := json.Unmarshal(input.Request.StageConfig, &options); err != nil {
		lp.Errorf("Failed to parse stage options for %s: %v", input.Request.StageName, err)
		return sdk.StageStatusFailure
	}

	fm, ok := loadManagedManifest(lp, input.Request.TargetDeploymentSource, input.Request.Deployment)
	if !ok {
		return sdk.StageStatusFailure
	}

	client, err := p.getClient(dt, input.Logger)
	if err != nil {
		lp.Errorf("Unable to create Lambda client for target %s: %v", dt.Name, err)
		return sdk.StageStatusFailure
	}

	if !promoteFunction(ctx, lp, input.Logger, input.Client, client, fm, input.Request.RunningDeploymentSource.CommitHash, options) {
		return sdk.StageStatusFailure
	}

	return sdk.StageStatusSuccess
}

func promoteFunction(
	ctx context.Context,
	lp sdk.StageLogPersister,
	logger *zap.Logger,
	mdStore metadataStore,
	client provider.Client,
	fm provider.FunctionManifest,
	runningCommitHash string,
	options lambdaconfig.PromoteStageOptions,
) bool {
	lp.Infof("Start promote new version of the lambda function: %s", fm.Spec.Name)

	metadata := map[string]string{
		promotePercentageMetadataKey: strconv.Itoa(options.Percent.Int()),
	}
	if err := mdStore.PutStageMetadataMulti(ctx, metadata); err != nil {
		logger.Error("failed to save routing percentage to stage metadata", zap.Error(err))
	}

	version, ok, err := mdStore.GetDeploymentPluginMetadata(ctx, rolloutVersionMetadataKey(fm.Spec.Name))
	if err != nil {
		lp.Errorf("Failed to read rollout version metadata for Lambda function %s: %v", fm.Spec.Name, err)
		return false
	}
	if !ok {
		lp.Errorf("Unable to prepare version to promote for Lambda function %s: Not found", fm.Spec.Name)
		return false
	}

	trafficCfg, err := client.GetTrafficConfig(ctx, fm)
	if errors.Is(err, provider.ErrNotFound) {
		if options.Percent.Int() != 100 {
			lp.Error("No previous version available to handle traffic, new version has to get 100 percent of traffic")
			return false
		}
		if err := client.CreateTrafficConfig(ctx, fm, version); err != nil {
			lp.Errorf("Failed to create traffic routing for Lambda function %s (version: %s): %v", fm.Spec.Name, version, err)
			return false
		}
		lp.Successf("Successfully routed all traffic to Lambda function %s (version v%s)", fm.Spec.Name, version)
		return true
	}
	if err != nil {
		lp.Errorf("Failed to prepare traffic routing for Lambda function %s: %v", fm.Spec.Name, err)
		return false
	}

	if !configureTrafficRouting(trafficCfg, version, options.Percent.Int()) {
		lp.Errorf("Failed to prepare traffic routing for Lambda function %s", fm.Spec.Name)
		return false
	}

	promoteTrafficCfgData, err := trafficCfg.Encode()
	if err != nil {
		lp.Errorf("Unable to encode promote traffic config for rollback: %v", err)
		return false
	}
	if err := mdStore.PutDeploymentPluginMetadata(ctx, promoteTrafficMetadataKey(runningCommitHash), promoteTrafficCfgData); err != nil {
		lp.Errorf("Unable to store promote traffic config for rollback: %v", err)
		return false
	}

	if err := client.UpdateTrafficConfig(ctx, fm, trafficCfg); err != nil {
		lp.Errorf("Failed to update traffic routing for Lambda function %s (version: %s): %v", fm.Spec.Name, version, err)
		return false
	}

	lp.Successf("Successfully promoted version (v%s) of Lambda function %s to handle %s of traffic", version, fm.Spec.Name, options.Percent.String())
	return true
}
