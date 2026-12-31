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

package provider

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/terraform/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/terraform/toolregistry"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
)

// NewTerraformCommand initializes a Terraform command, including `terraform init`.
// The given opts are applied after the options built from the application config.
func NewTerraformCommand(ctx context.Context, client *sdk.Client, ds sdk.DeploymentSource[config.ApplicationConfigSpec], dt *sdk.DeployTarget[config.DeployTargetConfig], opts ...Option) (*Terraform, error) {
	var (
		appSpec = ds.ApplicationConfig.Spec
		flags   = appSpec.CommandFlags
		envs    = appSpec.CommandEnvs
	)

	var (
		infoWriter io.Writer
		output     bytes.Buffer
	)
	slp, err := client.StageLogPersister()
	if err != nil {
		// stage log persister is not available when this functions is called outside deployment.
		// so we keep the output to show why a command failed.
		infoWriter = &output
	} else {
		infoWriter = slp
	}

	tr := toolregistry.NewRegistry(client.ToolRegistry())
	terraformPath, err := tr.Terraform(ctx, appSpec.TerraformVersion)
	if err != nil {
		return nil, fmt.Errorf("failed to find terraform (%v)", err)
	}

	cmd := newTerraform(
		terraformPath,
		ds.ApplicationDirectory,
		append([]Option{
			WithVars(mergeVars(dt.Config.Vars, appSpec.Vars)),
			WithVarFiles(appSpec.VarFiles),
			WithAdditionalFlags(flags.Shared, flags.Init, flags.Plan, flags.Apply),
			WithAdditionalEnvs(envs.Shared, envs.Init, envs.Plan, envs.Apply),
		}, opts...)...,
	)

	if err := showUsingVersion(ctx, cmd, infoWriter); err != nil {
		return nil, err
	}

	if err := cmd.init(ctx, infoWriter); err != nil {
		return nil, NewCommandError("init", err, output.String())
	}

	if err := selectWorkspace(ctx, cmd, appSpec.Workspace, infoWriter); err != nil {
		return nil, err
	}

	return cmd, nil
}

func mergeVars(deployTargetVars []string, appVars []string) []string {
	mergedVars := make([]string, 0, len(deployTargetVars)+len(appVars))
	seen := make(map[string]struct{}, len(deployTargetVars)+len(appVars))

	add := func(vars []string) {
		for _, v := range vars {
			key, _, _ := strings.Cut(v, "=")
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			mergedVars = append(mergedVars, v)
		}
	}

	add(deployTargetVars)
	add(appVars)
	return mergedVars
}

func showUsingVersion(ctx context.Context, cmd *Terraform, w io.Writer) error {
	version, err := cmd.version(ctx)
	if err != nil {
		return fmt.Errorf("failed to check terraform version (%v)", err)
	}
	fmt.Fprintf(w, "Using terraform version %q to execute the terraform commands", version)
	return nil
}

func selectWorkspace(ctx context.Context, cmd *Terraform, workspace string, w io.Writer) error {
	if workspace == "" {
		return nil
	}
	if err := cmd.selectWorkspace(ctx, workspace); err != nil {
		return fmt.Errorf("failed to select workspace %q (%v). You might need to create the workspace before using by command %q", workspace, err, "terraform workspace new "+workspace)
	}
	fmt.Fprintf(w, "Selected workspace %q", workspace)
	return nil
}
