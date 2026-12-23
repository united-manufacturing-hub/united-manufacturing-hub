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
	"slices"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// This file models s6-svscan.
// https://github.com/skarnet/s6/blob/v2.13.1.0/src/supervision/s6-svscan.c

// svscanPID is the PID of s6-svscan, which adopts every process whose parent
// has exited.
const svscanPID = 1

const (
	// danglingLinkRetry is when s6-svscan scans again after a scan that met a
	// link without a target.
	danglingLinkRetry = 4 * time.Second
	// tooManyServicesRetry is when it scans again after a scan that met more
	// services than it allows.
	tooManyServicesRetry = 60 * time.Second
)

type svscan struct {
	control fifo
	// services is the table of directories that s6-svscan runs a supervisor for.
	services []*scannedService
	// scanAt is when the next scan is due, or the zero time.
	scanAt time.Time
	// prunePending is set by -n: after the next successful scan, the
	// supervisors of inactive services get a signal to exit.
	prunePending bool
	frozen       bool
	// stuck is frozen with an s6-svscanctl that blocks.
	stuck bool
}

type scannedService struct {
	dir  *serviceDir
	kind s6.Supervisor
	// active is whether the last successful scan found the service.
	active bool
	// supervisor is nil while none runs.
	supervisor *supervisorProcess
	// startAt is the earliest time of the next start.
	startAt time.Time
}

// stepSvscan makes the next change that s6-svscan makes now, and reports
// whether there was one.
func (f *Fake) stepSvscan() bool {
	if f.svscan.frozen || f.svscan.stuck {
		return false
	}

	if !f.svscan.control.isEmpty() {
		f.applyScanCommand(f.svscan.control.pop())

		return true
	}

	scanDue := !f.svscan.scanAt.IsZero()
	if scanDue && !f.svscan.scanAt.After(f.now) {
		f.scan()

		return true
	}

	if f.svscan.prunePending && !scanDue {
		f.svscan.prunePending = false
		f.prune()

		return true
	}

	return f.startSupervisors()
}

func (f *Fake) applyScanCommand(command s6Command) {
	switch command {
	case rescanCommand:
		f.svscan.scanAt = f.now
	case rescanAndPruneCommand:
		f.svscan.scanAt = f.now
		f.svscan.prunePending = true
	}
}

// scan updates the table of services from the links. A link without a target
// and too many services each end the scan before it changes the table.
func (f *Fake) scan() {
	var found []*scannedService

	for _, name := range sortedNames(f.links) {
		dir := f.linkedDir(name)
		if dir == nil {
			f.svscan.scanAt = f.now.Add(danglingLinkRetry)

			return
		}

		found = append(found, f.scannedServiceOf(dir, s6.MainSupervisor))

		if dir.hasLogDir() {
			found = append(found, f.scannedServiceOf(dir, s6.LogSupervisor))
		}
	}

	services := slices.DeleteFunc(slices.Clone(f.svscan.services), func(service *scannedService) bool {
		return service.supervisor == nil && !slices.Contains(found, service)
	})

	for _, service := range found {
		if !slices.Contains(services, service) {
			services = append(services, service)
		}
	}

	if len(services) > f.settings.SupervisorLimit {
		f.svscan.scanAt = f.now.Add(tooManyServicesRetry)

		return
	}

	for _, service := range services {
		service.active = slices.Contains(found, service)
	}

	f.svscan.services = services
	f.svscan.scanAt = time.Time{}
}

// scannedServiceOf returns the table's entry for dir, or a new one that is not
// in the table yet. s6-svscan knows a directory by its inode, so a directory
// that was deleted and created again is a new service.
func (f *Fake) scannedServiceOf(dir *serviceDir, kind s6.Supervisor) *scannedService {
	for _, service := range f.svscan.services {
		if service.dir == dir && service.kind == kind {
			return service
		}
	}

	return &scannedService{dir: dir, kind: kind, startAt: f.now}
}

func (f *Fake) prune() {
	for _, service := range f.svscan.services {
		if !service.active && service.supervisor != nil {
			service.supervisor.exitRequested = true
		}
	}
}

// startSupervisors starts the supervisor of one active service that has none.
func (f *Fake) startSupervisors() bool {
	for _, service := range f.svscan.services {
		if !service.active || service.supervisor != nil || service.startAt.After(f.now) {
			continue
		}

		service.startAt = f.now.Add(f.settings.SupervisorRestartDelay)
		f.startSupervisor(service)

		return true
	}

	return false
}

func (f *Fake) startSupervisor(service *scannedService) {
	// s6-supervise finds its directory through the link and exits when there
	// is none or when another s6-supervise runs in it
	dir := f.linkedDir(service.dir.name)
	if dir == nil || f.supervisorOf(dir, service.kind) != nil {
		return
	}

	if service.kind == s6.LogSupervisor && !dir.hasLogDir() {
		return
	}

	supervisor := &supervisorProcess{
		process: f.newProcess(dir, service.kind, supervisorRole(service.kind), svscanPID),
		service: service,
	}
	supervisor.process.supervisor = supervisor
	service.supervisor = supervisor
	f.supervisors = append(f.supervisors, supervisor)
	f.recordProcess(ActionProcessStart, supervisor.process)
	f.initSupervisor(supervisor)
}

func supervisorRole(kind s6.Supervisor) s6.ProcessRole {
	if kind == s6.LogSupervisor {
		return s6.RoleLogSupervisor
	}

	return s6.RoleSupervisor
}

// removeSupervisor takes a supervisor that exited out of s6-svscan's table.
func (f *Fake) removeSupervisor(supervisor *supervisorProcess) {
	f.supervisors = slices.DeleteFunc(f.supervisors, func(other *supervisorProcess) bool { return other == supervisor })
	supervisor.service.supervisor = nil

	if !supervisor.service.active {
		f.svscan.services = slices.DeleteFunc(f.svscan.services, func(service *scannedService) bool {
			return service == supervisor.service
		})
	}
}
