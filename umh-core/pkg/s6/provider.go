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
	"path/filepath"
	"syscall"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
)

// Paths are the directories the library works in.
type Paths struct {
	// Repository holds one service directory per service.
	Repository string
	// ScanDir is the directory s6-svscan scans; it holds one link per
	// service directory that s6 supervises.
	ScanDir string
	// LogRoot holds one log directory per service.
	LogRoot string
	// ProcRoot is where the proc file system is mounted.
	ProcRoot string
}

// DefaultPaths returns the directories of umh-core's container.
func DefaultPaths() Paths {
	return Paths{
		// Not constants.GetS6RepositoryBaseDir: with USE_FSMV2_S6 on, the
		// repository stays under /tmp also when S6_PERSIST_DIRECTORY is set.
		Repository: "/tmp/umh-core-services",
		ScanDir:    constants.S6BaseDir,
		LogRoot:    constants.S6LogBaseDir,
		ProcRoot:   "/proc",
	}
}

type library struct {
	paths   Paths
	limiter *readLimiter
	// signal is syscall.Kill; a test replaces it to see the signals sent.
	signal func(pid int, signal syscall.Signal) error
}

func newLibrary(paths Paths) *library {
	return &library{paths: paths, limiter: newReadLimiter(readLimit), signal: syscall.Kill}
}

// NewLibraryProvider returns the LibraryProvider of the library that runs s6
// in paths. Its handles share one record of hung reads, so a path that hung
// for one caller is refused for every caller until its read returns.
func NewLibraryProvider(paths Paths) LibraryProvider {
	return &libraryProvider{library: newLibrary(paths)}
}

type libraryProvider struct {
	library *library
}

// Library returns the shared library; only the fake s6 library uses identity.
func (p *libraryProvider) Library(_ string) Library {
	return p.library
}

// joinName returns root/name. Every path of a service is built through it, so
// no path is built from a ServiceName that NewServiceName did not make.
func joinName(root string, name ServiceName) (string, error) {
	if !name.IsValid() {
		return "", ErrNameZero
	}

	return filepath.Join(root, name.String()), nil
}

func (l *library) serviceDir(name ServiceName) (string, error) {
	return joinName(l.paths.Repository, name)
}

// supervisorDir returns the directory a supervisor runs in: the service
// directory for the main supervisor and its log subdirectory for the log one.
func (l *library) supervisorDir(name ServiceName, supervisor Supervisor) (string, error) {
	serviceDir, err := l.serviceDir(name)
	if err != nil {
		return "", err
	}

	if supervisor == LogSupervisor {
		return filepath.Join(serviceDir, dirPaths[DirLog]), nil
	}

	return serviceDir, nil
}

func (l *library) filePath(name ServiceName, dir Dir, file FileName) (string, error) {
	serviceDir, err := l.serviceDir(name)
	if err != nil {
		return "", err
	}

	relative, err := dir.Path(file)
	if err != nil {
		return "", err
	}

	return filepath.Join(serviceDir, relative), nil
}
