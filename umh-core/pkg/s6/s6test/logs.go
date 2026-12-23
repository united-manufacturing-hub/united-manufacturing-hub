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

package s6test

import (
	"context"
	"path/filepath"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// A logDir is the log directory of one service. It is apart from the service
// directory, so it outlives it.
type logDir struct {
	// configEntryName is empty when the directory has no config entry name.
	configEntryName string
}

func (f *Fake) ensureLogDir(name string) *logDir {
	dir, exists := f.logDirs[name]
	if !exists {
		dir = &logDir{}
		f.logDirs[name] = dir
	}

	return dir
}

func (h *handle) LogDirs(ctx context.Context) ([]string, error) {
	return readPath(ctx, h.fake, h.fake.paths.LogRoot, func() ([]string, error) {
		return sortedNames(h.fake.logDirs), nil
	})
}

func (h *handle) LogConfigEntryNames(ctx context.Context) (map[string]string, error) {
	names, err := h.LogDirs(ctx)
	if err != nil {
		return nil, err
	}

	configEntryNames := make(map[string]string, len(names))

	for _, name := range names {
		configEntryName, err := h.readLogConfigEntryName(ctx, name)
		if err != nil {
			return nil, err
		}

		configEntryNames[name] = configEntryName
	}

	return configEntryNames, nil
}

func (h *handle) readLogConfigEntryName(ctx context.Context, name string) (string, error) {
	path := filepath.Join(h.fake.paths.LogRoot, name, configEntryNameFile)

	return readPath(ctx, h.fake, path, func() (string, error) {
		dir, exists := h.fake.logDirs[name]
		if !exists {
			return "", nil
		}

		return dir.configEntryName, nil
	})
}

func (h *handle) WriteLogConfigEntryName(ctx context.Context, name s6.ServiceName, configEntryName string) error {
	if !name.IsValid() {
		return s6.ErrNameZero
	}

	action := Action{Kind: ActionWriteLogConfigEntryName, Service: name.String(), Detail: configEntryName}

	return h.change(action, ctx.Err, func() {
		h.fake.ensureLogDir(name.String()).configEntryName = configEntryName
	})
}

func (h *handle) RemoveLogs(ctx context.Context, name s6.ServiceName) error {
	if !name.IsValid() {
		return s6.ErrNameZero
	}

	action := Action{Kind: ActionRemoveLogs, Service: name.String()}

	return h.change(action, ctx.Err, func() {
		delete(h.fake.logDirs, name.String())
	})
}

// LogRunScript returns the script of the real library, which only builds a
// text, for the fake's log directory.
func (h *handle) LogRunScript(name s6.ServiceName, maxFileSizeBytes int64) (string, error) {
	return s6.NewLibraryProvider(h.fake.paths).Library(h.identity).LogRunScript(name, maxFileSizeBytes)
}
