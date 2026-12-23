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
	"syscall"
)

func (l *library) Kill(_ context.Context, name ServiceName, pid int) error {
	if !name.IsValid() {
		return ErrNameZero
	}

	if pid < 2 {
		return fmt.Errorf("kill %d: %w", pid, ErrPID)
	}

	err := l.signal(pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("kill %d: %w", pid, err)
	}

	return nil
}
