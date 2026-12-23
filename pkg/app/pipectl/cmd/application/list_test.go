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

package application

import "testing"

func TestParseApplicationLabelFilters(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		raw     []string
		want    map[string]string
		wantErr bool
	}{
		{name: "empty", raw: nil, want: map[string]string{}},
		{name: "pairs", raw: []string{"env:prod", "team:backend"}, want: map[string]string{"env": "prod", "team": "backend"}},
		{name: "trim space", raw: []string{" env:prod ", " team : backend "}, want: map[string]string{"env": "prod", "team": "backend"}},
		{name: "value contains colon", raw: []string{"url:https://example.com"}, want: map[string]string{"url": "https://example.com"}},
		{name: "equals is not a separator", raw: []string{"env=prod"}, wantErr: true},
		{name: "missing value separator", raw: []string{"env"}, wantErr: true},
		{name: "empty key", raw: []string{":prod"}, wantErr: true},
		{name: "one bad entry rejects the whole list", raw: []string{"env:prod", "team"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseApplicationLabelFilters(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseApplicationLabelFilters(%v) error = nil", tt.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseApplicationLabelFilters(%v) error = %v", tt.raw, err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("parseApplicationLabelFilters(%v) = %v, want %v", tt.raw, got, tt.want)
			}
			for k, v := range tt.want {
				if got[k] != v {
					t.Fatalf("parseApplicationLabelFilters(%v)[%q] = %q, want %q", tt.raw, k, got[k], v)
				}
			}
		})
	}
}

