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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseReleaseConfig(t *testing.T) {
	fakeShowCommitter := true
	testcases := []struct {
		name        string
		configFile  string
		expected    *ReleaseConfig
		expectedErr error
	}{
		{
			name:        "empty config",
			configFile:  "testdata/empty-config.txt",
			expectedErr: fmt.Errorf("tag must be specified"),
		},
		{
			name:       "valid config",
			configFile: "testdata/valid-config.txt",
			expected: &ReleaseConfig{
				Tag:  "v1.1.0",
				Name: "hello",
				CommitInclude: ReleaseCommitMatcherConfig{
					Contains: []string{
						"app/hello",
					},
				},
				CommitExclude: ReleaseCommitMatcherConfig{
					Prefixes: []string{
						"Merge pull request #",
					},
				},
				CommitCategories: []ReleaseCommitCategoryConfig{
					{
						ID:    "_category_0",
						Title: "Breaking Changes",
						ReleaseCommitMatcherConfig: ReleaseCommitMatcherConfig{
							Contains: []string{"change-category/breaking-change"},
						},
					},
					{
						ID:    "_category_1",
						Title: "New Features",
						ReleaseCommitMatcherConfig: ReleaseCommitMatcherConfig{
							Contains: []string{"change-category/new-feature"},
						},
					},
					{
						ID:    "_category_2",
						Title: "Notable Changes",
						ReleaseCommitMatcherConfig: ReleaseCommitMatcherConfig{
							Contains: []string{"change-category/notable-change"},
						},
					},
					{
						ID:                         "_category_3",
						Title:                      "Internal Changes",
						ReleaseCommitMatcherConfig: ReleaseCommitMatcherConfig{},
					},
				},
				ReleaseNoteGenerator: ReleaseNoteGeneratorConfig{
					ShowCommitter:       &fakeShowCommitter,
					UseReleaseNoteBlock: true,
				},
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := testdata.ReadFile(tc.configFile)
			require.NoError(t, err)

			cfg, err := parseReleaseConfig(data)
			assert.Equal(t, tc.expected, cfg)
			assert.Equal(t, tc.expectedErr, err)
		})
	}
}

func TestBuildReleaseCommits(t *testing.T) {
	ctx := context.Background()
	fakeShowCommitter := true
	config := ReleaseConfig{
		Tag:  "v1.1.0",
		Name: "hello",
		CommitInclude: ReleaseCommitMatcherConfig{
			Contains: []string{
				"app/hello",
			},
		},
		CommitExclude: ReleaseCommitMatcherConfig{
			Prefixes: []string{
				"Merge pull request #",
			},
		},
		CommitCategories: []ReleaseCommitCategoryConfig{
			{
				ID:    "breaking-change",
				Title: "Breaking Changes",
				ReleaseCommitMatcherConfig: ReleaseCommitMatcherConfig{
					Contains: []string{"change-category/breaking-change"},
				},
			},
			{
				ID:    "new-feature",
				Title: "New Features",
				ReleaseCommitMatcherConfig: ReleaseCommitMatcherConfig{
					Contains: []string{"change-category/new-feature"},
				},
			},
			{
				ID:    "notable-change",
				Title: "Notable Changes",
				ReleaseCommitMatcherConfig: ReleaseCommitMatcherConfig{
					Contains: []string{"change-category/notable-change"},
				},
			},
			{
				ID:                         "internal-change",
				Title:                      "Internal Changes",
				ReleaseCommitMatcherConfig: ReleaseCommitMatcherConfig{},
			},
		},
		ReleaseNoteGenerator: ReleaseNoteGeneratorConfig{
			ShowCommitter:       &fakeShowCommitter,
			UseReleaseNoteBlock: true,
		},
	}

	testcases := []struct {
		name     string
		commits  []Commit
		config   ReleaseConfig
		expected []ReleaseCommit
		wantErr  bool
	}{
		{
			name:     "empty",
			expected: []ReleaseCommit{},
			wantErr:  false,
		},
		{
			name: "ok",
			commits: []Commit{
				{
					Subject: "Commit 1 message",
					Body:    "commit 1\napp/hello\n- change-category/breaking-change",
				},
				{
					Subject: "Commit 2 message",
					Body:    "commit 2\napp/hello",
				},
				{
					Subject: "Commit 3 message",
					Body:    "commit 3\napp/hello\n- change-category/notable-change",
				},
				{
					Subject: "Commit 4 message",
					Body:    "commit 4\napp/hello\n```release-note\nCommit 4 release note\n```\n- change-category/notable-change\n",
				},
				{
					Subject: "Commit 5 message",
					Body:    "commit 5",
				},
			},
			config: config,
			expected: []ReleaseCommit{
				{
					Commit: Commit{
						Subject: "Commit 1 message",
						Body:    "commit 1\napp/hello\n- change-category/breaking-change",
					},
					CategoryName: "breaking-change",
					ReleaseNote:  "Commit 1 message",
				},
				{
					Commit: Commit{
						Subject: "Commit 2 message",
						Body:    "commit 2\napp/hello",
					},
					CategoryName: "internal-change",
					ReleaseNote:  "Commit 2 message",
				},
				{
					Commit: Commit{
						Subject: "Commit 3 message",
						Body:    "commit 3\napp/hello\n- change-category/notable-change",
					},
					CategoryName: "notable-change",
					ReleaseNote:  "Commit 3 message",
				},
				{
					Commit: Commit{
						Subject: "Commit 4 message",
						Body:    "commit 4\napp/hello\n```release-note\nCommit 4 release note\n```\n- change-category/notable-change\n",
					},
					CategoryName: "notable-change",
					ReleaseNote:  "Commit 4 release note",
				},
			},
			wantErr: false,
		},
		{
			name: "Add include condition: parent of merge commit",
			commits: []Commit{
				{
					Hash:         "a",
					ParentHashes: []string{"z"},
					Subject:      "Commit 1 message",
					Body:         "commit 1",
				},
				{
					Hash:         "b",
					ParentHashes: []string{"a"},
					Subject:      "Commit 2 message",
					Body:         "commit 2",
				},
				{
					Hash:         "c",
					ParentHashes: []string{"z", "b"},
					Subject:      "Commit 3 message",
					Body:         "commit 3\napp/hello\n- change-category/notable-change",
				},
				{
					Hash:         "d",
					ParentHashes: []string{"c"},
					Subject:      "Commit 4 message",
					Body:         "commit 4",
				},
				{
					Hash:         "e",
					ParentHashes: []string{"c", "d"},
					Subject:      "Commit 5 message",
					Body:         "commit 5",
				},
			},
			config: func(base ReleaseConfig) ReleaseConfig {
				base.CommitInclude.ParentOfMergeCommit = true
				return base
			}(config),
			expected: []ReleaseCommit{
				{
					Commit: Commit{
						Hash:         "a",
						ParentHashes: []string{"z"},
						Subject:      "Commit 1 message",
						Body:         "commit 1",
					},
					CategoryName: "internal-change",
					ReleaseNote:  "Commit 1 message",
				},
				{
					Commit: Commit{
						Hash:         "b",
						ParentHashes: []string{"a"},
						Subject:      "Commit 2 message",
						Body:         "commit 2",
					},
					CategoryName: "internal-change",
					ReleaseNote:  "Commit 2 message",
				},
				{
					Commit: Commit{
						Hash:         "c",
						ParentHashes: []string{"z", "b"},
						Subject:      "Commit 3 message",
						Body:         "commit 3\napp/hello\n- change-category/notable-change",
					},
					CategoryName: "notable-change",
					ReleaseNote:  "Commit 3 message",
				},
			},
			wantErr: false,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := buildReleaseCommits(ctx, nil, tc.commits, tc.config, nil)
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestRenderReleaseNote(t *testing.T) {
	testcases := []struct {
		name     string
		proposal ReleaseProposal
		config   ReleaseConfig
		expected string
	}{
		{
			name: "no category",
			proposal: ReleaseProposal{
				Tag:    "v0.2.0",
				PreTag: "v0.1.0",
				Commits: []ReleaseCommit{
					{
						Commit: Commit{
							Subject: "Commit 1 message",
							Body:    "commit 1\n- change-category/breaking-change",
						},
						ReleaseNote: "Commit 1 message",
					},
					{
						Commit: Commit{
							Subject: "Commit 2 message",
							Body:    "commit 2",
						},
						ReleaseNote: "Commit 2 message",
					},
					{
						Commit: Commit{
							Subject: "Commit 3 message",
							Body:    "commit 3\n- change-category/notable-change",
						},
						ReleaseNote: "Commit 3 message",
					},
					{
						Commit: Commit{
							Subject: "Commit 4 message",
							Body:    "commit 4\n```release-note\nCommit 4 release note\n```\n- change-category/notable-change",
						},
						ReleaseNote: "Commit 4 release note",
					},
				},
			},
			config:   ReleaseConfig{},
			expected: "testdata/no-category-release-note.txt",
		},
		{
			name: "has category",
			proposal: ReleaseProposal{
				Tag:    "v0.2.0",
				PreTag: "v0.1.0",
				Commits: []ReleaseCommit{
					{
						Commit: Commit{
							Subject: "Commit 1 message",
							Body:    "commit 1\n- change-category/breaking-change",
						},
						CategoryName: "breaking-change",
						ReleaseNote:  "Commit 1 message",
					},
					{
						Commit: Commit{
							Subject: "Commit 2 message",
							Body:    "commit 2",
						},
						CategoryName: "internal-change",
						ReleaseNote:  "Commit 2 message",
					},
					{
						Commit: Commit{
							Subject: "Commit 3 message",
							Body:    "commit 3\n- change-category/notable-change",
						},
						CategoryName: "notable-change",
						ReleaseNote:  "Commit 3 message",
					},
					{
						Commit: Commit{
							Subject: "Commit 4 message",
							Body:    "commit 4\n```release-note\nCommit 4 release note\n```\n- change-category/notable-change",
						},
						CategoryName: "notable-change",
						ReleaseNote:  "Commit 4 release note",
					},
				},
			},
			config: ReleaseConfig{
				CommitCategories: []ReleaseCommitCategoryConfig{
					{
						ID:    "breaking-change",
						Title: "Breaking Changes",
					},
					{
						ID:    "new-feature",
						Title: "New Features",
					},
					{
						ID:    "notable-change",
						Title: "Notable Changes",
					},
					{
						ID:    "internal-change",
						Title: "Internal Changes",
					},
				},
			},
			expected: "testdata/has-category-release-note.txt",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got := renderReleaseNote(tc.proposal, tc.config)

			expected, err := testdata.ReadFile(tc.expected)
			require.NoError(t, err)

			assert.Equal(t, string(expected), string(got))
		})
	}
}

func TestBuildReleaseProposal_LastReleaseOnReleaseBranch(t *testing.T) {
	t.Parallel()

	repoDir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	commit := func(message, file, content string) string {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(repoDir, file), []byte(content), 0600))
		git("add", file)
		git("commit", "--no-gpg-sign", "-m", message)
		return git("rev-parse", "HEAD")
	}

	// v0.1.1 is released from a release branch with a fix that was picked from the main branch.
	git("init", "-b", "main")
	commit("Release v0.1.0", "RELEASE", "tag: v0.1.0")
	git("tag", "--no-sign", "v0.1.0")
	fix := commit("Fix the bug (#1)", "fix.txt", "fix")
	git("checkout", "-b", "release-v0.1.x", "v0.1.0")
	git("cherry-pick", "--no-gpg-sign", fix)
	git("commit", "--amend", "--no-gpg-sign", "-m", "Fix the bug (#1) (#2)")
	commit("Release v0.1.1", "RELEASE", "tag: v0.1.1")
	git("tag", "--no-sign", "v0.1.1")

	// v0.2.0 is released from the main branch.
	git("checkout", "main")
	base := commit("Update RELEASE to v0.1.1 (#3)", "RELEASE", "tag: v0.1.1")
	commit("Add a feature (#4)", "feature.txt", "feature")
	head := commit("Release v0.2.0 (#5)", "RELEASE", "tag: v0.2.0")

	p, err := buildReleaseProposal(context.Background(), nil, "RELEASE", "git", repoDir, &githubEvent{
		BaseCommit: base,
		HeadCommit: head,
	})
	require.NoError(t, err)

	subjects := make([]string, 0, len(p.Commits))
	for _, c := range p.Commits {
		subjects = append(subjects, c.Subject)
	}
	assert.Equal(t, "v0.1.1", p.PreTag)
	assert.Equal(t, []string{
		"Release v0.2.0 (#5)",
		"Add a feature (#4)",
		"Update RELEASE to v0.1.1 (#3)",
		"Fix the bug (#1)",
	}, subjects)
}
