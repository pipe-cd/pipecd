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

package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChangedFiles(t *testing.T) {
	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()

	var (
		org      = "test-repo-org"
		repoName = "repo-changed-files"
		ctx      = context.Background()
	)

	err = faker.makeRepo(org, repoName)
	require.NoError(t, err)
	r := &repo{
		dir:     faker.repoDir(org, repoName),
		gitPath: faker.gitPath,
	}

	previousCommit, err := r.GetCommitForRev(ctx, "HEAD")
	require.NoError(t, err)
	require.NotEqual(t, "", previousCommit.Hash)

	err = os.MkdirAll(filepath.Join(r.dir, "new-dir"), os.ModePerm)
	require.NoError(t, err)
	path := filepath.Join(r.dir, "new-dir", "new-file.txt")
	err = os.WriteFile(path, []byte("content"), os.ModePerm)
	require.NoError(t, err)

	readmeFilePath := filepath.Join(r.dir, "README.md")
	err = os.WriteFile(readmeFilePath, []byte("new content"), os.ModePerm)
	require.NoError(t, err)

	err = r.addCommit(ctx, "Added new file", nil)
	require.NoError(t, err)

	headCommit, err := r.GetCommitForRev(ctx, "HEAD")
	require.NoError(t, err)
	require.NotEqual(t, "", headCommit.Hash)

	changedFiles, err := r.ChangedFiles(ctx, previousCommit.Hash, headCommit.Hash)
	sort.Strings(changedFiles)
	expectedChangedFiles := []string{
		"new-dir/new-file.txt",
		"README.md",
	}
	sort.Strings(expectedChangedFiles)

	require.NoError(t, err)
	assert.Equal(t, expectedChangedFiles, changedFiles)
}

func TestChangedFilesSpecialCharacters(t *testing.T) {
	t.Parallel()

	apps := []string{
		"café",
		"アプリ",
		"plain",
		"with space",
	}
	// Characters that git quotes even with core.quotePath=false.
	// They are not allowed in Windows file names.
	if runtime.GOOS != "windows" {
		apps = append(apps, `quo"te`, "new\nline")
	}

	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}

	run("init")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "test")
	// Make the test independent of the developer's global git config.
	run("config", "core.quotePath", "true")

	write := func(content string) {
		for _, a := range apps {
			p := filepath.Join(dir, "apps", a, "deploy.yaml")
			require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
			require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
		}
	}

	write("a")
	run("add", ".")
	run("commit", "-m", "base")
	write("b")
	run("commit", "-am", "change")

	r := &repo{dir: dir, gitPath: "git"}
	got, err := r.ChangedFiles(context.Background(), "HEAD~1", "HEAD")
	require.NoError(t, err)

	want := make([]string, 0, len(apps))
	for _, a := range apps {
		// git always reports paths with forward slashes.
		want = append(want, "apps/"+a+"/deploy.yaml")
	}
	assert.ElementsMatch(t, want, got)
}

func TestChangedFilesRename(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}

	run("init")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "test")
	// Make the test independent of the developer's global git config.
	run("config", "diff.renames", "true")

	oldPath := filepath.Join(dir, "apps", "app-a", "configmap.yaml")
	require.NoError(t, os.MkdirAll(filepath.Dir(oldPath), 0o755))
	require.NoError(t, os.WriteFile(oldPath, []byte("kind: ConfigMap\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "apps", "app-b"), 0o755))
	run("add", ".")
	run("commit", "-m", "base")

	run("mv", "apps/app-a/configmap.yaml", "apps/app-b/configmap.yaml")
	run("commit", "-m", "move")

	r := &repo{dir: dir, gitPath: "git"}
	got, err := r.ChangedFiles(context.Background(), "HEAD~1", "HEAD")
	require.NoError(t, err)

	// A renamed file must report both the old and the new path.
	assert.ElementsMatch(t, []string{
		"apps/app-a/configmap.yaml",
		"apps/app-b/configmap.yaml",
	}, got)
}

func TestAddCommit(t *testing.T) {
	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()

	var (
		org      = "test-repo-org"
		repoName = "repo-add-commit"
		ctx      = context.Background()
	)

	err = faker.makeRepo(org, repoName)
	require.NoError(t, err)
	r := &repo{
		dir:     faker.repoDir(org, repoName),
		gitPath: faker.gitPath,
	}

	commits, err := r.ListCommits(ctx, "")
	require.NoError(t, err)
	require.Equal(t, 1, len(commits))

	path := filepath.Join(r.dir, "new-file.txt")
	err = os.WriteFile(path, []byte("content"), os.ModePerm)
	require.NoError(t, err)

	err = r.addCommit(ctx, "Added new file with trailers", map[string]string{"Test-Hoge": "fuga", "abc": "def", "ABC": "def", "abe": "def"})
	require.NoError(t, err)

	err = r.addCommit(ctx, "No change", nil)
	require.Equal(t, ErrNoChange, err)

	err = os.WriteFile(path, []byte("fixed content"), os.ModePerm)
	require.NoError(t, err)
	err = r.addCommit(ctx, "Fixed new file without trailers", nil)
	require.NoError(t, err)

	commits, err = r.ListCommits(ctx, "")
	require.NoError(t, err)
	require.Equal(t, 3, len(commits))
	assert.Equal(t, "Fixed new file without trailers", commits[0].Message)
	assert.Equal(t, "", commits[0].Body)
	assert.Equal(t, "Added new file with trailers", commits[1].Message)
	assert.Equal(t, "ABC: def\nTest-Hoge: fuga\nabc: def\nabe: def", commits[1].Body)
}

func TestCommitChanges(t *testing.T) {
	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()

	var (
		org      = "test-repo-org"
		repoName = "repo-commit-changes"
		ctx      = context.Background()
	)

	err = faker.makeRepo(org, repoName)
	require.NoError(t, err)
	r := &repo{
		dir:     faker.repoDir(org, repoName),
		gitPath: faker.gitPath,
	}

	commits, err := r.ListCommits(ctx, "")
	require.NoError(t, err)
	require.Equal(t, 1, len(commits))

	changes := map[string][]byte{
		"README.md":     []byte("new-readme"),
		"a/b/c/new.txt": []byte("new-hello"),
	}
	err = r.CommitChanges(ctx, "new-branch", "New commit with changes", true, changes, nil)
	require.NoError(t, err)

	commits, err = r.ListCommits(ctx, "")
	require.NoError(t, err)
	require.Equal(t, 2, len(commits))
	assert.Equal(t, "New commit with changes", commits[0].Message)
	assert.Equal(t, "", commits[0].Body)

	// Commit with trailers
	trailers := map[string]string{
		"test": "hoge",
	}
	changes2 := map[string][]byte{
		"README.md": []byte("new-readme2"),
	}
	err = r.CommitChanges(ctx, "new-branch2", "New commit with changes and trailers", true, changes2, trailers)
	require.NoError(t, err)

	commits, err = r.ListCommits(ctx, "")
	require.NoError(t, err)
	require.Equal(t, 3, len(commits))
	assert.Equal(t, "New commit with changes and trailers", commits[0].Message)
	assert.Equal(t, "test: hoge", commits[0].Body)

	// Check the content of the latest commit
	bytes, err := os.ReadFile(filepath.Join(r.dir, "README.md"))
	require.NoError(t, err)
	assert.Equal(t, string(changes2["README.md"]), string(bytes))

	bytes, err = os.ReadFile(filepath.Join(r.dir, "a/b/c/new.txt"))
	require.NoError(t, err)
	assert.Equal(t, string(changes["a/b/c/new.txt"]), string(bytes))
}

func Test_setGCAutoDetach(t *testing.T) {
	getGCAutoDetach := func(ctx context.Context, repo *repo) (bool, error) {
		cmd := exec.CommandContext(ctx, repo.gitPath, "config", "--get", "gc.autoDetach")
		cmd.Dir = repo.dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			return false, err
		}
		v, err := strconv.ParseBool(strings.TrimSuffix(string(out), "\n"))
		if err != nil {
			return false, err
		}

		return v, nil
	}

	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()

	var (
		org      = "test-repo-org"
		repoName = "repo-set-gc-auto-detach"
		ctx      = context.Background()
	)

	err = faker.makeRepo(org, repoName)
	require.NoError(t, err)

	r := &repo{
		dir:     faker.repoDir(org, repoName),
		gitPath: faker.gitPath,
	}

	// set  as true firstly, and then set as false.
	// set true
	err = r.setGCAutoDetach(ctx, true)
	require.NoError(t, err)

	got, err := getGCAutoDetach(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	require.NoError(t, err)

	assert.Equal(t, true, got)

	// set false
	err = r.setGCAutoDetach(ctx, false)
	require.NoError(t, err)

	got, err = getGCAutoDetach(ctx, r)
	require.NoError(t, err)

	assert.Equal(t, false, got)
}

func TestCopy(t *testing.T) {
	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()

	var (
		org      = "test-repo-org"
		repoName = "repo-copy"
		ctx      = context.Background()
	)

	err = faker.makeRepo(org, repoName)
	require.NoError(t, err)
	r := &repo{
		dir:     faker.repoDir(org, repoName),
		gitPath: faker.gitPath,
	}

	commits, err := r.ListCommits(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, 1, len(commits))

	tmpDir := filepath.Join(faker.dir, "tmp-repo")
	newRepo, err := r.Copy(tmpDir)
	require.NoError(t, err)

	assert.NotEqual(t, r, newRepo)

	assert.NoError(t, newRepo.Clean())
}

func TestCopyToModify(t *testing.T) {
	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()

	var (
		org      = "test-repo-org"
		repoName = "repo-copy"
		ctx      = context.Background()
	)

	err = faker.makeRepo(org, repoName)
	require.NoError(t, err)
	r := &repo{
		dir:     faker.repoDir(org, repoName),
		gitPath: faker.gitPath,
		remote:  faker.repoDir(org, repoName), // use the same directory as remote, it's not a real remote. it's strange but it's ok for testing.
	}

	commits, err := r.ListCommits(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, 1, len(commits))

	tmpDir := filepath.Join(faker.dir, "tmp-repo")
	newRepo, err := r.CopyToModify(tmpDir)
	require.NoError(t, err)

	// we can copy the repo to another directory multiple times
	tmpDir2 := filepath.Join(faker.dir, "tmp-repo2")
	newRepo2, err := r.CopyToModify(tmpDir2)
	require.NoError(t, err)

	assert.NotEqual(t, r, newRepo)

	newRepoCommits, err := newRepo.ListCommits(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, 1, len(newRepoCommits))

	assert.Equal(t, commits, newRepoCommits)
	assert.NoError(t, newRepo.Clean())
	assert.NoError(t, newRepo2.Clean())
}

func TestGetCommitForRev(t *testing.T) {
	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()

	var (
		org      = "test-repo-org"
		repoName = "repo-get-commit-from-rev"
		ctx      = context.Background()
	)

	err = faker.makeRepo(org, repoName)
	require.NoError(t, err)
	r := &repo{
		dir:     faker.repoDir(org, repoName),
		gitPath: faker.gitPath,
	}

	commits, err := r.ListCommits(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, 1, len(commits))

	commit, err := r.GetCommitForRev(ctx, "HEAD")
	require.NoError(t, err)
	assert.Equal(t, commits[0].Hash, commit.Hash)
}

func TestPull(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name string
		// The commands that a developer runs after piped cloned the repository.
		commands [][]string
		expected string
	}{
		{
			name:     "no change",
			expected: "second",
		},
		{
			name: "a new commit",
			commands: [][]string{
				{"commit", "--allow-empty", "-m", "third"},
				{"push", "origin", "main"},
			},
			expected: "third",
		},
		{
			name: "the last commit was amended",
			commands: [][]string{
				{"commit", "--allow-empty", "--amend", "-m", "second amended"},
				{"push", "--force", "origin", "main"},
			},
			expected: "second amended",
		},
		{
			name: "the last commit was removed",
			commands: [][]string{
				{"reset", "--hard", "HEAD~1"},
				{"push", "--force", "origin", "main"},
			},
			expected: "first",
		},
		{
			name: "the last commit was removed and another one was added",
			commands: [][]string{
				{"reset", "--hard", "HEAD~1"},
				{"commit", "--allow-empty", "-m", "third"},
				{"push", "--force", "origin", "main"},
			},
			expected: "third",
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var (
				ctx       = context.Background()
				dir       = t.TempDir()
				remote    = filepath.Join(dir, "remote")
				developer = filepath.Join(dir, "developer")
			)
			git := func(dir string, args ...string) {
				cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				require.NoError(t, err, string(out))
			}
			git(dir, "init", "--bare", "--initial-branch=main", remote)
			git(dir, "init", "--initial-branch=main", developer)
			git(developer, "remote", "add", "origin", remote)
			for i, message := range []string{"first", "second"} {
				require.NoError(t, os.WriteFile(filepath.Join(developer, "file.txt"), []byte(message), os.ModePerm))
				git(developer, "add", "file.txt")
				git(developer, "commit", "-m", message)
				if i == 1 {
					git(developer, "push", "origin", "main")
				}
			}

			c, err := NewClient()
			require.NoError(t, err)
			defer c.Clean()
			r, err := c.Clone(ctx, "repo-id", remote, "main", filepath.Join(dir, "piped"))
			require.NoError(t, err)

			for _, args := range tc.commands {
				git(developer, args...)
			}
			require.NoError(t, r.Pull(ctx, "main"))

			commit, err := r.GetLatestCommit(ctx)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, commit.Message)

			expectedContent, err := os.ReadFile(filepath.Join(developer, "file.txt"))
			require.NoError(t, err)
			content, err := os.ReadFile(filepath.Join(r.GetPath(), "file.txt"))
			require.NoError(t, err)
			assert.Equal(t, string(expectedContent), string(content))
		})
	}
}

func TestCleanPath(t *testing.T) {
	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()

	var (
		org      = "test-repo-org"
		repoName = "repo-clean-path"
		ctx      = context.Background()
	)

	err = faker.makeRepo(org, repoName)
	require.NoError(t, err)
	r := &repo{
		dir:     faker.repoDir(org, repoName),
		gitPath: faker.gitPath,
	}

	// create two directories and a file in each
	// repo-clean-path/part1/new-file.txt
	// repo-clean-path/part2/new-file.txt
	dirs := []string{"part1", "part2"}
	for _, dir := range dirs {
		partDir := filepath.Join(r.dir, dir)
		err = os.MkdirAll(partDir, os.ModePerm)
		require.NoError(t, err)

		path := filepath.Join(partDir, "new-file.txt")
		err = os.WriteFile(path, []byte("content"), os.ModePerm)
		require.NoError(t, err)
	}

	// create other dir outside the repo
	// repo-clean-path/outside-dir/new-file.txt
	outsideDir := filepath.Join(r.dir, "..", "outside-dir")
	require.NoError(t, err)

	err = os.MkdirAll(outsideDir, os.ModePerm)
	require.NoError(t, err)

	path := filepath.Join(outsideDir, "new-file.txt")
	err = os.WriteFile(path, []byte("content"), os.ModePerm)
	require.NoError(t, err)

	// clean the repo-dir/part1
	err = r.CleanPath(ctx, "part1")
	require.NoError(t, err)

	// check the repo-dir/part1 is removed
	_, err = os.Stat(filepath.Join(r.dir, "part1"))
	assert.True(t, os.IsNotExist(err))

	// check the repo-dir/part2 is still there
	_, err = os.Stat(filepath.Join(r.dir, "part2"))
	assert.NoError(t, err)

	// check the outside dir can't be cleaned with relative path
	err = r.CleanPath(ctx, "../outside-dir")
	require.Error(t, err)

	// check the outside dir can't be cleaned with relative path
	err = r.CleanPath(ctx, outsideDir)
	require.Error(t, err)
}
