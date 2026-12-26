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

package deployment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/ecs/config"
	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"go.uber.org/zap"
)

func TestECSPlugin_DetermineStrategy_TaskDefinitionFile(t *testing.T) {
	type spec = config.ECSApplicationSpec
	source := func(t *testing.T, file, blueImage string) sdk.DeploymentSource[spec] {
		t.Helper()
		dir := t.TempDir()
		for name, image := range map[string]string{"blue.json": blueImage, "green.json": "app:v2"} {
			data := `{"family":"app","containerDefinitions":[{"name":"app","memory":128,"image":"` + image + `"}]}`
			if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cfg := &spec{}
		cfg.Input.TaskDefinitionFile = file
		return sdk.DeploymentSource[spec]{
			ApplicationDirectory: dir,
			ApplicationConfig:    &sdk.ApplicationConfig[spec]{Spec: cfg},
		}
	}

	for _, tc := range []struct {
		name          string
		blueImage     string
		missingConfig bool
		want          sdk.SyncStrategy
	}{
		{name: "image changed", blueImage: "app:v1", want: sdk.SyncStrategyPipelineSync},
		{name: "same image", blueImage: "app:v2", want: sdk.SyncStrategyQuickSync},
		{name: "missing running config", blueImage: "app:v2", missingConfig: true, want: sdk.SyncStrategyPipelineSync},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Both revisions contain both files. Reusing the target filename would silently compare green.json twice.
			in := &sdk.DetermineStrategyInput[spec]{Logger: zap.NewNop()}
			in.Request.RunningDeploymentSource = source(t, "blue.json", tc.blueImage)
			in.Request.TargetDeploymentSource = source(t, "green.json", tc.blueImage)
			if tc.missingConfig {
				in.Request.RunningDeploymentSource.ApplicationConfig = nil
			}
			got, err := (&ECSPlugin{}).DetermineStrategy(t.Context(), nil, in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Strategy != tc.want {
				t.Fatalf("wanted %v, got %v (%s)", tc.want, got.Strategy, got.Summary)
			}
		})
	}
}
