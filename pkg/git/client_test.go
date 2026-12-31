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
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestClone(t *testing.T) {
	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()

	c, err := NewClient()
	require.NoError(t, err)
	require.NotNil(t, c)
	defer c.Clean()

	err = faker.makeRepo("test-clone-org", "repo-1")
	require.NoError(t, err)
	err = faker.makeRepo("test-clone-org", "repo-2")
	require.NoError(t, err)

	ctx := context.Background()

	repo1Path, err := os.MkdirTemp("", "repo1path")
	require.NoError(t, err)
	repo1, err := c.Clone(ctx, "repo-1", filepath.Join(faker.dir, "test-clone-org/repo-1"), "", repo1Path)
	require.NoError(t, err)
	require.NotNil(t, repo1)
	defer func() {
		assert.NoError(t, repo1.Clean())
	}()
	commits1, err := repo1.ListCommits(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, 1, len(commits1))

	repo2Path, err := os.MkdirTemp("", "repo2path")
	require.NoError(t, err)
	repo2, err := c.Clone(ctx, "repo-2", filepath.Join(faker.dir, "test-clone-org/repo-2"), "", repo2Path)
	require.NoError(t, err)
	require.NotNil(t, repo2)
	defer func() {
		assert.NoError(t, repo2.Clean())
	}()
	commits2, err := repo1.ListCommits(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, 1, len(commits2))

	// Make sure client fetches the update.
	commander := gitCommander{
		gitPath: c.(*client).gitPath,
		dir:     faker.dir,
		org:     "test-clone-org",
		repo:    "repo-1",
	}
	err = commander.addCommit("note.txt", "note.text context")
	require.NoError(t, err)
	repo12Path, err := os.MkdirTemp("", "repo12path")
	require.NoError(t, err)
	repo12, err := c.Clone(ctx, "repo-1", filepath.Join(faker.dir, "test-clone-org/repo-1"), "master", repo12Path)
	require.NoError(t, err)
	require.NotNil(t, repo12)
	defer func() {
		assert.NoError(t, repo12.Clean())
	}()
	commits12, err := repo12.ListCommits(ctx, "")
	require.NoError(t, err)
	require.Equal(t, 2, len(commits12))
	assert.Equal(t, "Added note.txt", commits12[0].Message)
}

func TestRepoWithPassword(t *testing.T) {
	t.Parallel()

	const username, password = "user", "token"

	gitPath, err := exec.LookPath("git")
	require.NoError(t, err)
	execPath, err := exec.Command(gitPath, "--exec-path").Output()
	require.NoError(t, err)
	backend := filepath.Join(strings.TrimSpace(string(execPath)), "git-http-backend")
	if _, err := os.Stat(backend); err != nil {
		t.Skip("git-http-backend is not installed")
	}

	// Prepare a remote that requires basic authentication.
	faker, err := newFaker()
	require.NoError(t, err)
	defer faker.clean()
	require.NoError(t, faker.makeRepo("org", "repo"))
	bareDir := filepath.Join(t.TempDir(), "repo.git")
	out, err := exec.Command(gitPath, "clone", "--bare", faker.repoDir("org", "repo"), bareDir).CombinedOutput()
	require.NoError(t, err, string(out))
	out, err = exec.Command(gitPath, "-C", bareDir, "config", "http.receivepack", "true").CombinedOutput()
	require.NoError(t, err, string(out))

	handler := &cgi.Handler{
		Path: backend,
		Env:  []string{"GIT_PROJECT_ROOT=" + filepath.Dir(bareDir), "GIT_HTTP_EXPORT_ALL=1"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if u, p, ok := req.BasicAuth(); !ok || u != username || p != password {
			w.Header().Set("WWW-Authenticate", "Basic")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, req)
	}))
	defer server.Close()

	c, err := NewClient(
		WithUserName(username),
		WithPassword(password),
		WithGitEnv("GIT_TERMINAL_PROMPT=0"),
	)
	require.NoError(t, err)
	defer func() { assert.NoError(t, c.Clean()) }()

	ctx := t.Context()
	r, err := c.Clone(ctx, "repo", server.URL+"/repo.git", "master", "")
	require.NoError(t, err)
	defer func() { assert.NoError(t, r.Clean()) }()
	require.NoError(t, r.Pull(ctx, "master"))

	// Change the repository in the same way as the event watcher does.
	copied, err := r.CopyToModify(filepath.Join(t.TempDir(), "copied"))
	require.NoError(t, err)
	require.NoError(t, copied.CommitChanges(ctx, "master", "Update README.md", false, map[string][]byte{"README.md": []byte("updated")}, nil))
	require.NoError(t, copied.Push(ctx, "master"))

	require.NoError(t, r.Pull(ctx, "master"))
	commit, err := r.GetLatestCommit(ctx)
	require.NoError(t, err)
	assert.Equal(t, "Update README.md", commit.Message)
}

type faker struct {
	dir     string
	gitPath string
}

func newFaker() (*faker, error) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return nil, err
	}
	remoteDir, err := os.MkdirTemp("", "remote")
	if err != nil {
		return nil, err
	}
	return &faker{
		dir:     remoteDir,
		gitPath: gitPath,
	}, nil
}

func (f *faker) clean() {
	os.RemoveAll(f.dir)
}

//nolint:unparam
func (f *faker) repoDir(org, repo string) string {
	return filepath.Join(f.dir, org, repo)
}

func (f *faker) makeRepo(org, repo string) error {
	rdir := filepath.Join(f.dir, org, repo)
	if err := os.MkdirAll(rdir, os.ModePerm); err != nil {
		return err
	}
	commander := gitCommander{
		gitPath: f.gitPath,
		dir:     f.dir,
		org:     org,
		repo:    repo,
	}

	err := commander.runGitCommands([][]string{
		{"init", "--initial-branch", "master"},
	})
	if err != nil {
		return err
	}

	content := fmt.Sprintf("Hello, %s/%s.\n", org, repo)
	return commander.addCommit("README.md", content)
}

type gitCommander struct {
	gitPath string
	dir     string
	org     string
	repo    string
}

func (g gitCommander) runGitCommands(commands [][]string) error {
	rdir := filepath.Join(g.dir, g.org, g.repo)
	for _, cmds := range commands {
		c := exec.Command(g.gitPath, cmds...)
		c.Dir = rdir
		if b, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("%s %v: %v, %s", g.gitPath, cmds, err, string(b))
		}
	}
	return nil
}

func (g gitCommander) addCommit(filename string, content string) error {
	rdir := filepath.Join(g.dir, g.org, g.repo)
	path := filepath.Join(rdir, filename)
	if err := os.WriteFile(path, []byte(content), os.ModePerm); err != nil {
		return err
	}
	return g.runGitCommands([][]string{
		{"add", "."},
		{"config", "user.email", "test@gmail.com"},
		{"config", "user.name", "test-user"},
		{"commit", "-m", fmt.Sprintf("Added %s", filename)},
	})
}

func TestRetryCommand(t *testing.T) {
	var (
		ranCount   = 0
		commandOut = []byte("hello")
		commandErr = fmt.Errorf("test-error")
		logger     = zap.NewNop()
	)
	testcases := []struct {
		name             string
		commandSuccessAt int
		expectedError    error
	}{
		{
			name:             "success at the first time",
			commandSuccessAt: 1,
			expectedError:    nil,
		},
		{
			name:             "success at the second time",
			commandSuccessAt: 2,
			expectedError:    nil,
		},
		{
			name:             "failure at all",
			commandSuccessAt: 5,
			expectedError:    commandErr,
		},
	}
	for _, tc := range testcases {
		ranCount = 0
		out, err := retryCommand(3, time.Millisecond, logger, func() ([]byte, error) {
			ranCount++
			if tc.commandSuccessAt == ranCount {
				return commandOut, nil
			}
			return commandOut, commandErr
		})
		assert.Equal(t, commandOut, out)
		assert.Equal(t, tc.expectedError, err)
	}
}
