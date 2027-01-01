// Copyright 2024 The PipeCD Authors.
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

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shurcooL/githubv4"

	"github.com/pipe-cd/pipecd/pkg/model"
)

type PlanPreviewResult struct {
	Applications        []ApplicationResult
	FailureApplications []FailureApplication
	FailurePipeds       []FailurePiped
}

func (r *PlanPreviewResult) HasError() bool {
	return len(r.FailureApplications)+len(r.FailurePipeds) > 0
}

func (r *PlanPreviewResult) NoChange() bool {
	return len(r.Applications)+len(r.FailureApplications)+len(r.FailurePipeds) == 0
}

type ApplicationResult struct {
	ApplicationInfo
	SyncStrategy string // QUICK_SYNC, PIPELINE
	// Deprecated: Use PluginPlanResults in pipedv1
	PlanSummary string
	// Deprecated: Use PluginPlanResults in pipedv1
	PlanDetails string
	NoChange    bool

	PluginPlanResults []*model.PluginPlanPreviewResult
}

type FailurePiped struct {
	PipedInfo
	Reason string
}

type FailureApplication struct {
	ApplicationInfo
	Reason string
	// Deprecated: Use PluginPlanResults in pipedv1
	PlanDetails string

	PluginPlanResults []*model.PluginPlanPreviewResult
}

type PipedInfo struct {
	PipedID  string
	PipedURL string
}

type ApplicationInfo struct {
	ApplicationID   string
	ApplicationName string
	ApplicationURL  string
	Env             string
	// Deprecated: Use PluginNames in pipedv1
	ApplicationKind      string // KUBERNETES, TERRAFORM, CLOUDRUN, LAMBDA, ECS
	ApplicationDirectory string

	PlannedPluginNames string
	AllPluginNames     string
}

func retrievePlanPreview(
	ctx context.Context,
	remoteURL,
	baseBranch,
	headBranch,
	headCommit,
	address,
	apiKey string,
	timeout time.Duration,
	pipedHandleTimeout time.Duration,
) (*PlanPreviewResult, error) {

	dir, err := os.MkdirTemp("", "")
	if err != nil {
		return nil, fmt.Errorf("failed to create a temporary directory (%w)", err)
	}
	outPath := filepath.Join(dir, "result.json")

	args := []string{
		"plan-preview",
		"--repo-remote-url", remoteURL,
		"--base-branch", baseBranch,
		"--head-branch", headBranch,
		"--head-commit", headCommit,
		"--address", address,
		"--api-key", apiKey,
		"--timeout", timeout.String(),
		"--piped-handle-timeout", pipedHandleTimeout.String(),
		"--out", outPath,
	}
	cmd := exec.CommandContext(ctx, "pipectl", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to execute pipectl command (%w) (%s)", err, string(out))
	}

	log.Println(string(out))

	data, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read result file (%w)", err)
	}

	var r PlanPreviewResult
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("failed to parse result file (%w)", err)
	}

	return &r, nil
}

const (
	successBadgeURL      = `[![PLAN_PREVIEW](https://img.shields.io/static/v1?label=PipeCD&message=Plan_Preview&color=success&style=flat)](https://pipecd.dev/docs/user-guide/plan-preview/)`
	failureBadgeURL      = `[![PLAN_PREVIEW](https://img.shields.io/static/v1?label=PipeCD&message=Plan_Preview&color=orange&style=flat)](https://pipecd.dev/docs/user-guide/plan-preview/)`
	actionBadgeURLFormat = "[![ACTIONS](https://img.shields.io/static/v1?label=PipeCD&message=Action_Log&style=flat)](%s)"

	noChangeTitleFormat       = "Ran plan-preview against head commit %s of this pull request. PipeCD detected `0` updated application. It means no deployment will be triggered once this pull request got merged.\n"
	hasChangeTitleFormat      = "Ran plan-preview against head commit %s of this pull request. PipeCD detected `%d` updated applications and here are their plan results. Once this pull request got merged their deployments will be triggered to run as these estimations.\n"
	detailsFormat             = "<details>\n<summary>Details (Click me)</summary>\n<p>\n\n``` %s\n%s\n```\n</p>\n</details>\n\n"
	detailsOmittedMessage     = "The details are too long to display. Please check the actions log to see full details.\n\n"
	commentTruncatedMessage   = "\n**This comment is too long, so the rest was left out. Please check the actions log to see the full result.**\n"
	appInfoWithEnvFormat      = "app: [%s](%s), env: %s, kind: %s"
	appInfoWithoutEnvFormat   = "app: [%s](%s), kind: %s"
	appInfoWithEnvFormatV1    = "app: [%s](%s), env: %s, planned plugin(s): %s"
	appInfoWithoutEnvFormatV1 = "app: [%s](%s), planned plugin(s): %s"

	// GitHub rejects a comment that has more characters.
	ghMessageLenLimit = 65536

	githubServerURLEnv  = "GITHUB_SERVER_URL"
	githubRepositoryEnv = "GITHUB_REPOSITORY"
	githubRunIDEnv      = "GITHUB_RUN_ID"

	// Terraform plan format
	prefixTerraformPlan = "Terraform will perform the following actions:"
	// Terraform changes to outputs format
	prefixTerraformChangesToOutput = "Changes to Outputs:"
)

// makeCommentBody makes a comment that GitHub accepts: details are omitted when
// they do not fit, and if there are too many applications the comment is cut.
func makeCommentBody(event *githubEvent, r *PlanPreviewResult, title string) string {
	// The titles, summaries and errors count as well, so the details can only
	// use the space that is left.
	withoutDetails := renderCommentBody(event, r, title, 0)
	space := ghMessageLenLimit - utf8.RuneCountInString(withoutDetails)

	return truncateCommentBody(renderCommentBody(event, r, title, space))
}

// truncateCommentBody cuts the comment after the last line that fits.
func truncateCommentBody(body string) string {
	runes := []rune(body)
	if len(runes) <= ghMessageLenLimit {
		return body
	}
	body = string(runes[:ghMessageLenLimit-utf8.RuneCountInString(commentTruncatedMessage)])
	if i := strings.LastIndex(body, "\n"); i >= 0 {
		body = body[:i+1]
	}
	return body + commentTruncatedMessage
}

// renderCommentBody replaces details with a short message if they need more than
// the given space, in addition to the space of that message.
func renderCommentBody(event *githubEvent, r *PlanPreviewResult, title string, space int) string {
	var b strings.Builder

	writeDetails := func(lang, details string) {
		if details == "" {
			return
		}
		details = fmt.Sprintf(detailsFormat, lang, details)
		needed := max(0, utf8.RuneCountInString(details)-utf8.RuneCountInString(detailsOmittedMessage))
		if needed > space {
			b.WriteString(detailsOmittedMessage)
			return
		}
		space -= needed
		b.WriteString(details)
	}

	fmt.Fprintf(&b, "%s\n", makeFilterComment(title))

	if !r.HasError() {
		b.WriteString(successBadgeURL)
	} else {
		b.WriteString(failureBadgeURL)
	}

	if actionLogURL := makeActionLogURL(); actionLogURL != "" {
		fmt.Fprintf(&b, " ")
		fmt.Fprintf(&b, actionBadgeURLFormat, actionLogURL)
	}
	b.WriteString("\n\n")

	if title != "" {
		fmt.Fprintf(&b, "# %s\n\n", title)
	}

	if event.IsComment {
		fmt.Fprintf(&b, "@%s ", event.SenderLogin)
	}

	if r.NoChange() {
		fmt.Fprintf(&b, noChangeTitleFormat, event.HeadCommit)
		return b.String()
	}

	fmt.Fprintf(&b, hasChangeTitleFormat, event.HeadCommit, len(r.Applications))

	changedApps, pipelineApps, quickSyncApps := groupApplicationResults(r.Applications)
	if len(changedApps)+len(pipelineApps)+len(quickSyncApps) > 0 {
		b.WriteString("\n## Plans\n\n")
	}

	for _, app := range changedApps {
		fmt.Fprintf(&b, "### %s\n", makeTitleText(&app.ApplicationInfo))
		fmt.Fprintf(&b, "Sync strategy: %s\n", app.SyncStrategy)

		if app.AllPluginNames == "" {
			// pipedv0
			fmt.Fprintf(&b, "Summary: %s\n\n", app.PlanSummary)
			var (
				lang    = "diff"
				details = app.PlanDetails
			)
			if app.ApplicationKind == "TERRAFORM" {
				if shortened, err := generateTerraformShortPlanDetails(details); err == nil {
					details = shortened
				}
				details = terraformPlanToDiff(details)
			}
			writeDetails(lang, details)
		} else {
			// pipedv1
			fmt.Fprintf(&b, "  Plugin(s): %s\n", app.AllPluginNames)
			fmt.Fprintf(&b, "  Summary:\n")
			for _, ppr := range app.PluginPlanResults {
				fmt.Fprintf(&b, "  - %s(%s): %s\n", ppr.PluginName, ppr.DeployTarget, ppr.PlanSummary)
			}
			fmt.Fprint(&b, "\n  Details:\n")
			for _, ppr := range app.PluginPlanResults {
				fmt.Fprintf(&b, "  - %s(%s):\n", ppr.PluginName, ppr.DeployTarget)

				var (
					lang    = ppr.DiffLanguage
					details = string(ppr.PlanDetails)
				)
				switch lang {
				case "":
					lang = "diff" // Use diff by default
				case "hcl":
					if shortened, err := generateTerraformShortPlanDetails(details); err == nil {
						details = shortened
					}
					details = terraformPlanToDiff(details)
					lang = "diff"
				}
				writeDetails(lang, details)
			}
		}

	}

	if len(pipelineApps)+len(quickSyncApps) > 0 {
		b.WriteString("### No resource changes were detected but the following apps will also be triggered\n")

		if len(pipelineApps) > 0 {
			b.WriteString("\n###### `PIPELINE`\n")
			for _, app := range pipelineApps {
				fmt.Fprintf(&b, "\n- %s\n", makeTitleText(&app.ApplicationInfo))
			}
		}

		if len(quickSyncApps) > 0 {
			b.WriteString("\n###### `QUICK_SYNC`\n")
			for _, app := range quickSyncApps {
				fmt.Fprintf(&b, "\n- %s\n", makeTitleText(&app.ApplicationInfo))
			}
		}
	}

	if !r.HasError() {
		return b.String()
	}

	fmt.Fprintf(&b, "\n## NOTE\n\n")

	if len(r.FailureApplications) > 0 {
		fmt.Fprintf(&b, "**An error occurred while building plan-preview for the following applications**\n")

		for _, app := range r.FailureApplications {
			fmt.Fprintf(&b, "\n### %s\n", makeTitleText(&app.ApplicationInfo))
			fmt.Fprintf(&b, "Reason: %s\n\n", app.Reason)

			if app.AllPluginNames == "" {
				// pipedv0
				var lang = "diff"
				if app.ApplicationKind == "TERRAFORM" {
					lang = "hcl"
				}

				writeDetails(lang, app.PlanDetails)
			} else {
				// pipedv1
				for _, ppr := range app.PluginPlanResults {
					fmt.Fprintf(&b, "  - %s(%s):\n", ppr.PluginName, ppr.DeployTarget)
					writeDetails(ppr.DiffLanguage, string(ppr.PlanDetails))
				}
			}
		}
	}

	if len(r.FailurePipeds) > 0 {
		fmt.Fprintf(&b, "**An error occurred while building plan-preview for applications of the following Pipeds**\n")

		for _, piped := range r.FailurePipeds {
			fmt.Fprintf(&b, "\n### piped: [%s](%s)\n", piped.PipedID, piped.PipedURL)
			fmt.Fprintf(&b, "Reason: %s\n\n", piped.Reason)
		}
	}

	return b.String()
}

func groupApplicationResults(apps []ApplicationResult) (changes, pipelines, quicks []ApplicationResult) {
	for _, app := range apps {
		if !app.NoChange {
			changes = append(changes, app)
			continue
		}
		if app.SyncStrategy == "PIPELINE" {
			pipelines = append(pipelines, app)
			continue
		}
		quicks = append(quicks, app)
	}
	return
}

func makeActionLogURL() string {
	serverURL := os.Getenv(githubServerURLEnv)
	if serverURL == "" {
		return ""
	}

	repoURL := os.Getenv(githubRepositoryEnv)
	if repoURL == "" {
		return ""
	}

	runID := os.Getenv(githubRunIDEnv)
	if runID == "" {
		return ""
	}

	return fmt.Sprintf("%s/%s/actions/runs/%s", serverURL, repoURL, runID)
}

func makeTitleText(app *ApplicationInfo) string {
	if app.AllPluginNames == "" {
		// pipedv0
		if app.Env == "" {
			return fmt.Sprintf(appInfoWithoutEnvFormat, app.ApplicationName, app.ApplicationURL, strings.ToLower(app.ApplicationKind))
		}
		return fmt.Sprintf(appInfoWithEnvFormat, app.ApplicationName, app.ApplicationURL, app.Env, strings.ToLower(app.ApplicationKind))
	} else {
		// pipedv1
		if app.Env == "" {
			return fmt.Sprintf(appInfoWithoutEnvFormatV1, app.ApplicationName, app.ApplicationURL, app.PlannedPluginNames)
		}
		return fmt.Sprintf(appInfoWithEnvFormatV1, app.ApplicationName, app.ApplicationURL, app.Env, app.PlannedPluginNames)
	}
}

func generateTerraformShortPlanDetails(details string) (string, error) {
	r := strings.NewReader(details)
	scanner := bufio.NewScanner(r)
	var (
		start, length int
		newLine       = len([]byte("\n"))
	)
	// NOTE: scanner.Scan() return false if the buffer size of one line exceed bufio.MaxScanTokenSize(65536 byte).
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, prefixTerraformPlan) || strings.Contains(line, prefixTerraformChangesToOutput) {
			start = length
			break
		}
		length += len(scanner.Bytes())
		length += newLine
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return details[start:], nil
}

// terraformChangeMarkers are the markers Terraform puts in front of a changed
// line of a plan, longest first so that "-/+" is not matched as "-".
var terraformChangeMarkers = []string{"-/+", "+/-", "+", "-"}

// terraformHeredocStart matches the start of a heredoc value in a plan, such
// as `user_data = <<-EOT`, and captures the delimiter that ends it.
var terraformHeredocStart = regexp.MustCompile(`<<-?([A-Za-z_][A-Za-z0-9_]*)\s*$`)

// terraformPlanToDiff rewrites a Terraform plan so that GitHub renders its
// added and removed lines in color inside a "diff" code block. GitHub colors a
// line only when its first character is "+" or "-", but Terraform indents the
// marker, so the marker is moved to the start of the line and the indentation
// is kept after it. Lines without a marker, such as "~" updates and "#"
// comments, are returned unchanged. Lines inside a heredoc value are returned
// unchanged as well, because their content is literal and a YAML list item
// such as "- nginx" is not a change marker.
func terraformPlanToDiff(details string) string {
	var (
		lines            = strings.Split(details, "\n")
		heredocDelimiter string
	)
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " ")

		if heredocDelimiter != "" {
			if trimmed == heredocDelimiter {
				heredocDelimiter = ""
			}
			continue
		}
		if m := terraformHeredocStart.FindStringSubmatch(line); m != nil {
			heredocDelimiter = m[1]
		}

		indent := line[:len(line)-len(trimmed)]
		if indent == "" {
			continue
		}
		for _, marker := range terraformChangeMarkers {
			if strings.HasPrefix(trimmed, marker+" ") {
				lines[i] = marker + indent + trimmed[len(marker):]
				break
			}
		}
	}
	return strings.Join(lines, "\n")
}

func minimizePreviousComment(ctx context.Context, ghGraphQLClient *githubv4.Client, event *githubEvent, key string) {
	// Find comments we sent before
	comment, err := findLatestPlanPreviewComment(ctx, ghGraphQLClient, event.Owner, event.Repo, event.PRNumber, key)
	if err != nil {
		log.Printf("Unable to find the previous comment to minimize (%v)\n", err)
	}

	if comment == nil {
		return
	}

	if bool(comment.IsMinimized) {
		log.Println("Previous plan-preview comment has already minimized. So don't minimize anything")
		return
	}

	if err := minimizeComment(ctx, ghGraphQLClient, comment.ID, "OUTDATED"); err != nil {
		log.Printf("warning: cannot minimize comment: %s\n", err.Error())
		return
	}

	log.Println("Successfully minimized last plan-preview result on pull request")
}
