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
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

// configEntryNameFile holds the config entry name in a service directory's
// data subdirectory and in a log directory. s6 never touches a data
// subdirectory.
var configEntryNameFile = FileName{name: "config-entry-name"}

func (l *library) ReadFile(ctx context.Context, name ServiceName, dir Dir, file FileName) ([]byte, error) {
	path, err := l.filePath(name, dir, file)
	if err != nil {
		return nil, err
	}

	return l.readRegularFile(ctx, path)
}

func (l *library) ReadConfigEntryName(ctx context.Context, name ServiceName) (string, error) {
	content, err := l.ReadFile(ctx, name, DirData, configEntryNameFile)
	if err != nil {
		return "", err
	}

	return string(content), nil
}

func (l *library) ServiceDirExists(ctx context.Context, name ServiceName) (bool, error) {
	path, err := l.serviceDir(name)
	if err != nil {
		return false, err
	}

	return limitedRead(ctx, l.limiter, path, func() (bool, error) {
		return pathExists(path, os.Stat)
	})
}

func (l *library) ServiceDirs(ctx context.Context) ([]string, error) {
	return l.listDir(ctx, l.paths.Repository)
}

func (l *library) WriteFile(ctx context.Context, name ServiceName, file ServiceFile) error {
	path, err := l.filePath(name, file.Dir, file.Name)
	if err != nil {
		return err
	}

	mode := fs.FileMode(0o644)
	if file.Executable {
		mode = 0o755
	}

	return writeFileSynced(ctx, path, file.Content, mode)
}

func (l *library) CreateIfMissing(ctx context.Context, name ServiceName, dir Dir, file FileName) error {
	path, err := l.filePath(name, dir, file)
	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	created, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}

	if err != nil {
		return err
	}

	return created.Close()
}

func (l *library) WriteConfigEntryName(ctx context.Context, name ServiceName, configEntryName string) error {
	path, err := l.filePath(name, DirData, configEntryNameFile)
	if err != nil {
		return err
	}

	return writeFileSynced(ctx, path, []byte(configEntryName), 0o644)
}

func (l *library) RemoveServiceDir(ctx context.Context, name ServiceName) error {
	path, err := l.serviceDir(name)
	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return os.RemoveAll(path)
}

func (l *library) readRegularFile(ctx context.Context, path string) ([]byte, error) {
	return limitedRead(ctx, l.limiter, path, func() ([]byte, error) {
		file, err := openRegularFile(path)
		if err != nil {
			return nil, err
		}

		defer func() { _ = file.Close() }()

		return io.ReadAll(file)
	})
}

// openRegularFile opens path for reading without blocking and without
// following a symbolic link, and only when it is a regular file: opening a
// FIFO without O_NONBLOCK blocks until a writer opens it.
func openRegularFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, syscall.ELOOP) {
		return nil, fmt.Errorf("%s: %w", path, ErrNotRegularFile)
	}

	if err != nil {
		return nil, err
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return nil, err
	}

	if !info.Mode().IsRegular() {
		_ = file.Close()

		return nil, fmt.Errorf("%s: %w", path, ErrNotRegularFile)
	}

	return file, nil
}

func (l *library) listDir(ctx context.Context, path string) ([]string, error) {
	return limitedRead(ctx, l.limiter, path, func() ([]string, error) {
		entries, err := os.ReadDir(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}

		if err != nil {
			return nil, err
		}

		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}

		slices.Sort(names)

		return names, nil
	})
}

func pathExists(path string, stat func(string) (fs.FileInfo, error)) (bool, error) {
	_, err := stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return true, nil
}

// writeFileSynced replaces path with content through a temporary file in the
// same directory, so a reader sees the old or the new content and never a
// part, and flushes the file and the directory to disk.
func writeFileSynced(ctx context.Context, path string, content []byte, mode fs.FileMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}

	temporaryPath, err := writeTemporaryFile(directory, filepath.Base(path), content, mode)
	if err != nil {
		return err
	}

	if err := os.Rename(temporaryPath, path); err != nil {
		_ = os.Remove(temporaryPath)

		return err
	}

	return syncDirectory(directory)
}

func writeTemporaryFile(directory string, baseName string, content []byte, mode fs.FileMode) (string, error) {
	file, err := os.CreateTemp(directory, "."+baseName+".*.tmp")
	if err != nil {
		return "", err
	}

	err = writeAndSync(file, content, mode)
	closeErr := file.Close()

	if err == nil {
		err = closeErr
	}

	if err != nil {
		_ = os.Remove(file.Name())

		return "", err
	}

	return file.Name(), nil
}

func writeAndSync(file *os.File, content []byte, mode fs.FileMode) error {
	if _, err := file.Write(content); err != nil {
		return err
	}

	if err := file.Chmod(mode); err != nil {
		return err
	}

	return file.Sync()
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}

	defer func() { _ = directory.Close() }()

	return directory.Sync()
}
