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

// newBufferedCore builds the raw (unsampled) core on a buffer, mirroring
// what New and Initialize wire up, so tests can inspect the exact rendered
// lines.
func newBufferedCore(t *testing.T, format LogFormat) (zapcore.Core, *bytes.Buffer) {
	t.Helper()

	out := &bytes.Buffer{}
	return zapcore.NewCore(
		newEncoder(format),
		zapcore.AddSync(out),
		zap.NewAtomicLevelAt(zapcore.DebugLevel),
	), out
}

// Audit records must never be dropped: the sampler that keeps the normal log
// readable discards repeated messages below Warn, and a discarded repeat is
// a lost audit event. The audit core is the raw core, without the sampler.
func TestAuditCoreDoesNotDropRepeats(t *testing.T) {
	rawCore, out := newBufferedCore(t, FormatPretty)
	audit := zap.New(rawCore, zap.AddCaller())

	const repeats = 20
	for i := 0; i < repeats; i++ {
		audit.Sugar().Infow("action finished", "result", "success")
	}

	if got := strings.Count(out.String(), "action finished"); got != repeats {
		t.Errorf("want %d audit lines, got %d:\n%s", repeats, got, out.String())
	}
}

// The control: the sampled core does drop repeats within one tick, which is
// the behavior audit records must not inherit.
func TestSampledCoreDropsRepeats(t *testing.T) {
	rawCore, out := newBufferedCore(t, FormatPretty)
	sampled := zap.New(NewLevelSampledCore(rawCore, 10_000_000, 3, 100), zap.AddCaller())

	const repeats = 20
	for i := 0; i < repeats; i++ {
		sampled.Sugar().Infow("action finished", "result", "success")
	}

	if got := strings.Count(out.String(), "action finished"); got != 3 {
		t.Errorf("want the sampler to keep 3 of %d repeats, got %d:\n%s", repeats, got, out.String())
	}
}
