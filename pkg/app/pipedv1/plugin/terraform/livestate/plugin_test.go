// Copyright 2025 The PipeCD Authors.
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
	"fmt"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/pipe-cd/piped-plugin-sdk-go/toolregistry/toolregistrytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/terraform/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/terraform/provider"
)

func TestMakeSyncState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		result  provider.PlanResult
		commit  string
		want    sdk.ApplicationSyncState
		wantErr bool
	}{
		{
			name: "no changes",
			result: provider.PlanResult{
				Imports:  0,
				Adds:     0,
				Changes:  0,
				Destroys: 0,
			},
			commit: "commit1",
			want: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateSynced,
				ShortReason: "",
				Reason:      "",
			},
			wantErr: false,
		},
		{
			name: "has changes",
			result: provider.PlanResult{
				Imports:    1,
				Adds:       2,
				Changes:    3,
				Destroys:   4,
				PlanOutput: "Terraform will perform the following actions:\nsome changes\nPlan: 1 to import, 2 to add, 3 to change, 4 to destroy.",
			},
			commit: "1234567890abcdef",
			want: sdk.ApplicationSyncState{
				Status:      sdk.ApplicationSyncStateOutOfSync,
				ShortReason: "There are 10 manifests that are not synced (1 imports, 2 adds, 4 deletes, 3 changes)",
				Reason: fmt.Sprintf("Diff between the defined state in Git at commit 1234567 and actual live state:\n\n" +
					"--- Actual   (LiveState)\n" +
					"+++ Expected (Git)\n\n" +
					"some changes\nPlan: 1 to import, 2 to add, 3 to change, 4 to destroy.\n"),
			},
			wantErr: false,
		},
		{
			name: "invalid plan output",
			result: provider.PlanResult{
				Imports:    1,
				Adds:       1,
				Changes:    1,
				Destroys:   1,
				PlanOutput: "<invalid plan output> Terraform will perform the following actions:",
			},
			commit:  "1234567890abcdef",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := makeSyncState(tt.result, tt.commit)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGetLivestate_ReportsTerraformErrors(t *testing.T) {
	t.Parallel()

	appDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "main.tf"), []byte(`resource "terraform_data" "example" {
  input = var.missing
}
`), 0o644))

	p := &Plugin{}
	_, err := p.GetLivestate(context.Background(), nil, []*sdk.DeployTarget[config.DeployTargetConfig]{{Name: "dt-1"}}, &sdk.GetLivestateInput[config.ApplicationConfigSpec]{
		Request: sdk.GetLivestateRequest[config.ApplicationConfigSpec]{
			DeploymentSource: sdk.DeploymentSource[config.ApplicationConfigSpec]{
				ApplicationDirectory: appDir,
				ApplicationConfig: &sdk.ApplicationConfig[config.ApplicationConfigSpec]{
					Spec: &config.ApplicationConfigSpec{TerraformVersion: "1.12.0"},
				},
			},
		},
		Client: sdk.NewClient(nil, "terraform", "app-id", "", nil, toolregistrytest.NewTestToolRegistry(t)),
		Logger: zap.NewNop(),
	})
	// Drift detection runs terraform with colors, which must not end up in the error.
	require.ErrorContains(t, err, `failed to execute 'terraform plan' (exit status 1)
Error: Reference to undeclared input variable

  on main.tf line 2, in resource "terraform_data" "example":
   2:   input = var.missing
`)
}

func TestGetLivestate_DriftDetectionDisabled(t *testing.T) {
	t.Parallel()

	disabled := false
	dts := []*sdk.DeployTarget[config.DeployTargetConfig]{
		{
			Name:   "tf-target",
			Config: config.DeployTargetConfig{DriftDetectionEnabled: &disabled},
		},
	}

	// No client or deployment source is set: a target with drift detection
	// disabled must return before any terraform command is created or run.
	p := &Plugin{}
	got, err := p.GetLivestate(context.Background(), nil, dts, &sdk.GetLivestateInput[config.ApplicationConfigSpec]{})
	assert.NoError(t, err)
	assert.Equal(t, sdk.ApplicationSyncStateUnknown, got.SyncState.Status)
	assert.Equal(t, "Drift detection is disabled for deploy target tf-target", got.SyncState.ShortReason)
}

// A plan can change the state without an action on a resource. Terraform then counts nothing,
// but the application is still out of sync.
func TestGetLivestate_OnlyStateChanges(t *testing.T) {
	t.Parallel()

	const state = `{
  "version": 4,
  "terraform_version": "1.12.0",
  "serial": 1,
  "lineage": "00000000-0000-0000-0000-000000000000",
  "outputs": {},
  "resources": [{
    "mode": "managed",
    "type": "terraform_data",
    "name": "old",
    "provider": "provider[\"terraform.io/builtin/terraform\"]",
    "instances": [{
      "schema_version": 0,
      "attributes": {"id": "web", "input": null, "output": null, "triggers_replace": null}
    }]
  }]
}`

	testcases := []struct {
		name       string
		main       string
		state      string
		wantReason string
	}{
		{
			name: "new output",
			main: `output "url" {
  value = "https://example.com"
}
`,
			wantReason: "Changes to Outputs:\n+   url = \"https://example.com\"\n",
		},
		{
			name:  "moved resource",
			state: state,
			main: `resource "terraform_data" "new" {}

moved {
  from = terraform_data.old
  to   = terraform_data.new
}
`,
			wantReason: "  # terraform_data.old has moved to terraform_data.new\n",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			appDir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(appDir, "main.tf"), []byte(tc.main), 0o644))
			if tc.state != "" {
				require.NoError(t, os.WriteFile(filepath.Join(appDir, "terraform.tfstate"), []byte(tc.state), 0o644))
			}

			p := &Plugin{}
			got, err := p.GetLivestate(context.Background(), nil, []*sdk.DeployTarget[config.DeployTargetConfig]{{Name: "dt-1"}}, &sdk.GetLivestateInput[config.ApplicationConfigSpec]{
				Request: sdk.GetLivestateRequest[config.ApplicationConfigSpec]{
					DeploymentSource: sdk.DeploymentSource[config.ApplicationConfigSpec]{
						ApplicationDirectory: appDir,
						CommitHash:           "1234567890abcdef",
						ApplicationConfig: &sdk.ApplicationConfig[config.ApplicationConfigSpec]{
							Spec: &config.ApplicationConfigSpec{TerraformVersion: "1.12.0"},
						},
					},
				},
				Client: sdk.NewClient(nil, "terraform", "app-id", "", nil, toolregistrytest.NewTestToolRegistry(t)),
				Logger: zap.NewNop(),
			})
			require.NoError(t, err)
			assert.Equal(t, sdk.ApplicationSyncStateOutOfSync, got.SyncState.Status)
			assert.Equal(t, "There are changes to the Terraform state that are not synced (no changes to the infrastructure)", got.SyncState.ShortReason)
			assert.Contains(t, got.SyncState.Reason, tc.wantReason)
		})
	}
}
