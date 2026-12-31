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
	"fmt"

	"github.com/pipe-cd/piped-plugin-sdk-go/unit"
)

type KubernetesTrafficRoutingMethod string

const (
	// KubernetesTrafficRoutingMethodPodSelector is the way by updating the selector in Service to switching all of traffic.
	KubernetesTrafficRoutingMethodPodSelector KubernetesTrafficRoutingMethod = "podselector"
	// KubernetesTrafficRoutingMethodIstio is the way by updating the VirtualService to update traffic routing.
	KubernetesTrafficRoutingMethodIstio KubernetesTrafficRoutingMethod = "istio"
)

// KubernetesTrafficRouting represents the traffic routing configuration for a Kubernetes application.
type KubernetesTrafficRouting struct {
	// The method to be used for traffic routing.
	// The default is PodSelector: the way by updating the selector in Service to switching all of traffic.
	Method KubernetesTrafficRoutingMethod `json:"method"`
	// The Istio-specific configuration for traffic routing.
	Istio *IstioTrafficRouting `json:"istio"`
}

// DetermineKubernetesTrafficRoutingMethod determines the routing method should be used based on the TrafficRouting config.
// The default is PodSelector: the way by updating the selector in Service to switching all of traffic.
func DetermineKubernetesTrafficRoutingMethod(cfg *KubernetesTrafficRouting) KubernetesTrafficRoutingMethod {
	if cfg == nil || cfg.Method == "" {
		return KubernetesTrafficRoutingMethodPodSelector
	}
	return cfg.Method
}

// IstioTrafficRouting represents the Istio-specific configuration for traffic routing.
type IstioTrafficRouting struct {
	// List of routes in the VirtualService that can be changed to update traffic routing.
	// Empty means all routes should be updated.
	EditableRoutes []string `json:"editableRoutes"`
	// TODO: Add a validate to ensure this was configured or using the default value by service name.
	// The service host.
	Host string `json:"host"`
	// The reference to VirtualService manifest.
	// Empty means the first VirtualService resource will be used.
	VirtualService K8sResourceReference `json:"virtualService"`
}

// K8sTrafficRoutingStageOptions contains all configurable values for a K8S_TRAFFIC_ROUTING stage.
type K8sTrafficRoutingStageOptions struct {
	// Which variant should receive all traffic.
	// "primary" or "canary" or "baseline" can be populated.
	All string `json:"all"`
	// The percentage of traffic should be routed to PRIMARY variant.
	Primary unit.Percentage `json:"primary"`
	// The percentage of traffic should be routed to CANARY variant.
	Canary unit.Percentage `json:"canary"`
	// The percentage of traffic should be routed to BASELINE variant.
	Baseline unit.Percentage `json:"baseline"`

	// primarySet records whether "primary" was given, so that an explicit 0
	// can be told apart from an omitted primary.
	primarySet bool
}

// UnmarshalJSON decodes the options and records whether "primary" was given.
func (opts *K8sTrafficRoutingStageOptions) UnmarshalJSON(data []byte) error {
	type plain K8sTrafficRoutingStageOptions
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	_, decoded.primarySet = fields["primary"]
	*opts = K8sTrafficRoutingStageOptions(decoded)
	return nil
}

// Percentages returns the primary, canary, and baseline percentages from the K8sTrafficRoutingStageOptions.
func (opts K8sTrafficRoutingStageOptions) Percentages() (primary, canary, baseline int) {
	switch opts.All {
	case "primary":
		return 100, 0, 0
	case "canary":
		return 0, 100, 0
	case "baseline":
		return 0, 0, 100
	}
	return opts.Primary.Int(), opts.Canary.Int(), opts.Baseline.Int()
}

// Validate checks that "all", when set, names a known variant, and otherwise
// that every percentage is between 0 and 100 and canary plus baseline is at
// most 100. Primary receives the rest when it is omitted, so a primary that is
// given, including an explicit 0, must make the three add up to exactly 100.
func (opts K8sTrafficRoutingStageOptions) Validate() error {
	switch opts.All {
	case "primary", "canary", "baseline":
		return nil
	case "":
	default:
		return fmt.Errorf("invalid traffic routing option all %q: must be primary, canary or baseline", opts.All)
	}
	primary, canary, baseline := opts.Percentages()
	for _, v := range []struct {
		name  string
		value int
	}{{"primary", primary}, {"canary", canary}, {"baseline", baseline}} {
		if v.value < 0 || v.value > 100 {
			return fmt.Errorf("invalid traffic routing percentage %s=%d: must be between 0 and 100", v.name, v.value)
		}
	}
	if canary+baseline > 100 {
		return fmt.Errorf("invalid traffic routing percentages: canary=%d and baseline=%d add up to more than 100", canary, baseline)
	}
	if (opts.primarySet || primary != 0) && primary+canary+baseline != 100 {
		return fmt.Errorf("invalid traffic routing percentages: primary=%d, canary=%d, baseline=%d add up to %d, want 100", primary, canary, baseline, primary+canary+baseline)
	}
	return nil
}

// DisplayString returns the display string for the K8sTrafficRoutingStageOptions.
// This is used to display the traffic routing configuration in the UI.
func (opts K8sTrafficRoutingStageOptions) DisplayString() string {
	primary, canary, baseline := opts.Percentages()
	return fmt.Sprintf("Primary: %d%%, Canary: %d%%, Baseline: %d%%", primary, canary, baseline)
}
