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

package scaffold

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pipe-cd/pipecd/pkg/cli"
)

func TestInit(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantFiles []string
		wantErr   string
	}{
		{
			name:      "default stage and directory",
			args:      []string{"--name", "my-plugin", "--module", "example.com/my-plugin"},
			wantFiles: []string{"my-plugin/go.mod", "my-plugin/my_plugin_run_stage.go"},
		},
		{
			name:      "stages and output directory are set",
			args:      []string{"--name", "my-plugin", "--module", "example.com/my-plugin", "--stages", "MY_PREPARE,MY_CHECK", "--output-dir", "out"},
			wantFiles: []string{"out/go.mod", "out/my_prepare_stage.go", "out/my_check_stage.go"},
		},
		{
			name:      "deployment plugin",
			args:      []string{"--kind", "deployment", "--name", "my-plugin", "--module", "example.com/my-plugin"},
			wantFiles: []string{"my-plugin/config/config.go", "my-plugin/deployment/plugin.go", "my-plugin/deployment/my_plugin_sync_stage.go", "my-plugin/deployment/my_plugin_rollback_stage.go"},
		},
		{
			name:    "invalid kind",
			args:    []string{"--kind", "Deployment", "--name", "my-plugin", "--module", "example.com/my-plugin"},
			wantErr: `invalid kind "Deployment"`,
		},
		{
			name:    "stages are separated by a space",
			args:    []string{"--name", "my-plugin", "--module", "example.com/my-plugin", "--stages", "MY_PREPARE", "MY_CHECK"},
			wantErr: "unexpected arguments [MY_CHECK] (hint: separate --stages with commas",
		},
		{
			name:    "invalid name",
			args:    []string{"--name", "My Plugin", "--module", "example.com/my-plugin"},
			wantErr: "invalid plugin name",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			cmd := NewCommand()
			cli.NewApp("pipedev", "").AddCommands(cmd)
			cmd.Root().SetArgs(append([]string{"init"}, tc.args...))

			err := cmd.Execute()

			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				files, err := filepath.Glob("*")
				require.NoError(t, err)
				assert.Empty(t, files)
				return
			}
			require.NoError(t, err)
			for _, f := range tc.wantFiles {
				assert.FileExists(t, f)
			}
		})
	}
}
