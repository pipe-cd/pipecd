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
	"io"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

func (p *Plugin) executeRollbackStage(
	ctx context.Context,
	input *sdk.ExecuteStageInput[lambdaconfig.ApplicationSpec],
	dt *sdk.DeployTarget[lambdaconfig.DeployTargetConfig],
) sdk.StageStatus {
	lp := input.Client.LogPersister()

	runningSource := input.Request.RunningDeploymentSource
	if runningSource.CommitHash == "" {
		lp.Error("Unable to determine the last deployed commit to rollback. It seems this is the first deployment.")
		return sdk.StageStatusFailure
	}

	fm, ok := loadManagedManifest(lp, runningSource, input.Request.Deployment)
	if !ok {
		return sdk.StageStatusFailure
	}

	client, err := p.getClient(dt, input.Logger)
	if err != nil {
		lp.Errorf("Unable to create Lambda client for target %s: %v", dt.Name, err)
		return sdk.StageStatusFailure
	}

	if !rollbackFunction(ctx, lp, input.Client, client, fm, runningSource.CommitHash, p.getPrepareZip()) {
		return sdk.StageStatusFailure
	}

	return sdk.StageStatusSuccess
}

func rollbackFunction(
	ctx context.Context,
	lp sdk.StageLogPersister,
	mdStore metadataStore,
	client provider.Client,
	fm provider.FunctionManifest,
	runningCommitHash string,
	prepareZip func(context.Context, provider.SourceCode) (io.Reader, error),
) bool {
	lp.Infof("Start rolling back the lambda function: %s to previous state", fm.Spec.Name)

	if err := createOrUpdateFunction(ctx, lp, client, fm, prepareZip, false); err != nil {
		lp.Errorf("Unable to rollback Lambda function %s configuration: %v", fm.Spec.Name, err)
		return false
	}
	lp.Infof("Rolled back the lambda function %s configuration", fm.Spec.Name)

	promotedTrafficData, promotedFound, err := mdStore.GetDeploymentPluginMetadata(ctx, promoteTrafficMetadataKey(runningCommitHash))
	if err != nil {
		lp.Errorf("Failed to read promoted traffic config from metadata store: %v", err)
		return false
	}
	if !promotedFound {
		lp.Info("Traffic routing has not been changed during the deployment. No traffic rollback needed.")
		return true
	}

	originalTrafficData, originalFound, err := mdStore.GetDeploymentPluginMetadata(ctx, originalTrafficMetadataKey(runningCommitHash))
	if err != nil {
		lp.Errorf("Failed to read original traffic config from metadata store: %v", err)
		return false
	}
	if !originalFound {
		lp.Errorf("Unable to prepare original traffic config to rollback Lambda function %s", fm.Spec.Name)
		return false
	}

	var originalTrafficCfg provider.RoutingTrafficConfig
	if err := originalTrafficCfg.Decode([]byte(originalTrafficData)); err != nil {
		lp.Errorf("Unable to decode original traffic config for Lambda function %s: %v", fm.Spec.Name, err)
		return false
	}

	var promotedTrafficCfg provider.RoutingTrafficConfig
	if err := promotedTrafficCfg.Decode([]byte(promotedTrafficData)); err != nil {
		lp.Errorf("Unable to decode promoted traffic config for Lambda function %s: %v", fm.Spec.Name, err)
		return false
	}

	switch len(originalTrafficCfg) {
	case 2:
		if err := client.UpdateTrafficConfig(ctx, fm, originalTrafficCfg); err != nil {
			lp.Errorf("Failed to rollback original traffic config for Lambda function %s: %v", fm.Spec.Name, err)
			return false
		}
		lp.Successf("Successfully rolled back Lambda function %s traffic config", fm.Spec.Name)
		return true
	case 1:
		primary, ok := originalTrafficCfg[provider.TrafficPrimaryVersionKeyName]
		if !ok || primary.Percent != 100 {
			lp.Error("Unable to prepare original traffic config: invalid original traffic config stored")
			return false
		}

		// Reset secondary weight to 0% so AWS Lambda drops the candidate routing split cleanly.
		if !configureTrafficRouting(promotedTrafficCfg, primary.Version, 100) {
			lp.Errorf("Unable to prepare traffic config to rollback Lambda function %s: cannot reset promoted version", fm.Spec.Name)
			return false
		}

		if err := client.UpdateTrafficConfig(ctx, fm, promotedTrafficCfg); err != nil {
			lp.Errorf("Failed to rollback original traffic config for Lambda function %s: %v", fm.Spec.Name, err)
			return false
		}
		lp.Successf("Successfully rolled back Lambda function %s traffic config to version %s", fm.Spec.Name, primary.Version)
		return true
	default:
		lp.Error("Unable to prepare original traffic config: invalid original traffic config stored")
		return false
	}
}
