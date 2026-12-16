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
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"
	"go.uber.org/zap/buffer"
	"go.uber.org/zap/zapcore"
)

const (
	levelColumnWidth  = 8  // [ERROR] = 7, pad to 8
	callerColumnWidth = 40 // longest common caller path
	nameColumnWidth   = 45 // longest common logger name; longer ones are left-truncated
)

// padRight pads s with spaces on the right so its displayed width reaches
// the given number of columns. Width is measured in runes, not bytes, so
// multi-byte characters (e.g. "…") align correctly. If s is already >=
// width, it is returned as-is.
func padRight(s string, width int) string {
	n := utf8.RuneCountInString(s)
	if n >= width {
		return s
	}
	return s + strings.Repeat(" ", width-n)
}

// truncateLeft shortens s to maxLen runes by keeping the rightmost
// characters, prefixing with "…" so the reader knows content was cut.
// It operates on runes to avoid splitting a multi-byte UTF-8 sequence.
func truncateLeft(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return "…" + string(r[len(r)-(maxLen-1):])
}

// PrettyConsoleEncoder is a custom encoder that produces human-readable logs
// in a format like:
// [2006-01-02 15:04:05] [INFO] [ComponentName] Message here.
type PrettyConsoleEncoder struct {
	*zapcore.EncoderConfig
	pool buffer.Pool

	// contextFields holds the structured fields bound to the logger with
	// With(...). zapcore's ioCore.With serializes them into the cloned
	// encoder immediately (zapcore/core.go addFields(clone.enc, ...)); they
	// never appear in EncodeEntry's fields parameter, which only carries the
	// fields of the individual call. Keeping them here lets every line the
	// logger writes carry them (ENG-9308: the acting user on action logs).
	//
	// The slice is immutable once published: With mutates only its own clone
	// and Clone copies the slice, so concurrent reads from EncodeEntry and
	// concurrent Clone calls never race.
	contextFields []zapcore.Field
}

// NewPrettyConsoleEncoder creates a new PrettyConsoleEncoder instance.
func NewPrettyConsoleEncoder(cfg zapcore.EncoderConfig) zapcore.Encoder {
	return &PrettyConsoleEncoder{
		EncoderConfig: &cfg,
		pool:          buffer.NewPool(),
	}
}

// Clone implements zapcore.Encoder interface.
func (e *PrettyConsoleEncoder) Clone() zapcore.Encoder {
	return &PrettyConsoleEncoder{
		EncoderConfig: e.EncoderConfig,
		pool:          e.pool,
		contextFields: append([]zapcore.Field(nil), e.contextFields...),
	}
}

// EncodeEntry formats a log entry in a human-readable format.
func (e *PrettyConsoleEncoder) EncodeEntry(entry zapcore.Entry, fields []zapcore.Field) (*buffer.Buffer, error) {
	line := e.pool.Get()

	// not needed anymore as S6 automatically adds timestamps
	// Format timestamp
	// line.AppendByte('[')
	// if entry.Time.IsZero() {
	// 	line.AppendString("no timestamp")
	// } else {
	// line.AppendString(entry.Time.Format("2006-01-02 15:04:05 MST"))
	// }
	// line.AppendByte(']')

	// Level column
	levelStr := "[" + entry.Level.CapitalString() + "]"
	line.AppendString(padRight(levelStr, levelColumnWidth))
	line.AppendByte(' ')

	// Caller column — left-truncate paths that exceed the column width
	if entry.Caller.Defined {
		callerStr := "[" + truncateLeft(entry.Caller.TrimmedPath(), callerColumnWidth-2) + "]"
		line.AppendString(padRight(callerStr, callerColumnWidth))
		line.AppendByte(' ')
	}

	// Logger name column — left-truncate names that exceed the column width
	if entry.LoggerName != "" {
		nameStr := "[" + truncateLeft(entry.LoggerName, nameColumnWidth-2) + "]"
		line.AppendString(padRight(nameStr, nameColumnWidth))
		line.AppendByte(' ')
	}

	// Format log message
	line.AppendString(entry.Message)

	// Add fields if any: context fields bound with With(...) first, then the
	// fields of the individual call. Copied, not appended in place, because
	// EncodeEntry must not mutate the encoder's slice.
	all := make([]zapcore.Field, 0, len(e.contextFields)+len(fields))
	all = append(all, e.contextFields...)
	all = append(all, fields...)

	if len(all) > 0 {
		line.AppendString(" - ")
		addFields(line, all)
	}

	// Add line ending
	line.AppendString(e.LineEnding)

	return line, nil
}

// Adds fields to the log line.
func addFields(line *buffer.Buffer, fields []zapcore.Field) {
	enc := zapcore.NewMapObjectEncoder()
	for i, field := range fields {
		field.AddTo(enc)

		if i > 0 {
			line.AppendString(", ")
		}

		line.AppendString(field.Key)
		line.AppendString("=")
		line.AppendString(fmt.Sprintf("%v", enc.Fields[field.Key]))
	}
}

// ObjectEncoder methods. zapcore calls these to serialize the fields bound
// with Logger.With(...) into the cloned encoder (see contextFields). Each
// stores the value as a zapcore.Field, reconstructed through the matching
// field constructor so it renders exactly like a field passed to the call
// itself. OpenNamespace has no rendering in this flat format and stays a
// no-op.

// AddArray implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddArray(key string, arr zapcore.ArrayMarshaler) error {
	e.contextFields = append(e.contextFields, zap.Array(key, arr))
	return nil
}

// AddObject implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddObject(key string, obj zapcore.ObjectMarshaler) error {
	e.contextFields = append(e.contextFields, zap.Object(key, obj))
	return nil
}

// AddBinary implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddBinary(key string, value []byte) {
	e.contextFields = append(e.contextFields, zap.Binary(key, value))
}

// AddByteString implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddByteString(key string, value []byte) {
	e.contextFields = append(e.contextFields, zap.ByteString(key, value))
}

// AddBool implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddBool(key string, value bool) {
	e.contextFields = append(e.contextFields, zap.Bool(key, value))
}

// AddComplex128 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddComplex128(key string, value complex128) {
	e.contextFields = append(e.contextFields, zap.Complex128(key, value))
}

// AddComplex64 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddComplex64(key string, value complex64) {
	e.contextFields = append(e.contextFields, zap.Complex64(key, value))
}

// AddDuration implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddDuration(key string, value time.Duration) {
	e.contextFields = append(e.contextFields, zap.Duration(key, value))
}

// AddFloat64 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddFloat64(key string, value float64) {
	e.contextFields = append(e.contextFields, zap.Float64(key, value))
}

// AddFloat32 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddFloat32(key string, value float32) {
	e.contextFields = append(e.contextFields, zap.Float32(key, value))
}

// AddInt implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddInt(key string, value int) {
	e.contextFields = append(e.contextFields, zap.Int(key, value))
}

// AddInt64 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddInt64(key string, value int64) {
	e.contextFields = append(e.contextFields, zap.Int64(key, value))
}

// AddInt32 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddInt32(key string, value int32) {
	e.contextFields = append(e.contextFields, zap.Int32(key, value))
}

// AddInt16 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddInt16(key string, value int16) {
	e.contextFields = append(e.contextFields, zap.Int16(key, value))
}

// AddInt8 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddInt8(key string, value int8) {
	e.contextFields = append(e.contextFields, zap.Int8(key, value))
}

// AddString implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddString(key string, value string) {
	e.contextFields = append(e.contextFields, zap.String(key, value))
}

// AddTime implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddTime(key string, value time.Time) {
	e.contextFields = append(e.contextFields, zap.Time(key, value))
}

// AddUint implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddUint(key string, value uint) {
	e.contextFields = append(e.contextFields, zap.Uint(key, value))
}

// AddUint64 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddUint64(key string, value uint64) {
	e.contextFields = append(e.contextFields, zap.Uint64(key, value))
}

// AddUint32 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddUint32(key string, value uint32) {
	e.contextFields = append(e.contextFields, zap.Uint32(key, value))
}

// AddUint16 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddUint16(key string, value uint16) {
	e.contextFields = append(e.contextFields, zap.Uint16(key, value))
}

// AddUint8 implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddUint8(key string, value uint8) {
	e.contextFields = append(e.contextFields, zap.Uint8(key, value))
}

// AddUintptr implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddUintptr(key string, value uintptr) {
	e.contextFields = append(e.contextFields, zap.Uintptr(key, value))
}

// AddReflected implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) AddReflected(key string, value interface{}) error {
	e.contextFields = append(e.contextFields, zap.Reflect(key, value))
	return nil
}

// OpenNamespace implements zapcore.ObjectEncoder.
func (e *PrettyConsoleEncoder) OpenNamespace(key string) {
	// Flat key=value rendering: namespaces have no effect.
}
