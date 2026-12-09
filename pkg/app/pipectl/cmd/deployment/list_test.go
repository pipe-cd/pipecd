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

package deployment

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListCommandFlagUsage(t *testing.T) {
	root := &command{}
	cmd := newListCommand(root)

	testcases := []struct {
		flag     string
		expected string
	}{
		{
			flag:     "status",
			expected: "The list of deployment statuses to filter. (DEPLOYMENT_PENDING|DEPLOYMENT_PLANNED|DEPLOYMENT_RUNNING|DEPLOYMENT_ROLLING_BACK|DEPLOYMENT_SUCCESS|DEPLOYMENT_FAILURE|DEPLOYMENT_CANCELLED)",
		},
		{
			flag:     "app-id",
			expected: "The list of application ids to filter.",
		},
		{
			flag:     "app-kind",
			expected: "The list of application kinds to filter. (KUBERNETES|TERRAFORM|LAMBDA|CLOUDRUN|ECS)",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.flag, func(t *testing.T) {
			flag := cmd.Flags().Lookup(tc.flag)
			require.NotNil(t, flag)
			assert.Equal(t, tc.expected, flag.Usage)
		})
	}
}

func TestListCommandFlagUsageIsStable(t *testing.T) {
	first := newListCommand(&command{}).Flags().Lookup("app-kind").Usage
	for i := 0; i < 20; i++ {
		assert.Equal(t, first, newListCommand(&command{}).Flags().Lookup("app-kind").Usage)
	}
}
