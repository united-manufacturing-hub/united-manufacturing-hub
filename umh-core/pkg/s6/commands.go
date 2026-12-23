// Copyright 2025 UMH Systems GmbH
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

package s6

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// commandWaitDelay is how long a command's output may stay open after ctx
// ended and the command was killed: a child that inherited the output would
// otherwise hold up the return until it exits.
// https://pkg.go.dev/os/exec#Cmd.WaitDelay
const commandWaitDelay = time.Second

func (l *library) Start(ctx context.Context, name ServiceName, supervisor Supervisor) error {
	return l.svc(ctx, name, supervisor, "-U")
}

func (l *library) Stop(ctx context.Context, name ServiceName, supervisor Supervisor) error {
	return l.svc(ctx, name, supervisor, "-D")
}

func (l *library) KillProcessGroup(ctx context.Context, name ServiceName, supervisor Supervisor) error {
	return l.svc(ctx, name, supervisor, "-K")
}

func (l *library) Rescan(ctx context.Context) error {
	return runCommand(ctx, "s6-svscanctl", "-a", l.paths.ScanDir)
}

func (l *library) RescanAndPrune(ctx context.Context) error {
	return runCommand(ctx, "s6-svscanctl", "-an", l.paths.ScanDir)
}

// svc addresses the service directory by its absolute path, so a name that
// starts with - is never read as an option, and the command reaches the
// supervisor also after the link is gone.
func (l *library) svc(ctx context.Context, name ServiceName, supervisor Supervisor, option string) error {
	target, err := l.serviceDir(name)
	if err != nil {
		return err
	}

	if supervisor == LogSupervisor {
		target = filepath.Join(target, "log")
	}

	return runCommand(ctx, "s6-svc", option, target)
}

func runCommand(ctx context.Context, program string, arguments ...string) error {
	command := exec.CommandContext(ctx, program, arguments...)
	command.WaitDelay = commandWaitDelay

	output, err := command.CombinedOutput()
	if err == nil {
		return nil
	}

	commandLine := program + " " + strings.Join(arguments, " ")
	trimmedOutput := strings.TrimSpace(string(output))

	// Wait returns the killed process's exit error and drops ctx's error
	// https://github.com/golang/go/blob/go1.27.5/src/os/exec/exec.go#L954-L959
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s: %w: %w: %s", commandLine, ctxErr, err, trimmedOutput)
	}

	return fmt.Errorf("%s: %w: %s", commandLine, err, trimmedOutput)
}
