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
	"fmt"
	"io"
	"time"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"go.uber.org/zap"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

type metadataStore interface {
	GetDeploymentPluginMetadata(ctx context.Context, key string) (string, bool, error)
	PutDeploymentPluginMetadata(ctx context.Context, key, value string) error
	PutStageMetadataMulti(ctx context.Context, metadata map[string]string) error
}

func rolloutVersionMetadataKey(functionName string) string {
	return fmt.Sprintf("%s-rollout", functionName)
}

func originalTrafficMetadataKey(runningCommitHash string) string {
	return fmt.Sprintf("original-traffic-%s", runningCommitHash)
}

func promoteTrafficMetadataKey(runningCommitHash string) string {
	return fmt.Sprintf("latest-promote-traffic-%s", runningCommitHash)
}

func loadManagedManifest(
	lp sdk.StageLogPersister,
	ds sdk.DeploymentSource[lambdaconfig.ApplicationSpec],
	dep sdk.Deployment,
) (provider.FunctionManifest, bool) {
	appCfg, err := ds.AppConfig()
	if err != nil {
		lp.Errorf("Failed to load application config: %v", err)
		return provider.FunctionManifest{}, false
	}

	lp.Infof("Loading lambda function manifest at commit %s", ds.CommitHash)
	fm, err := provider.LoadFunctionManifest(ds.ApplicationDirectory, appCfg.Spec.Input.FunctionManifestFile)
	if err != nil {
		lp.Errorf("Failed to load lambda function manifest: %v", err)
		return provider.FunctionManifest{}, false
	}

	provider.InjectManagementTags(&fm, dep.PipedID, dep.ApplicationID, ds.CommitHash)
	lp.Infof("Successfully loaded lambda function manifest at commit %s", ds.CommitHash)
	return fm, true
}

func createOrUpdateFunction(
	ctx context.Context,
	lp sdk.StageLogPersister,
	client provider.Client,
	fm provider.FunctionManifest,
	prepareZip func(context.Context, provider.SourceCode) (io.Reader, error),
	create bool,
) error {
	if fm.Spec.ImageURI != "" || fm.Spec.S3Bucket != "" {
		if create {
			return client.CreateFunction(ctx, fm)
		}
		return client.UpdateFunction(ctx, fm)
	}

	zipReader, err := prepareZip(ctx, fm.Spec.SourceCode)
	if err != nil {
		lp.Errorf("Failed to prepare zip from Lambda function source (%s): %v", fm.Spec.SourceCode.Git, err)
		return err
	}
	if create {
		return client.CreateFunctionFromSource(ctx, fm, zipReader)
	}
	return client.UpdateFunctionFromSource(ctx, fm, zipReader)
}

func buildAndPublish(
	ctx context.Context,
	lp sdk.StageLogPersister,
	logger *zap.Logger,
	client provider.Client,
	fm provider.FunctionManifest,
	prepareZip func(context.Context, provider.SourceCode) (io.Reader, error),
	retryAttempts int,
	retryInterval time.Duration,
) (string, bool) {
	found, err := client.IsFunctionExist(ctx, fm.Spec.Name)
	if err != nil {
		lp.Errorf("Unable to validate function name %s: %v", fm.Spec.Name, err)
		return "", false
	}

	if err := createOrUpdateFunction(ctx, lp, client, fm, prepareZip, !found); err != nil {
		if found {
			lp.Errorf("Failed to update lambda function %s: %v", fm.Spec.Name, err)
		} else {
			lp.Errorf("Failed to create lambda function %s: %v", fm.Spec.Name, err)
		}
		return "", false
	}

	lp.Info("Waiting to update lambda function in progress...")
	start := time.Now()
	var version string
	err = retryConstant(ctx, retryAttempts, retryInterval, func() error {
		v, err := client.PublishFunction(ctx, fm)
		if err != nil {
			logger.Error("Failed to publish new version for Lambda function", zap.Error(err))
			return err
		}
		version = v
		return nil
	})
	if err != nil {
		lp.Errorf("Failed to commit new version for Lambda function %s: %v", fm.Spec.Name, err)
		return "", false
	}

	lp.Infof("Successfully committed new version (v%s) for Lambda function %s after duration %v", version, fm.Spec.Name, time.Since(start))
	return version, true
}

func saveOriginalTrafficConfig(
	ctx context.Context,
	lp sdk.StageLogPersister,
	mdStore metadataStore,
	client provider.Client,
	fm provider.FunctionManifest,
	runningCommitHash string,
) (provider.RoutingTrafficConfig, bool, error) {
	trafficCfg, err := client.GetTrafficConfig(ctx, fm)
	if err != nil {
		return nil, false, err
	}

	// Preserve the initial pre-deployment snapshot across retries so resuming after an alias
	// update does not overwrite the original rollback target with the candidate traffic config.
	key := originalTrafficMetadataKey(runningCommitHash)
	_, found, err := mdStore.GetDeploymentPluginMetadata(ctx, key)
	if err != nil {
		lp.Errorf("Unable to read original traffic config for rollback: %v", err)
		return nil, true, err
	}
	if found {
		return trafficCfg, true, nil
	}

	encoded, err := trafficCfg.Encode()
	if err != nil {
		lp.Errorf("Unable to encode current traffic config for rollback: %v", err)
		return nil, true, err
	}
	if err := mdStore.PutDeploymentPluginMetadata(ctx, key, encoded); err != nil {
		lp.Errorf("Unable to store current traffic config for rollback: %v", err)
		return nil, true, err
	}
	return trafficCfg, true, nil
}

func configureTrafficRouting(trafficCfg provider.RoutingTrafficConfig, version string, percent int) bool {
	primary, ok := trafficCfg[provider.TrafficPrimaryVersionKeyName]
	if !ok {
		return false
	}
	trafficCfg[provider.TrafficPrimaryVersionKeyName] = provider.VersionTraffic{
		Version: version,
		Percent: float64(percent),
	}
	if primary.Version != version {
		trafficCfg[provider.TrafficSecondaryVersionKeyName] = provider.VersionTraffic{
			Version: primary.Version,
			Percent: float64(100 - percent),
		}
	} else if secondary, ok := trafficCfg[provider.TrafficSecondaryVersionKeyName]; ok {
		trafficCfg[provider.TrafficSecondaryVersionKeyName] = provider.VersionTraffic{
			Version: secondary.Version,
			Percent: float64(100 - percent),
		}
	}
	return true
}

func retryConstant(ctx context.Context, maxAttempts int, interval time.Duration, fn func() error) error {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	var err error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if ctx.Err() != nil {
			if err != nil {
				return err
			}
			return ctx.Err()
		}
		err = fn()
		if err == nil {
			return nil
		}
		if attempt == maxAttempts-1 {
			break
		}
		if interval > 0 {
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return err
			case <-timer.C:
			}
		}
	}
	return err
}
