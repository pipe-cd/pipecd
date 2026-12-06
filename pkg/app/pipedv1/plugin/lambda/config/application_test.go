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

func TestApplicationSpec_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "omitted input applies default function manifest file",
			raw:  `{}`,
			want: "function.yaml",
		},
		{
			name: "empty input applies default function manifest file",
			raw:  `{"input":{}}`,
			want: "function.yaml",
		},
		{
			name: "explicit function manifest file",
			raw:  `{"input":{"functionManifestFile":"custom/fn.yaml"}}`,
			want: "custom/fn.yaml",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got ApplicationSpec
			require.NoError(t, json.Unmarshal([]byte(tc.raw), &got))
			assert.Equal(t, tc.want, got.Input.FunctionManifestFile)
		})
	}
}

func TestDeploymentInput_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want DeploymentInput
	}{
		{
			name: "default function manifest file",
			raw:  `{}`,
			want: DeploymentInput{
				FunctionManifestFile: "function.yaml",
			},
		},
		{
			name: "custom function manifest file",
			raw:  `{"functionManifestFile":"lambda/my-fn.yaml"}`,
			want: DeploymentInput{
				FunctionManifestFile: "lambda/my-fn.yaml",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got DeploymentInput
			require.NoError(t, json.Unmarshal([]byte(tc.raw), &got))
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestPromoteStageOptions_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		want    int
		wantErr bool
	}{
		{
			name: "numeric percentage",
			raw:  `{"percent":50}`,
			want: 50,
		},
		{
			name: "string percentage with suffix",
			raw:  `{"percent":"25%"}`,
			want: 25,
		},
		{
			name: "string percentage without suffix",
			raw:  `{"percent":"100"}`,
			want: 100,
		},
		{
			name:    "out of range high",
			raw:     `{"percent":101}`,
			wantErr: true,
		},
		{
			name:    "out of range negative",
			raw:     `{"percent":-1}`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got PromoteStageOptions
			err := json.Unmarshal([]byte(tc.raw), &got)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.Percent.Int())
		})
	}
}
