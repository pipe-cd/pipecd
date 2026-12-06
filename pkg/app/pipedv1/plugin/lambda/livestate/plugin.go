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

package livestate

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	sdk "github.com/pipe-cd/piped-plugin-sdk-go"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

const (
	resourceTypeFunction = "Lambda:Function"
	resourceTypeAlias    = "Lambda:Alias"
)

var (
	_ sdk.LivestatePlugin[lambdaconfig.PluginConfig, lambdaconfig.DeployTargetConfig, lambdaconfig.ApplicationSpec] = (*Plugin)(nil)
	_ sdk.Initializer[lambdaconfig.PluginConfig, lambdaconfig.DeployTargetConfig]                                   = (*Plugin)(nil)
)

// Plugin implements sdk.LivestatePlugin and sdk.Initializer for AWS Lambda.
type Plugin struct {
	client      provider.Client
	initialized sync.Once
}

// Initialize creates the AWS Lambda client for the configured deploy target.
func (p *Plugin) Initialize(
	_ context.Context,
	input *sdk.InitializeInput[lambdaconfig.PluginConfig, lambdaconfig.DeployTargetConfig],
) error {
	var err error
	p.initialized.Do(func() {
		if len(input.DeployTargets) != 1 {
			err = fmt.Errorf("only 1 deploy target is allowed but got %d", len(input.DeployTargets))
			return
		}
		var (
			dtName   string
			dtConfig lambdaconfig.DeployTargetConfig
		)
		for name, cfg := range input.DeployTargets {
			dtName = name
			dtConfig = cfg.Config
		}
		p.client, err = provider.DefaultRegistry().Client(dtName, dtConfig, input.Logger)
	})
	return err
}

// GetLivestate returns the current live state and sync status of the Lambda function and alias.
func (p *Plugin) GetLivestate(
	ctx context.Context,
	_ *lambdaconfig.PluginConfig,
	deployTargets []*sdk.DeployTarget[lambdaconfig.DeployTargetConfig],
	input *sdk.GetLivestateInput[lambdaconfig.ApplicationSpec],
) (*sdk.GetLivestateResponse, error) {
	if p.client == nil {
		return nil, errors.New("livestate plugin is not initialized")
	}
	if len(deployTargets) == 0 {
		return nil, errors.New("no deploy target configured")
	}

	appCfg, err := input.Request.DeploymentSource.AppConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to load application config: %w", err)
	}

	desiredFM, err := provider.LoadFunctionManifest(
		input.Request.DeploymentSource.ApplicationDirectory,
		appCfg.Spec.Input.FunctionManifestFile,
	)
	if err != nil {
		return &sdk.GetLivestateResponse{
			SyncState: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateInvalidConfig,
				ShortReason: fmt.Sprintf("Invalid function manifest: %v", err),
			},
		}, nil
	}

	fnOut, err := p.client.GetFunction(ctx, desiredFM.Spec.Name)
	if errors.Is(err, provider.ErrNotFound) {
		return &sdk.GetLivestateResponse{
			SyncState: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: fmt.Sprintf("Lambda function %s not found", desiredFM.Spec.Name),
			},
		}, nil
	}
	if err != nil {
		return &sdk.GetLivestateResponse{
			SyncState: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: fmt.Sprintf("Failed to query Lambda function: %v", err),
			},
		}, nil
	}

	var trafficCfg provider.RoutingTrafficConfig
	if tc, err := p.client.GetTrafficConfig(ctx, desiredFM); err == nil {
		trafficCfg = tc
	}

	deployTargetName := deployTargets[0].Name
	return &sdk.GetLivestateResponse{
		LiveState: sdk.ApplicationLiveState{
			Resources: buildResourceStates(fnOut, trafficCfg, deployTargetName),
		},
		SyncState: computeSyncState(fnOut, desiredFM, input.Request.DeploymentSource.CommitHash),
	}, nil
}

func buildResourceStates(fnOut *lambda.GetFunctionOutput, trafficCfg provider.RoutingTrafficConfig, deployTarget string) []sdk.ResourceState {
	if fnOut == nil || fnOut.Configuration == nil {
		return nil
	}

	fc := fnOut.Configuration
	fnARN := aws.ToString(fc.FunctionArn)
	fnName := aws.ToString(fc.FunctionName)
	healthStatus, healthDesc := functionHealthStatus(fc)

	meta := map[string]string{
		"runtime": string(fc.Runtime),
		"memory":  strconv.Itoa(int(aws.ToInt32(fc.MemorySize))),
		"timeout": strconv.Itoa(int(aws.ToInt32(fc.Timeout))),
	}
	if fc.State != "" {
		meta["state"] = string(fc.State)
	}
	if commit, ok := fnOut.Tags[provider.LabelCommitHash]; ok {
		meta["commit"] = commit
	}

	resources := []sdk.ResourceState{
		{
			ID:                fnARN,
			Name:              fnName,
			ResourceType:      resourceTypeFunction,
			ResourceMetadata:  meta,
			HealthStatus:      healthStatus,
			HealthDescription: healthDesc,
			DeployTarget:      deployTarget,
		},
	}

	if primary, ok := trafficCfg[provider.TrafficPrimaryVersionKeyName]; ok {
		aliasMeta := map[string]string{
			"primaryVersion": primary.Version,
			"primaryPercent": fmt.Sprintf("%.0f%%", primary.Percent),
		}
		if secondary, ok := trafficCfg[provider.TrafficSecondaryVersionKeyName]; ok {
			aliasMeta["secondaryVersion"] = secondary.Version
			aliasMeta["secondaryPercent"] = fmt.Sprintf("%.0f%%", secondary.Percent)
		}
		resources = append(resources, sdk.ResourceState{
			ID:               fmt.Sprintf("%s:%s", fnARN, provider.DefaultAliasName),
			ParentIDs:        []string{fnARN},
			Name:             provider.DefaultAliasName,
			ResourceType:     resourceTypeAlias,
			ResourceMetadata: aliasMeta,
			HealthStatus:     sdk.ResourceHealthStateHealthy,
			DeployTarget:     deployTarget,
		})
	}

	return resources
}

func functionHealthStatus(fc *types.FunctionConfiguration) (sdk.ResourceHealthStatus, string) {
	switch fc.State {
	case types.StateActive:
		return sdk.ResourceHealthStateHealthy, ""
	case types.StatePending, types.StateInactive, types.StateFailed:
		desc := fmt.Sprintf("Function is in %s state", fc.State)
		if fc.StateReason != nil && *fc.StateReason != "" {
			desc = fmt.Sprintf("%s: %s", desc, *fc.StateReason)
		}
		return sdk.ResourceHealthStateUnhealthy, desc
	default:
		return sdk.ResourceHealthStateUnknown, ""
	}
}

func computeSyncState(fnOut *lambda.GetFunctionOutput, desired provider.FunctionManifest, commitHash string) sdk.ApplicationSyncState {
	if fnOut == nil || fnOut.Configuration == nil {
		return sdk.ApplicationSyncState{
			Status:      sdk.ApplicationSyncStateOutOfSync,
			ShortReason: fmt.Sprintf("Lambda function %s not found", desired.Spec.Name),
		}
	}

	if commitHash != "" {
		liveCommit := fnOut.Tags[provider.LabelCommitHash]
		if liveCommit != commitHash {
			return sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: "Deployed commit does not match current commit",
				Reason:      fmt.Sprintf("deployed: %s, expected: %s", liveCommit, commitHash),
			}
		}
	}

	live := provider.ConvertToManifest(fnOut)
	if driftReason := detectConfigDrift(live.Spec, desired.Spec); driftReason != "" {
		return sdk.ApplicationSyncState{
			Status:      sdk.ApplicationSyncStateOutOfSync,
			ShortReason: "Live Lambda configuration differs from desired manifest",
			Reason:      driftReason,
		}
	}

	return sdk.ApplicationSyncState{Status: sdk.ApplicationSyncStateSynced}
}

func detectConfigDrift(live, desired provider.FunctionManifestSpec) string {
	if live.Memory != desired.Memory {
		return fmt.Sprintf("memory differs: live=%d, desired=%d", live.Memory, desired.Memory)
	}
	if live.Timeout != desired.Timeout {
		return fmt.Sprintf("timeout differs: live=%d, desired=%d", live.Timeout, desired.Timeout)
	}
	if desired.ImageURI != "" && live.ImageURI != desired.ImageURI {
		return fmt.Sprintf("image differs: live=%s, desired=%s", live.ImageURI, desired.ImageURI)
	}
	if desired.Runtime != "" && live.Runtime != desired.Runtime {
		return fmt.Sprintf("runtime differs: live=%s, desired=%s", live.Runtime, desired.Runtime)
	}
	if desired.Handler != "" && live.Handler != desired.Handler {
		return fmt.Sprintf("handler differs: live=%s, desired=%s", live.Handler, desired.Handler)
	}
	if desired.Role != "" && live.Role != desired.Role {
		return fmt.Sprintf("role differs: live=%s, desired=%s", live.Role, desired.Role)
	}
	if !maps.Equal(live.Environments, desired.Environments) {
		return "environment variables differ"
	}
	return ""
}
