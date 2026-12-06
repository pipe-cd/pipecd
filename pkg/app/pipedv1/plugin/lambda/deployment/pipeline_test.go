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
	"testing"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildQuickSyncPipeline(t *testing.T) {
	t.Parallel()

	withoutRollback := buildQuickSyncPipeline(false)
	require.Len(t, withoutRollback, 1)
	assert.Equal(t, StageLambdaSync, withoutRollback[0].Name)
	assert.False(t, withoutRollback[0].Rollback)

	withRollback := buildQuickSyncPipeline(true)
	require.Len(t, withRollback, 2)
	assert.Equal(t, StageLambdaSync, withRollback[0].Name)
	assert.Equal(t, StageLambdaRollback, withRollback[1].Name)
	assert.True(t, withRollback[1].Rollback)
}

func TestBuildPipelineStages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		stages        []sdk.StageConfig
		rollback      bool
		wantNames     []string
		wantIndexes   []int
		wantRollbacks []bool
		wantErr       error
	}{
		{
			name: "canary and promote without rollback",
			stages: []sdk.StageConfig{
				{Name: StageLambdaCanaryRollout, Index: 0},
				{Name: StageLambdaPromote, Index: 1},
			},
			rollback:      false,
			wantNames:     []string{StageLambdaCanaryRollout, StageLambdaPromote},
			wantIndexes:   []int{0, 1},
			wantRollbacks: []bool{false, false},
		},
		{
			name: "with rollback uses smallest requested index",
			stages: []sdk.StageConfig{
				{Name: StageLambdaCanaryRollout, Index: 2},
				{Name: StageLambdaPromote, Index: 5},
			},
			rollback:      true,
			wantNames:     []string{StageLambdaCanaryRollout, StageLambdaPromote, StageLambdaRollback},
			wantIndexes:   []int{2, 5, 2},
			wantRollbacks: []bool{false, false, true},
		},
		{
			name:     "rollback with no stages returns error",
			stages:   nil,
			rollback: true,
			wantErr:  ErrRollbackRequiresStages,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := buildPipelineStages(&sdk.BuildPipelineSyncStagesInput{
				Request: sdk.BuildPipelineSyncStagesRequest{
					Stages:   tc.stages,
					Rollback: tc.rollback,
				},
			})
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, len(tc.wantNames))
			for i, s := range got {
				assert.Equal(t, tc.wantNames[i], s.Name)
				assert.Equal(t, tc.wantIndexes[i], s.Index)
				assert.Equal(t, tc.wantRollbacks[i], s.Rollback)
			}
		})
	}
}
