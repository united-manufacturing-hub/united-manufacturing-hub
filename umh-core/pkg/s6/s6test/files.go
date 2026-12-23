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
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// configEntryNameFile is the name of the file that holds a config entry name.
const configEntryNameFile = "config-entry-name"

// configEntryNamePath is where the real library keeps the config entry name
// in a service directory.
const configEntryNamePath = "data/" + configEntryNameFile

const logDirPrefix = "log/"

// A file is one version of a file. A write replaces the file as a rename does,
// so a pointer to a file identifies it as an inode does.
type file struct {
	content    []byte
	executable bool
}

type serviceDir struct {
	name string
	// files holds the files by their path relative to the directory.
	files map[string]*file
	// supervise is indexed by s6.MainSupervisor and s6.LogSupervisor.
	supervise [2]superviseFiles
	// lastCommands holds the last start or stop command sent to each
	// supervisor since the container started, indexed as supervise.
	lastCommands [2]ActionKind
	// deleted is set when the directory was removed. Processes can still work
	// in it.
	deleted bool
}

func (f *Fake) ensureServiceDir(name string) *serviceDir {
	dir, exists := f.serviceDirs[name]
	if !exists {
		dir = &serviceDir{name: name, files: map[string]*file{}}
		f.serviceDirs[name] = dir
	}

	return dir
}

// hasLogDir reports whether dir has a log subdirectory. The fake has no empty
// directories, so it does once a file is in it.
func (d *serviceDir) hasLogDir() bool {
	for path := range d.files {
		if strings.HasPrefix(path, logDirPrefix) {
			return true
		}
	}

	return false
}

func (f *Fake) servicePath(name s6.ServiceName) (string, error) {
	return joinName(f.paths.Repository, name)
}

func joinName(root string, name s6.ServiceName) (string, error) {
	if !name.IsValid() {
		return "", s6.ErrNameZero
	}

	return filepath.Join(root, name.String()), nil
}

func (f *Fake) filePath(name s6.ServiceName, relativePath string) (string, error) {
	servicePath, err := f.servicePath(name)
	if err != nil {
		return "", err
	}

	return filepath.Join(servicePath, relativePath), nil
}

// readPath returns what value returns, as one read of path. A fault of a path
// in alsoReads hits the read too.
func readPath[T any](ctx context.Context, f *Fake, path string, value func() (T, error), alsoReads ...string) (T, error) {
	f.enter()
	defer f.leave()

	if err := f.awaitRead(ctx, path, alsoReads...); err != nil {
		var zero T

		return zero, err
	}

	return value()
}

func notExist(path string) error {
	return &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
}

// change records action and applies it unless refusal returns an error.
func (h *handle) change(action Action, refusal func() error, apply func()) error {
	h.fake.enter()
	defer h.fake.leave()

	action.Identity = h.identity
	action.Err = refusal()
	h.fake.record(action)

	if action.Err != nil {
		return action.Err
	}

	apply()

	return nil
}

func (h *handle) ReadFile(ctx context.Context, name s6.ServiceName, dir s6.Dir, fileName s6.FileName) ([]byte, error) {
	if !name.IsValid() {
		return nil, s6.ErrNameZero
	}

	relativePath, err := dir.Path(fileName)
	if err != nil {
		return nil, err
	}

	return h.readFile(ctx, name, relativePath)
}

func (h *handle) ReadConfigEntryName(ctx context.Context, name s6.ServiceName) (string, error) {
	content, err := h.readFile(ctx, name, configEntryNamePath)
	if err != nil {
		return "", err
	}

	return string(content), nil
}

func (h *handle) readFile(ctx context.Context, name s6.ServiceName, relativePath string) ([]byte, error) {
	path, err := h.fake.filePath(name, relativePath)
	if err != nil {
		return nil, err
	}

	return readPath(ctx, h.fake, path, func() ([]byte, error) {
		dir, dirExists := h.fake.serviceDirs[name.String()]
		if !dirExists {
			return nil, notExist(path)
		}

		existing, fileExists := dir.files[relativePath]
		if !fileExists {
			return nil, notExist(path)
		}

		return slices.Clone(existing.content), nil
	})
}

func (h *handle) ServiceDirExists(ctx context.Context, name s6.ServiceName) (bool, error) {
	path, err := h.fake.servicePath(name)
	if err != nil {
		return false, err
	}

	return readPath(ctx, h.fake, path, func() (bool, error) {
		_, exists := h.fake.serviceDirs[name.String()]

		return exists, nil
	})
}

func (h *handle) ServiceDirs(ctx context.Context) ([]string, error) {
	return readPath(ctx, h.fake, h.fake.paths.Repository, func() ([]string, error) {
		return sortedNames(h.fake.serviceDirs), nil
	})
}

func sortedNames[V any](byName map[string]V) []string {
	return slices.Sorted(maps.Keys(byName))
}

func (h *handle) WriteFile(ctx context.Context, name s6.ServiceName, serviceFile s6.ServiceFile) error {
	if !name.IsValid() {
		return s6.ErrNameZero
	}

	relativePath, err := serviceFile.Dir.Path(serviceFile.Name)
	if err != nil {
		return err
	}

	action := Action{Kind: ActionWriteFile, Service: name.String(), Detail: relativePath}

	return h.writeFile(ctx, name, relativePath, file{content: serviceFile.Content, executable: serviceFile.Executable}, action)
}

func (h *handle) WriteConfigEntryName(ctx context.Context, name s6.ServiceName, configEntryName string) error {
	action := Action{Kind: ActionWriteConfigEntryName, Service: name.String(), Detail: configEntryName}

	return h.writeFile(ctx, name, configEntryNamePath, file{content: []byte(configEntryName)}, action)
}

func (h *handle) writeFile(ctx context.Context, name s6.ServiceName, relativePath string, written file, action Action) error {
	path, err := h.fake.filePath(name, relativePath)
	if err != nil {
		return err
	}

	refusal := func() error { return h.fake.refuseCreate(ctx, path) }

	return h.change(action, refusal, func() {
		h.fake.ensureServiceDir(name.String()).files[relativePath] = &file{
			content:    slices.Clone(written.content),
			executable: written.executable,
		}
	})
}

func (h *handle) CreateIfMissing(ctx context.Context, name s6.ServiceName, dir s6.Dir, fileName s6.FileName) error {
	if !name.IsValid() {
		return s6.ErrNameZero
	}

	relativePath, err := dir.Path(fileName)
	if err != nil {
		return err
	}

	path, err := h.fake.filePath(name, relativePath)
	if err != nil {
		return err
	}

	action := Action{Kind: ActionCreateIfMissing, Service: name.String(), Detail: relativePath}

	refusal := func() error {
		if dir, dirExists := h.fake.serviceDirs[name.String()]; dirExists && dir.files[relativePath] != nil {
			return ctx.Err()
		}

		return h.fake.refuseCreate(ctx, path)
	}

	return h.change(action, refusal, func() {
		files := h.fake.ensureServiceDir(name.String()).files
		if _, exists := files[relativePath]; !exists {
			files[relativePath] = &file{}
		}
	})
}

func (h *handle) RemoveServiceDir(ctx context.Context, name s6.ServiceName) error {
	path, err := h.fake.servicePath(name)
	if err != nil {
		return err
	}

	action := Action{Kind: ActionRemoveServiceDir, Service: name.String()}
	refusal := func() error { return h.fake.refuseChange(ctx, path) }

	return h.change(action, refusal, func() {
		h.fake.deleteServiceDir(name.String())
	})
}

func (f *Fake) deleteServiceDir(name string) {
	dir, exists := f.serviceDirs[name]
	if !exists {
		return
	}

	dir.deleted = true
	dir.files = map[string]*file{}
	dir.supervise = [2]superviseFiles{}

	delete(f.serviceDirs, name)
}
