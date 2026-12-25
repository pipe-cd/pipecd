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

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadEventWatcher(t *testing.T) {
	want := &EventWatcherSpec{Events: []EventWatcherEvent{
		{
			Name: "app1-image-update",
			Replacements: []EventWatcherReplacement{
				{
					File:      "app1/deployment.yaml",
					YAMLField: "$.spec.template.spec.containers[0].image",
				},
			},
		},
		{
			Name: "app2-helm-release",
			Labels: map[string]string{
				"repoId": "repo-1",
			},
			Replacements: []EventWatcherReplacement{
				{
					File:      "app2/.pipe.yaml",
					YAMLField: "$.spec.input.helmChart.version",
				},
			},
		},
	}}

	t.Run("valid config files given", func(t *testing.T) {
		got, err := LoadEventWatcher("testdata", []string{"event-watcher.yaml"}, nil)
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("rejects replacement with both yamlField and regex", func(t *testing.T) {
		repoRoot := t.TempDir()
		pipeDir := filepath.Join(repoRoot, SharedConfigurationDirName)
		require.NoError(t, os.MkdirAll(pipeDir, 0o755))
		cfg := `apiVersion: pipecd.dev/v1beta1
kind: EventWatcher
spec:
  events:
    - name: update
      replacements:
        - file: app.yaml
          yamlField: '$.foo'
          regex: 'tag=(v[0-9]+)'
`
		cfgPath := filepath.Join(pipeDir, "event-watcher.yaml")
		require.NoError(t, os.WriteFile(cfgPath, []byte(cfg), 0o600))

		_, err := LoadEventWatcher(repoRoot, nil, nil)
		assert.EqualError(t, err, "failed to load config file "+cfgPath+`: event "update" has multiple fields`)
	})
}

func TestEventWatcherValidate(t *testing.T) {
	testcases := []struct {
		name             string
		eventWatcherSpec EventWatcherSpec
		wantErr          bool
		wantErrMsg       string
	}{
		{
			name: "no name given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Replacements: []EventWatcherReplacement{
							{
								File:      "file",
								YAMLField: "$.foo",
							},
						},
					},
				},
			},
			wantErr: true,
		},
		{
			name: "no replacements given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "no replacement file given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Replacements: []EventWatcherReplacement{
							{
								YAMLField: "$.foo",
							},
						},
					},
				},
			},
			wantErr: true,
		},
		{
			name: "no replacement field given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Replacements: []EventWatcherReplacement{
							{
								File: "file",
							},
						},
					},
				},
			},
			wantErr: true,
		},
		{
			name: "both yaml and json given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:      "file",
								YAMLField: "$.foo",
								JSONField: "$.foo",
							},
						},
					},
				},
			},
			wantErr:    true,
			wantErrMsg: `event "event-a" has multiple fields`,
		},
		{
			name: "both yaml and hcl given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:      "file",
								YAMLField: "$.foo",
								HCLField:  "$.foo",
							},
						},
					},
				},
			},
			wantErr:    true,
			wantErrMsg: `event "event-a" has multiple fields`,
		},
		{
			name: "both json and hcl given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:      "file",
								JSONField: "$.foo",
								HCLField:  "$.foo",
							},
						},
					},
				},
			},
			wantErr:    true,
			wantErrMsg: `event "event-a" has multiple fields`,
		},
		{
			name: "both yaml and regex given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:      "file",
								YAMLField: "$.foo",
								Regex:     "tag=(v[0-9]+)",
							},
						},
					},
				},
			},
			wantErr:    true,
			wantErrMsg: `event "event-a" has multiple fields`,
		},
		{
			name: "both json and regex given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:      "file",
								JSONField: "$.foo",
								Regex:     "tag=(v[0-9]+)",
							},
						},
					},
				},
			},
			wantErr:    true,
			wantErrMsg: `event "event-a" has multiple fields`,
		},
		{
			name: "both hcl and regex given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:     "file",
								HCLField: "$.foo",
								Regex:    "tag=(v[0-9]+)",
							},
						},
					},
				},
			},
			wantErr:    true,
			wantErrMsg: `event "event-a" has multiple fields`,
		},
		{
			name: "three fields given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:      "file",
								YAMLField: "$.foo",
								JSONField: "$.foo",
								Regex:     "tag=(v[0-9]+)",
							},
						},
					},
				},
			},
			wantErr:    true,
			wantErrMsg: `event "event-a" has multiple fields`,
		},
		{
			name: "second replacement has both yaml and regex",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:      "file-1",
								YAMLField: "$.foo",
							},
							{
								File:      "file-2",
								YAMLField: "$.bar",
								Regex:     "tag=(v[0-9]+)",
							},
						},
					},
				},
			},
			wantErr:    true,
			wantErrMsg: `event "event-a" has multiple fields`,
		},
		{
			name: "valid regex config given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:  "file",
								Regex: "tag=(v[0-9]+)",
							},
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "valid config given",
			eventWatcherSpec: EventWatcherSpec{
				Events: []EventWatcherEvent{
					{
						Name: "event-a",
						Replacements: []EventWatcherReplacement{
							{
								File:      "file",
								YAMLField: "$.foo",
							},
						},
					},
				},
			},
			wantErr: false,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.eventWatcherSpec.Validate()
			if tc.wantErrMsg != "" {
				assert.EqualError(t, err, tc.wantErrMsg)
				return
			}
			assert.Equal(t, tc.wantErr, err != nil)
		})
	}
}

func TestEventWatcherReplacementValidate(t *testing.T) {
	for _, tc := range []struct {
		name        string
		replacement EventWatcherReplacement
		wantErr     string
	}{
		{
			name:    "no file name",
			wantErr: "replacement has no file name",
		},
		{
			name: "JSON field",
			replacement: EventWatcherReplacement{
				File:      "file",
				JSONField: "$.image",
			},
			wantErr: "replacement has an unsupported jsonField",
		},
		{
			name: "HCL field",
			replacement: EventWatcherReplacement{
				File:     "file",
				HCLField: "image",
			},
			wantErr: "replacement has an unsupported HCLField",
		},
		{
			name: "no field",
			replacement: EventWatcherReplacement{
				File: "file",
			},
			wantErr: "replacement has no field",
		},
		{
			name: "YAML field and regex",
			replacement: EventWatcherReplacement{
				File:      "file",
				YAMLField: "$.image",
				Regex:     `image: (.+)`,
			},
		},
		{
			name: "regex",
			replacement: EventWatcherReplacement{
				File:  "file",
				Regex: `image: (.+)`,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.wantErr == "" {
				assert.NoError(t, tc.replacement.Validate())
				return
			}
			assert.EqualError(t, tc.replacement.Validate(), tc.wantErr)
		})
	}
}

func TestFilterEventWatcherFiles(t *testing.T) {
	testcases := []struct {
		name     string
		files    []string
		includes []string
		excludes []string
		want     []string
		wantErr  bool
	}{
		{
			name:    "both includes and excludes aren't given",
			files:   []string{"file-1"},
			want:    []string{"file-1"},
			wantErr: false,
		},
		{
			name:     "both includes and excludes are given",
			files:    []string{"file-1"},
			want:     []string{},
			includes: []string{"file-1"},
			excludes: []string{"file-1"},
			wantErr:  false,
		},
		{
			name:     "includes given",
			files:    []string{"file-1", "file-2", "file-3"},
			includes: []string{"file-1", "file-3"},
			want:     []string{"file-1", "file-3"},
			wantErr:  false,
		},
		{
			name:     "excludes given",
			files:    []string{"file-1", "file-2", "file-3"},
			excludes: []string{"file-1", "file-3"},
			want:     []string{"file-2"},
			wantErr:  false,
		},
		{
			name:     "includes with pattern given",
			files:    []string{"dir/file-1.yaml", "dir/file-2.yaml", "dir/file-3.yaml"},
			includes: []string{"dir/*.yaml"},
			want:     []string{"dir/file-1.yaml", "dir/file-2.yaml", "dir/file-3.yaml"},
			wantErr:  false,
		},
		{
			name:     "excludes with pattern given",
			files:    []string{"dir/file-1.yaml", "dir/file-2.yaml", "dir/file-3.yaml", "dir-2/file-1.yaml"},
			excludes: []string{"dir/*.yaml"},
			want:     []string{"dir-2/file-1.yaml"},
			wantErr:  false,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := filterEventWatcherFiles(tc.files, tc.includes, tc.excludes)
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.want, got)
		})
	}
}
