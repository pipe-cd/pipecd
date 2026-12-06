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

package planpreview

import (
	"context"
	"errors"
	"fmt"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

var _ sdk.PlanPreviewPlugin[lambdaconfig.PluginConfig, lambdaconfig.DeployTargetConfig, lambdaconfig.ApplicationSpec] = (*Plugin)(nil)

// Plugin implements sdk.PlanPreviewPlugin for AWS Lambda.
type Plugin struct{}

// GetPlanPreview computes the unified YAML diff between the running and target LambdaFunction manifests.
func (p *Plugin) GetPlanPreview(
	_ context.Context,
	_ *lambdaconfig.PluginConfig,
	dts []*sdk.DeployTarget[lambdaconfig.DeployTargetConfig],
	input *sdk.GetPlanPreviewInput[lambdaconfig.ApplicationSpec],
) (*sdk.GetPlanPreviewResponse, error) {
	if len(dts) == 0 {
		return nil, errors.New("no deploy target configured")
	}

	targetDS := input.Request.TargetDeploymentSource
	targetAppCfg, err := targetDS.AppConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to load target app config: %w", err)
	}

	targetFM, err := provider.LoadFunctionManifest(targetDS.ApplicationDirectory, targetAppCfg.Spec.Input.FunctionManifestFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load target function manifest: %w", err)
	}

	runningDS := input.Request.RunningDeploymentSource
	var runningFM *provider.FunctionManifest
	if runningDS.CommitHash != "" {
		runningAppCfg, err := runningDS.AppConfig()
		if err != nil {
			return nil, fmt.Errorf("failed to load running app config: %w", err)
		}
		fm, err := provider.LoadFunctionManifest(runningDS.ApplicationDirectory, runningAppCfg.Spec.Input.FunctionManifestFile)
		if err != nil {
			return nil, fmt.Errorf("failed to load running function manifest: %w", err)
		}
		runningFM = &fm
	}

	diffStr, err := diffManifests(runningFM, &targetFM)
	if err != nil {
		return nil, fmt.Errorf("failed to diff function manifests: %w", err)
	}

	return toResponse(dts[0].Name, diffStr), nil
}
