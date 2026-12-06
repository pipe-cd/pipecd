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

func (p *Plugin) executeSyncStage(
	ctx context.Context,
	input *sdk.ExecuteStageInput[lambdaconfig.ApplicationSpec],
	dt *sdk.DeployTarget[lambdaconfig.DeployTargetConfig],
) sdk.StageStatus {
	lp := input.Client.LogPersister()

	fm, ok := loadManagedManifest(lp, input.Request.TargetDeploymentSource, input.Request.Deployment)
	if !ok {
		return sdk.StageStatusFailure
	}

	client, err := p.getClient(dt, input.Logger)
	if err != nil {
		lp.Errorf("Unable to create Lambda client for target %s: %v", dt.Name, err)
		return sdk.StageStatusFailure
	}

	attempts, interval := p.getRetryConfig()
	if !syncFunction(
		ctx,
		lp,
		input.Logger,
		input.Client,
		client,
		fm,
		input.Request.RunningDeploymentSource.CommitHash,
		p.getPrepareZip(),
		attempts,
		interval,
	) {
		return sdk.StageStatusFailure
	}

	return sdk.StageStatusSuccess
}

func syncFunction(
	ctx context.Context,
	lp sdk.StageLogPersister,
	logger *zap.Logger,
	mdStore metadataStore,
	client provider.Client,
	fm provider.FunctionManifest,
	runningCommitHash string,
	prepareZip func(context.Context, provider.SourceCode) (io.Reader, error),
	retryAttempts int,
	retryInterval time.Duration,
) bool {
	lp.Info("Start applying the lambda function manifest")

	version, ok := buildAndPublish(ctx, lp, logger, client, fm, prepareZip, retryAttempts, retryInterval)
	if !ok {
		lp.Errorf("Failed to build new version for Lambda function %s", fm.Spec.Name)
		return false
	}

	trafficCfg, found, err := saveOriginalTrafficConfig(ctx, lp, mdStore, client, fm, runningCommitHash)
	if errors.Is(err, provider.ErrNotFound) {
		if err := client.CreateTrafficConfig(ctx, fm, version); err != nil {
			lp.Errorf("Failed to create traffic routing for Lambda function %s (version: %s): %v", fm.Spec.Name, version, err)
			return false
		}
		lp.Infof("Successfully applied the lambda function manifest (version: v%s)", version)
		return true
	}
	if err != nil {
		if !found {
			lp.Errorf("Failed to prepare traffic routing for Lambda function %s: %v", fm.Spec.Name, err)
		}
		return false
	}

	if !configureTrafficRouting(trafficCfg, version, 100) {
		lp.Errorf("Failed to prepare traffic routing for Lambda function %s", fm.Spec.Name)
		return false
	}

	encoded, err := trafficCfg.Encode()
	if err != nil {
		lp.Errorf("Unable to encode updated traffic config for rollback: %v", err)
		return false
	}
	if err := mdStore.PutDeploymentPluginMetadata(ctx, promoteTrafficMetadataKey(runningCommitHash), encoded); err != nil {
		lp.Errorf("Unable to store updated traffic config for rollback: %v", err)
		return false
	}

	if err := client.UpdateTrafficConfig(ctx, fm, trafficCfg); err != nil {
		lp.Errorf("Failed to update traffic routing for Lambda function %s (version: %s): %v", fm.Spec.Name, version, err)
		return false
	}

	lp.Successf("Successfully applied the manifest for Lambda function %s version (v%s)", fm.Spec.Name, version)
	return true
}
