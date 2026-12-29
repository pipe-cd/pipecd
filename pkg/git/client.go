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
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

const (
	defaultUsername = "piped"
	defaultEmail    = "pipecd.dev@gmail.com"
)

// Client is a git client for cloning/fetching git repo.
// It keeps a local cache for faster future cloning.
type Client interface {
	// Clone clones a specific git repository to the given destination.
	Clone(ctx context.Context, repoID, remote, branch, destination string) (Repo, error)
	// Clean removes all cache data.
	Clean() error
}

type client struct {
	username          string
	email             string
	gcAutoDetach      bool // whether to be executed `git gc`in the foreground when some git commands (e.g. merge, commit and so on) are executed.
	gitPath           string
	cacheDir          string
	mu                sync.Mutex
	repoSingleFlights *singleflight.Group
	repoLocks         map[string]*sync.Mutex
	password          string

	gitEnvs       []string
	gitEnvsByRepo map[string][]string
	logger        *zap.Logger
}

type Option func(*client)

func WithGitEnv(env string) Option {
	return func(c *client) {
		c.gitEnvs = append(c.gitEnvs, env)
	}
}

func WithGitEnvForRepo(remote string, env string) Option {
	return func(c *client) {
		c.gitEnvsByRepo[remote] = append(c.gitEnvsByRepo[remote], env)
	}
}

func WithLogger(logger *zap.Logger) Option {
	return func(c *client) {
		c.logger = logger
	}
}

func WithUserName(n string) Option {
	return func(c *client) {
		if n != "" {
			c.username = n
		}
	}
}

func WithEmail(e string) Option {
	return func(c *client) {
		if e != "" {
			c.email = e
		}
	}
}

func WithPassword(password string) Option {
	return func(c *client) {
		if password != "" {
			c.password = password
		}
	}
}

// NewClient creates a new CLient instance for cloning git repositories.
// After using Clean should be called to delete cache data.
func NewClient(opts ...Option) (Client, error) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("unable to find the path of git: %v", err)
	}

	cacheDir, err := os.MkdirTemp("", "gitcache")
	if err != nil {
		return nil, fmt.Errorf("unable to create a temporary directory for git cache: %v", err)
	}

	c := &client{
		username:          defaultUsername,
		email:             defaultEmail,
		gcAutoDetach:      false, // Disable this by default. See issue #4760, discussion #4758.
		gitPath:           gitPath,
		cacheDir:          cacheDir,
		repoSingleFlights: new(singleflight.Group),
		repoLocks:         make(map[string]*sync.Mutex),
		gitEnvsByRepo:     make(map[string][]string, 0),
		logger:            zap.NewNop(),
	}

	for _, opt := range opts {
		opt(c)
	}

	return c, nil
}

// Clone clones a specific git repository to the given destination.
func (c *client) Clone(ctx context.Context, repoID, remote, branch, destination string) (Repo, error) {
	var (
		repoCachePath = filepath.Join(c.cacheDir, repoID)
		logger        = c.logger.With(
			zap.String("repo-id", repoID),
			zap.String("remote", remote),
			zap.String("repo-cache-path", repoCachePath),
		)
	)

	_, err, _ := c.repoSingleFlights.Do(repoID, func() (any, error) {
		authArgs := []string{}
		if c.username != "" && c.password != "" {
			token := fmt.Sprintf("%s:%s", c.username, c.password)
			encodedToken := base64.StdEncoding.EncodeToString([]byte(token))
			header := fmt.Sprintf("Authorization: Basic %s", encodedToken)
			authArgs = append(authArgs, "-c", fmt.Sprintf("http.extraHeader=%s", header))
		}

		_, err := os.Stat(repoCachePath)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}

		if os.IsNotExist(err) {
			// Cache miss, clone for the first time.
			logger.Info(fmt.Sprintf("cloning %s for the first time", repoID))
			if err := os.MkdirAll(filepath.Dir(repoCachePath), os.ModePerm); err != nil && !os.IsExist(err) {
				return nil, err
			}
			out, err := retryCommand(3, time.Second, logger, func() ([]byte, error) {
				args := []string{"clone", "--mirror", remote, repoCachePath}
				args = append(authArgs, args...)
				return runGitCommand(ctx, c.gitPath, "", c.envsForRepo(remote), args...)
			})
			if err != nil {
				logger.Error("failed to clone from remote",
					zap.String("out", string(out)),
					zap.Error(err),
				)
				return nil, fmt.Errorf("failed to clone from remote: %v", err)
			}
		} else {
			// Cache hit. Do a git fetch to keep updated.
			c.logger.Info(fmt.Sprintf("fetching %s to update the cache", repoID))
			out, err := retryCommand(3, time.Second, c.logger, func() ([]byte, error) {
				args := []string{"fetch"}
				args = append(authArgs, args...)
				return runGitCommand(ctx, c.gitPath, repoCachePath, c.envsForRepo(remote), args...)
			})
			if err != nil {
				logger.Error("failed to fetch from remote",
					zap.String("out", string(out)),
					zap.Error(err),
				)
				return nil, fmt.Errorf("failed to fetch: %v", err)
			}
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}

	c.lockRepo(repoID)
	defer c.unlockRepo(repoID)

	var (
		worktreeAdded bool
		succeeded     bool
	)
	if destination != "" {
		err = os.MkdirAll(destination, os.ModePerm)
		if err != nil {
			return nil, err
		}
	} else {
		destination, err = os.MkdirTemp("", "git")
		if err != nil {
			return nil, err
		}
		defer func() {
			if succeeded {
				return
			}
			// Use context.Background so cleanup still runs if the caller canceled ctx.
			removeTempWorktree(context.Background(), c.gitPath, repoCachePath, destination, c.envsForRepo(remote), worktreeAdded, logger)
		}()
	}

	// git worktree add [-f] [--detach] [--checkout] [--lock [--reason <string>]]
	//                   [--orphan] [(-b | -B) <new-branch>] <path> [<commit-ish>]
	args := []string{"-C", repoCachePath, "worktree", "add", "--detach", destination}
	if branch != "" {
		args = append(args, branch)
	}

	logger.Info("cloning a repo from cached one in local",
		zap.String("src", repoCachePath),
		zap.String("dst", destination),
	)
	if out, err := runGitCommand(ctx, c.gitPath, "", c.envsForRepo(remote), args...); err != nil {
		logger.Error("failed to clone from local",
			zap.String("out", string(out)),
			zap.String("branch", branch),
			zap.String("repo-path", destination),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to clone from local: %v", err)
	}
	worktreeAdded = true

	r := NewRepo(destination, c.gitPath, remote, branch, c.envsForRepo(remote))
	if c.username != "" || c.email != "" {
		if err := r.setUser(ctx, c.username, c.email); err != nil {
			return nil, fmt.Errorf("failed to set user: %v", err)
		}
	}

	logger.Info("setting gc.autoDetach", zap.Bool("gc.autoDetach", c.gcAutoDetach))
	if err := r.setGCAutoDetach(ctx, c.gcAutoDetach); err != nil {
		return nil, fmt.Errorf("failed to set auto detach: %v", err)
	}

	// Because we did a local cloning so the remote url of origin
	// is the path to the cache directory.
	// We do this change to correct it.
	if err := r.setRemote(ctx, remote); err != nil {
		return nil, fmt.Errorf("failed to set remote: %v", err)
	}

	succeeded = true
	return r, nil
}

// Clean removes all cache data.
func (c *client) Clean() error {
	return os.RemoveAll(c.cacheDir)
}

func (c *client) lockRepo(repoID string) {
	c.mu.Lock()
	if _, ok := c.repoLocks[repoID]; !ok {
		c.repoLocks[repoID] = &sync.Mutex{}
	}
	mu := c.repoLocks[repoID]
	c.mu.Unlock()

	mu.Lock()
}

func (c *client) unlockRepo(repoID string) {
	c.mu.Lock()
	c.repoLocks[repoID].Unlock()
	c.mu.Unlock()
}

func (c *client) envsForRepo(remote string) []string {
	envs := c.gitEnvsByRepo[remote]
	return append(envs, c.gitEnvs...)
}

func removeTempWorktree(ctx context.Context, gitPath, repoCachePath, destination string, envs []string, worktreeAdded bool, logger *zap.Logger) {
	// Resolve before os.RemoveAll deletes destination so symlinked temp paths
	// (such as /var/folders on macOS) still match the gitdir entry.
	candidates := map[string]struct{}{
		filepath.Clean(filepath.Join(destination, ".git")): {},
	}
	if resolved, err := filepath.EvalSymlinks(destination); err == nil {
		candidates[filepath.Clean(filepath.Join(resolved, ".git"))] = struct{}{}
	}

	// Only remove the registration belonging to destination; avoid
	// `git worktree prune`, which scans the entire mirror and can race with
	// concurrent Repo.Copy calls.
	worktreesDir := filepath.Join(repoCachePath, "worktrees")
	entries, err := os.ReadDir(worktreesDir)
	if err != nil && !os.IsNotExist(err) {
		logger.Warn("failed to read worktrees directory during cleanup",
			zap.String("worktrees-dir", worktreesDir),
			zap.Error(err),
		)
	}
	var adminDirs []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		adminDir := filepath.Join(worktreesDir, entry.Name())
		raw, err := os.ReadFile(filepath.Join(adminDir, "gitdir"))
		if err != nil {
			continue
		}
		gitDir := filepath.Clean(strings.TrimRight(string(raw), "\r\n"))
		if _, ok := candidates[gitDir]; ok {
			adminDirs = append(adminDirs, adminDir)
			continue
		}
		if resolvedDir, err := filepath.EvalSymlinks(filepath.Dir(gitDir)); err == nil {
			if _, ok := candidates[filepath.Clean(filepath.Join(resolvedDir, filepath.Base(gitDir)))]; ok {
				adminDirs = append(adminDirs, adminDir)
			}
		}
	}

	_, statErr := os.Stat(filepath.Join(destination, ".git"))
	hasGitDir := statErr == nil
	if worktreeAdded || (len(adminDirs) > 0 && hasGitDir) {
		out, err := runGitCommand(ctx, gitPath, "", envs, "-C", repoCachePath, "worktree", "remove", "--force", "--force", destination)
		if err == nil {
			return
		}
		logger.Warn("failed to remove temporary worktree",
			zap.String("out", string(out)),
			zap.String("repo-path", destination),
			zap.Error(err),
		)
	}

	if err := os.RemoveAll(destination); err != nil {
		logger.Warn("failed to remove temporary checkout directory",
			zap.String("repo-path", destination),
			zap.Error(err),
		)
	}
	for _, adminDir := range adminDirs {
		if err := os.RemoveAll(adminDir); err != nil {
			logger.Warn("failed to remove temporary worktree registration",
				zap.String("admin-dir", adminDir),
				zap.String("repo-path", destination),
				zap.Error(err),
			)
		}
	}
}

func runGitCommand(ctx context.Context, execPath, dir string, envs []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, execPath, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), envs...)
	return cmd.CombinedOutput()
}

// retryCommand retries a command a few times with a constant backoff.
//
//nolint:unparam
func retryCommand(retries int, interval time.Duration, logger *zap.Logger, commander func() ([]byte, error)) (out []byte, err error) {
	for i := range retries {
		out, err = commander()
		if err == nil {
			return
		}
		logger.Warn(fmt.Sprintf("command was failed %d times, sleep %v before retrying command", i+1, interval))
		time.Sleep(interval)
	}
	return
}
