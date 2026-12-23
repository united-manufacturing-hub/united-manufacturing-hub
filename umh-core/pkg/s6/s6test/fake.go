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
	"cmp"
	"sync"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// Settings change how the fake models s6. A field that is zero stands for what
// s6 2.13.1.0 does.
type Settings struct {
	// RestartDelay is how long a supervisor waits before it starts a process
	// that exited again, 1 s in s6.
	RestartDelay time.Duration
	// LockRetryDelay is how long a supervisor waits before the next start when
	// supervise/service-lock is missing, 60 s in s6.
	LockRetryDelay time.Duration
	// StopDelay is how long a main or log process takes to exit after a
	// SIGTERM. The zero value makes it exit at once.
	StopDelay time.Duration
	// ReusePIDs gives a new process the PID that was freed last. Otherwise PIDs
	// increase.
	ReusePIDs bool
	// ReadLimit is how long one read may hang before it returns s6.ErrReadHung,
	// 500 ms in the real library.
	ReadLimit time.Duration
	// FIFOCapacity is how many bytes a control FIFO holds, 64 KiB on Linux.
	FIFOCapacity int
	// BlockingCallsReturnAtOnce makes a read, an s6-svc and an s6-svscanctl
	// that would block return at once what they return when their time limit
	// passes, so that no fake time passes.
	BlockingCallsReturnAtOnce bool
	// SupervisorRestartDelay is the least time between two starts of the same
	// supervisor, 1 s in s6.
	SupervisorRestartDelay time.Duration
	// SupervisorLimit is how many supervisors s6-svscan runs, 1000 in s6.
	SupervisorLimit int
}

func (s Settings) withDefaults() Settings {
	s.RestartDelay = cmp.Or(s.RestartDelay, time.Second)
	s.LockRetryDelay = cmp.Or(s.LockRetryDelay, time.Minute)
	s.SupervisorRestartDelay = cmp.Or(s.SupervisorRestartDelay, time.Second)
	s.ReadLimit = cmp.Or(s.ReadLimit, 500*time.Millisecond)
	s.FIFOCapacity = cmp.Or(s.FIFOCapacity, 64<<10)
	s.SupervisorLimit = cmp.Or(s.SupervisorLimit, 1000)

	return s
}

// A Fake is an s6.LibraryProvider whose handles share one fake s6 installation.
// Its methods can be called from several goroutines.
type Fake struct {
	settings Settings
	paths    s6.Paths

	mutex sync.Mutex
	// now is the time up to which the state below is current.
	now         time.Time
	serviceDirs map[string]*serviceDir
	logDirs     map[string]*logDir
	containerState

	// finishExits125 holds the services whose finish script exits with 125.
	finishExits125 map[string]bool
	files          fileFaults
	// commandsIgnoreCancellation makes every command block.
	commandsIgnoreCancellation bool
	// changed is closed when a call that can end a wait is over. It is nil
	// while nothing waits.
	changed chan struct{}
	actions []Action
	// observe is nil when no observer is set.
	observe func(action Action, before Snapshot)
}

// containerState is what a container restart resets.
type containerState struct {
	// links holds the names in the scan directory.
	links       map[string]bool
	svscan      svscan
	supervisors []*supervisorProcess
	// processes holds every running process, oldest first.
	processes []*process
	nextPID   int
	// freePIDs holds the PIDs of processes that are gone.
	freePIDs []int
	// pidSources holds the reads that returned a PID to a caller.
	pidSources map[readPID][]PIDSource
	// lastCommands holds the last start or stop command sent to each service.
	lastCommands map[serviceKey]ActionKind
}

func newContainerState() containerState {
	return containerState{
		links:        map[string]bool{},
		nextPID:      firstPID,
		pidSources:   map[readPID][]PIDSource{},
		lastCommands: map[serviceKey]ActionKind{},
	}
}

// New returns a Fake without services.
func New(settings Settings) *Fake {
	return &Fake{
		settings:       settings.withDefaults(),
		paths:          s6.DefaultPaths(),
		serviceDirs:    map[string]*serviceDir{},
		logDirs:        map[string]*logDir{},
		containerState: newContainerState(),
		finishExits125: map[string]bool{},
		files:          newFileFaults(),
	}
}

// Library returns a handle whose actions carry identity.
func (f *Fake) Library(identity string) s6.Library {
	return &handle{fake: f, identity: identity}
}

// enter locks the fake and brings its state up to the current time.
func (f *Fake) enter() {
	f.mutex.Lock()
	f.advanceTo(time.Now())
}

// leave lets s6 react to what the caller changed and unlocks the fake.
func (f *Fake) leave() {
	f.settle()
	f.wakeWaiters()
	f.mutex.Unlock()
}

// A handle is the s6.Library of one caller.
type handle struct {
	fake     *Fake
	identity string
}
