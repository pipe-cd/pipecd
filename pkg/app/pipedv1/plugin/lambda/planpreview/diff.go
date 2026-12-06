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

package planpreview

import (
	"fmt"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/pmezard/go-difflib/difflib"
	"sigs.k8s.io/yaml"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

func diffManifests(oldFM, newFM *provider.FunctionManifest) (string, error) {
	var oldYAML string
	if oldFM != nil {
		data, err := yaml.Marshal(oldFM)
		if err != nil {
			return "", fmt.Errorf("failed to marshal running function manifest: %w", err)
		}
		oldYAML = string(data)
	}

	newData, err := yaml.Marshal(newFM)
	if err != nil {
		return "", fmt.Errorf("failed to marshal target function manifest: %w", err)
	}

	ud := difflib.UnifiedDiff{
		A:        difflib.SplitLines(oldYAML),
		B:        difflib.SplitLines(string(newData)),
		FromFile: "function.yaml (running)",
		ToFile:   "function.yaml (target)",
		Context:  3,
	}
	return difflib.GetUnifiedDiffString(ud)
}

func toResponse(deployTarget, diffStr string) *sdk.GetPlanPreviewResponse {
	noChange := diffStr == ""
	summary := "No changes were detected"
	var details []byte
	if !noChange {
		summary = "Lambda function definition changed"
		details = []byte(diffStr)
	}

	return &sdk.GetPlanPreviewResponse{
		Results: []sdk.PlanPreviewResult{
			{
				DeployTarget: deployTarget,
				NoChange:     noChange,
				Summary:      summary,
				Details:      details,
				DiffLanguage: "diff",
			},
		},
	}
}
