// Copyright 2025 The PipeCD Authors.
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

	"github.com/pipe-cd/piped-plugin-sdk-go/unit"
)

func TestDetermineKubernetesTrafficRoutingMethod(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  *KubernetesTrafficRouting
		want KubernetesTrafficRoutingMethod
	}{
		{
			name: "nil config should return pod selector method",
			cfg:  nil,
			want: KubernetesTrafficRoutingMethodPodSelector,
		},
		{
			name: "empty method should return pod selector method",
			cfg: &KubernetesTrafficRouting{
				Method: "",
			},
			want: KubernetesTrafficRoutingMethodPodSelector,
		},
		{
			name: "pod selector method should be returned when specified",
			cfg: &KubernetesTrafficRouting{
				Method: KubernetesTrafficRoutingMethodPodSelector,
			},
			want: KubernetesTrafficRoutingMethodPodSelector,
		},
		{
			name: "istio method should be returned when specified",
			cfg: &KubernetesTrafficRouting{
				Method: KubernetesTrafficRoutingMethodIstio,
			},
			want: KubernetesTrafficRoutingMethodIstio,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := DetermineKubernetesTrafficRoutingMethod(tt.cfg)
			if got != tt.want {
				t.Errorf("DetermineKubernetesTrafficRoutingMethod() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestK8sTrafficRoutingStageOptions_Percentages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		opts         K8sTrafficRoutingStageOptions
		wantPrimary  int
		wantCanary   int
		wantBaseline int
	}{
		{
			name: "all traffic to primary",
			opts: K8sTrafficRoutingStageOptions{
				All: "primary",
			},
			wantPrimary:  100,
			wantCanary:   0,
			wantBaseline: 0,
		},
		{
			name: "all traffic to canary",
			opts: K8sTrafficRoutingStageOptions{
				All: "canary",
			},
			wantPrimary:  0,
			wantCanary:   100,
			wantBaseline: 0,
		},
		{
			name: "all traffic to baseline",
			opts: K8sTrafficRoutingStageOptions{
				All: "baseline",
			},
			wantPrimary:  0,
			wantCanary:   0,
			wantBaseline: 100,
		},
		{
			name: "custom split with all percentages",
			opts: K8sTrafficRoutingStageOptions{
				Primary:  unit.Percentage{Number: 50},
				Canary:   unit.Percentage{Number: 30},
				Baseline: unit.Percentage{Number: 20},
			},
			wantPrimary:  50,
			wantCanary:   30,
			wantBaseline: 20,
		},
		{
			name: "custom split with only primary and canary",
			opts: K8sTrafficRoutingStageOptions{
				Primary: unit.Percentage{Number: 80},
				Canary:  unit.Percentage{Number: 20},
			},
			wantPrimary:  80,
			wantCanary:   20,
			wantBaseline: 0,
		},
		{
			name:         "empty options should return all zeros",
			opts:         K8sTrafficRoutingStageOptions{},
			wantPrimary:  0,
			wantCanary:   0,
			wantBaseline: 0,
		},
		{
			name: "invalid 'all' value should use percentages",
			opts: K8sTrafficRoutingStageOptions{
				All:     "invalid",
				Primary: unit.Percentage{Number: 60},
				Canary:  unit.Percentage{Number: 40},
			},
			wantPrimary:  60,
			wantCanary:   40,
			wantBaseline: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gotPrimary, gotCanary, gotBaseline := tt.opts.Percentages()
			assert.Equal(t, tt.wantPrimary, gotPrimary, "primary percentage")
			assert.Equal(t, tt.wantCanary, gotCanary, "canary percentage")
			assert.Equal(t, tt.wantBaseline, gotBaseline, "baseline percentage")
		})
	}
}

func TestK8sTrafficRoutingStageOptions_DisplayString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts K8sTrafficRoutingStageOptions
		want string
	}{
		{
			name: "all traffic to primary",
			opts: K8sTrafficRoutingStageOptions{
				All: "primary",
			},
			want: "Primary: 100%, Canary: 0%, Baseline: 0%",
		},
		{
			name: "all traffic to canary",
			opts: K8sTrafficRoutingStageOptions{
				All: "canary",
			},
			want: "Primary: 0%, Canary: 100%, Baseline: 0%",
		},
		{
			name: "all traffic to baseline",
			opts: K8sTrafficRoutingStageOptions{
				All: "baseline",
			},
			want: "Primary: 0%, Canary: 0%, Baseline: 100%",
		},
		{
			name: "custom split with all percentages",
			opts: K8sTrafficRoutingStageOptions{
				Primary:  unit.Percentage{Number: 50},
				Canary:   unit.Percentage{Number: 30},
				Baseline: unit.Percentage{Number: 20},
			},
			want: "Primary: 50%, Canary: 30%, Baseline: 20%",
		},
		{
			name: "custom split with only primary and canary",
			opts: K8sTrafficRoutingStageOptions{
				Primary: unit.Percentage{Number: 80},
				Canary:  unit.Percentage{Number: 20},
			},
			want: "Primary: 80%, Canary: 20%, Baseline: 0%",
		},
		{
			name: "custom split with only primary",
			opts: K8sTrafficRoutingStageOptions{
				Primary: unit.Percentage{Number: 100},
			},
			want: "Primary: 100%, Canary: 0%, Baseline: 0%",
		},
		{
			name: "custom split with only baseline",
			opts: K8sTrafficRoutingStageOptions{
				Baseline: unit.Percentage{Number: 100},
			},
			want: "Primary: 0%, Canary: 0%, Baseline: 100%",
		},
		{
			name: "empty options should return all zeros",
			opts: K8sTrafficRoutingStageOptions{},
			want: "Primary: 0%, Canary: 0%, Baseline: 0%",
		},
		{
			name: "invalid 'all' value should use percentages",
			opts: K8sTrafficRoutingStageOptions{
				All:     "invalid",
				Primary: unit.Percentage{Number: 60},
				Canary:  unit.Percentage{Number: 40},
			},
			want: "Primary: 60%, Canary: 40%, Baseline: 0%",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.opts.DisplayString()
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestK8sTrafficRoutingStageOptions_Validate(t *testing.T) {
	t.Parallel()

	pct := func(n int) unit.Percentage { return unit.Percentage{Number: n} }
	tests := []struct {
		name    string
		opts    K8sTrafficRoutingStageOptions
		wantErr bool
	}{
		{name: "all primary", opts: K8sTrafficRoutingStageOptions{All: "primary"}},
		{name: "all baseline ignores percentages", opts: K8sTrafficRoutingStageOptions{All: "baseline", Primary: pct(80)}},
		{name: "unknown all", opts: K8sTrafficRoutingStageOptions{All: "stable"}, wantErr: true},
		{name: "primary and canary sum to 100", opts: K8sTrafficRoutingStageOptions{Primary: pct(80), Canary: pct(20)}},
		{name: "three variants sum to 100", opts: K8sTrafficRoutingStageOptions{Primary: pct(50), Canary: pct(25), Baseline: pct(25)}},
		{name: "sum above 100", opts: K8sTrafficRoutingStageOptions{Primary: pct(80), Canary: pct(80)}, wantErr: true},
		{name: "sum below 100", opts: K8sTrafficRoutingStageOptions{Primary: pct(50), Canary: pct(20)}, wantErr: true},
		{name: "canary only, primary gets the rest", opts: K8sTrafficRoutingStageOptions{Canary: pct(30)}},
		{name: "canary and baseline above 100", opts: K8sTrafficRoutingStageOptions{Canary: pct(60), Baseline: pct(50)}, wantErr: true},
		{name: "canary above 100", opts: K8sTrafficRoutingStageOptions{Canary: pct(150)}, wantErr: true},
		{name: "negative percentage", opts: K8sTrafficRoutingStageOptions{Primary: pct(120), Canary: pct(-20)}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.opts.Validate()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestK8sTrafficRoutingStageOptions_ValidateDecoded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		config  string
		wantErr bool
	}{
		{name: "primary omitted", config: `{"canary": "30%"}`},
		{name: "explicit primary 0 as number", config: `{"primary": 0, "canary": 30}`, wantErr: true},
		{name: "explicit primary 0 as percentage", config: `{"primary": "0%", "canary": "30%"}`, wantErr: true},
		{name: "explicit primary 0 with canary 100", config: `{"primary": "0%", "canary": "100%"}`},
		{name: "primary and canary sum to 100", config: `{"primary": "70%", "canary": "30%"}`},
		{name: "all primary", config: `{"all": "primary"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var opts K8sTrafficRoutingStageOptions
			if err := json.Unmarshal([]byte(tt.config), &opts); err != nil {
				t.Fatal(err)
			}
			err := opts.Validate()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
