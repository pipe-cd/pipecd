# CI Overview

An overview of PipeCD’s GitHub Actions CI workflows, what each workflow does,
and when it runs.

## Who Is This Document For?

This document is intended for contributors who:
- submit pull requests to PipeCD
- want to understand which CI workflows run and why
- need basic context to debug CI failures
---

## CI Philosophy

PipeCD’s CI is designed to:
- provide fast feedback on pull requests
- prevent regressions on the default and release branches
- keep workflows explicit and deterministic
- automate release and publishing tasks safely

---

## Workflow Overview

Below is a brief description of each GitHub Actions workflow under
`.github/workflows/`.

### `test.yaml`
**What it does:** Runs Go unit tests to validate core functionality.  
**When it runs:** On pull requests and pushes to the default branch.

---

### `lint.yaml`
**What it does:** Runs linters and static analysis to enforce code quality.
The `docs` job checks changed Markdown files under `docs/content/` for
accessibility (markdownlint) and style (Vale). Run it locally with
`make lint/docs`.  
**When it runs:** On pull requests and pushes to the default branch.

---

### `build.yaml`
**What it does:** Builds PipeCD binaries to ensure the project compiles correctly.  
**When it runs:** On pull requests and pushes to the default branch.

---

### `gen.yaml`
**What it does:** Verifies that generated files are up to date.  
**When it runs:** On pull requests to prevent uncommitted generated changes.

---

### `web.yaml`
**What it does:** Builds and validates the PipeCD Web UI.  
**When it runs:** On pull requests that include web-related changes.

---

### `chart.yaml`
**What it does:** Validates Helm charts used to deploy PipeCD.  
**When it runs:** On pull requests affecting Helm chart files.

---

### `codeql-analysis.yaml`
**What it does:** Runs CodeQL security analysis to detect potential vulnerabilities.  
**When it runs:** On a scheduled basis and on selected pushes.

---

### `pull-request-event.yaml`
**What it does:** Nothing by itself. It only exists so that `labeler.yaml` and `first-time-contributor.yaml` can run after it with a token that has write permission, without using `pull_request_target`.  
**When it runs:** When a pull request is opened, reopened or updated.

---

### `labeler.yaml`
**What it does:** Automatically applies labels to pull requests based on changed files.  
**When it runs:** After `pull-request-event.yaml` completes, so when a pull request is opened or updated.

---

### `stale.yaml`
**What it does:** Marks and closes inactive issues and pull requests.  
**When it runs:** On a scheduled basis.

---

### `first-time-contributor.yaml`
**What it does:** Posts a welcome comment for first-time issue authors and first-time pull request authors. The pull request welcome includes helpful resources (contributing guide, DCO sign-off instructions, local check commands).
**When it runs:** For newly opened issues, and after `pull-request-event.yaml` completes for a pull request from a user with no previous pull requests in the repository.

---

### `thank-you.yaml`
**What it does:** Posts a thank-you comment to the pull request author, skipping bots and maintainers.  
**When it runs:** When a commit is pushed to `master`, for the merged pull request of that commit.

---

### `cherry_pick.yaml`
**What it does:** Automates cherry-picking changes into release branches.  
**When it runs:** When manually triggered by maintainers.

---

### `plugin_release.yaml`
**What it does:** Builds and publishes PipeCD plugins.  
**When it runs:** During plugin release workflows.

---

### `publish_binary.yaml`
**What it does:** Builds and publishes PipeCD binaries.  
**When it runs:** During release workflows.

---

### `publish_pipedv1_exp.yaml`
**What it does:** Builds and publishes experimental `pipedv1` container images.  
**When it runs:** On prerelease or experimental release triggers.

---

### `publish_image_chart.yaml`
**What it does:** Publishes Helm charts and related container images.  
**When it runs:** During release workflows.

---

### `publish_tool.yaml`
**What it does:** Builds and publishes PipeCD CLI and tooling images.  
**When it runs:** On tool release events.

---

### `publish_site.yaml`
**What it does:** Builds and publishes the PipeCD documentation website.  
**When it runs:** On documentation updates and release events.

---

### `prerelease.yaml`
**What it does:** Prepares prerelease artifacts for testing and validation.  
**When it runs:** When a prerelease is triggered.

---

### `release.yaml`
**What it does:** Orchestrates the full PipeCD release process.  
**When it runs:** When a release is created.

---

### `build_tool.yaml`
**What it does:** Builds internal tooling images used by CI and release workflows.  
**When it runs:** On pushes affecting tool-related code.

---

## Debugging CI Failures

When a CI check fails:
1. Identify which workflow failed.
2. Read the workflow name to understand its responsibility.
3. Check the job logs for the specific failure.

Most CI failures are scoped to a single concern (tests, lint, build, or web),
which usually makes the root cause clear.

## References

- **PipeCD GitHub Actions workflows**  
  https://github.com/pipe-cd/pipecd/tree/master/.github/workflows

- **Contributing Guide**  
  https://github.com/pipe-cd/pipecd/blob/master/CONTRIBUTING.md

- **GitHub Actions documentation**  
  https://docs.github.com/en/actions
