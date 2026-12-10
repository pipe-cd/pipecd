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

package config

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeployTargetConfig_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	boolPtr := func(v bool) *bool { return &v }

	tests := []struct {
		name    string
		input   string
		want    DeployTargetConfig
		wantErr bool
	}{
		{
			name:  "default driftDetectionEnabled when omitted",
			input: `{}`,
			want: DeployTargetConfig{
				DriftDetectionEnabled: boolPtr(true),
			},
		},
		{
			name:  "explicit driftDetectionEnabled false is preserved",
			input: `{"driftDetectionEnabled": false}`,
			want: DeployTargetConfig{
				DriftDetectionEnabled: boolPtr(false),
			},
		},
		{
			name:  "vars and explicit driftDetectionEnabled true",
			input: `{"vars": ["image_id=ami-abc123", "image_id_list=[\"ami-abc123\",\"ami-def456\"]"], "driftDetectionEnabled": true}`,
			want: DeployTargetConfig{
				Vars:                  []string{"image_id=ami-abc123", `image_id_list=["ami-abc123","ami-def456"]`},
				DriftDetectionEnabled: boolPtr(true),
			},
		},
		{
			name:    "invalid field type returns error",
			input:   `{"vars": 123}`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got DeployTargetConfig
			err := json.Unmarshal([]byte(tc.input), &got)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestApplicationConfigSpec_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    ApplicationConfigSpec
		wantErr bool
	}{
		{
			name:  "empty config uses zero values",
			input: `{}`,
			want:  ApplicationConfigSpec{},
		},
		{
			name: "full application config spec",
			input: `{
                "workspace": "prod",
                "terraformVersion": "1.9.5",
                "vars": ["region=ap-south-1"],
                "varFiles": ["prod.tfvars"],
                "commandFlags": {
                    "shared": ["-no-color"],
                    "init": ["-upgrade"],
                    "plan": ["-detailed-exitcode"],
                    "apply": ["-auto-approve"]
                },
                "commandEnvs": {
                    "shared": ["TF_LOG=INFO"],
                    "init": ["TF_PLUGIN_CACHE_DIR=/tmp/cache"],
                    "plan": ["TF_VAR_env=prod"],
                    "apply": ["TF_IN_AUTOMATION=true"]
                }
            }`,
			want: ApplicationConfigSpec{
				Workspace:        "prod",
				TerraformVersion: "1.9.5",
				Vars:             []string{"region=ap-south-1"},
				VarFiles:         []string{"prod.tfvars"},
				CommandFlags: TerraformCommandFlags{
					Shared: []string{"-no-color"},
					Init:   []string{"-upgrade"},
					Plan:   []string{"-detailed-exitcode"},
					Apply:  []string{"-auto-approve"},
				},
				CommandEnvs: TerraformCommandEnvs{
					Shared: []string{"TF_LOG=INFO"},
					Init:   []string{"TF_PLUGIN_CACHE_DIR=/tmp/cache"},
					Plan:   []string{"TF_VAR_env=prod"},
					Apply:  []string{"TF_IN_AUTOMATION=true"},
				},
			},
		},
		{
			name:    "invalid field type returns error",
			input:   `{"workspace": 123}`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got ApplicationConfigSpec
			err := json.Unmarshal([]byte(tc.input), &got)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTerraformPlanStageOptions_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    TerraformPlanStageOptions
		wantErr bool
	}{
		{
			name:  "default exitOnNoChanges is false",
			input: `{}`,
			want:  TerraformPlanStageOptions{ExitOnNoChanges: false},
		},
		{
			name:  "explicit exitOnNoChanges true",
			input: `{"exitOnNoChanges": true}`,
			want:  TerraformPlanStageOptions{ExitOnNoChanges: true},
		},
		{
			name:    "invalid field type returns error",
			input:   `{"exitOnNoChanges": "yes"}`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got TerraformPlanStageOptions
			err := json.Unmarshal([]byte(tc.input), &got)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
