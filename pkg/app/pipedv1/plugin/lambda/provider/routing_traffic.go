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

package provider

import "encoding/json"

// TrafficConfigKeyName represents the key in a Lambda alias traffic configuration map.
type TrafficConfigKeyName string

const (
	// TrafficPrimaryVersionKeyName points to the primary version traffic configuration.
	TrafficPrimaryVersionKeyName TrafficConfigKeyName = "primary"
	// TrafficSecondaryVersionKeyName points to the secondary version traffic configuration.
	TrafficSecondaryVersionKeyName TrafficConfigKeyName = "secondary"
)

// RoutingTrafficConfig maps primary and secondary traffic entries for a Lambda alias.
type RoutingTrafficConfig map[TrafficConfigKeyName]VersionTraffic

// Encode serializes RoutingTrafficConfig to JSON.
func (c *RoutingTrafficConfig) Encode() (string, error) {
	out, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// Decode populates RoutingTrafficConfig from JSON data.
func (c *RoutingTrafficConfig) Decode(data []byte) error {
	return json.Unmarshal(data, c)
}

// VersionTraffic represents a Lambda version and the percentage of traffic routed to it.
type VersionTraffic struct {
	Version string  `json:"version"`
	Percent float64 `json:"percent"`
}
