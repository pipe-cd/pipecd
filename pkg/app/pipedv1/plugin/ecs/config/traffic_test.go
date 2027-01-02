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

	"github.com/pipe-cd/piped-plugin-sdk-go/unit"
)

func TestPercentages(t *testing.T) {
	tests := []struct {
		name        string
		opts        ECSTrafficRoutingStageOptions
		wantPrimary int
		wantCanary  int
	}{
		{
			name:        "default: neither set returns 100/0",
			opts:        ECSTrafficRoutingStageOptions{},
			wantPrimary: 100,
			wantCanary:  0,
		},
		{
			name:        "primary set to 80",
			opts:        ECSTrafficRoutingStageOptions{Primary: unit.Percentage{Number: 80}},
			wantPrimary: 80,
			wantCanary:  20,
		},
		{
			name:        "canary set to 30",
			opts:        ECSTrafficRoutingStageOptions{Canary: unit.Percentage{Number: 30}},
			wantPrimary: 70,
			wantCanary:  30,
		},
		{
			name:        "primary set to 100",
			opts:        ECSTrafficRoutingStageOptions{Primary: unit.Percentage{Number: 100}},
			wantPrimary: 100,
			wantCanary:  0,
		},
		{
			name:        "canary set to 100",
			opts:        ECSTrafficRoutingStageOptions{Canary: unit.Percentage{Number: 100}},
			wantPrimary: 0,
			wantCanary:  100,
		},
		{
			name:        "primary takes precedence when both set",
			opts:        ECSTrafficRoutingStageOptions{Primary: unit.Percentage{Number: 60}, Canary: unit.Percentage{Number: 30}},
			wantPrimary: 60,
			wantCanary:  40,
		},
		{
			name:        "primary out of range (0) falls through to canary",
			opts:        ECSTrafficRoutingStageOptions{Primary: unit.Percentage{Number: 0}, Canary: unit.Percentage{Number: 40}},
			wantPrimary: 60,
			wantCanary:  40,
		},
		{
			name:        "primary out of range (>100) falls through to canary",
			opts:        ECSTrafficRoutingStageOptions{Primary: unit.Percentage{Number: 101}, Canary: unit.Percentage{Number: 40}},
			wantPrimary: 60,
			wantCanary:  40,
		},
		{
			name:        "canary out of range (0) returns default",
			opts:        ECSTrafficRoutingStageOptions{Canary: unit.Percentage{Number: 0}},
			wantPrimary: 100,
			wantCanary:  0,
		},
		{
			name:        "canary out of range (>100) returns default",
			opts:        ECSTrafficRoutingStageOptions{Canary: unit.Percentage{Number: 101}},
			wantPrimary: 100,
			wantCanary:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPrimary, gotCanary := tt.opts.Percentages()
			if gotPrimary != tt.wantPrimary || gotCanary != tt.wantCanary {
				t.Errorf("Percentages() = (%d, %d), want (%d, %d)", gotPrimary, gotCanary, tt.wantPrimary, tt.wantCanary)
			}
		})
	}
}

func TestECSTrafficRoutingStageOptions_Unmarshal(t *testing.T) {
	tests := []struct {
		config      string
		wantPrimary int
		wantCanary  int
	}{
		{config: `{"canary": 20}`, wantPrimary: 80, wantCanary: 20},
		{config: `{"canary": "20%"}`, wantPrimary: 80, wantCanary: 20},
		{config: `{"primary": "80"}`, wantPrimary: 80, wantCanary: 20},
		{config: `{"primary": "100%"}`, wantPrimary: 100, wantCanary: 0},
	}
	for _, tt := range tests {
		t.Run(tt.config, func(t *testing.T) {
			var opts ECSTrafficRoutingStageOptions
			if err := json.Unmarshal([]byte(tt.config), &opts); err != nil {
				t.Fatalf("failed to unmarshal %s: %v", tt.config, err)
			}
			gotPrimary, gotCanary := opts.Percentages()
			if gotPrimary != tt.wantPrimary || gotCanary != tt.wantCanary {
				t.Errorf("Percentages() = (%d, %d), want (%d, %d)", gotPrimary, gotCanary, tt.wantPrimary, tt.wantCanary)
			}
		})
	}
}
