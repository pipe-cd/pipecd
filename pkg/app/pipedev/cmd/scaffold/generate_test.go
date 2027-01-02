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
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPlugin(t *testing.T) {
	t.Parallel()

	const module = "example.com/my-plugin"

	tests := []struct {
		name         string
		kind         string // stage if empty
		plugin       string
		module       string
		stages       []string
		wantStages   []stage
		wantRollback *stage
		wantErr      string
	}{
		{
			name:       "the default stage is named after the plugin",
			plugin:     "my-plugin",
			module:     module,
			wantStages: []stage{{Name: "MY_PLUGIN_RUN", ConstName: "stageMyPluginRun", Method: "executeMyPluginRun", File: "my_plugin_run_stage.go"}},
		},
		{
			name:   "stages keep the given order",
			plugin: "my-plugin",
			module: module,
			stages: []string{"RUN_TEST", "CHECK2"},
			wantStages: []stage{
				{Name: "RUN_TEST", ConstName: "stageRunTest", Method: "executeRunTest", File: "run_test_stage.go"},
				{Name: "CHECK2", ConstName: "stageCheck2", Method: "executeCheck2", File: "check2_stage.go"},
			},
		},
		{
			name:         "a deployment plugin gets a sync stage and a rollback stage",
			kind:         kindDeployment,
			plugin:       "my-plugin",
			module:       module,
			wantStages:   []stage{{Name: "MY_PLUGIN_SYNC", ConstName: "stageMyPluginSync", Method: "executeMyPluginSync", File: "my_plugin_sync_stage.go"}},
			wantRollback: &stage{Name: "MY_PLUGIN_ROLLBACK", ConstName: "stageMyPluginRollback", Method: "executeMyPluginRollback", File: "my_plugin_rollback_stage.go"},
		},
		{
			name:    "kind is unknown",
			kind:    "livestate",
			plugin:  "my-plugin",
			module:  module,
			wantErr: `invalid kind "livestate"`,
		},
		{
			name:    "plugin name has a path separator",
			plugin:  "../plugin",
			module:  module,
			wantErr: `invalid plugin name "../plugin"`,
		},
		{
			name:    "plugin name ends with a dash",
			plugin:  "my-plugin-",
			module:  module,
			wantErr: `invalid plugin name "my-plugin-"`,
		},
		{
			name:    "module path has a line break",
			plugin:  "my-plugin",
			module:  "example.com/plugin\nreplace x => y",
			wantErr: "malformed module path",
		},
		{
			name:    "module path is a package of the standard library",
			plugin:  "my-plugin",
			module:  "plugin",
			wantErr: "malformed module path",
		},
		{
			name:    "stage name is empty",
			plugin:  "my-plugin",
			module:  module,
			stages:  []string{"MY_STAGE", ""},
			wantErr: `invalid stage name ""`,
		},
		{
			name:    "stage name has an empty word",
			plugin:  "my-plugin",
			module:  module,
			stages:  []string{"MY__STAGE"},
			wantErr: `invalid stage name "MY__STAGE"`,
		},
		{
			name:    "stage name ends with a line break",
			plugin:  "my-plugin",
			module:  module,
			stages:  []string{"MY_STAGE\n"},
			wantErr: "invalid stage name",
		},
		{
			name:    "the same stage is given twice",
			plugin:  "my-plugin",
			module:  module,
			stages:  []string{"MY_STAGE", "MY_STAGE"},
			wantErr: `duplicate stage "MY_STAGE"`,
		},
		{
			name:    "two stages generate the same identifier",
			plugin:  "my-plugin",
			module:  module,
			stages:  []string{"A1", "A_1"},
			wantErr: `stages "A1" and "A_1" would generate the same Go identifier`,
		},
		{
			name:    "a stage is named like the rollback stage",
			kind:    kindDeployment,
			plugin:  "my-plugin",
			module:  module,
			stages:  []string{"MY_PLUGIN_ROLLBACK"},
			wantErr: `stage "MY_PLUGIN_ROLLBACK" clashes with the rollback stage "MY_PLUGIN_ROLLBACK"`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p, err := newPlugin(cmp.Or(tc.kind, kindStage), tc.plugin, tc.module, tc.stages)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantStages, p.Stages)
			assert.Equal(t, tc.wantRollback, p.Rollback)
		})
	}
}

func TestGenerate(t *testing.T) {
	t.Parallel()

	files := generateFiles(t, kindStage, "MY_PREPARE", "MY_CHECK")

	assert.Len(t, files, 7)
	assert.Contains(t, string(files["go.mod"]), "module example.com/my-plugin\n")
	assert.Contains(t, string(files["my_prepare_stage.go"]), "func (p *plugin) executeMyPrepare(")
	assert.Contains(t, string(files["my_check_stage.go"]), "func (p *plugin) executeMyCheck(")

	// The generated plugin also compiles with a missing or mixed up stage.
	plugin := string(files["plugin.go"])
	assert.Contains(t, plugin, `stageMyPrepare = "MY_PREPARE"`)
	assert.Contains(t, plugin, "return []string{\n\t\tstageMyPrepare,\n\t\tstageMyCheck,\n\t}")
	assert.Contains(t, plugin, "case stageMyCheck:\n\t\treturn &sdk.ExecuteStageResponse{\n\t\t\tStatus: p.executeMyCheck(ctx, input),")

	// Without the quotes, YAML reads names like yes and NULL as other types.
	readme := string(files["README.md"])
	assert.Contains(t, readme, `- name: "my-plugin"`)
	assert.Contains(t, readme, `- name: "MY_PREPARE"`)
}

func TestGenerateDeployment(t *testing.T) {
	t.Parallel()

	files := generateFiles(t, kindDeployment, "MY_PREPARE", "MY_APPLY")

	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	assert.ElementsMatch(t, []string{
		"go.mod",
		"main.go",
		"README.md",
		"config/config.go",
		"deployment/plugin.go",
		"deployment/pipeline.go",
		"deployment/pipeline_test.go",
		"deployment/my_prepare_stage.go",
		"deployment/my_apply_stage.go",
		"deployment/my_plugin_rollback_stage.go",
	}, paths)

	plugin := string(files["deployment/plugin.go"])
	assert.Contains(t, plugin, "return []string{\n\t\tstageMyPrepare,\n\t\tstageMyApply,\n\t\tstageMyPluginRollback,\n\t}")
	assert.Contains(t, plugin, "case stageMyPluginRollback:\n\t\treturn &sdk.ExecuteStageResponse{\n\t\t\tStatus: p.executeMyPluginRollback(ctx, dts, input),")

	// A quick sync runs the first stage, which can be wrong with several stages.
	const quickSyncTODO = "// TODO: quick sync defaults to the first stage"
	pipeline := string(files["deployment/pipeline.go"])
	assert.Contains(t, pipeline, "Name:               stageMyPrepare,")
	assert.Contains(t, pipeline, quickSyncTODO)
	assert.NotContains(t, string(generateFiles(t, kindDeployment)["deployment/pipeline.go"]), quickSyncTODO)

	// There is nothing to roll back to on the first deployment.
	const guard = `if input.Request.RunningDeploymentSource.CommitHash == "" {`
	assert.Contains(t, string(files["deployment/my_plugin_rollback_stage.go"]), guard)
	assert.NotContains(t, string(files["deployment/my_apply_stage.go"]), guard)
	assert.Contains(t, string(files["deployment/my_apply_stage.go"]), "TargetDeploymentSource")
	assert.Contains(t, string(files["main.go"]), `"example.com/my-plugin/deployment"`)
	assert.Contains(t, string(files["README.md"]), `"my-plugin": {}`)
}

func TestWrite(t *testing.T) {
	t.Parallel()

	files := map[string][]byte{
		"go.mod":           []byte("module example.com/my-plugin\n"),
		"config/config.go": []byte("package config\n"),
	}

	tests := []struct {
		name     string
		existing string
		wantErr  string
	}{
		{name: "the directory does not exist"},
		{name: "a freshly cloned empty repository", existing: "out/.git/HEAD"},
		{name: "the directory is not empty", existing: "out/notes.txt", wantErr: "is not empty"},
		{name: "the directory is a file", existing: "out", wantErr: "failed to read the output directory"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			if tc.existing != "" {
				path := filepath.Join(root, tc.existing)
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, nil, 0o644))
			}
			dir := filepath.Join(root, "out")

			err := write(dir, files)

			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				assert.NoFileExists(t, filepath.Join(dir, "go.mod"))
				return
			}
			require.NoError(t, err)
			for name, want := range files {
				got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
				require.NoError(t, err)
				assert.Equal(t, want, got)
			}
		})
	}
}

// The wait plugin stands in for the official plugins, Dependabot updates it.
func TestGoModMatchesTheWaitPlugin(t *testing.T) {
	t.Parallel()

	wait, err := os.ReadFile("../../../pipedv1/plugin/wait/go.mod")
	require.NoError(t, err)

	_, versions, _ := strings.Cut(string(generateFiles(t, kindStage)["go.mod"]), "\n\n")
	for _, line := range strings.Split(strings.TrimSpace(versions), "\n") {
		assert.Contains(t, string(wait), strings.TrimPrefix(line, "require ")+"\n", "update templates/go.mod.tmpl")
	}
}

// The in-tree SDK shows that an SDK change breaks the templates before the SDK
// is released.
func TestGeneratedPluginBuilds(t *testing.T) {
	t.Parallel()

	inTreeSDK, err := filepath.Abs("../../../../plugin/sdk")
	require.NoError(t, err)

	tests := []struct {
		name   string
		kind   string
		stages []string
		sdk    string
	}{
		{name: "default stage", kind: kindStage},
		{name: "stages named like files that Go treats specially", kind: kindStage, stages: []string{"RUN_TEST", "RUN_LINUX_ARM64", "PLUGIN", "MAIN"}, sdk: inTreeSDK},
		{name: "in-tree SDK", kind: kindStage, sdk: inTreeSDK},
		{name: "deployment plugin", kind: kindDeployment},
		{name: "deployment plugin with stages named like its files", kind: kindDeployment, stages: []string{"PIPELINE", "PIPELINE_TEST", "PLUGIN", "RUN_TEST"}, sdk: inTreeSDK},
		{name: "deployment plugin with the in-tree SDK", kind: kindDeployment, sdk: inTreeSDK},
	}
	// Not parallel, so that they share the build cache.
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if testing.Short() && tc.sdk == "" {
				t.Skip("skipping published SDK build in -short mode")
			}
			dir := t.TempDir()
			require.NoError(t, write(dir, generateFiles(t, tc.kind, tc.stages...)))

			run := func(args ...string) {
				cmd := exec.Command("go", args...)
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				require.NoError(t, err, string(out))
			}
			if tc.sdk != "" {
				run("mod", "edit", "-replace=github.com/pipe-cd/piped-plugin-sdk-go="+tc.sdk)
			}
			run("mod", "tidy")
			run("vet", "./...")
			run("test", "./...")
		})
	}
}

func generateFiles(t *testing.T, kind string, stages ...string) map[string][]byte {
	t.Helper()

	p, err := newPlugin(kind, "my-plugin", "example.com/my-plugin", stages)
	require.NoError(t, err)
	files, err := p.generate()
	require.NoError(t, err)
	return files
}
