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
	"io/fs"
	"os"
	"path/filepath"
)

// Link and Unlink ignore requestedBy: only the fake s6 library records it.

func (l *library) linkPath(name ServiceName) string {
	return filepath.Join(l.paths.ScanDir, name.String())
}

func (l *library) Link(ctx context.Context, _ string, name ServiceName) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return os.Symlink(l.serviceDir(name), l.linkPath(name))
}

func (l *library) Unlink(ctx context.Context, _ string, name ServiceName) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	err := os.Remove(l.linkPath(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

func (l *library) ReadLink(ctx context.Context, name ServiceName) (LinkState, error) {
	path := l.linkPath(name)

	return limitedRead(ctx, l.limiter, path, func() (LinkState, error) {
		linkExists, err := pathExists(path, os.Lstat)
		if err != nil {
			return LinkState{}, err
		}

		if !linkExists {
			return LinkState{}, nil
		}

		targetExists, err := pathExists(path, os.Stat)
		if err != nil {
			return LinkState{}, err
		}

		return LinkState{Exists: true, TargetExists: targetExists}, nil
	})
}

func (l *library) Links(ctx context.Context) ([]string, error) {
	return l.listDir(ctx, l.paths.ScanDir)
}
