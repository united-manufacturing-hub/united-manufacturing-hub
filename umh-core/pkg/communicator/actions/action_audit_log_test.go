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

package actions

import (
	"testing"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/pkg/encoding"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
)

// observeAuditLogger routes the audit logger into an observer core until the
// test ends. Swaps forAuditFn, so tests that use it must not call
// t.Parallel(), the same contract as newActionFromPayloadFn.
func observeAuditLogger(t *testing.T) *observer.ObservedLogs {
	t.Helper()

	core, logs := observer.New(zapcore.InfoLevel)

	prev := forAuditFn
	forAuditFn = func() *zap.SugaredLogger { return zap.New(core).Sugar() }
	t.Cleanup(func() { forAuditFn = prev })

	return logs
}

// failingParseAction fails at Parse, to drive the audit line of a rejected
// action.
type failingParseAction struct{}

func (a *failingParseAction) Parse(_ interface{}) error { return errTestParse }
func (a *failingParseAction) Validate() error           { return nil }
func (a *failingParseAction) Execute() (interface{}, map[string]interface{}, error) {
	return nil, nil, nil
}
func (a *failingParseAction) getUserEmail() string { return "user@example.com" }
func (a *failingParseAction) getUuid() uuid.UUID   { return uuid.Nil }

var errTestParse = &testError{"parse refused"}

type testError struct{ msg string }

func (e *testError) Error() string { return e.msg }

// fieldText renders one observed entry's message and fields, the same way
// the PrettyConsoleEncoder writes them.
func fieldText(e observer.LoggedEntry) string {
	return entryText(e)
}

// A finished action writes two audit records — received and finished — and
// both name the acting user, the action type and the action UUID, so an
// auditor can answer who did what, when (ENG-9308).
func TestActionAuditLogRecordsActingUser(t *testing.T) {
	audit := observeAuditLogger(t)
	logs := observeGlobalLogger(t, zapcore.DebugLevel)

	configManager, replies := runSetConfigFile(t)
	assertSetConfigFileSucceeded(t, configManager, replies)

	received := audit.FilterMessage("action received").All()
	if len(received) != 1 {
		t.Fatalf("want 1 'action received' entry, got %d: %v", len(received), audit.All())
	}

	finished := audit.FilterMessage("action finished").All()
	if len(finished) != 1 {
		t.Fatalf("want 1 'action finished' entry, got %d: %v", len(finished), audit.All())
	}

	for _, e := range append(received, finished...) {
		ctx := e.ContextMap()

		if user, _ := ctx["user"].(string); user != "user@example.com" {
			t.Errorf("%q entry lacks the acting user: %s", e.Message, fieldText(e))
		}

		if actionType, _ := ctx["action_type"].(string); actionType != string(models.SetConfigFile) {
			t.Errorf("%q entry lacks the action type: %s", e.Message, fieldText(e))
		}

		if actionUUID, _ := ctx["action_uuid"].(string); actionUUID == "" {
			t.Errorf("%q entry lacks the action UUID: %s", e.Message, fieldText(e))
		}
	}

	if result, _ := finished[0].ContextMap()["result"].(string); result != "success" {
		t.Errorf("want result=success on the finished entry, got: %s", fieldText(finished[0]))
	}

	// The action pipeline's own Debug lines carry the acting user too, so
	// every line the action writes can be attributed.
	for _, line := range []string{"Handling action message", "Action executed, sending reply"} {
		entries := logs.FilterMessageSnippet(line).All()
		if len(entries) != 1 {
			t.Fatalf("want 1 %q entry, got %d: %v", line, len(entries), logs.All())
		}

		if user, _ := entries[0].ContextMap()["user"].(string); user != "user@example.com" {
			t.Errorf("%q entry lacks the acting user: %s", line, fieldText(entries[0]))
		}
	}
}

// An action that fails at Parse gets one audit record naming the phase, so
// the trail shows the action was rejected, not executed.
func TestActionAuditLogRecordsParseFailure(t *testing.T) {
	audit := observeAuditLogger(t)

	prev := newActionFromPayloadFn
	t.Cleanup(func() { newActionFromPayloadFn = prev })

	newActionFromPayloadFn = func(_ uuid.UUID, _ models.ActionMessagePayload, _ string, _ chan *models.UMHMessage, _ *fsm.SnapshotManager, _ config.ConfigManager, _ *zap.SugaredLogger, _ deps.FSMLogger) Action {
		return &failingParseAction{}
	}

	HandleActionMessage(
		uuid.New(),
		models.ActionMessagePayload{
			ActionType:    models.SetConfigFile,
			ActionUUID:    uuid.New(),
			ActionPayload: map[string]interface{}{},
		},
		"user@example.com",
		make(chan *models.UMHMessage, 32),
		"", nil, uuid.Nil, fsm.NewSnapshotManager(), config.NewMockConfigManager(),
	)

	finished := audit.FilterMessage("action finished").All()
	if len(finished) != 1 {
		t.Fatalf("want 1 'action finished' entry, got %d: %v", len(finished), audit.All())
	}

	ctx := finished[0].ContextMap()
	if result, _ := ctx["result"].(string); result != "failure" {
		t.Errorf("want result=failure, got: %s", fieldText(finished[0]))
	}

	if phase, _ := ctx["phase"].(string); phase != "parse" {
		t.Errorf("want phase=parse, got: %s", fieldText(finished[0]))
	}
}

// An action type the instance does not know gets an audit record of its own:
// a user sent an action the instance refused to run.
func TestActionAuditLogRecordsRefusedAction(t *testing.T) {
	audit := observeAuditLogger(t)

	HandleActionMessage(
		uuid.New(),
		models.ActionMessagePayload{
			ActionType:    models.ActionType("no-such-action-type"),
			ActionUUID:    uuid.New(),
			ActionPayload: map[string]interface{}{},
		},
		"user@example.com",
		make(chan *models.UMHMessage, 32),
		"", nil, uuid.Nil, fsm.NewSnapshotManager(), config.NewMockConfigManager(),
	)

	refused := audit.FilterMessage("action refused").All()
	if len(refused) != 1 {
		t.Fatalf("want 1 'action refused' entry, got %d: %v", len(refused), audit.All())
	}

	ctx := refused[0].ContextMap()
	if reason, _ := ctx["reason"].(string); reason != "unknown action type" {
		t.Errorf("want reason=unknown action type, got: %s", fieldText(refused[0]))
	}

	if user, _ := ctx["user"].(string); user != "user@example.com" {
		t.Errorf("want the acting user on the refused entry, got: %s", fieldText(refused[0]))
	}
}

// TestActionAuditLogRendersToStdoutE2E runs an action through the real, un-
// swapped audit logger, so the test binary's output carries the rendered
// [Audit] lines through the production encoder. The acceptance test greps
// that output from outside; inside the process this only asserts the action
// succeeded.
func TestActionAuditLogRendersToStdoutE2E(t *testing.T) {
	out := make(chan *models.UMHMessage, 32)

	HandleActionMessage(
		uuid.New(),
		models.ActionMessagePayload{
			ActionType:    models.SetConfigFile,
			ActionUUID:    uuid.New(),
			ActionPayload: map[string]interface{}{},
		},
		"audit-e2e@example.com",
		out,
		"", nil, uuid.Nil, fsm.NewSnapshotManager(), config.NewMockConfigManager(),
	)
	close(out)

	sawFailure := false

	for msg := range out {
		dec, err := encoding.DecodeMessageFromUMHInstanceToUser(msg.Content)
		if err != nil {
			t.Fatalf("decode reply: %v", err)
		}

		if reply, ok := dec.Payload.(map[string]interface{}); ok {
			if state, _ := reply["actionReplyState"].(string); state == string(models.ActionFinishedWithFailure) {
				sawFailure = true
			}
		}
	}

	// The empty payload fails at Parse, which is the shortest path that
	// writes both audit records: received and finished.
	if !sawFailure {
		t.Fatal("want the action to fail on the empty payload, so both audit records are written")
	}
}
