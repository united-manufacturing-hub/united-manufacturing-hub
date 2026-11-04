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

package benthos

import (
	"errors"
	"regexp"
	"time"

	"go.uber.org/zap"

	fsmv2sentry "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/sentry"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/sentry"
	benthossvc "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/benthos"
	s6service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
)

// pluginErrorReportingEnabled maps the benthos-umh plugin names (as returned
// by dataflowcomponentserviceconfig.BenthosPluginName) reported to Sentry to
// the value of their Sentry "feature" tag. A name can be an input or an
// output plugin.
var pluginErrorReportingEnabled = map[string]string{
	"ads": "beckhoff-ads",
}

const pluginErrorDebounceWindow = 1 * time.Hour

// pluginErrorLogWindowMaxLines caps attached log lines against chatty bursts.
const pluginErrorLogWindowMaxLines = 500

// pluginErrorEvent carries the data needed to report a plugin runtime error
// to Sentry off the hot reconcile loop.
type pluginErrorEvent struct {
	pluginName     string
	feature        string
	instanceID     string
	errorKind      string
	errorOwner     string
	triggerMessage string
	recentLogs     []s6service.LogEntry
	logger         *zap.SugaredLogger
}

// Building a Sentry event captures a stack trace and, at error level, dumps
// every goroutine in the process, so it stays off the reconcile goroutine.
// 64 is a generous headroom over realistic concurrent bridge counts per
// instance (~5 bridges/CPU core, see agent.enableResourceLimitBlocking); not
// derived from a hard requirement.
var pluginErrorCh = make(chan pluginErrorEvent, 64)

// pluginErrorDebouncer reuses fsmv2's per-fingerprint Sentry debouncer
// (map + mutex + periodic cleanup) instead of rolling our own.
var pluginErrorDebouncer = fsmv2sentry.NewFingerprintDebouncer(pluginErrorDebounceWindow)

func init() {
	go processPluginErrors()
}

// processPluginErrors turns queued plugin error events into Sentry reports.
// Debouncing per plugin name, instance and error_kind already happened before the
// event was queued (see pluginErrorsToReport), so the global debounce of
// pkg/sentry is skipped.
func processPluginErrors() {
	for ev := range pluginErrorCh {
		sentry.ReportErrorWithContextNoGlobalDebounce(
			pluginError(ev.errorKind),
			ev.logger,
			map[string]interface{}{
				// Fingerprint key: one Sentry issue per error_kind.
				"trigger":      ev.errorKind,
				"error.kind":   ev.errorKind,
				"error.owner":  ev.errorOwner,
				"feature":      ev.feature,
				"operation":    ev.pluginName + "_plugin_runtime_error",
				"service_type": "benthos",
				"protocol":     ev.pluginName,
				"instance_id":  ev.instanceID,
				// []string, not string: routes to Sentry's untruncated "extra" context.
				"log_message": []string{ev.triggerMessage},
				"recent_logs": formatLogEntries(ev.recentLogs),
			},
		)
	}
}

// pluginErrorsToReport returns one event per error_kind to report from the
// lines newer than scannedUntil and inside logWindow, and the timestamp of the
// newest scanned line as the new scannedUntil. Each error_kind is reported at
// most once per pluginErrorDebounceWindow per plugin and instance. The caller
// sets recentLogs and logger on the events.
// Lines with error_owner user are reported too, a known defect (ENG-7780).
func pluginErrorsToReport(inputPlugin, outputPlugin, instanceID string, logs []s6service.LogEntry, scannedUntil, currentTime time.Time, logWindow time.Duration) ([]pluginErrorEvent, time.Time) {
	var toReport []pluginErrorEvent

	cutoff := currentTime.Add(-logWindow)
	newest := scannedUntil

	for _, l := range logs {
		if !l.Timestamp.After(scannedUntil) || l.Timestamp.Before(cutoff) {
			continue
		}

		if l.Timestamp.After(newest) {
			newest = l.Timestamp
		}

		pluginName := linePlugin(l.Content, inputPlugin, outputPlugin)

		feature, enabled := pluginErrorReportingEnabled[pluginName]
		if !enabled {
			continue
		}

		degrades, errorKind, errorOwner := benthossvc.ClassifyLogLine(l.Content)
		if errorKind == "" {
			if !degrades {
				continue
			}

			errorKind, errorOwner = pluginName+"::unclassified", benthossvc.ErrorOwnerUnknown
		}

		// ShouldCapture records the key when it returns true, so later lines
		// of the same error_kind in this scan are skipped too.
		if !pluginErrorDebouncer.ShouldCapture(pluginName + "|" + instanceID + "|" + errorKind) {
			continue
		}

		toReport = append(toReport, pluginErrorEvent{
			pluginName:     pluginName,
			feature:        feature,
			instanceID:     instanceID,
			errorKind:      errorKind,
			errorOwner:     errorOwner,
			triggerMessage: l.Content,
		})
	}

	return toReport, newest
}

// componentPathRe matches the path field Benthos adds to the lines of the
// input and the output. Their processors log a longer path, such as
// root.input.processors.0, and do not match.
var componentPathRe = regexp.MustCompile(`(?:^|\s)path="?root\.(input|output)(?:[\s"]|$)`)

// linePlugin returns the plugin name of the component that logged line, or ""
// for lines of processors and of Benthos core.
func linePlugin(line, inputPlugin, outputPlugin string) string {
	m := componentPathRe.FindStringSubmatch(line)

	switch {
	case m == nil:
		return ""
	case m[1] == "input":
		return inputPlugin
	default:
		return outputPlugin
	}
}

// reportPluginErrorsAsync queues every reportable plugin error in the new
// log lines for Sentry, no-op if neither the input nor the output plugin is
// enabled. Non-blocking: safe to call from the reconcile loop on every tick.
// logs/currentTime/logWindow are the same window used for degraded detection.
// It returns the new scannedUntil for the next call.
func reportPluginErrorsAsync(inputPlugin, outputPlugin, instanceID string, logs []s6service.LogEntry, scannedUntil, currentTime time.Time, logWindow time.Duration, logger *zap.SugaredLogger) time.Time {
	_, inputEnabled := pluginErrorReportingEnabled[inputPlugin]
	_, outputEnabled := pluginErrorReportingEnabled[outputPlugin]

	if !inputEnabled && !outputEnabled {
		return scannedUntil
	}

	toReport, scannedUntil := pluginErrorsToReport(inputPlugin, outputPlugin, instanceID, logs, scannedUntil, currentTime, logWindow)
	if len(toReport) == 0 {
		return scannedUntil
	}

	recentLogs := recentLogsWithinWindow(logs, currentTime, logWindow, pluginErrorLogWindowMaxLines)

	for _, event := range toReport {
		event.recentLogs = recentLogs
		event.logger = logger

		select {
		case pluginErrorCh <- event:
		default: // drop rather than block reconcile
			// The debouncer has already recorded the error_kind, so the drop
			// silences it for pluginErrorDebounceWindow.
			if logger != nil {
				logger.Warnf("Sentry queue full, dropped benthos plugin error %s of plugin %s on %s; it is not reported for %s",
					event.errorKind, event.pluginName, instanceID, pluginErrorDebounceWindow)
			}
		}
	}

	return scannedUntil
}

// recentLogsWithinWindow returns the entries of logs newer than
// currentTime-window, capped to the last maxLines entries.
func recentLogsWithinWindow(logs []s6service.LogEntry, currentTime time.Time, window time.Duration, maxLines int) []s6service.LogEntry {
	cutoff := currentTime.Add(-window)

	var recent []s6service.LogEntry

	for _, l := range logs {
		if l.Timestamp.Before(cutoff) {
			continue
		}

		recent = append(recent, l)
	}

	if len(recent) > maxLines {
		recent = recent[len(recent)-maxLines:]
	}

	return recent
}

// formatLogEntries renders log entries as "<timestamp>  <content>" lines.
func formatLogEntries(logs []s6service.LogEntry) []string {
	lines := make([]string, 0, len(logs))

	for _, l := range logs {
		lines = append(lines, l.Timestamp.UTC().Format(time.RFC3339Nano)+"  "+l.Content)
	}

	return lines
}

// pluginError builds the message for one error_kind. Sentry groups on the
// message, so it contains the error_kind and nothing else that varies (see
// s6DirectoryHealthError for the same convention).
func pluginError(errorKind string) error {
	return errors.New("benthos plugin error " + errorKind)
}
