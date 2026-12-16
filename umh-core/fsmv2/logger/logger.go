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
	"os"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// maxLevelCore enables only entries strictly below max, delegating everything
// else to the embedded Core. It is the counterpart to zapcore's
// IncreaseLevelCore (which sets a minimum) and lets NewLevelSampledCore route
// sub-Warn entries through the sampler while Warn and above bypass it.
type maxLevelCore struct {
	zapcore.Core
	max zapcore.Level
}

func (c maxLevelCore) Enabled(l zapcore.Level) bool {
	return l < c.max && c.Core.Enabled(l)
}

func (c maxLevelCore) Check(e zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if e.Level >= c.max {
		return ce
	}
	return c.Core.Check(e, ce)
}

func (c maxLevelCore) With(fields []zapcore.Field) zapcore.Core {
	return maxLevelCore{Core: c.Core.With(fields), max: c.max}
}

// NewLevelSampledCore wraps inner with zap's battle-tested message-based
// sampler for entries below Warn, while Warn and above pass through unsampled
// so warnings and errors are never dropped. Within each tick the first
// occurrences of a message are logged, then every thereafter-th.
//
// The sampler keys on the entry message, so keep the message constant and put
// variable data in structured fields (Infow("updating converter", "name",
// name)) for repeated calls to share a bucket. Interpolated messages (Infof)
// produce a unique string per call and will not be grouped.
func NewLevelSampledCore(inner zapcore.Core, tick time.Duration, first, thereafter int) zapcore.Core {
	low := zapcore.NewSamplerWithOptions(maxLevelCore{Core: inner, max: zapcore.WarnLevel}, tick, first, thereafter)

	high, err := zapcore.NewIncreaseLevelCore(inner, zapcore.WarnLevel)
	if err != nil {
		// Only happens when the core's minimum level is already above Warn
		// (e.g. Error-only), so there is nothing below Warn to sample. Return
		// inner unsampled so no errors are ever dropped.
		return inner
	}

	return zapcore.NewTee(low, high)
}

// LogLevel represents the logging level.
type LogLevel string

// LogFormat represents the logging format.
type LogFormat string

const (
	// DebugLevel logs debug level messages.
	DebugLevel LogLevel = "DEBUG"
	// InfoLevel logs informational messages.
	InfoLevel LogLevel = "INFO"
	// WarnLevel logs warning messages.
	WarnLevel LogLevel = "WARN"
	// ErrorLevel logs error messages.
	ErrorLevel LogLevel = "ERROR"
	// DPanicLevel logs critical errors and panics in development.
	DPanicLevel LogLevel = "DPANIC"
	// PanicLevel logs critical errors and panics.
	PanicLevel LogLevel = "PANIC"
	// FatalLevel logs fatal errors.
	FatalLevel LogLevel = "FATAL"
	// ProductionLevel is an alias for InfoLevel, used for easier configuration.
	ProductionLevel LogLevel = "PRODUCTION"

	// FormatConsole indicates human-readable console format.
	FormatConsole LogFormat = "CONSOLE"
	// FormatJSON indicates structured JSON format.
	FormatJSON LogFormat = "JSON"
	// FormatPretty indicates highly human-readable format.
	FormatPretty LogFormat = "PRETTY"
)

var (
	// Mutex to ensure thread safety for logger initialization.
	loggerMutex sync.Once
	// initialized tracks whether the global logger has been initialized.
	initialized bool
	// auditLogger writes audit records (ENG-9308). Unlike the global logger
	// its core is not wrapped in NewLevelSampledCore: an audit record answers
	// who did what, when, and dropping a repeat — which is what the sampler
	// does to repeated messages below Warn — would silently lose an audit
	// event. Built in Initialize next to the global logger, so it shares the
	// format and the output, but not the level and not the sampler: raising
	// LOGGING_LEVEL does not delete audit records.
	auditLogger *zap.Logger
)

// getLogLevel converts a string log level to zapcore.Level.
func getLogLevel(level LogLevel) zapcore.Level {
	switch strings.ToUpper(string(level)) {
	case string(DebugLevel):
		return zapcore.DebugLevel
	case string(InfoLevel):
		return zapcore.InfoLevel
	case string(WarnLevel):
		return zapcore.WarnLevel
	case string(ErrorLevel):
		return zapcore.ErrorLevel
	case string(DPanicLevel):
		return zapcore.DPanicLevel
	case string(PanicLevel):
		return zapcore.PanicLevel
	case string(FatalLevel):
		return zapcore.FatalLevel
	case string(ProductionLevel):
		return zapcore.InfoLevel
	default:
		return zapcore.InfoLevel
	}
}

// getLogFormat returns the log format based on the environment variable or default value.
func getLogFormat(defaultFormat LogFormat) LogFormat {
	format := LogFormat(getEnv("LOGGING_FORMAT", string(defaultFormat)))
	if format != FormatConsole && format != FormatJSON && format != FormatPretty {
		return defaultFormat
	}

	return format
}

// getEnv gets environment variable with a default value.
func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}

	return value
}

// timeEncoder encodes the time as a human-readable timestamp.
func timeEncoder(t time.Time, enc zapcore.PrimitiveArrayEncoder) {
	enc.AppendString(t.Format("2006-01-02 15:04:05 MST"))
}

// New creates a new zap logger with the specified log level and format.
func New(logLevel string, logFormat LogFormat) *zap.Logger {
	// Sample repeated messages below Warn to keep logs readable; Warn and
	// above are never sampled. Keys on the message string, so keep messages
	// constant and put variable data in structured fields.
	sampledCore := NewLevelSampledCore(newCore(getLogLevel(LogLevel(logLevel)), logFormat), 10*time.Second, 3, 100)

	// Create the logger
	logger := zap.New(sampledCore, zap.AddCaller())

	return logger
}

// newCore builds the unsampled core shared by the global logger (which wraps
// it with the sampler) and the audit logger (which does not).
func newCore(level zapcore.Level, logFormat LogFormat) zapcore.Core {
	// Core configuration
	return zapcore.NewCore(
		newEncoder(logFormat),
		zapcore.AddSync(os.Stdout),
		zap.NewAtomicLevelAt(level),
	)
}

// newEncoder builds the encoder for the configured log format.
func newEncoder(logFormat LogFormat) zapcore.Encoder {
	// Configure encoder
	encoderConfig := zapcore.EncoderConfig{
		TimeKey:        "time",
		LevelKey:       "level",
		NameKey:        "component",
		CallerKey:      "caller",
		FunctionKey:    zapcore.OmitKey,
		MessageKey:     "msg",
		StacktraceKey:  "stacktrace",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeDuration: zapcore.StringDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}

	// Configure different encode levels and time formats based on the log format
	if logFormat == FormatConsole || logFormat == FormatPretty {
		// For console format, use colors and custom time format
		encoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
		encoderConfig.EncodeTime = timeEncoder
		// Define a custom console encoder format
		encoderConfig.ConsoleSeparator = " | "
	} else {
		// For JSON format, use standard encoders
		encoderConfig.EncodeLevel = zapcore.CapitalLevelEncoder
		encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	}

	// Choose the encoder based on format
	switch logFormat {
	case FormatPretty:
		return NewPrettyConsoleEncoder(encoderConfig)
	case FormatConsole:
		return zapcore.NewConsoleEncoder(encoderConfig)
	case FormatJSON:
		return zapcore.NewJSONEncoder(encoderConfig)
	default:
		return zapcore.NewJSONEncoder(encoderConfig)
	}
}

// Initialize sets up the global logger with the specified log level using zap.ReplaceGlobals().
func Initialize() {
	loggerMutex.Do(func() {
		if getEnv("LOGGING_DISABLED", "") == "true" {
			Disable()
			return
		}

		logLevel := getEnv("LOGGING_LEVEL", string(ProductionLevel))
		logFormat := getLogFormat(FormatPretty) // Default to human-readable pretty format
		logger := New(logLevel, logFormat)

		// The audit logger shares format and output with the global logger,
		// but not its level and not its sampler: an audit record must never
		// be dropped (ENG-9308), so raising LOGGING_LEVEL does not delete
		// them either — LOGGING_DISABLED is the one switch that turns them
		// off. It is not exposed to ReplaceGlobals, so tests that swap the
		// global logger keep the production audit behavior.
		auditLogger = newAuditLogger(logFormat)

		// Log initialization information
		logger.Info("Logger initialized",
			zap.String("level", logLevel),
			zap.String("format", string(logFormat)))

		// Replace the global loggers with our configured logger
		zap.ReplaceGlobals(logger)

		initialized = true
	})
}

// GetLogger returns the global logger, initializing it if needed.
func GetLogger() *zap.Logger {
	if !initialized {
		Initialize()
	}

	return zap.L()
}

// GetSugaredLogger returns the global sugared logger, initializing it if needed.
func GetSugaredLogger() *zap.SugaredLogger {
	if !initialized {
		Initialize()
	}

	return zap.S()
}

// Sync flushes any buffered log entries.
func Sync() error {
	return zap.L().Sync()
}

// For creates a named logger for a specific component.
func For(component string) *zap.SugaredLogger {
	if !initialized {
		Initialize()
	}

	return zap.S().Named(component)
}

// newAuditLogger builds the audit logger: the format and the output of the
// global logger, a level of its own (Info — raising LOGGING_LEVEL must not
// delete audit records), and no sampler.
func newAuditLogger(logFormat LogFormat) *zap.Logger {
	return zap.New(newCore(zapcore.InfoLevel, logFormat), zap.AddCaller())
}

// ForAudit creates a named logger for audit records (ENG-9308).
//
// Audit records answer who did what, when, on the instance, so they are
// written through a core of their own that the message sampler does not
// wrap: the sampler drops repeated messages below Warn, and a dropped repeat
// is a lost audit event. They share the format and the output of the global
// logger, but not its level and not its sampler, and they carry the logger
// name [Audit], so a reader can tell them apart from the surrounding
// component log lines and filter them out, for example with grep '\[Audit\]'.
//
// Where the record names a user, bind the user with With("user", email) so
// every line carries them.
func ForAudit() *zap.SugaredLogger {
	if !initialized {
		Initialize()
	}

	if auditLogger == nil {
		// Logging is disabled: audit records go nowhere, like every other
		// log line.
		return zap.NewNop().Sugar()
	}

	return auditLogger.Named(ComponentAudit).Sugar()
}

// Disable replaces the global logger with a no-op logger that discards all
// output without any allocations. Call this in TestMain or BeforeSuite to
// silence all logging during tests.
func Disable() {
	nop := zap.NewNop()
	zap.ReplaceGlobals(nop)
	initialized = true
}
