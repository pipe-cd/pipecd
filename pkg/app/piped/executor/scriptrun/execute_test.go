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

package scriptrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pipe-cd/pipecd/pkg/app/piped/deploysource"
	"github.com/pipe-cd/pipecd/pkg/app/piped/executor"
	"github.com/pipe-cd/pipecd/pkg/config"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func Test_Executor_Execute_cancelStopsScript(t *testing.T) {
	dir := t.TempDir()
	alive := filepath.Join(dir, "alive")
	// The background process writes alive only if it outlives the cancellation.
	e, logs := newTestExecutor(dir, "echo $$ > shell.pid; (sleep 2; touch alive) & wait")

	sig, handler := executor.NewStopSignal()
	done := make(chan model.StageStatus, 1)
	go func() {
		done <- e.Execute(sig)
	}()

	shellPID := readPID(t, filepath.Join(dir, "shell.pid"))
	t.Cleanup(func() {
		_ = syscall.Kill(shellPID, syscall.SIGKILL)
	})
	assert.NoFileExists(t, alive)

	handler.Cancel()

	select {
	case status := <-done:
		assert.Equal(t, model.StageStatus_STAGE_CANCELLED, status)
	case <-time.After(10 * time.Second):
		t.Fatal("Execute did not return after the stage was cancelled")
	}

	time.Sleep(3 * time.Second)
	assert.NoFileExists(t, alive)
	assertProcessGone(t, shellPID)
	assert.NotContains(t, logs.all(), "failed to exec command")
}

func Test_Executor_Execute_timeoutStopsScript(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	alive := filepath.Join(dir, "alive")
	// The background process reports that it started, then writes alive only
	// if it outlives the timeout.
	e, _ := newTestExecutor(dir, "(touch started; sleep 2; touch alive) & wait")
	e.StageConfig.ScriptRunStageOptions.Timeout = config.Duration(time.Second)

	sig, _ := executor.NewStopSignal()
	assert.Equal(t, model.StageStatus_STAGE_FAILURE, e.Execute(sig))

	assert.FileExists(t, started)
	time.Sleep(3 * time.Second)
	assert.NoFileExists(t, alive)
}

func Test_Executor_Execute_failingDeploySourceReturnsImmediately(t *testing.T) {
	dir := t.TempDir()
	e, _ := newTestExecutor(dir, "sleep 60")
	e.TargetDSP = &testDeploySourceProvider{dir: dir, err: errors.New("no deploy source")}

	sig, _ := executor.NewStopSignal()
	start := time.Now()
	assert.Equal(t, model.StageStatus_STAGE_FAILURE, e.Execute(sig))
	assert.Less(t, time.Since(start), time.Second)
}

func Test_Executor_Execute_returnsWhenBackgroundProcessHoldsOutput(t *testing.T) {
	dir := t.TempDir()
	alive := filepath.Join(dir, "alive")
	// The background shell outlives the script and keeps the output pipe open.
	e, logs := newTestExecutor(dir, "sh -c 'sleep 10; touch alive' &")

	sig, _ := executor.NewStopSignal()
	start := time.Now()
	status := e.Execute(sig)

	assert.Equal(t, model.StageStatus_STAGE_FAILURE, status)
	assert.Less(t, time.Since(start), 30*time.Second)

	time.Sleep(7 * time.Second)
	assert.NoFileExists(t, alive)
	assert.Contains(t, logs.all(), "The script exited but a process it started was still holding its output")
}

func newTestExecutor(dir, script string) (*Executor, *testLogPersister) {
	logPersister := &testLogPersister{}
	e := &Executor{
		Input: executor.Input{
			Stage: &model.PipelineStage{
				Status: model.StageStatus_STAGE_RUNNING,
			},
			StageConfig: config.PipelineStage{
				ScriptRunStageOptions: &config.ScriptRunStageOptions{
					Run:     script,
					Timeout: config.Duration(6 * time.Hour),
				},
			},
			Deployment: &model.Deployment{
				Id: "deployment-id",
				Trigger: &model.DeploymentTrigger{
					Commit: &model.Commit{Hash: "commit-hash"},
				},
				GitPath: &model.ApplicationGitPath{
					Repo: &model.ApplicationGitRepository{Remote: "repo-remote"},
				},
			},
			TargetDSP:    &testDeploySourceProvider{dir: dir},
			LogPersister: logPersister,
		},
	}
	return e, logPersister
}

func readPID(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(path)
		if err == nil {
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			require.NoError(t, err)
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
	return 0
}

func assertProcessGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("process %d is still running", pid)
}

type testDeploySourceProvider struct {
	dir string
	err error
}

func (p *testDeploySourceProvider) Revision() string {
	return ""
}

func (p *testDeploySourceProvider) Get(_ context.Context, _ io.Writer) (*deploysource.DeploySource, error) {
	if p.err != nil {
		return nil, p.err
	}
	return &deploysource.DeploySource{AppDir: p.dir}, nil
}

func (p *testDeploySourceProvider) GetReadOnly(ctx context.Context, logWriter io.Writer) (*deploysource.DeploySource, error) {
	return p.Get(ctx, logWriter)
}

type testLogPersister struct {
	mu   sync.Mutex
	logs []string
}

func (l *testLogPersister) Write(log []byte) (int, error) {
	l.append(string(log))
	return len(log), nil
}

func (l *testLogPersister) Info(log string) {
	l.append(log)
}

func (l *testLogPersister) Infof(format string, a ...any) {
	l.append(fmt.Sprintf(format, a...))
}

func (l *testLogPersister) Success(log string) {
	l.append(log)
}

func (l *testLogPersister) Successf(format string, a ...any) {
	l.append(fmt.Sprintf(format, a...))
}

func (l *testLogPersister) Error(log string) {
	l.append(log)
}

func (l *testLogPersister) Errorf(format string, a ...any) {
	l.append(fmt.Sprintf(format, a...))
}

func (l *testLogPersister) all() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.logs, "\n")
}

func (l *testLogPersister) append(log string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.logs = append(l.logs, log)
}
