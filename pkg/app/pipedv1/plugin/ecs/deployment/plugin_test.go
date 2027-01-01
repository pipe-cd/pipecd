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
	"testing"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	ecsconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/ecs/config"
)

func TestECSPlugin_ExecuteStage_NoDeployTarget(t *testing.T) {
	t.Parallel()

	for _, stage := range []string{StageECSSync, StageECSRollback} {
		t.Run(stage, func(t *testing.T) {
			t.Parallel()

			p := &ECSPlugin{}
			got, err := p.ExecuteStage(context.Background(), nil, nil, &sdk.ExecuteStageInput[ecsconfig.ECSApplicationSpec]{
				Request: sdk.ExecuteStageRequest[ecsconfig.ECSApplicationSpec]{
					StageName: stage,
				},
				Client: sdk.NewClient(nil, "ecs", "app-id", "stage-id", &fakeLogPersister{}, nil),
				Logger: zap.NewNop(),
			})

			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, sdk.StageStatusFailure, got.Status)
		})
	}
}
