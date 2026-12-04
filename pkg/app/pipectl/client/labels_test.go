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

package client

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLabels(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name    string
		labels  []string
		want    map[string]string
		wantErr bool
	}{
		{
			name:   "no labels",
			labels: nil,
			want:   map[string]string{},
		},
		{
			name:   "valid labels",
			labels: []string{"env:prod", "team:backend"},
			want:   map[string]string{"env": "prod", "team": "backend"},
		},
		{
			name:   "value containing a colon",
			labels: []string{"url:http://example.com"},
			want:   map[string]string{"url": "http://example.com"},
		},
		{
			name:   "empty value",
			labels: []string{"env:"},
			want:   map[string]string{"env": ""},
		},
		{
			name:    "equals sign instead of colon",
			labels:  []string{"env=prod"},
			wantErr: true,
		},
		{
			name:    "missing value",
			labels:  []string{"env"},
			wantErr: true,
		},
		{
			name:    "empty key",
			labels:  []string{":prod"},
			wantErr: true,
		},
		{
			name:    "one malformed label among valid ones",
			labels:  []string{"env:prod", "team"},
			wantErr: true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseLabels(tc.labels)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
