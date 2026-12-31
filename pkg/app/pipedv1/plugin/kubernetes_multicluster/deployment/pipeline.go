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

package deployment

import (
	"encoding/json"
	"errors"
	"slices"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"go.uber.org/zap"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/config"
)

const (
	// StageK8sMultiSync represents the state where
	// all resources should be synced with the Git state.
	StageK8sMultiSync = "K8S_MULTI_SYNC"
	// StageK8sMultiRollback represents the state where all deployed resources should be rollbacked.
	StageK8sMultiRollback = "K8S_MULTI_ROLLBACK"
	// StageK8sMultiCanaryRollout represents the state where the new version is deployed as CANARY to all targets.
	StageK8sMultiCanaryRollout = "K8S_MULTI_CANARY_ROLLOUT"
	// StageK8sMultiCanaryClean represents the state where all canary resources should be removed.
	StageK8sMultiCanaryClean = "K8S_MULTI_CANARY_CLEAN"
	// StageK8sMultiPrimaryRollout represents the state where the new version is promoted as PRIMARY to all targets.
	StageK8sMultiPrimaryRollout = "K8S_MULTI_PRIMARY_ROLLOUT"
	// StageK8sMultiBaselineRollout represents the state where the current version is deployed as BASELINE to all targets.
	StageK8sMultiBaselineRollout = "K8S_MULTI_BASELINE_ROLLOUT"
	// StageK8sMultiBaselineClean represents the state where all baseline resources should be removed.
	StageK8sMultiBaselineClean = "K8S_MULTI_BASELINE_CLEAN"
	// StageK8sMultiTrafficRouting represents the state where traffic is routed between variants.
	StageK8sMultiTrafficRouting = "K8S_MULTI_TRAFFIC_ROUTING"
)

var allStages = []string{
	StageK8sMultiSync,
	StageK8sMultiRollback,
	StageK8sMultiCanaryRollout,
	StageK8sMultiCanaryClean,
	StageK8sMultiPrimaryRollout,
	StageK8sMultiBaselineRollout,
	StageK8sMultiBaselineClean,
	StageK8sMultiTrafficRouting,
}

const (
	// StageDescriptionK8sMultiSync represents the description of the K8sSync stage.
	StageDescriptionK8sMultiSync = "Sync by applying all manifests"
	// StageDescriptionK8sMultiRollback represents the description of the K8sRollback stage.
	StageDescriptionK8sMultiRollback = "Rollback the deployment"
	// StageDescriptionK8sMultiCanaryRollout represents the description of the K8sCanaryRollout stage.
	StageDescriptionK8sMultiCanaryRollout = "Rollout the new version as CANARY to all targets"
	// StageDescriptionK8sMultiCanaryClean represents the description of the K8sCanaryClean stage.
	StageDescriptionK8sMultiCanaryClean = "Remove all canary resources"
	// StageDescriptionK8sMultiPrimaryRollout represents the description of the K8sPrimaryRollout stage.
	StageDescriptionK8sMultiPrimaryRollout = "Rollout the new version as PRIMARY to all targets"
	// StageDescriptionK8sMultiBaselineRollout represents the description of the K8sBaselineRollout stage.
	StageDescriptionK8sMultiBaselineRollout = "Rollout the current version as BASELINE to all targets"
	// StageDescriptionK8sMultiBaselineClean represents the description of the K8sBaselineClean stage.
	StageDescriptionK8sMultiBaselineClean = "Remove all baseline resources"
	// StageDescriptionK8sMultiTrafficRouting represents the description of the K8sTrafficRouting stage.
	StageDescriptionK8sMultiTrafficRouting = "Update traffic routing percentages for all targets"
)

var errRollbackRequiresStages = errors.New("rollback requires at least one stage")

func buildQuickSyncPipeline(autoRollback bool) []sdk.QuickSyncStage {
	out := make([]sdk.QuickSyncStage, 0, 2)

	out = append(out, sdk.QuickSyncStage{
		Name:               StageK8sMultiSync,
		Description:        StageDescriptionK8sMultiSync,
		Rollback:           false,
		Metadata:           make(map[string]string, 0),
		AvailableOperation: sdk.ManualOperationNone,
	},
	)

	if autoRollback {
		out = append(out, sdk.QuickSyncStage{
			Name:               StageK8sMultiRollback,
			Description:        StageDescriptionK8sMultiRollback,
			Rollback:           true,
			Metadata:           make(map[string]string, 0),
			AvailableOperation: sdk.ManualOperationNone,
		})
	}

	return out
}

// buildPipelineStages builds the pipeline stages with the given SDK stages.
func buildPipelineStages(input *sdk.BuildPipelineSyncStagesInput) ([]sdk.PipelineStage, error) {
	stages := input.Request.Stages
	autoRollback := input.Request.Rollback
	logger := input.Logger

	out := make([]sdk.PipelineStage, 0, len(stages)+1)

	for _, s := range stages {
		metadata, err := initialMetadata(s, logger)
		if err != nil {
			return nil, err
		}
		out = append(out, sdk.PipelineStage{
			Name:               s.Name,
			Index:              s.Index,
			Rollback:           false,
			Metadata:           metadata,
			AvailableOperation: sdk.ManualOperationNone,
		})
	}

	if autoRollback {
		if len(stages) == 0 {
			return nil, errRollbackRequiresStages
		}
		// we set the index of the rollback stage to the minimum index of all stages.
		minIndex := slices.MinFunc(stages, func(a, b sdk.StageConfig) int {
			return a.Index - b.Index
		}).Index

		out = append(out, sdk.PipelineStage{
			Name:               StageK8sMultiRollback,
			Index:              minIndex,
			Rollback:           true,
			Metadata:           make(map[string]string, 0),
			AvailableOperation: sdk.ManualOperationNone,
		})
	}

	return out, nil
}

func initialMetadata(s sdk.StageConfig, logger *zap.Logger) (map[string]string, error) {
	switch s.Name {
	case StageK8sMultiTrafficRouting:
		stageCfg := kubeconfig.K8sTrafficRoutingStageOptions{}
		if len(s.Config) > 0 {
			if err := json.Unmarshal(s.Config, &stageCfg); err != nil {
				if logger != nil {
					logger.Error("failed to unmarshal stage config", zap.Error(err))
				}
				return nil, err
			}
		}
		return map[string]string{
			sdk.MetadataKeyStageDisplay: stageCfg.DisplayString(),
		}, nil
	default:
		return make(map[string]string), nil
	}
}
