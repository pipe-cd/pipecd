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
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseCommit(t *testing.T) {
	log, err := testdata.ReadFile("testdata/log.txt")
	require.NoError(t, err)
	require.NotNil(t, log)

	expected := []Commit{
		{
			Author:                  "nghialv",
			Committer:               "kapetanios-robot",
			CreatedAt:               1565752022,
			Hash:                    "74e20ede0242fdc7fd75b5be56e8d7fa72060707",
			AbbreviatedHash:         "74e20ed",
			ParentHashes:            []string{"ea8674c36467fc4d5a2e7900fa47e6c0d7b40948"},
			AbbreviatedParentHashes: []string{"ea8674c"},
			Subject:                 "wip",
		},
		{
			Author:                  "Le Van Nghia",
			Committer:               "kapetanios-robot",
			CreatedAt:               1565749682,
			Hash:                    "c9a7596e7e92ea5e3f03eeb951f632acb02b88a3",
			AbbreviatedHash:         "c9a7596",
			ParentHashes:            []string{"74e20ede0242fdc7fd75b5be56e8d7fa72060707"},
			AbbreviatedParentHashes: []string{"74e20ed"},
			Subject:                 `Add implementation of inplug service (#648)`,
			Body: `**What this PR does / why we need it**:

**Which issue(s) this PR fixes**:

Fixes #

**Does this PR introduce a user-facing change?**:
<!--
If no, just write "NONE" in the release-note block below.
-->
` + "```" + `release-note
NONE
` + "```" + `

This PR was merged by Kapetanios.`,
		},
		{
			Author:                  "nghialv",
			Committer:               "kapetanios-robot",
			CreatedAt:               2565752022,
			Hash:                    "24e20ede0242fdc7fd75b5be56e8d7fa72060707",
			AbbreviatedHash:         "24e20ed",
			ParentHashes:            []string{"74e20ede0242fdc7fd75b5be56e8d7fa72060707", "c9a7596e7e92ea5e3f03eeb951f632acb02b88a3"},
			AbbreviatedParentHashes: []string{"74e20ed", "c9a7596"},
			Subject:                 `Added commands to "kapectl" for creating, updating project secret (#475)`,
		},
	}
	commits, err := parseCommits(string(log))
	require.NoError(t, err)
	sort.Slice(expected, func(i, j int) bool {
		return expected[i].Hash > expected[j].Hash
	})
	sort.Slice(commits, func(i, j int) bool {
		return commits[i].Hash > commits[j].Hash
	})
	assert.Equal(t, expected, commits)
}

func TestChangedFilesNonASCIIPath(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}

	dir := t.TempDir()
	runGit := func(args ...string) string {
		cmd := exec.Command(gitPath, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return string(out)
	}

	runGit("init", "-q")
	runGit("commit", "-q", "--allow-empty", "-m", "base")
	from := strings.TrimSpace(runGit("rev-parse", "HEAD"))

	files := []string{"README.md", filepath.Join("services", "café", "RELEASE")}
	for _, f := range files {
		p := filepath.Join(dir, f)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte("tag: v0.1.0\n"), 0o644))
	}
	runGit("add", ".")
	runGit("commit", "-q", "-m", "add files")
	to := strings.TrimSpace(runGit("rev-parse", "HEAD"))

	got, err := changedFiles(context.Background(), gitPath, dir, from, to)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"README.md", "services/café/RELEASE"}, got)
}
