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
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	logger "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/logger"
	internalfsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/internal/fsm"
	benthosserviceconfig "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/benthosserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/dataflowcomponentserviceconfig"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm"
	s6fsm "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/fsm/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/metrics"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/sentry"
	benthos_service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/benthos"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
	s6service "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/serviceregistry"
	standarderrors "github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/standarderrors"
)

// The functions in this file define heavier, possibly fail-prone operations
// (for example, network or file I/O) that the Benthos FSM might need to perform.
// They are intended to be called from Reconcile.
//
// IMPORTANT:
//   - Each action is expected to be idempotent, since it may be retried
//     multiple times due to transient failures.
//   - Each action takes a context.Context and can return an error if the operation fails.
//   - If an error occurs, the Reconcile function must handle
//     setting error state and scheduling a retry/backoff.

// logS6DirectoryState provides comprehensive diagnostic logging when S6 state is empty or problematic.
// This helps troubleshoot "not existing" errors (ENG-3468) by capturing the full state of S6 directories.
// This function spawns a short-lived goroutine for async logging to avoid blocking the reconciliation loop.
func (b *BenthosInstance) logS6DirectoryState(trigger string) {
	// Only log when S6FSMState is empty or shows problems
	s6State := b.ObservedState.ServiceInfo.S6FSMState
	if s6State != "" && s6State != benthos_service.S6StateNotExisting {
		return
	}

	// Capture snapshots of mutable data to avoid data races in the goroutine
	// We only copy what we actually need for logging, not entire structures
	serviceName := b.baseFSMInstance.GetID()
	currentFSMState := b.baseFSMInstance.GetCurrentFSMState()
	logger := b.baseFSMInstance.GetLogger()

	// Copy S6 ServiceInfo (it's a value type, so this is a deep copy)
	s6Info := b.ObservedState.ServiceInfo.S6ObservedState.ServiceInfo

	// Extract only the Benthos status fields we actually use
	benthosStatusReason := b.ObservedState.ServiceInfo.BenthosStatus.StatusReason
	healthIsLive := b.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsLive
	healthIsReady := b.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsReady
	metricsState := b.ObservedState.ServiceInfo.BenthosStatus.BenthosMetrics.MetricsState

	// Copy only the last 3 log entries (not the entire log array)
	var lastLogs []s6service.LogEntry

	logs := b.ObservedState.ServiceInfo.BenthosStatus.BenthosLogs
	if len(logs) > 0 {
		n := min(3, len(logs))
		// Make a copy of just the last n entries
		lastLogs = append([]s6service.LogEntry(nil), logs[len(logs)-n:]...)
	}

	// Create a timeout context for the async logging goroutine to prevent leaks
	logCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

	// Spawn short-lived goroutine for async diagnostic logging and Sentry reporting.
	// This prevents blocking the reconciliation loop with I/O operations.
	// The goroutine completes quickly after logging diagnostics.
	go func() {
		defer cancel()

		b.logS6DirectoryStateAsync(
			logCtx,
			trigger, s6State, serviceName, currentFSMState, logger,
			s6Info, benthosStatusReason, healthIsLive, healthIsReady,
			metricsState, lastLogs,
		)
	}()
}

// logS6DirectoryStateAsync performs the actual diagnostic logging in a goroutine.
// All parameters are immutable snapshots to avoid data races.
// This is a short-lived goroutine that completes quickly after logging.
func (b *BenthosInstance) logS6DirectoryStateAsync(
	ctx context.Context,
	trigger string,
	s6State string,
	serviceName string,
	currentFSMState string,
	logger *zap.SugaredLogger,
	s6Info s6service.ServiceInfo,
	benthosStatusReason string,
	healthIsLive bool,
	healthIsReady bool,
	metricsState interface{},
	lastLogs []s6service.LogEntry,
) {
	// Convert to S6 service name format (benthos- prefix)
	s6ServiceName := "benthos-" + serviceName
	// Check the repository directory (where services are actually created)
	// not the scan directory (which only has symlinks for running services)
	repositoryPath := filepath.Join(constants.GetS6RepositoryBaseDir(), s6ServiceName)
	scanPath := filepath.Join(constants.S6BaseDir, s6ServiceName)
	// Use repository path as the primary servicePath for existence checks
	servicePath := repositoryPath

	// Gather comprehensive directory state
	var (
		dirExists, isDir, statusExists, runExists, downExists bool
		statusSize, runSize                                   int64
		superviseExists                                       bool
		pidFileExists                                         bool
		pid                                                   string
	)

	// Check main service directory

	if info, err := os.Stat(servicePath); err == nil {
		dirExists = true
		isDir = info.IsDir()

		if isDir {
			// Check supervise directory
			supervisePath := filepath.Join(servicePath, "supervise")
			if _, err := os.Stat(supervisePath); err == nil {
				superviseExists = true

				// Check status file
				statusPath := filepath.Join(supervisePath, "status")
				if sInfo, err := os.Stat(statusPath); err == nil {
					statusExists = true
					statusSize = sInfo.Size()
				}

				// Check PID file
				pidPath := filepath.Join(supervisePath, "pid")
				if pidBytes, err := os.ReadFile(pidPath); err == nil {
					pidFileExists = true
					pid = strings.TrimSpace(string(pidBytes))
				}
			}

			// Check run script
			runPath := filepath.Join(servicePath, "run")
			if rInfo, err := os.Stat(runPath); err == nil {
				runExists = true
				runSize = rInfo.Size()
			}

			// Check down file (indicates service should not auto-start)
			downPath := filepath.Join(servicePath, "down")
			if _, err := os.Stat(downPath); err == nil {
				downExists = true
			}
		}
	}

	// Check if process is actually running
	processRunning := false

	if pid != "" {
		procPath := "/proc/" + pid
		if _, err := os.Stat(procPath); err == nil {
			processRunning = true
		}
	}

	// Note: s6Info is now a parameter, already captured as a snapshot

	// TODO(ENG-3468): Remove DEBUG logging and Sentry reporting once S6 directory corruption issues are resolved
	// Using DEBUG + Sentry to capture production diagnostics without log spam
	// Also check if service is in scan directory (running)
	var scanDirExists, scanDirIsDir bool
	if scanInfo, err := os.Stat(scanPath); err == nil {
		scanDirExists = true
		scanDirIsDir = scanInfo.IsDir()
	}

	logger.Debugf(
		"S6 Directory State Debug [trigger=%s]: "+
			"service=%s, repositoryPath=%s, scanPath=%s, FSMState='%s', currentFSM=%s, "+
			"repository[exists=%v, isDir=%v], scan[exists=%v, isDir=%v], supervise[exists=%v], "+
			"status[exists=%v, size=%d], run[exists=%v, size=%d], "+
			"down[exists=%v], pid[exists=%v, value=%s, running=%v], "+
			"s6State='%s', benthosStatus='%s'",
		trigger, serviceName, repositoryPath, scanPath, s6State, currentFSMState,
		dirExists, isDir, scanDirExists, scanDirIsDir, superviseExists,
		statusExists, statusSize, runExists, runSize,
		downExists, pidFileExists, pid, processRunning,
		s6State,
		benthosStatusReason,
	)

	// Log complete S6 ServiceInfo
	logger.Debugf(
		"S6 ServiceInfo [trigger=%s]: "+
			"PID=%d, PGID=%d, ExitCode=%d, Status=%s, "+
			"Uptime=%ds, DownTime=%ds, ReadyTime=%ds, "+
			"WantUp=%v, IsPaused=%v, IsFinishing=%v, IsWantingUp=%v, IsReady=%v, IsDownAndReady=%v, "+
			"LastChangedAt=%v, LastReadyAt=%v, LastDeploymentTime=%v",
		trigger,
		s6Info.Pid, s6Info.Pgid, s6Info.ExitCode, s6Info.Status,
		s6Info.Uptime, s6Info.DownTime, s6Info.ReadyTime,
		s6Info.WantUp, s6Info.IsPaused, s6Info.IsFinishing, s6Info.IsWantingUp, s6Info.IsReady, s6Info.IsDownAndReady,
		s6Info.LastChangedAt, s6Info.LastReadyAt, s6Info.LastDeploymentTime,
	)

	// Log exit history if present
	if len(s6Info.ExitHistory) > 0 {
		logger.Debugf(
			"S6 Exit History [trigger=%s]: Last %d exits: %+v",
			trigger, len(s6Info.ExitHistory), s6Info.ExitHistory,
		)
	}

	// If we're in a problematic state, log additional context
	if s6State == "" || s6State == benthos_service.S6StateNotExisting {
		// Log what files are actually present
		if dirExists && isDir {
			entries, err := os.ReadDir(servicePath)
			if err == nil {
				var fileList []string
				for _, entry := range entries {
					fileList = append(fileList, entry.Name())
				}

				logger.Debugf(
					"S6 Directory contents for %s: %v",
					serviceName, fileList,
				)
			}
		}

		// Log Benthos-specific health and metrics
		// Note: These values are now parameters, not read from b.ObservedState
		logger.Debugf(
			"Benthos Status [trigger=%s]: health[live=%v, ready=%v], "+
				"metricsState=%+v, logsCount=%d",
			trigger, healthIsLive, healthIsReady,
			metricsState,
			len(lastLogs),
		)

		// Log last few Benthos logs if any errors
		// Note: lastLogs already contains only the last 3 entries we need
		if len(lastLogs) > 0 {
			logger.Debugf(
				"Last Benthos logs: %+v", lastLogs,
			)
		}
	}

	// Report to Sentry for production visibility (uses built-in 2hr debounce to prevent spam)
	// This ensures we capture diagnostics even when customers run at INFO log level
	diagnosticContext := map[string]interface{}{
		"trigger":          trigger,
		"service_name":     serviceName,
		"service_path":     servicePath,
		"fsm_state":        currentFSMState,
		"s6_state":         s6State,
		"directory_exists": dirExists,
		"is_directory":     isDir,
		"supervise_exists": superviseExists,
		"status_exists":    statusExists,
		"status_size":      statusSize,
		"run_exists":       runExists,
		"run_size":         runSize,
		"down_exists":      downExists,
		"pid_file_exists":  pidFileExists,
		"pid":              pid,
		"process_running":  processRunning,
		"benthos_status":   benthosStatusReason,
		"health_live":      healthIsLive,
		"health_ready":     healthIsReady,
	}

	sentry.ReportIssueWithContext(
		s6DirectoryHealthError(trigger),
		sentry.IssueTypeWarning,
		logger,
		diagnosticContext,
	)
}

// Sentry fingerprints on the message, so this must not interpolate per-service or
// per-state values — they travel as tags instead. Guarded by s6_diagnostic_message_test.go.
func s6DirectoryHealthError(trigger string) error {
	return fmt.Errorf("S6 directory health issue: trigger=%s", trigger)
}

// CreateInstance attempts to add the Benthos to the S6 manager.
func (b *BenthosInstance) CreateInstance(ctx context.Context, filesystemService filesystem.Service) error {
	b.baseFSMInstance.GetLogger().Debugf("Starting Action: Adding Benthos service %s to S6 manager ...", b.baseFSMInstance.GetID())

	err := b.service.AddBenthosToS6Manager(ctx, filesystemService, &b.config, b.baseFSMInstance.GetID())
	if err != nil {
		if errors.Is(err, benthos_service.ErrServiceAlreadyExists) {
			b.baseFSMInstance.GetLogger().Debugf("Benthos service %s already exists in S6 manager", b.baseFSMInstance.GetID())

			return nil // do not throw an error, as each action is expected to be idempotent
		}

		return fmt.Errorf("failed to add Benthos service %s to S6 manager: %w", b.baseFSMInstance.GetID(), err)
	}

	b.baseFSMInstance.GetLogger().Debugf("Benthos service %s added to S6 manager", b.baseFSMInstance.GetID())

	return nil
}

// RemoveInstance is executed while the Benthos FSM sits in the *removing*
// state.  The helper it calls (`RemoveBenthosFromS6Manager`) returns three
// kinds of answers:
//
//   - nil                    – all artefacts are gone  →  fire remove_done
//   - ErrServiceNotExist     – never created / already cleaned up
//     → success, idempotent
//   - ErrRemovalPending      – child S6-FSM is still deleting; *not* an error
//     → stay in removing and try again next tick
//   - everything else        – real failure  → bubble up so the back-off
//     decorator can suspend operations.
func (b *BenthosInstance) RemoveInstance(
	ctx context.Context,
	fs filesystem.Service,
) error {
	b.baseFSMInstance.GetLogger().
		Infof("Removing Benthos service %s from S6 manager …",
			b.baseFSMInstance.GetID())

	err := b.service.RemoveBenthosFromS6Manager(
		ctx, fs, b.baseFSMInstance.GetID())

	switch {
	// ---------------------------------------------------------------
	// happy paths
	// ---------------------------------------------------------------
	case err == nil: // fully removed
		b.baseFSMInstance.GetLogger().
			Infof("Benthos service %s removed from S6 manager",
				b.baseFSMInstance.GetID())

		return nil

	case errors.Is(err, benthos_service.ErrServiceNotExist):
		b.baseFSMInstance.GetLogger().
			Infof("Benthos service %s already removed from S6 manager",
				b.baseFSMInstance.GetID())
		// idempotent: was already gone
		return nil

	// ---------------------------------------------------------------
	// transient path – keep retrying
	// ---------------------------------------------------------------
	case errors.Is(err, standarderrors.ErrRemovalPending):
		b.baseFSMInstance.GetLogger().
			Infof("Benthos service %s removal still in progress",
				b.baseFSMInstance.GetID())
		// not an error from the FSM's perspective – just means "try again"
		return err

	// ---------------------------------------------------------------
	// real error – escalate
	// ---------------------------------------------------------------
	default:
		b.baseFSMInstance.GetLogger().
			Errorf("failed to remove service %s: %s",
				b.baseFSMInstance.GetID(), err)

		return fmt.Errorf("failed to remove service %s: %w",
			b.baseFSMInstance.GetID(), err)
	}
}

// StartInstance attempts to start the benthos by setting the desired state to running for the given instance.
func (b *BenthosInstance) StartInstance(ctx context.Context, filesystemService filesystem.Service) error {
	b.baseFSMInstance.GetLogger().Debugf("Starting Action: Starting Benthos service %s ...", b.baseFSMInstance.GetID())

	// TODO: Add pre-start validation

	// Set the desired state to running for the given instance
	err := b.service.StartBenthos(ctx, filesystemService, b.baseFSMInstance.GetID())
	if err != nil {
		// if the service is not there yet but we attempt to start it, we need to throw an error
		return fmt.Errorf("failed to start Benthos service %s: %w", b.baseFSMInstance.GetID(), err)
	}

	b.baseFSMInstance.GetLogger().Debugf("Benthos service %s start command executed", b.baseFSMInstance.GetID())

	return nil
}

// StopInstance attempts to stop the Benthos by setting the desired state to stopped for the given instance.
func (b *BenthosInstance) StopInstance(ctx context.Context, filesystemService filesystem.Service) error {
	b.baseFSMInstance.GetLogger().Debugf("Starting Action: Stopping Benthos service %s ...", b.baseFSMInstance.GetID())

	// Set the desired state to stopped for the given instance
	err := b.service.StopBenthos(ctx, filesystemService, b.baseFSMInstance.GetID())
	if err != nil {
		// if the service is not there yet but we attempt to stop it, we need to throw an error
		return fmt.Errorf("failed to stop Benthos service %s: %w", b.baseFSMInstance.GetID(), err)
	}

	b.baseFSMInstance.GetLogger().Debugf("Benthos service %s stop command executed", b.baseFSMInstance.GetID())

	return nil
}

// CheckForCreation checks if the Benthos service should be created.
func (b *BenthosInstance) CheckForCreation(ctx context.Context, filesystemService filesystem.Service) bool {
	return true
}

// getServiceStatus gets the status of the Benthos service
// its main purpose is to handle the edge cases where the service is not yet created or not yet running.
func (b *BenthosInstance) getServiceStatus(ctx context.Context, services serviceregistry.Provider, tick uint64, loopStartTime time.Time) (benthos_service.ServiceInfo, error) {
	info, err := b.service.Status(ctx, services, b.baseFSMInstance.GetID(), b.config.MetricsPort, tick, loopStartTime)
	if err != nil {
		// If there's an error getting the service status, we need to distinguish between cases
		switch {
		case errors.Is(err, benthos_service.ErrServiceNotExist):
			// If the service is being created, we don't want to count this as an error
			// The instance is likely in Creating or ToBeCreated state, so service doesn't exist yet
			// This will be handled in the reconcileStateTransition where the service gets created
			if b.baseFSMInstance.GetCurrentFSMState() == internalfsm.LifecycleStateCreating ||
				b.baseFSMInstance.GetCurrentFSMState() == internalfsm.LifecycleStateToBeCreated {
				return benthos_service.ServiceInfo{}, benthos_service.ErrServiceNotExist
			}

			// Log the warning but don't treat it as a fatal error
			b.baseFSMInstance.GetLogger().Debugf("Service not found, will be created during reconciliation")

			return benthos_service.ServiceInfo{}, nil
		case errors.Is(err, benthos_service.ErrLastObservedStateNil):
			// If the last observed state is nil, we can ignore this error
			infoWithFailedHealthChecks := info
			infoWithFailedHealthChecks.BenthosStatus.HealthCheck.IsLive = false
			infoWithFailedHealthChecks.BenthosStatus.HealthCheck.IsReady = false

			return infoWithFailedHealthChecks, nil
		case errors.Is(err, benthos_service.ErrBenthosMonitorNotRunning):
			// If the metrics service is not running, we are unable to get the logs/metrics, therefore we must return an empty status
			if !IsRunningState(b.baseFSMInstance.GetCurrentFSMState()) {
				return info, nil
			}
		}

		// For other errors, log them and return
		b.baseFSMInstance.GetLogger().Errorf("error updating observed state for %s: %s", b.baseFSMInstance.GetID(), err)

		return benthos_service.ServiceInfo{}, err
	}

	return info, nil
}

// UpdateObservedStateOfInstance updates the observed state of the service.
func (b *BenthosInstance) UpdateObservedStateOfInstance(ctx context.Context, services serviceregistry.Provider, snapshot fsm.SystemSnapshot) error {
	if ctx.Err() != nil {
		if b.baseFSMInstance.IsDeadlineExceededAndHandle(ctx.Err(), snapshot.Tick, "UpdateObservedStateOfInstance") {
			return nil
		}

		return ctx.Err()
	}

	// Use the context passed from reconcileExternalChanges, which already has proper timeout allocation
	// This context was created with CreateUpdateObservedStateContextWithMinimum to ensure
	// it has either 80% of manager time OR the minimum required time, whichever is larger

	start := time.Now()

	info, err := b.getServiceStatus(ctx, services, snapshot.Tick, snapshot.SnapshotTime)
	if err != nil {
		return err
	}

	metrics.ObserveReconcileTime(logger.ComponentBenthosInstance, b.baseFSMInstance.GetID()+".getServiceStatus", time.Since(start))
	// Store the raw service info
	b.ObservedState.ServiceInfo = info

	currentState := b.baseFSMInstance.GetCurrentFSMState()
	desiredState := b.baseFSMInstance.GetDesiredFSMState()
	// If both desired and current state are stopped, we can return immediately
	// There wont be any logs, metrics, etc. to check
	if desiredState == OperationalStateStopped && currentState == OperationalStateStopped {
		return nil
	}

	// Fetch the actual Benthos config from the service
	start = time.Now()
	observedConfig, err := b.service.GetConfig(ctx, services.GetFileSystem(), b.baseFSMInstance.GetID())
	metrics.ObserveReconcileTime(logger.ComponentBenthosInstance, b.baseFSMInstance.GetID()+".getConfig", time.Since(start))

	if err == nil {
		// Only update if we successfully got the config
		b.ObservedState.ObservedBenthosServiceConfig = observedConfig
	} else {
		if strings.Contains(err.Error(), benthos_service.ErrServiceNotExist.Error()) {
			// Log the error but don't fail - this might happen during creation when the config file doesn't exist yet
			b.baseFSMInstance.GetLogger().Debugf("Service not found, will be created during reconciliation: %v", err)

			return nil
		} else {
			return fmt.Errorf("failed to get observed Benthos config: %w", err)
		}
	}

	// Detect a config change - but let the S6 manager handle the actual reconciliation
	// Use new ConfigsEqual function that handles Benthos defaults properly
	if !benthosserviceconfig.ConfigsEqual(b.config, b.ObservedState.ObservedBenthosServiceConfig) {
		// Check if the service exists before attempting to update
		if b.service.ServiceExists(ctx, services.GetFileSystem(), b.baseFSMInstance.GetID()) {
			b.baseFSMInstance.GetLogger().Debugf("Observed Benthos config is different from desired config, updating S6 configuration")

			// Use the new ConfigDiff function for better debug output
			diffStr := benthosserviceconfig.ConfigDiff(b.config, b.ObservedState.ObservedBenthosServiceConfig)
			b.baseFSMInstance.GetLogger().Debugf("Configuration differences: %s", diffStr)

			// Update the config in the S6 manager
			err := b.service.UpdateBenthosInS6Manager(ctx, services.GetFileSystem(), &b.config, b.baseFSMInstance.GetID())
			if err != nil {
				return fmt.Errorf("failed to update Benthos service configuration: %w", err)
			}
		} else {
			b.baseFSMInstance.GetLogger().Debugf("Config differences detected but service does not exist yet, skipping update")
		}
	}

	return nil
}

// IsBenthosS6Running reports true when the FSM state is
// s6fsm.OperationalStateRunning.
//
// It returns:
//
//	ok     – true when running, false otherwise.
//	reason – empty when ok is true; otherwise a short operator-friendly
//	         explanation.
func (b *BenthosInstance) IsBenthosS6Running() (bool, string) {
	if b.ObservedState.ServiceInfo.S6FSMState == s6fsm.OperationalStateRunning {
		return true, ""
	}

	currentState := b.ObservedState.ServiceInfo.S6FSMState
	if currentState == "" {
		// Log diagnostic info when we encounter empty S6 state
		b.logS6DirectoryState("IsBenthosS6Running_empty_state")

		currentState = benthos_service.S6StateNotExisting
	}

	return false, "s6 is not running, current state: " + currentState
}

// IsBenthosS6Stopped reports true when the FSM state is
// s6fsm.OperationalStateStopped.
//
// It returns:
//
//	ok     – true when stopped, false otherwise.
//	reason – empty when ok is true; otherwise a short operator-friendly
//	         explanation.
func (b *BenthosInstance) IsBenthosS6Stopped() (bool, string) {
	// Check for both explicit stopped state and empty string.
	// Empty string occurs when a service crashes (e.g., due to invalid config) and gets
	// completely removed from S6, leaving no state. This is effectively "stopped" from
	// the FSM perspective and allows proper recovery from corrupted states (see ENG-3243).
	fsmState := b.ObservedState.ServiceInfo.S6FSMState
	switch fsmState {
	case "":
		// Log diagnostic info when we encounter empty S6 state
		b.logS6DirectoryState("IsBenthosS6Stopped_empty_state")
		// Empty state means S6 FSM doesn't exist in manager - treat as stopped (ENG-3522)
		return true, "service not existing (effectively stopped)"
	case s6fsm.OperationalStateStopped:
		return true, ""
	}

	return false, "s6 is not stopped, current state: " + fsmState
}

// IsBenthosConfigLoaded reports true once Benthos uptime is at least
// constants.BenthosTimeUntilConfigLoadedInSeconds, indicating the
// configuration was parsed without panic.
//
// It returns:
//
//	ok     – true when config is considered loaded, false otherwise.
//	reason – empty when ok is true; otherwise the current uptime versus the
//	         threshold.
func (b *BenthosInstance) IsBenthosConfigLoaded() (bool, string) {
	currentUptime := b.ObservedState.ServiceInfo.S6ObservedState.ServiceInfo.Uptime
	if currentUptime >= constants.BenthosTimeUntilConfigLoadedInSeconds {
		return true, ""
	}

	return false, fmt.Sprintf("uptime %d s (< %d s threshold)", currentUptime, constants.BenthosTimeUntilConfigLoadedInSeconds)
}

// IsBenthosHealthchecksPassed debounces Benthos liveness/readiness.
//
// Historical context:
//
//  1. **Original behaviour** – We returned *true* as soon as Benthos reported
//     `IsLive && IsReady`.  A one-tick spike of readiness was enough to push
//     the FSM from *starting_waiting_for_healthchecks* to *idle/active*, even
//     if the connection was not really up and would be marked as failed a ms later.
//
//  2. **Counter experiment** – We tried redefining “connected” with
//     connection_up > connection_failed + connection_lost
//     for input and output.  Turned out Benthos sets `IsReady` by checking
//     *those same counters*, so the experiment yielded identical results and
//     added no value.
//
//  3. **Time-based debounce (rejected)** – Holding a `time.Time` inside the
//     function and comparing with `time.Now()` fixed flapping but forced every
//     caller to take its own wall-clock sample – awkward in unit tests.
//
//  4. **Current tick-based debounce** – The function is now handed the current
//     *tick* (`currentTick uint64`).  We remember the first tick at which
//     Benthos became healthy and only report `ok=true` once
//
//     currentTick - healthChecksPassingSinceTick >= BenthosHealthCheckStableDurationInTicks
//
//     If health ever drops back to false, `healthChecksPassingSinceTick` is
//     reset and the timer restarts.
//
//     *Pros:*
//     • deterministic in tests (we control ticks)
//     • zero extra `time.Now()` calls during reconcile
//     • behaviour is still “≈ 5 s of stability” in production
//
// Return values:
//
//	ok     – true after the stable-duration requirement is met
//	reason – empty on success; otherwise why we’re still waiting or which probe
//	         failed (“healthchecks passing but not stable yet …”, or
//	         “healthchecks did not pass: live=false, ready=true”, etc.)
func (b *BenthosInstance) IsBenthosHealthchecksPassed(currentTick uint64) (bool, string) {
	// Check if all health checks are currently passing
	allChecksPassing := b.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsLive &&
		b.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsReady

	// If health checks are passing, update or initialize the timestamp
	if allChecksPassing {
		if b.healthChecksPassingSinceTick == 0 {
			b.healthChecksPassingSinceTick = currentTick
		}
	} else {
		// Reset the timestamp if any check fails
		b.healthChecksPassingSinceTick = 0

		return false, fmt.Sprintf("healthchecks did not pass: live=%t, ready=%t",
			b.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsLive,
			b.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsReady)
	}

	// If we have a timestamp and enough time has passed, return success
	if b.healthChecksPassingSinceTick != 0 {
		elapsed := currentTick - b.healthChecksPassingSinceTick
		if elapsed >= constants.BenthosHealthCheckStableDurationInTicks {
			return true, ""
		}

		percentage := (100 * elapsed) / constants.BenthosHealthCheckStableDurationInTicks

		return false, fmt.Sprintf("healthchecks passing but not stable yet (%d %%)",
			percentage)
	}

	return false, fmt.Sprintf("healthchecks not passing: live=%t, ready=%t",
		b.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsLive,
		b.ObservedState.ServiceInfo.BenthosStatus.HealthCheck.IsReady)
}

// AnyRestartsSinceCreation determines if the Benthos service has restarted since its creation.
func (b *BenthosInstance) AnyRestartsSinceCreation() bool {
	// We can analyse the S6 ExitHistory to determine if the service has restarted in the last seconds
	// We need to check if any of the exit codes are 0 (which means a restart)
	// and if the time of the restart is within the last seconds
	if len(b.ObservedState.ServiceInfo.S6ObservedState.ServiceInfo.ExitHistory) == 0 {
		return false
	}

	return true
}

// IsBenthosRunningForSomeTimeWithoutErrors reports true when Benthos has been
// up for at least constants.BenthosTimeUntilRunningInSeconds, recent logs show
// no issues, and metrics are error‑free.
//
// It returns:
//
//	ok     – true when all conditions pass, false otherwise.
//	reason – empty when ok is true; otherwise the first detected failure.
func (b *BenthosInstance) IsBenthosRunningForSomeTimeWithoutErrors(currentTime time.Time, logWindow time.Duration) (bool, string) {
	currentUptime := b.ObservedState.ServiceInfo.S6ObservedState.ServiceInfo.Uptime
	if currentUptime < constants.BenthosTimeUntilRunningInSeconds {
		return false, fmt.Sprintf("uptime %d s (< %d s threshold)", currentUptime, constants.BenthosTimeUntilRunningInSeconds)
	}

	// Check if there are any issues in the Benthos logs
	logsFine, reason := b.IsBenthosLogsFine(currentTime, logWindow)
	if !logsFine {
		return false, reason
	}

	// Check if there are any errors in the Benthos metrics
	metricsFine, reason := b.IsBenthosMetricsErrorFree(currentTime)
	if !metricsFine {
		return false, reason
	}

	return true, ""
}

// processLifetime returns how long the current Benthos process has been
// running at currentTime. It returns 0 if the process is down or S6 started
// it after currentTime.
//
// The whole-second Uptime drops fractions of a second, so a log window built
// from it misses errors logged right after startup.
func (b *BenthosInstance) processLifetime(currentTime time.Time) time.Duration {
	s6Info := b.ObservedState.ServiceInfo.S6ObservedState.ServiceInfo
	if s6Info.Status != s6service.ServiceUp {
		return 0
	}

	processStartedAt := s6Info.LastChangedAt
	// currentTime is taken when the tick starts and S6 status is read later
	// in the tick, so a process started in between has a later start time.
	if processStartedAt.After(currentTime) {
		return 0
	}

	lifetime := currentTime.Sub(processStartedAt)

	return lifetime
}

// IsBenthosLogsFine reports true when no suspicious entries are found in the
// recent log window. It also queues the plugin errors in log lines it has not
// scanned before for Sentry (see reportPluginErrorsAsync).
//
// It returns:
//
//	ok     – true when logs look clean, false otherwise.
//	reason – empty when ok is true; otherwise the first offending log line.
func (b *BenthosInstance) IsBenthosLogsFine(currentTime time.Time, logWindow time.Duration) (bool, string) {
	// Check errors from the last logWindow, but only from the current process
	// run, so errors logged before a restart do not count.
	scanWindow := min(logWindow, b.processLifetime(currentTime))

	logs := b.ObservedState.ServiceInfo.BenthosStatus.BenthosLogs

	// Plugin errors include tagged warnings, which do not degrade the instance.
	b.pluginErrorsScannedUntil = reportPluginErrorsAsync(
		dataflowcomponentserviceconfig.BenthosPluginName(b.config.Input),
		dataflowcomponentserviceconfig.BenthosPluginName(b.config.Output),
		b.baseFSMInstance.GetID(),
		logs,
		b.pluginErrorsScannedUntil,
		currentTime,
		scanWindow,
		b.baseFSMInstance.GetLogger(),
	)

	logsFine, logEntry, lastAt := b.service.IsLogsFine(logs, currentTime, scanWindow)
	if !logsFine {
		// The flow recovers once the last offending line is older than
		// logWindow, because the process lifetime only grows. The message
		// names the first one, because that one started it.
		timeUntilClear := lastAt.Add(logWindow).Sub(currentTime)
		if timeUntilClear > 0 {
			return false, fmt.Sprintf("found error (clears in %v): %s",
				timeUntilClear.Round(time.Second),
				logEntry.Content)
		}
		// This shouldn't happen as IsLogsFine filters by time window, but keep as fallback
		return false, "found error: " + logEntry.Content
	}

	return true, ""
}

// IsBenthosMetricsErrorFree wraps service.IsMetricsErrorFree, judged at
// currentTime.
//
// It returns:
//
//	ok     – true when metrics contain no errors, false otherwise.
//	reason – empty when ok is true; otherwise a service‑provided explanation.
func (b *BenthosInstance) IsBenthosMetricsErrorFree(currentTime time.Time) (bool, string) {
	return b.service.IsMetricsErrorFree(b.ObservedState.ServiceInfo.BenthosStatus.BenthosMetrics, currentTime)
}

// IsBenthosDegraded reports true when a previously healthy instance has
// degraded (i.e. any of the startup predicates now fail).
//
// It returns:
//
//	degraded – true when degraded, false when still healthy.
//	reason   – empty when degraded is false; otherwise the first failure cause.
func (b *BenthosInstance) IsBenthosDegraded(currentTime time.Time, logWindow time.Duration, currentTick uint64) (bool, string) {
	running, reason := b.IsBenthosS6Running()
	if !running {
		return true, reason
	}

	// Use the same validation as the starting path
	// (IsBenthosRunningForSomeTimeWithoutErrors) instead of the weaker
	// IsBenthosConfigLoaded + IsBenthosLogsFine combination.  This ensures
	// that after a process restart (e.g. config change while degraded) the
	// full 10-second uptime + clean-logs + clean-metrics check must pass
	// before recovery, matching the starting_waiting_for_service_to_remain_running
	// gate.  Without this the degraded → idle transition fires at ~5 s,
	// skipping error detection for the new config.
	stableRun, reason := b.IsBenthosRunningForSomeTimeWithoutErrors(currentTime, logWindow)
	if !stableRun {
		return true, reason
	}

	healthy, reason := b.IsBenthosHealthchecksPassed(currentTick)
	if !healthy {
		return true, reason
	}

	return false, ""
}

// IsBenthosWithProcessingActivity reports true when metrics (or other signals)
// show that the instance is actively processing data.
//
// It returns:
//
//	ok     – true when processing activity is detected, false otherwise.
//	reason – empty when ok is true; otherwise a service‑provided explanation.
func (b *BenthosInstance) IsBenthosWithProcessingActivity() (bool, string) {
	hasActivity, reason := b.service.HasProcessingActivity(b.ObservedState.ServiceInfo.BenthosStatus)
	if !hasActivity {
		return false, reason
	}

	return true, ""
}
