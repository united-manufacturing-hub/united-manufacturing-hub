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

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// This file models s6-supervise.
// https://github.com/skarnet/s6/blob/v2.13.1.0/src/supervision/s6-supervise.c

type supervisorProcess struct {
	process *process
	service *scannedService
	// exitRequested is a signal of s6-svscan that the supervisor has not
	// handled yet.
	exitRequested bool
}

// supervisorOf returns the supervisor that runs in dir, or nil.
func (f *Fake) supervisorOf(dir *serviceDir, kind s6.Supervisor) *supervisorProcess {
	for _, supervisor := range f.supervisors {
		if supervisor.process.dir == dir && supervisor.process.kind == kind {
			return supervisor
		}
	}

	return nil
}

// stepSupervisors makes the next change that a supervisor makes now, and
// reports whether there was one.
func (f *Fake) stepSupervisors() bool {
	for _, supervisor := range f.supervisors {
		if f.stepSupervisor(supervisor) {
			return true
		}
	}

	return false
}

func (f *Fake) stepSupervisor(supervisor *supervisorProcess) bool {
	if supervisor.exitRequested {
		f.endProcess(supervisor.process)

		return true
	}

	return false
}

func (h *handle) IsSupervisorRunning(ctx context.Context, name s6.ServiceName, kind s6.Supervisor) (bool, error) {
	path, err := h.fake.supervisePath(name, kind, "lock")
	if err != nil {
		return false, err
	}

	return readPath(ctx, h.fake, path, func() (bool, error) {
		dir, exists := h.fake.serviceDirs[name.String()]

		return exists && h.fake.supervisorOf(dir, kind) != nil, nil
	})
}

func (h *handle) SupervisorCount(ctx context.Context) (int, error) {
	return readPath(ctx, h.fake, h.fake.paths.ProcRoot, func() (int, error) {
		return len(h.fake.supervisors), nil
	})
}

func (f *Fake) supervisePath(name s6.ServiceName, kind s6.Supervisor, fileName string) (string, error) {
	return f.filePath(name, fileOf(kind, "supervise/"+fileName))
}

// fileOf returns the path of a file of the main or the log service, relative
// to the service directory.
func fileOf(kind s6.Supervisor, relativePath string) string {
	if kind == s6.LogSupervisor {
		return logDirPrefix + relativePath
	}

	return relativePath
}
