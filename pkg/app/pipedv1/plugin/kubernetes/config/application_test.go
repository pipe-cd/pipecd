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

func defaultVariantLabel() KubernetesVariantLabel {
	return KubernetesVariantLabel{
		Key:           "pipecd.dev/variant",
		PrimaryValue:  "primary",
		CanaryValue:   "canary",
		BaselineValue: "baseline",
	}
}

func TestKubernetesApplicationSpec_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		spec        KubernetesApplicationSpec
		expectedErr string
	}{
		{
			name: "valid default spec",
			spec: KubernetesApplicationSpec{
				VariantLabel: defaultVariantLabel(),
			},
		},
		{
			name: "helmChart without kustomizeOptions is valid",
			spec: KubernetesApplicationSpec{
				Input: KubernetesDeploymentInput{
					HelmChart: &InputHelmChart{Path: "./charts/myapp"},
				},
				VariantLabel: defaultVariantLabel(),
			},
		},
		{
			name: "helmChart with empty kustomizeOptions map is valid",
			spec: KubernetesApplicationSpec{
				Input: KubernetesDeploymentInput{
					HelmChart:        &InputHelmChart{Path: "./charts/myapp"},
					KustomizeOptions: map[string]string{},
				},
				VariantLabel: defaultVariantLabel(),
			},
		},
		{
			name: "kustomizeOptions without helmChart is valid",
			spec: KubernetesApplicationSpec{
				Input: KubernetesDeploymentInput{
					KustomizeOptions: map[string]string{"enable-alpha-plugins": "true"},
				},
				VariantLabel: defaultVariantLabel(),
			},
		},
		{
			name: "helmChart and kustomizeOptions are mutually exclusive",
			spec: KubernetesApplicationSpec{
				Input: KubernetesDeploymentInput{
					HelmChart:        &InputHelmChart{Path: "./charts/myapp"},
					KustomizeOptions: map[string]string{"enable-alpha-plugins": "true"},
				},
				VariantLabel: defaultVariantLabel(),
			},
			expectedErr: "helmChart and kustomizeOptions are mutually exclusive",
		},
		{
			name: "empty trafficRouting method is valid",
			spec: KubernetesApplicationSpec{
				VariantLabel:   defaultVariantLabel(),
				TrafficRouting: &KubernetesTrafficRouting{Method: ""},
			},
		},
		{
			name: "podselector trafficRouting method is valid",
			spec: KubernetesApplicationSpec{
				VariantLabel:   defaultVariantLabel(),
				TrafficRouting: &KubernetesTrafficRouting{Method: KubernetesTrafficRoutingMethodPodSelector},
			},
		},
		{
			name: "istio trafficRouting method is valid",
			spec: KubernetesApplicationSpec{
				VariantLabel:   defaultVariantLabel(),
				TrafficRouting: &KubernetesTrafficRouting{Method: KubernetesTrafficRoutingMethodIstio},
			},
		},
		{
			name: "unknown trafficRouting method is rejected",
			spec: KubernetesApplicationSpec{
				VariantLabel:   defaultVariantLabel(),
				TrafficRouting: &KubernetesTrafficRouting{Method: "nginx"},
			},
			expectedErr: `unknown trafficRouting.method: "nginx"`,
		},
		{
			name: "trafficRouting method matching is case sensitive",
			spec: KubernetesApplicationSpec{
				VariantLabel:   defaultVariantLabel(),
				TrafficRouting: &KubernetesTrafficRouting{Method: "PODSELECTOR"},
			},
			expectedErr: `unknown trafficRouting.method: "PODSELECTOR"`,
		},
		{
			name: "empty variantLabel key is rejected",
			spec: KubernetesApplicationSpec{
				VariantLabel: KubernetesVariantLabel{
					Key:           "",
					PrimaryValue:  "primary",
					CanaryValue:   "canary",
					BaselineValue: "baseline",
				},
			},
			expectedErr: "variantLabel.key must not be empty",
		},
		{
			name: "empty variantLabel primaryValue is rejected",
			spec: KubernetesApplicationSpec{
				VariantLabel: KubernetesVariantLabel{
					Key:           "pipecd.dev/variant",
					PrimaryValue:  "",
					CanaryValue:   "canary",
					BaselineValue: "baseline",
				},
			},
			expectedErr: "variantLabel.primaryValue must not be empty",
		},
		{
			name: "empty variantLabel canaryValue is rejected",
			spec: KubernetesApplicationSpec{
				VariantLabel: KubernetesVariantLabel{
					Key:           "pipecd.dev/variant",
					PrimaryValue:  "primary",
					CanaryValue:   "",
					BaselineValue: "baseline",
				},
			},
			expectedErr: "variantLabel.canaryValue must not be empty",
		},
		{
			name: "empty variantLabel baselineValue is rejected",
			spec: KubernetesApplicationSpec{
				VariantLabel: KubernetesVariantLabel{
					Key:           "pipecd.dev/variant",
					PrimaryValue:  "primary",
					CanaryValue:   "canary",
					BaselineValue: "",
				},
			},
			expectedErr: "variantLabel.baselineValue must not be empty",
		},
		{
			name: "duplicate primaryValue and canaryValue is rejected",
			spec: KubernetesApplicationSpec{
				VariantLabel: KubernetesVariantLabel{
					Key:           "pipecd.dev/variant",
					PrimaryValue:  "same",
					CanaryValue:   "same",
					BaselineValue: "baseline",
				},
			},
			expectedErr: `variantLabel values must be unique: primaryValue and canaryValue are both "same"`,
		},
		{
			name: "duplicate primaryValue and baselineValue is rejected",
			spec: KubernetesApplicationSpec{
				VariantLabel: KubernetesVariantLabel{
					Key:           "pipecd.dev/variant",
					PrimaryValue:  "same",
					CanaryValue:   "canary",
					BaselineValue: "same",
				},
			},
			expectedErr: `variantLabel values must be unique: primaryValue and baselineValue are both "same"`,
		},
		{
			name: "duplicate canaryValue and baselineValue is rejected",
			spec: KubernetesApplicationSpec{
				VariantLabel: KubernetesVariantLabel{
					Key:           "pipecd.dev/variant",
					PrimaryValue:  "primary",
					CanaryValue:   "same",
					BaselineValue: "same",
				},
			},
			expectedErr: `variantLabel values must be unique: canaryValue and baselineValue are both "same"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.spec.Validate()
			if tt.expectedErr != "" {
				assert.EqualError(t, err, tt.expectedErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestKubernetesApplicationSpec_UnmarshalJSONAndValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		data        string
		expectedErr string
	}{
		{
			name: "empty JSON applies variant defaults and validates",
			data: `{}`,
		},
		{
			name: "partial custom variantLabel fills remaining defaults and validates",
			data: `{"variantLabel":{"key":"my-custom/variant","primaryValue":"main","canaryValue":"test"}}`,
		},
		{
			name:        "custom variantLabel colliding with default value is rejected",
			data:        `{"variantLabel":{"primaryValue":"canary"}}`,
			expectedErr: `variantLabel values must be unique: primaryValue and canaryValue are both "canary"`,
		},
		{
			name:        "unknown trafficRouting method is rejected",
			data:        `{"trafficRouting":{"method":"gateway"}}`,
			expectedErr: `unknown trafficRouting.method: "gateway"`,
		},
		{
			name:        "helmChart and kustomizeOptions together are rejected",
			data:        `{"input":{"helmChart":{"path":"./chart"},"kustomizeOptions":{"enable-helm":"true"}}}`,
			expectedErr: "helmChart and kustomizeOptions are mutually exclusive",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var spec KubernetesApplicationSpec
			err := json.Unmarshal([]byte(tt.data), &spec)
			require.NoError(t, err)

			err = spec.Validate()
			if tt.expectedErr != "" {
				assert.EqualError(t, err, tt.expectedErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
