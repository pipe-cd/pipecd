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
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanHasChangeRegex(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "older than v1.5.0",
			input:    "Plan: 1 to add, 2 to change, 3 to destroy.",
			expected: []string{"Plan: 1 to add, 2 to change, 3 to destroy.", "", "1", "2", "3"},
		},
		{
			name:     "later than v1.5.0",
			input:    "Plan: 0 to import, 1 to add, 2 to change, 3 to destroy.",
			expected: []string{"Plan: 0 to import, 1 to add, 2 to change, 3 to destroy.", "0", "1", "2", "3"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, planHasChangeRegex.FindStringSubmatch(tc.input))
		})
	}
}

func TestParsePlanResult(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name        string
		input       string
		expected    PlanResult
		expectedErr bool
	}{
		{
			name:        "older than v1.5.0",
			input:       `Plan: 1 to add, 2 to change, 3 to destroy.`,
			expected:    PlanResult{Adds: 1, Changes: 2, Destroys: 3, HasStateChanges: true},
			expectedErr: false,
		},
		{
			name:        "later than v1.5.0",
			input:       `Plan: 1 to import, 1 to add, 2 to change, 3 to destroy.`,
			expected:    PlanResult{Imports: 1, Adds: 1, Changes: 2, Destroys: 3, HasStateChanges: true},
			expectedErr: false,
		},
		{
			name:        "Invalid number of changes",
			input:       `Plan: a to add, 2 to change, 3 to destroy.`,
			expectedErr: true,
		},
		{
			name:        "Invalid plan result output",
			input:       `Plan: 1 to add, 2 to change.`,
			expectedErr: true,
		},
		{
			name: "Changes to outputs",
			input: `terraform init -no-color
Initializing the backend...

Successfully configured the backend "gcs"! Terraform will automatically
use this backend unless the backend configuration changes.

Initializing provider plugins...
- Finding hashicorp/google versions matching "x.xx.x"...
- Installing hashicorp/google vx.xx.x...
- Installed hashicorp/google vx.xx.x (signed by HashiCorp)

Terraform has created a lock file .terraform.lock.hcl to record the provider
selections it made above. Include this file in your version control repository
so that Terraform can guarantee to make the same selections by default when
you run "terraform init" in the future.

Terraform has been successfully initialized!

You may now begin working with Terraform. Try running "terraform plan" to see
any changes that are required for your infrastructure. All Terraform commands
should now work.

If you ever set or change modules or backend configuration for Terraform,
rerun this command to reinitialize your working directory. If you forget, other
commands will detect it and remind you to do so if necessary.
terraform plan -lock=false -detailed-exitcode -no-colorgoogle_compute_global_address.xxx: Refreshing state... [id=projects/xxxx/global/addresses/xxxx]
google_service_account.xxxxx: Refreshing state... [id=projects/xxxx/serviceAccounts/xxxxx@xxxxx.iam.gserviceaccount.com]
google_compute_global_address.xxxx: Refreshing state... [id=projects/xxxx/global/addresses/xxxxxx]
google_dns_record_set.xxxxx: Refreshing state... [id=xxxxx/A]

Changes to Outputs:
  + global_address = xxxx

You can apply this plan to save these new output values to the Terraform
state, without changing any real infrastructure.

─────────────────────────────────────────────────────────────────────────────

Note: You didn't use the -out option to save this plan, so Terraform can't
guarantee to take exactly these actions if you run "terraform apply" now.`,
			expected:    PlanResult{HasStateChanges: true},
			expectedErr: false,
		},
		{
			name: "Refactor", // when using moved blocks or removed blocks
			input: `terraform init -no-color
Initializing the backend...

Successfully configured the backend "gcs"! Terraform will automatically
use this backend unless the backend configuration changes.

Initializing provider plugins...
- Finding hashicorp/google versions matching "x.xx.x"...
- Installing hashicorp/google vx.xx.x...
- Installed hashicorp/google vx.xx.x (signed by HashiCorp)

Terraform has created a lock file .terraform.lock.hcl to record the provider
selections it made above. Include this file in your version control repository
so that Terraform can guarantee to make the same selections by default when
you run "terraform init" in the future.

Terraform has been successfully initialized!

You may now begin working with Terraform. Try running "terraform plan" to see
any changes that are required for your infrastructure. All Terraform commands
should now work.

If you ever set or change modules or backend configuration for Terraform,
rerun this command to reinitialize your working directory. If you forget, other
commands will detect it and remind you to do so if necessary.
terraform plan -lock=false -detailed-exitcode -no-colorgoogle_compute_global_address.xxx: Refreshing state... [id=projects/xxxx/global/addresses/xxxx]
google_service_account.xxxxx: Refreshing state... [id=projects/xxxx/serviceAccounts/xxxxx@xxxxx.iam.gserviceaccount.com]
google_compute_global_address.xxxx: Refreshing state... [id=projects/xxxx/global/addresses/xxxxxx]
google_dns_record_set.xxxxx: Refreshing state... [id=xxxxx/A]

Terraform will perform the following actions:

  # google_dns_record_set.xxx has moved to google_dns_record_set.xxx
    resource "google_compute_global_forwarding_rule" "xxx" {
        id           = "xxxx"
        managed_zone = "xxxx"
        name         = "xxxx.xxxx.xxxx."
        # (4 unchanged attributes hidden)
    }

 # google_compute_global_address.xxx will no longer be managed by Terraform, but will not be destroyed
 # (destroy = false is set in the configuration)
 . resource "google_compute_global_address" "xxx" {
        id                 = "xxxx"
        name               = "xxxx"
        # (5 unchanged attributes hidden)
    }

Plan: 0 to add, 0 to change, 0 to destroy.

───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────

Note: You didn't use the -out option to save this plan, so Terraform can't guarantee to take exactly these actions if you run "terraform apply" now.`,
			expected:    PlanResult{HasStateChanges: true},
			expectedErr: false,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			result, err := parsePlanResult(tc.input, false)
			assert.Equal(t, tc.expectedErr, err != nil)
			result.PlanOutput = ""
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestNewCommandError(t *testing.T) {
	t.Parallel()

	exitErr := errors.New("exit status 1")
	tests := []struct {
		name   string
		output string
		want   string
	}{
		{
			name: "no output",
			want: "failed to execute 'terraform plan' (exit status 1)",
		},
		{
			name:   "colored error in a box",
			output: "data.x.y: Reading...\n\x1b[31m╷\x1b[0m\x1b[0m\n\x1b[31m│\x1b[0m \x1b[0m\x1b[1m\x1b[31mError: \x1b[0m\x1b[0m\x1b[1mInvalid reference\x1b[0m\n\x1b[31m│\x1b[0m \x1b[0m\n\x1b[31m│\x1b[0m \x1b[0m  on main.tf line 2:\n\x1b[31m╵\x1b[0m\x1b[0m\n",
			want:   "failed to execute 'terraform plan' (exit status 1)\nError: Invalid reference\n\n  on main.tf line 2:",
		},
		{
			name:   "error without a box",
			output: "Refreshing state...\n\nError: Invalid reference\n\n  on main.tf line 2:\n",
			want:   "failed to execute 'terraform plan' (exit status 1)\nError: Invalid reference\n\n  on main.tf line 2:",
		},
		{
			name:   "every error is kept",
			output: "╷\n│ Error: first\n│ \n╵\n╷\n│ Error: second\n│ \n╵\n",
			want:   "failed to execute 'terraform plan' (exit status 1)\nError: first\n\nError: second",
		},
		{
			name:   "the command line is left out",
			output: "terraform plan -var=token=secret\nError: Invalid reference\n",
			want:   "failed to execute 'terraform plan' (exit status 1)\nError: Invalid reference",
		},
		{
			name:   "output without an error message",
			output: "terraform plan -var=token=secret\ndata.x.y: Reading...\n",
			want:   "failed to execute 'terraform plan' (exit status 1)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := NewCommandError("plan", exitErr, tt.output)
			assert.EqualError(t, err, tt.want)
			assert.ErrorIs(t, err, exitErr)
		})
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name        string
		expected    string
		planResult  *PlanResult
		expectedErr bool
	}{
		{
			name: "success",
			planResult: &PlanResult{
				Imports:  1,
				Adds:     2,
				Changes:  3,
				Destroys: 4,
				PlanOutput: `
Terraform used the selected providers to generate the following execution plan. Resource actions are indicated with the following symbols:
  + create

Terraform will perform the following actions:
  + resource "test-add" "test" {
      + id    = (known after apply)
    }
  - resource "test-del" "test" {
      + id    = "foo"
    }

Plan: 1 to import, 2 to add, 3 to change, 4 to destroy.
`,
			},
			expected: `    resource "test-add" "test" {
+       id    = (known after apply)
    }
    resource "test-del" "test" {
+       id    = "foo"
    }
Plan: 1 to import, 2 to add, 3 to change, 4 to destroy.
`,
			expectedErr: false,
		},
		{
			name: "data source whose type and name contain resource",
			planResult: &PlanResult{
				Adds: 1,
				PlanOutput: `
Terraform used the selected providers to generate the following execution plan. Resource actions are indicated with the following symbols:
  + create
 <= read (data resources)

Terraform will perform the following actions:

  # data.azurerm_resource_group.resource_group will be read during apply
  # (depends on a resource or a module with changes pending)
 <= data "azurerm_resource_group" "resource_group" {
      + id       = (known after apply)
      + location = (known after apply)
      + name     = "example"
    }

  # azurerm_resource_group.example will be created
  + resource "azurerm_resource_group" "example" {
      + id       = (known after apply)
      + location = "westeurope"
      + name     = "example"
    }

Plan: 1 to add, 0 to change, 0 to destroy.
`,
			},
			expected: `  # data.azurerm_resource_group.resource_group will be read during apply
  # (depends on a resource or a module with changes pending)
 <= data "azurerm_resource_group" "resource_group" {
+       id       = (known after apply)
+       location = (known after apply)
+       name     = "example"
    }
  # azurerm_resource_group.example will be created
    resource "azurerm_resource_group" "example" {
+       id       = (known after apply)
+       location = "westeurope"
+       name     = "example"
    }
Plan: 1 to add, 0 to change, 0 to destroy.
`,
		},
		{
			name: "New outputs",
			planResult: &PlanResult{
				HasStateChanges: true,
				PlanOutput: `terraform init -no-color
Initializing the backend...

Successfully configured the backend "gcs"! Terraform will automatically
use this backend unless the backend configuration changes.

Initializing provider plugins... 
- Finding hashicorp/google versions matching "x.xx.x"...
- Installing hashicorp/google vx.xx.x...
- Installed hashicorp/google vx.xx.x (signed by HashiCorp)

Terraform has created a lock file .terraform.lock.hcl to record the provider
selections it made above. Include this file in your version control repository
so that Terraform can guarantee to make the same selections by default when
you run "terraform init" in the future.

Terraform has been successfully initialized!

You may now begin working with Terraform. Try running "terraform plan" to see
any changes that are required for your infrastructure. All Terraform commands
should now work.

If you ever set or change modules or backend configuration for Terraform,
rerun this command to reinitialize your working directory. If you forget, other
commands will detect it and remind you to do so if necessary.
terraform plan -lock=false -detailed-exitcode -no-colorgoogle_compute_global_address.xxx: Refreshing state... [id=projects/xxxx/global/addresses/xxxx]
google_service_account.xxxxx: Refreshing state... [id=projects/xxxx/serviceAccounts/xxxxx@xxxxx.iam.gserviceaccount.com]
google_compute_global_address.xxxx: Refreshing state... [id=projects/xxxx/global/addresses/xxxxxx]
google_dns_record_set.xxxxx: Refreshing state... [id=xxxxx/A]

Changes to Outputs:
  + global_address = xxxx

You can apply this plan to save these new output values to the Terraform
state, without changing any real infrastructure.

─────────────────────────────────────────────────────────────────────────────

Note: You didn't use the -out option to save this plan, so Terraform can't
guarantee to take exactly these actions if you run "terraform apply" now.`,
			},
			expected: `Changes to Outputs:
+   global_address = xxxx
`,
		},
		{
			// Without a legend and refreshed resources, the list of actions is close to the start.
			name: "moved resource in a short plan",
			planResult: &PlanResult{
				HasStateChanges: true,
				PlanOutput: `
Terraform will perform the following actions:

  # terraform_data.old has moved to terraform_data.new
    resource "terraform_data" "new" {
        id = "web"
    }

Plan: 0 to add, 0 to change, 0 to destroy.
`,
			},
			expected: `  # terraform_data.old has moved to terraform_data.new
    resource "terraform_data" "new" {
        id = "web"
    }
Plan: 0 to add, 0 to change, 0 to destroy.
`,
		},
		{
			name: "resources and outputs",
			planResult: &PlanResult{
				Adds:            1,
				HasStateChanges: true,
				PlanOutput: `
Terraform will perform the following actions:

  # terraform_data.web will be created
  + resource "terraform_data" "web" {
      + id = (known after apply)
    }

Plan: 1 to add, 0 to change, 0 to destroy.

Changes to Outputs:
  ~ tags = {
      ~ env = "dev" -> "prod"
        app = "web"
    }
  + text = <<-EOT
        first

        second
    EOT
  - url  = "https://example.com" -> null

Note: You didn't use the -out option to save this plan.`,
			},
			expected: `  # terraform_data.web will be created
    resource "terraform_data" "web" {
+       id = (known after apply)
    }
Plan: 1 to add, 0 to change, 0 to destroy.
Changes to Outputs:
~   tags = {
~       env = "dev" -> "prod"
        app = "web"
~   }
+   text = <<-EOT
+       first
+
+       second
+   EOT
-   url  = "https://example.com" -> null
`,
		},
		{
			name: "text of multi-line strings is kept",
			planResult: &PlanResult{
				Changes:         1,
				HasStateChanges: true,
				PlanOutput: `
Terraform will perform the following actions:

  # terraform_data.web will be updated in-place
  ~ resource "terraform_data" "web" {
        id     = "web"
      ~ input  = <<-EOT
            one
          - - old
          + - two
        EOT
      ~ output = <<-EOT
            one
            - old
        EOT -> (known after apply)
    }

Plan: 0 to add, 1 to change, 0 to destroy.

Changes to Outputs:
  + added   = <<-EOT
        first
        - flag
        block {
          + plus
        ]
    EOT
  ~ changed = <<-EOT
        - flag
      - old
      + new
        }
    EOT
  - gone    = <<-EOT
        bye
        + now
    EOT -> null
  + list    = [
      + <<-EOT
            a
            - b
        EOT,
      + "c",
    ]
`,
			},
			expected: `  # terraform_data.web will be updated in-place
    resource "terraform_data" "web" {
        id     = "web"
~       input  = <<-EOT
            one
-           - old
+           - two
~       EOT
~       output = <<-EOT
            one
            - old
~       EOT -> (known after apply)
    }
Plan: 0 to add, 1 to change, 0 to destroy.
Changes to Outputs:
+   added   = <<-EOT
+       first
+       - flag
+       block {
+         + plus
+       ]
+   EOT
~   changed = <<-EOT
        - flag
-       old
+       new
        }
~   EOT
-   gone    = <<-EOT
-       bye
-       + now
-   EOT -> null
+   list    = [
+       <<-EOT
+           a
+           - b
+       EOT,
+       "c",
+   ]
`,
		},
		{
			name: "output named resource",
			planResult: &PlanResult{
				HasStateChanges: true,
				PlanOutput: `
Changes to Outputs:
  + resource = {
      + name = "web"
    }
`,
			},
			expected: `Changes to Outputs:
+   resource = {
+       name = "web"
+   }
`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			actual, err := tc.planResult.Render()
			assert.Equal(t, tc.expected, actual)
			assert.Equal(t, tc.expectedErr, err != nil)
		})
	}
}

// fakeTerraform writes a script that stands in for terraform during a long apply.
// It records when it has started and, when it traps the interrupt, that it was
// interrupted.
func fakeTerraform(t *testing.T, trapInterrupt bool) (execPath, dir string) {
	dir = t.TempDir()
	trap := `trap 'echo > interrupted; exit 1' INT`
	if !trapInterrupt {
		trap = `trap '' INT`
	}
	script := "#!/bin/sh\n" + trap + "\necho > started\nwhile true; do sleep 0.05; done\n"
	execPath = filepath.Join(dir, "terraform")
	require.NoError(t, os.WriteFile(execPath, []byte(script), 0o755))
	return execPath, dir
}

func cancelApplyAfterStart(t *testing.T, execPath, dir string) (time.Duration, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- newTerraform(execPath, dir).Apply(ctx, io.Discard)
	}()
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(dir, "started"))
		return err == nil
	}, 10*time.Second, 10*time.Millisecond)

	start := time.Now()
	cancel()
	select {
	case err := <-done:
		return time.Since(start), err
	case <-time.After(30 * time.Second):
		t.Fatal("Apply did not return after ctx was cancelled")
		return 0, nil
	}
}

func TestApplyInterruptsTerraformOnCancel(t *testing.T) {
	execPath, dir := fakeTerraform(t, true)

	_, err := cancelApplyAfterStart(t, execPath, dir)
	require.Error(t, err)
	assert.FileExists(t, filepath.Join(dir, "interrupted"), "terraform must be interrupted, not killed, so it can release the state lock")
}

func TestApplyKillsTerraformThatIgnoresTheInterrupt(t *testing.T) {
	orig := applyInterruptGracePeriod
	applyInterruptGracePeriod = 200 * time.Millisecond
	t.Cleanup(func() { applyInterruptGracePeriod = orig })

	execPath, dir := fakeTerraform(t, false)

	elapsed, err := cancelApplyAfterStart(t, execPath, dir)
	require.Error(t, err)
	assert.NoFileExists(t, filepath.Join(dir, "interrupted"))
	assert.Less(t, elapsed, 10*time.Second, "terraform must be killed once the grace period has passed")
}
