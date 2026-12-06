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
	"fmt"
	"strconv"
	"strings"

	"github.com/creasty/defaults"
)

// ApplicationSpec represents the application specification for the Lambda plugin.
type ApplicationSpec struct {
	Input            DeploymentInput  `json:"input"`
	QuickSyncOptions SyncStageOptions `json:"quickSync"`
}

// UnmarshalJSON unmarshals ApplicationSpec and applies defaults even when nested objects are omitted.
func (s *ApplicationSpec) UnmarshalJSON(data []byte) error {
	type alias ApplicationSpec
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*s = ApplicationSpec(a)
	return defaults.Set(s)
}

// DeploymentInput defines the input for a Lambda deployment.
type DeploymentInput struct {
	// FunctionManifestFile is the name of the Lambda function manifest file in the application directory.
	// Default: "function.yaml".
	FunctionManifestFile string `json:"functionManifestFile,omitempty" default:"function.yaml"`
}

// UnmarshalJSON unmarshals DeploymentInput and applies default values.
func (di *DeploymentInput) UnmarshalJSON(data []byte) error {
	type alias DeploymentInput
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*di = DeploymentInput(a)
	return defaults.Set(di)
}

// SyncStageOptions contains options for the LAMBDA_SYNC stage.
type SyncStageOptions struct{}

// CanaryRolloutStageOptions contains options for the LAMBDA_CANARY_ROLLOUT stage.
type CanaryRolloutStageOptions struct{}

// PromoteStageOptions contains options for the LAMBDA_PROMOTE stage.
type PromoteStageOptions struct {
	// Percent specifies the percentage of traffic to route to the newly rolled out version.
	Percent Percentage `json:"percent"`
}

// Percentage represents an integer traffic percentage between 0 and 100.
// It accepts either a numeric value (e.g., 50) or a string (e.g., "50" or "50%").
type Percentage struct {
	Number    int
	HasSuffix bool
}

// Int returns the integer percentage value.
func (p Percentage) Int() int {
	return p.Number
}

// String formats the percentage for logging and display.
func (p Percentage) String() string {
	return fmt.Sprintf("%d%%", p.Number)
}

// UnmarshalJSON parses a percentage from either a JSON number or a string such as "50%".
func (p *Percentage) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		return fmt.Errorf("invalid percentage value: %q", s)
	}

	var hasSuffix bool
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		s = strings.Trim(s, `"`)
		if strings.HasSuffix(s, "%") {
			hasSuffix = true
			s = strings.TrimSuffix(s, "%")
		}
	}

	num, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("invalid percentage value %q: %w", string(data), err)
	}
	if num < 0 || num > 100 {
		return fmt.Errorf("percentage must be between 0 and 100, got %d", num)
	}

	p.Number = num
	p.HasSuffix = hasSuffix
	return nil
}
