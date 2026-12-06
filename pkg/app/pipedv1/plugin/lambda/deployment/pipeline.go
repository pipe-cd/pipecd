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
	"errors"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
)

// ErrRollbackRequiresStages is returned when rollback is requested without any pipeline stage.
var ErrRollbackRequiresStages = errors.New("rollback requires at least one stage")

const (
	// StageLambdaSync represents the quick-sync Lambda deployment stage.
	StageLambdaSync = "LAMBDA_SYNC"
	// StageLambdaCanaryRollout deploys and publishes a new Lambda version without shifting traffic.
	StageLambdaCanaryRollout = "LAMBDA_CANARY_ROLLOUT"
	// StageLambdaPromote shifts traffic on the Service alias to the rolled-out version.
	StageLambdaPromote = "LAMBDA_PROMOTE"
	// StageLambdaRollback restores the previous Lambda configuration and alias routing weights.
	StageLambdaRollback = "LAMBDA_ROLLBACK"
)

var allStages = []string{
	StageLambdaSync,
	StageLambdaCanaryRollout,
	StageLambdaPromote,
	StageLambdaRollback,
}

const (
	stageLambdaSyncDescription          = "Sync AWS Lambda function with manifest and route 100% traffic"
	stageLambdaCanaryRolloutDescription = "Roll out and publish a new Lambda function version"
	stageLambdaPromoteDescription       = "Promote rolled-out Lambda version to receive configured traffic"
	stageLambdaRollbackDescription      = "Rollback AWS Lambda function and traffic routing to previous version"
)

func buildQuickSyncPipeline(autoRollback bool) []sdk.QuickSyncStage {
	out := []sdk.QuickSyncStage{
		{
			Name:        StageLambdaSync,
			Description: stageLambdaSyncDescription,
			Rollback:    false,
		},
	}

	if autoRollback {
		out = append(out, sdk.QuickSyncStage{
			Name:        StageLambdaRollback,
			Description: stageLambdaRollbackDescription,
			Rollback:    true,
		})
	}

	return out
}

func buildPipelineStages(input *sdk.BuildPipelineSyncStagesInput) ([]sdk.PipelineStage, error) {
	stages := input.Request.Stages
	out := make([]sdk.PipelineStage, 0, len(stages)+1)

	for _, s := range stages {
		out = append(out, sdk.PipelineStage{
			Name:     s.Name,
			Index:    s.Index,
			Rollback: false,
		})
	}

	if input.Request.Rollback {
		if len(stages) == 0 {
			return nil, ErrRollbackRequiresStages
		}
		minIndex := stages[0].Index
		for _, s := range stages[1:] {
			if s.Index < minIndex {
				minIndex = s.Index
			}
		}
		out = append(out, sdk.PipelineStage{
			Name:     StageLambdaRollback,
			Index:    minIndex,
			Rollback: true,
		})
	}

	return out, nil
}
