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

package executor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// ScriptStopTimeout bounds how long a stopped stage waits for its script: the
// time Wait gives an output pipe to close, and the time the executor gives
// the goroutine running the script to return.
const ScriptStopTimeout = 5 * time.Second

// NewScriptCommand returns a command that runs the given script with /bin/sh.
// The shell is started in its own process group so that cancelling ctx
// terminates the processes the script started, not only the shell.
// A kill that fails for another reason than the group being gone is written
// to log and never changes the result of the command.
// WaitDelay makes Wait return instead of blocking forever on an output pipe
// still held by a process that outlived the script.
func NewScriptCommand(ctx context.Context, script string, log LogPersister) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-l", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if err := killScriptProcessGroup(cmd.Process.Pid, log); err != nil {
			if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
				logError(log, "Failed to kill the script (%v)", err)
			}
		}
		return nil
	}
	cmd.WaitDelay = ScriptStopTimeout
	return cmd
}

// RunScript runs the command and, when it fails, kills its process group
// before returning, so that a process left behind by a stopped or failed
// script does not outlive the stage. A successful script keeps its background
// processes.
func RunScript(cmd *exec.Cmd, log LogPersister) error {
	err := cmd.Run()
	if err != nil && cmd.Process != nil {
		killScriptProcessGroup(cmd.Process.Pid, log)
	}
	return err
}

// ScriptLeftProcessHoldingOutput reports whether the command returned because
// a process the script started kept its output pipe open.
func ScriptLeftProcessHoldingOutput(err error) bool {
	return errors.Is(err, exec.ErrWaitDelay)
}

func killScriptProcessGroup(pid int, log LogPersister) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if err == nil || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	logError(log, "Failed to kill the script process group (%v)", err)
	return err
}

func logError(log LogPersister, format string, a ...any) {
	if log != nil {
		log.Errorf(format, a...)
	}
}
