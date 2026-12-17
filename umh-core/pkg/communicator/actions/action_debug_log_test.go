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
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/logger"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/communicator/pkg/encoding"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
)

// Synthetic canaries. They are not real credentials.
const (
	setConfigTokenCanary    = "UAT_FAKE_TOKEN_C2_7f3a91"
	setConfigPasswordCanary = "UAT_FAKE_PASSWORD_C2_5be2c4"
)

// setConfigCanaryContent is a valid config.yaml that holds both canaries: the
// token where the AUTH_TOKEN lives, the password in a bridge variable.
var setConfigCanaryContent = `agent:
  metricsPort: 8080
  communicator:
    apiUrl: https://management.example.invalid
    authToken: ` + setConfigTokenCanary + `
  location:
    0: enterprise
protocolConverter:
  - name: c2-bridge
    desiredState: active
    protocolConverterServiceConfig:
      variables:
        PASSWORD: ` + setConfigPasswordCanary + `
`

// observeGlobalLogger routes the global zap logger, which logger.For reads,
// into an observer core at the given level until the test ends.
func observeGlobalLogger(t *testing.T, level zapcore.Level) *observer.ObservedLogs {
	t.Helper()

	// Initialize first: a later first call to logger.For would otherwise
	// replace the observer with the production logger.
	logger.Initialize()

	core, logs := observer.New(level)
	restore := zap.ReplaceGlobals(zap.New(core))
	t.Cleanup(restore)

	return logs
}

// entryText returns everything an observed entry would write: its message
// and its fields.
func entryText(e observer.LoggedEntry) string {
	return fmt.Sprintf("%s %v", e.Message, e.ContextMap())
}

// runSetConfigFile sends a set-config-file action with the canary config
// through HandleActionMessage and returns the config manager and the replies.
func runSetConfigFile(t *testing.T) (*config.MockConfigManager, []map[string]interface{}) {
	t.Helper()

	modTime := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	configManager := config.NewMockConfigManager().WithCacheModTime(modTime)

	out := make(chan *models.UMHMessage, 32)

	HandleActionMessage(
		uuid.New(),
		models.ActionMessagePayload{
			ActionType: models.SetConfigFile,
			ActionUUID: uuid.New(),
			ActionPayload: map[string]interface{}{
				"content":          setConfigCanaryContent,
				"lastModifiedTime": modTime.Format(time.RFC3339),
			},
		},
		"user@example.com",
		out,
		"", nil, uuid.Nil, fsm.NewSnapshotManager(), configManager,
	)
	close(out)

	var replies []map[string]interface{}

	for msg := range out {
		dec, err := encoding.DecodeMessageFromUMHInstanceToUser(msg.Content)
		if err != nil {
			t.Fatalf("decode reply: %v", err)
		}

		if reply, ok := dec.Payload.(map[string]interface{}); ok {
			replies = append(replies, reply)
		}
	}

	return configManager, replies
}

func assertSetConfigFileSucceeded(t *testing.T, configManager *config.MockConfigManager, replies []map[string]interface{}) {
	t.Helper()

	if configManager.ConfigAsString != setConfigCanaryContent {
		t.Errorf("config manager did not receive the unchanged content:\n got: %q\nwant: %q", configManager.ConfigAsString, setConfigCanaryContent)
	}

	for _, reply := range replies {
		if state, _ := reply["actionReplyState"].(string); state == string(models.ActionFinishedSuccessfull) {
			return
		}
	}

	t.Errorf("no %s reply; replies: %v", models.ActionFinishedSuccessfull, replies)
}

func assertNoCanary(t *testing.T, logs *observer.ObservedLogs) {
	t.Helper()

	markers := []string{base64.StdEncoding.EncodeToString([]byte(setConfigCanaryContent))}
	for _, c := range []string{setConfigTokenCanary, setConfigPasswordCanary} {
		markers = append(markers, c, base64.StdEncoding.EncodeToString([]byte(c)))
	}

	for _, e := range logs.All() {
		text := entryText(e)
		for _, m := range markers {
			if strings.Contains(text, m) {
				t.Errorf("%s log entry contains canary %q: %s", e.Level, m, text)
			}
		}
	}
}

// The set-config-file payload holds the whole config.yaml as one string, and
// config.yaml holds the AUTH_TOKEN. Key-based redaction cannot see inside it,
// so the action Debug log must leave the content out.
func TestSetConfigFileDebugLogOmitsConfigContent(t *testing.T) {
	logs := observeGlobalLogger(t, zapcore.DebugLevel)

	configManager, replies := runSetConfigFile(t)

	assertSetConfigFileSucceeded(t, configManager, replies)

	// Positive control: the Debug line was written, so the absence check
	// below has something to look at.
	handling := logs.FilterMessageSnippet("Handling action message").All()
	if len(handling) != 1 {
		t.Fatalf("want 1 'Handling action message' entry, got %d: %v", len(handling), logs.All())
	}

	if msg := handling[0].Message; !strings.Contains(msg, string(models.SetConfigFile)) {
		t.Errorf("'Handling action message' entry lacks the action type: %s", msg)
	}

	assertNoCanary(t, logs)
}

// At the default Info level the action still works and nothing it logs holds
// the content.
func TestSetConfigFileAtInfoLogsNoDebugEntry(t *testing.T) {
	logs := observeGlobalLogger(t, zapcore.InfoLevel)

	configManager, replies := runSetConfigFile(t)

	assertSetConfigFileSucceeded(t, configManager, replies)

	if n := logs.FilterLevelExact(zapcore.DebugLevel).Len(); n != 0 {
		t.Errorf("want no Debug entries at Info level, got %d", n)
	}

	if logs.Len() == 0 {
		t.Fatalf("want the action's Info entries as a positive control, got none")
	}

	assertNoCanary(t, logs)
}

// The get-config-file reply holds the whole config.yaml, so the action Debug
// log must not write the reply.
func TestGetConfigFileDebugLogOmitsConfigContent(t *testing.T) {
	logs := observeGlobalLogger(t, zapcore.DebugLevel)

	configManager := config.NewMockConfigManager().
		WithConfigAsString(setConfigCanaryContent).
		WithCacheModTime(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC))

	out := make(chan *models.UMHMessage, 32)

	HandleActionMessage(
		uuid.New(),
		models.ActionMessagePayload{
			ActionType:    models.GetConfigFile,
			ActionUUID:    uuid.New(),
			ActionPayload: map[string]interface{}{},
		},
		"user@example.com",
		out,
		"", nil, uuid.Nil, fsm.NewSnapshotManager(), configManager,
	)
	close(out)

	// Positive control: the reply carried the content, so the absence check
	// below is not passing because the action never read the file.
	var sawContent bool

	for msg := range out {
		dec, err := encoding.DecodeMessageFromUMHInstanceToUser(msg.Content)
		if err != nil {
			t.Fatalf("decode reply: %v", err)
		}

		if strings.Contains(fmt.Sprintf("%v", dec.Payload), setConfigTokenCanary) {
			sawContent = true
		}
	}

	if !sawContent {
		t.Fatalf("no reply carried the config content")
	}

	if logs.FilterMessageSnippet("Handling action message").Len() != 1 {
		t.Fatalf("want 1 'Handling action message' entry, got: %v", logs.All())
	}

	assertNoCanary(t, logs)
}

// stubAction returns a reply that holds the given marker.
type stubAction struct{ reply string }

func (a *stubAction) Parse(_ interface{}) error { return nil }
func (a *stubAction) Validate() error           { return nil }
func (a *stubAction) Execute() (interface{}, map[string]interface{}, error) {
	return map[string]interface{}{"value": a.reply}, nil, nil
}
func (a *stubAction) getUserEmail() string { return "user@example.com" }
func (a *stubAction) getUuid() uuid.UUID   { return uuid.Nil }

// The two generic Debug lines show the action type and UUID, never the
// payload or the reply, whatever the action type. Key-based redaction cannot
// see inside YAML strings, so any payload or reply can carry a secret.
func TestActionDebugLogOmitsPayloadAndReply(t *testing.T) {
	const (
		payloadMarker = "UAT_FAKE_PAYLOAD_VALUE_C2_3d81e0"
		replyMarker   = "UAT_FAKE_REPLY_VALUE_C2_9a62f4"
	)

	actionTypes := []models.ActionType{
		models.DeployDataFlowComponent,
		models.EditProtocolConverter,
		models.GetProtocolConverter,
		models.GetDataFlowComponent,
		models.DeployHistorian,
		models.GetConfigFile,
		models.SetConfigFile,
		models.GetLogs,
	}

	prev := newActionFromPayloadFn

	t.Cleanup(func() { newActionFromPayloadFn = prev })

	newActionFromPayloadFn = func(_ uuid.UUID, _ models.ActionMessagePayload, _ string, _ chan *models.UMHMessage, _ *fsm.SnapshotManager, _ config.ConfigManager, _ *zap.SugaredLogger, _ deps.FSMLogger) Action {
		return &stubAction{reply: replyMarker}
	}

	for _, actionType := range actionTypes {
		t.Run(string(actionType), func(t *testing.T) {
			logs := observeGlobalLogger(t, zapcore.DebugLevel)
			actionUUID := uuid.New()

			HandleActionMessage(
				uuid.New(),
				models.ActionMessagePayload{
					ActionType: actionType,
					ActionUUID: actionUUID,
					ActionPayload: map[string]interface{}{
						"host":    payloadMarker,
						"content": "password: " + payloadMarker,
					},
				},
				"user@example.com",
				make(chan *models.UMHMessage, 32),
				"", nil, uuid.Nil, nil, nil,
			)

			// Positive control: both Debug lines were written and name the
			// action, so the absence check below has something to look at.
			for _, line := range []string{"Handling action message", "Action executed, sending reply"} {
				entries := logs.FilterMessageSnippet(line).All()
				if len(entries) != 1 {
					t.Fatalf("want 1 %q entry, got %d: %v", line, len(entries), logs.All())
				}

				if msg := entries[0].Message; !strings.Contains(msg, string(actionType)) || !strings.Contains(msg, actionUUID.String()) {
					t.Errorf("%q entry lacks the action type or UUID: %s", line, msg)
				}
			}

			for _, e := range logs.All() {
				text := entryText(e)
				for _, m := range []string{payloadMarker, replyMarker} {
					if strings.Contains(text, m) {
						t.Errorf("%s log entry contains %q: %s", e.Level, m, text)
					}
				}
			}
		})
	}
}
