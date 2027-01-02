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

func TestApplicationConfigSpec_UnmarshalJSONFromInput(t *testing.T) {
	t.Parallel()

	want := ApplicationConfigSpec{
		Workspace:        "dev",
		TerraformVersion: "1.5.7",
		Vars:             []string{"project=pipecd"},
		VarFiles:         []string{"dev.tfvars"},
		CommandFlags:     TerraformCommandFlags{Plan: []string{"-parallelism=5"}},
	}

	testcases := []struct {
		name string
		data string
	}{
		{
			name: "fields at the top level",
			data: `{"workspace": "dev", "terraformVersion": "1.5.7", "vars": ["project=pipecd"], "varFiles": ["dev.tfvars"], "commandFlags": {"plan": ["-parallelism=5"]}}`,
		},
		{
			name: "fields under input as written by pipectl migrate",
			data: `{"input": {"workspace": "dev", "terraformVersion": "1.5.7", "vars": ["project=pipecd"], "varFiles": ["dev.tfvars"], "commandFlags": {"plan": ["-parallelism=5"]}}}`,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got ApplicationConfigSpec
			require.NoError(t, json.Unmarshal([]byte(tc.data), &got))
			assert.Equal(t, want, got)
		})
	}
}
