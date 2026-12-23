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
)

// An s6Command is one command of s6-svc or s6-svscanctl. option is the s6
// option that sends it.
type s6Command struct {
	kind   ActionKind
	option string
}

var (
	rescanCommand         = s6Command{kind: ActionRescan, option: "-a"}
	rescanAndPruneCommand = s6Command{kind: ActionRescanAndPrune, option: "-an"}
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
