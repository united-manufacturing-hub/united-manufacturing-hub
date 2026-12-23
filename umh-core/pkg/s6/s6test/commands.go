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
	"errors"
	"fmt"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

var errNotListening = errors.New("supervisor not listening")

// A serviceKey names the main or the log service of a service.
type serviceKey struct {
	name string
	kind s6.Supervisor
}

// An s6Command is one command of s6-svc or s6-svscanctl. option is the s6
// option that sends it.
type s6Command struct {
	kind   ActionKind
	option string
}

var (
	startCommand            = s6Command{kind: ActionStart, option: "-U"}
	stopCommand             = s6Command{kind: ActionStop, option: "-D"}
	killProcessGroupCommand = s6Command{kind: ActionKillProcessGroup, option: "-K"}
	rescanCommand           = s6Command{kind: ActionRescan, option: "-a"}
	rescanAndPruneCommand   = s6Command{kind: ActionRescanAndPrune, option: "-an"}
)

// A fifo is the control FIFO of s6-svscan or of one supervisor.
type fifo struct {
	entries []fifoEntry
	// size is how many bytes entries take.
	size int
}

// A fifoEntry is one command. The empty command stands for bytes that s6
// ignores.
type fifoEntry struct {
	command s6Command
	size    int
}

func (q *fifo) push(command s6Command) {
	q.add(fifoEntry{command: command, size: commandSize(command)})
}

// commandSize returns how many bytes a command takes in the FIFO: s6 writes
// one letter per option.
func commandSize(command s6Command) int {
	return len(command.option) - len("-")
}

func (q *fifo) fill(capacity int) {
	q.add(fifoEntry{size: capacity - q.size})
}

func (q *fifo) add(entry fifoEntry) {
	q.entries = append(q.entries, entry)
	q.size += entry.size
}

func (q *fifo) isEmpty() bool {
	return len(q.entries) == 0
}

func (q *fifo) pop() s6Command {
	first := q.entries[0]
	q.entries = q.entries[1:]
	q.size -= first.size

	return first.command
}

// Start sends s6-svc -U.
func (h *handle) Start(ctx context.Context, name s6.ServiceName, kind s6.Supervisor) error {
	return h.svc(ctx, name, kind, startCommand)
}

// Stop sends s6-svc -D.
func (h *handle) Stop(ctx context.Context, name s6.ServiceName, kind s6.Supervisor) error {
	return h.svc(ctx, name, kind, stopCommand)
}

// KillProcessGroup sends s6-svc -K.
func (h *handle) KillProcessGroup(ctx context.Context, name s6.ServiceName, kind s6.Supervisor) error {
	return h.svc(ctx, name, kind, killProcessGroupCommand)
}

func (h *handle) svc(ctx context.Context, name s6.ServiceName, kind s6.Supervisor, command s6Command) error {
	servicePath, err := h.fake.servicePath(name)
	if err != nil {
		return err
	}

	var control *fifo

	action := Action{Kind: command.kind, Service: name.String(), Supervisor: kind}
	refusal := func() error {
		err := h.fake.awaitCommand(ctx, func() (bool, error) {
			var err error

			control, err = h.fake.supervisorControl(name, kind)

			return err == nil && h.fake.hasRoom(control, command), err
		})
		if err != nil {
			return fmt.Errorf("s6-svc %s %s: %w", command.option, servicePath, err)
		}

		return nil
	}

	return h.change(action, refusal, func() {
		// -K leaves unchanged whether s6 wants the service up
		if command == startCommand || command == stopCommand {
			h.fake.lastCommands[serviceKey{name: name.String(), kind: kind}] = command.kind
		}

		control.push(command)
	})
}

// Rescan sends s6-svscanctl -a.
func (h *handle) Rescan(ctx context.Context) error {
	return h.svscanctl(ctx, rescanCommand)
}

// RescanAndPrune sends s6-svscanctl -an.
func (h *handle) RescanAndPrune(ctx context.Context) error {
	return h.svscanctl(ctx, rescanAndPruneCommand)
}

func (h *handle) svscanctl(ctx context.Context, command s6Command) error {
	action := Action{Kind: command.kind}
	refusal := func() error {
		err := h.fake.awaitCommand(ctx, func() (bool, error) {
			return !h.fake.svscan.stuck && h.fake.hasRoom(&h.fake.svscan.control, command), nil
		})
		if err != nil {
			return fmt.Errorf("s6-svscanctl %s %s: %w", command.option, h.fake.paths.ScanDir, err)
		}

		return nil
	}

	return h.change(action, refusal, func() {
		h.fake.svscan.control.push(command)
	})
}

func (f *Fake) hasRoom(control *fifo, command s6Command) bool {
	return control.size+commandSize(command) <= f.settings.FIFOCapacity
}

// awaitCommand returns nil once ready reports true, and an error when ready
// fails or ctx ends. A command has no limit of its own.
func (f *Fake) awaitCommand(ctx context.Context, ready func() (bool, error)) error {
	for {
		if f.commandsIgnoreCancellation {
			f.awaitChange(context.WithoutCancel(ctx), nil)

			continue
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		isReady, err := ready()
		if isReady || err != nil {
			return err
		}

		if f.settings.BlockingCallsReturnAtOnce {
			return context.DeadlineExceeded
		}

		f.awaitChange(ctx, nil)
	}
}

// supervisorControl returns the control FIFO that s6-svc writes to.
func (f *Fake) supervisorControl(name s6.ServiceName, kind s6.Supervisor) (*fifo, error) {
	dir, exists := f.serviceDirs[name.String()]
	if !exists {
		return nil, errNotListening
	}

	supervisor := f.supervisorOf(dir, kind)
	if supervisor == nil {
		return nil, errNotListening
	}

	return &supervisor.control, nil
}
