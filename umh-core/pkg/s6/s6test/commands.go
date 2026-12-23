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
	commands []s6Command
}

func (q *fifo) push(command s6Command) {
	q.commands = append(q.commands, command)
}

func (q *fifo) pop() s6Command {
	command := q.commands[0]
	q.commands = q.commands[1:]

	return command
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
		var err error

		control, err = h.fake.awaitSupervisorControl(ctx, name, kind)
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

func (f *Fake) awaitSupervisorControl(ctx context.Context, name s6.ServiceName, kind s6.Supervisor) (*fifo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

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

	return h.change(action, ctx.Err, func() {
		h.fake.svscan.control.push(command)
	})
}
