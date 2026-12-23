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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

func (l *library) Kill(ctx context.Context, name ServiceName, pid int) error {
	if !name.IsValid() {
		return ErrNameZero
	}

	if pid < 2 {
		return fmt.Errorf("kill %d: %w", pid, ErrPID)
	}

	belongs, err := l.isProcessOf(ctx, name, pid)
	if err != nil {
		return fmt.Errorf("kill %d: %w", pid, err)
	}

	// the process of the service exited and the kernel may have given its PID
	// to another process, so the service's process counts as killed
	if !belongs {
		return nil
	}

	err = l.signal(pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("kill %d: %w", pid, err)
	}

	return nil
}

// isProcessOf reports whether pid is a process of the service name, as
// Processes counts one: its working directory is the service directory or
// the log subdirectory. A PID without a process is none, and so is one whose
// working directory umh-core may not read: Processes leaves such a process
// out, since every process of a service runs as umh-core's user.
func (l *library) isProcessOf(ctx context.Context, name ServiceName, pid int) (bool, error) {
	dirs, err := l.supervisorDirs(name)
	if err != nil {
		return false, err
	}

	cwdLink := filepath.Join(l.paths.ProcRoot, strconv.Itoa(pid), "cwd")

	return limitedRead(ctx, l.limiter, cwdLink, func() (bool, error) {
		cwd, err := os.Readlink(cwdLink)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return false, nil
		}

		if err != nil {
			return false, err
		}

		return dirs.contains(procEntry{cwd: cwd}), nil
	})
}
