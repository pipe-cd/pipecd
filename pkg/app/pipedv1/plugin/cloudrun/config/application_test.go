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

func TestCloudRunApplicationSpec_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name     string
		initial  *CloudRunApplicationSpec
		data     string
		wantErr  bool
		expected CloudRunApplicationSpec
	}{
		{
			name: "explicit serviceManifestFile",
			data: `{"input":{"serviceManifestFile":"custom.yaml"},"quickSync":{}}`,
			expected: CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "custom.yaml",
				},
			},
		},
		{
			name: "empty object sets default serviceManifestFile",
			data: `{}`,
			expected: CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "service.yaml",
				},
			},
		},
		{
			name: "empty serviceManifestFile falls back to default",
			data: `{"input":{"serviceManifestFile":""}}`,
			expected: CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "service.yaml",
				},
			},
		},
		{
			name: "null input sets default serviceManifestFile",
			data: `{"input":null}`,
			expected: CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "service.yaml",
				},
			},
		},
		{
			name: "null json sets default serviceManifestFile",
			data: `null`,
			expected: CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "service.yaml",
				},
			},
		},
		{
			name: "empty object resets previous value to default",
			initial: &CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "existing.yaml",
				},
			},
			data: `{}`,
			expected: CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "service.yaml",
				},
			},
		},
		{
			name: "invalid JSON syntax returns error without mutating spec",
			initial: &CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "existing.yaml",
				},
			},
			data:    `{invalid}`,
			wantErr: true,
			expected: CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "existing.yaml",
				},
			},
		},
		{
			name: "wrong field type returns error without mutating spec",
			initial: &CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "existing.yaml",
				},
			},
			data:    `{"input":{"serviceManifestFile":123}}`,
			wantErr: true,
			expected: CloudRunApplicationSpec{
				Input: CloudRunDeploymentInput{
					ServiceManifestFile: "existing.yaml",
				},
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got CloudRunApplicationSpec
			if tc.initial != nil {
				got = *tc.initial
			}

			err := json.Unmarshal([]byte(tc.data), &got)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestCloudRunDeployTargetConfig_JSON(t *testing.T) {
	t.Parallel()

	t.Run("marshal omits empty credentialsFile", func(t *testing.T) {
		t.Parallel()

		cfg := CloudRunDeployTargetConfig{
			Project: "my-gcp-project",
			Region:  "asia-northeast1",
		}
		got, err := json.Marshal(cfg)
		require.NoError(t, err)
		assert.JSONEq(t, `{"project":"my-gcp-project","region":"asia-northeast1"}`, string(got))
	})

	t.Run("marshal includes credentialsFile when set", func(t *testing.T) {
		t.Parallel()

		cfg := CloudRunDeployTargetConfig{
			Project:         "my-gcp-project",
			Region:          "asia-northeast1",
			CredentialsFile: "/path/to/sa.json",
		}
		got, err := json.Marshal(cfg)
		require.NoError(t, err)
		assert.JSONEq(t, `{"project":"my-gcp-project","region":"asia-northeast1","credentialsFile":"/path/to/sa.json"}`, string(got))
	})

	t.Run("unmarshal populates all fields", func(t *testing.T) {
		t.Parallel()

		var got CloudRunDeployTargetConfig
		err := json.Unmarshal([]byte(`{"project":"my-gcp-project","region":"asia-northeast1","credentialsFile":"/path/to/sa.json"}`), &got)
		require.NoError(t, err)
		assert.Equal(t, CloudRunDeployTargetConfig{
			Project:         "my-gcp-project",
			Region:          "asia-northeast1",
			CredentialsFile: "/path/to/sa.json",
		}, got)
	})
}
