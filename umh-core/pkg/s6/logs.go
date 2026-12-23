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
	"os"
	"path/filepath"
)

func (l *library) logDir(name ServiceName) (string, error) {
	return joinName(l.paths.LogRoot, name)
}

func (l *library) WriteLogConfigEntryName(ctx context.Context, name ServiceName, configEntryName string) error {
	logDir, err := l.logDir(name)
	if err != nil {
		return err
	}

	return writeFileSynced(ctx, filepath.Join(logDir, configEntryNameFile.String()), []byte(configEntryName), 0o644)
}

func (l *library) LogConfigEntryNames(ctx context.Context) (map[string]string, error) {
	directories, err := l.LogDirs(ctx)
	if err != nil {
		return nil, err
	}

	configEntryNames := make(map[string]string, len(directories))

	for _, directory := range directories {
		content, err := l.readRegularFile(ctx, filepath.Join(l.paths.LogRoot, directory, configEntryNameFile.String()))
		if endsConfigEntryNameScan(ctx, err) {
			return nil, err
		}

		configEntryNames[directory] = string(content)
	}

	return configEntryNames, nil
}

// endsConfigEntryNameScan reports whether err ends LogConfigEntryNames: a hung
// read or the end of ctx. Any other error, such as a missing file or one that
// is not a regular file, gives an empty config entry name.
func endsConfigEntryNameScan(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}

	return errors.Is(err, ErrReadHung) || ctx.Err() != nil
}

func (l *library) LogDirs(ctx context.Context) ([]string, error) {
	return l.listDir(ctx, l.paths.LogRoot)
}

func (l *library) RemoveLogs(ctx context.Context, name ServiceName) error {
	logDir, err := l.logDir(name)
	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return os.RemoveAll(logDir)
}
