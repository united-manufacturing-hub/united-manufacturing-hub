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

package logger

import (
	"bytes"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// newTestLogger builds a logger on a buffer with the PrettyConsoleEncoder,
// mirroring what New() wires up for FormatPretty, so tests can inspect the
// exact rendered lines.
func newTestLogger(t *testing.T) (*zap.SugaredLogger, *bytes.Buffer) {
	t.Helper()

	encoderConfig := zapcore.EncoderConfig{
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeDuration: zapcore.StringDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}

	out := &bytes.Buffer{}
	core := zapcore.NewCore(
		NewPrettyConsoleEncoder(encoderConfig),
		zapcore.AddSync(out),
		zap.NewAtomicLevelAt(zapcore.DebugLevel),
	)

	return zap.New(core, zap.AddCaller()).Sugar(), out
}

// TestPrettyConsoleEncoderRendersWithFields verifies that fields bound with
// logger.With(...) — the mechanism every action uses to carry the acting
// user — actually reach the rendered line. zap serializes context fields
// into the cloned encoder at With() time (zapcore ioCore.With calls
// addFields(clone.enc, ...)), so the encoder itself must keep them.
// PrettyConsoleEncoder used to drop that state: its Add* methods wrote to a
// throwaway encoder (ENG-9308).
func TestPrettyConsoleEncoderRendersWithFields(t *testing.T) {
	log, buf := newTestLogger(t)

	child := log.With("user", "jane@example.com")
	child.Info("Parsing the payload")

	got := buf.String()
	if !strings.Contains(got, "Parsing the payload") {
		t.Errorf("message missing in output: %q", got)
	}

	if !strings.Contains(got, "user=jane@example.com") {
		t.Errorf("With-context field missing in output: %q", got)
	}
}

// TestPrettyConsoleEncoderRendersWithAndCallFields verifies the order:
// context fields first, then the fields of the individual call.
func TestPrettyConsoleEncoderRendersWithAndCallFields(t *testing.T) {
	log, buf := newTestLogger(t)

	child := log.With("user", "jane@example.com")
	child.Infow("Payload parsed", "uuid", "88dbe0d5-3373-50c7-945c-5d7d11d45da8")

	got := buf.String()
	if !strings.Contains(got, "user=jane@example.com, uuid=88dbe0d5-3373-50c7-945c-5d7d11d45da8") {
		t.Errorf("context and call fields missing or out of order: %q", got)
	}
}

// TestPrettyConsoleEncoderWithDoesNotAffectParent verifies that binding fields
// on a child logger does not leak them onto the parent, matching zap's
// documented With semantics.
func TestPrettyConsoleEncoderWithDoesNotAffectParent(t *testing.T) {
	log, buf := newTestLogger(t)

	child := log.With("user", "jane@example.com")
	child.Info("child line")
	log.Info("parent line")

	got := buf.String()
	if strings.Count(got, "user=jane@example.com") != 1 {
		t.Errorf("expected the user field on the child line only: %q", got)
	}
}

// TestPrettyConsoleEncoderRendersPerCallFields is the pre-existing behavior:
// fields passed to the call itself render after the message.
func TestPrettyConsoleEncoderRendersPerCallFields(t *testing.T) {
	log, buf := newTestLogger(t)

	log.Infow("Executing the action", "user", "jane@example.com")

	got := buf.String()
	if !strings.Contains(got, "Executing the action - user=jane@example.com") {
		t.Errorf("per-call field missing in output: %q", got)
	}
}
