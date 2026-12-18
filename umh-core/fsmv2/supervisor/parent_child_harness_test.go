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

package supervisor_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/cse/storage"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/factory"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

type treeSupervisor = supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState]

const (
	treeParentType = "treeparent"
	treeChildType  = "treechild"
	treeStaleType  = "treestale"
	treeMidType    = "treemid"
	treeRootID     = "root-worker"
	treeChildName  = "child1"
)

type treeKind int

const (
	treeKindParent treeKind = iota
	treeKindChild
	// treeKindStale reports observations one hour old until staleRecovered is set.
	treeKindStale
	// treeKindMid is a parent that renders midSpecs and stops in midStopTicks.
	treeKindMid
)

type treeStop struct {
	instance int
	deleted  bool
}

// treeConfig drives every worker of the harness and records what they see.
type treeConfig struct {
	mu        sync.Mutex
	specs     []config.ChildSpec
	stops     map[string][]treeStop
	instances map[string]int

	childCleanupTicks      int
	parentStopTicks        int
	parentWaitsForChildren bool
	parentChildCount       func() int
	parentStopKeepsSpecs   bool
	parentStoppedTicks     int
	midSpecs               []config.ChildSpec
	midStopTicks           int
	cleanedUp              map[string]int

	restartParent     atomic.Bool
	restartChild      atomic.Bool
	parentSawDisabled atomic.Bool
	childSawDisabled  atomic.Bool
	staleRecovered    atomic.Bool
	parentStale       atomic.Bool
}

func newTreeConfig() *treeConfig {
	return &treeConfig{
		stops:             map[string][]treeStop{},
		cleanedUp:         map[string]int{},
		instances:         map[string]int{},
		childCleanupTicks: 1,
		parentStopTicks:   1,
	}
}

func (c *treeConfig) setSpecs(specs []config.ChildSpec) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.specs = specs
}

func (c *treeConfig) currentSpecs() []config.ChildSpec {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]config.ChildSpec{}, c.specs...)
}

func (c *treeConfig) nextInstance(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.instances[name]++

	return c.instances[name]
}

func (c *treeConfig) instanceCount(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.instances[name]
}

func (c *treeConfig) recordStop(name string, stop treeStop) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.stops[name] = append(c.stops[name], stop)
}

func (c *treeConfig) stopsOf(name string) []treeStop {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]treeStop{}, c.stops[name]...)
}

func (c *treeConfig) stopsOfInstance(name string, instance int) []treeStop {
	var stops []treeStop

	for _, stop := range c.stopsOf(name) {
		if stop.instance == instance {
			stops = append(stops, stop)
		}
	}

	return stops
}

func (c *treeConfig) recordCleanedUp(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cleanedUp[name]++
}

func (c *treeConfig) cleanedUpCount(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.cleanedUp[name]
}

func (c *treeConfig) deletionsOf(name string) []treeStop {
	var deletions []treeStop

	for _, stop := range c.stopsOf(name) {
		if stop.deleted {
			deletions = append(deletions, stop)
		}
	}

	return deletions
}

func (c *treeConfig) instancesWithoutStop(name string) []int {
	stopped := map[int]bool{}
	for _, stop := range c.stopsOf(name) {
		stopped[stop.instance] = true
	}

	var missing []int

	for instance := 1; instance <= c.instanceCount(name); instance++ {
		if !stopped[instance] {
			missing = append(missing, instance)
		}
	}

	return missing
}

type treeWorker struct {
	cfg      *treeConfig
	name     string
	instance int
	kind     treeKind
}

func (w *treeWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	collectedAt := time.Now()

	staleParent := w.kind == treeKindParent && w.cfg.parentStale.Load()
	if staleParent || (w.kind == treeKindStale && !w.cfg.staleRecovered.Load()) {
		collectedAt = collectedAt.Add(-time.Hour)
	}

	return &supervisor.TestObservedState{ID: w.name, CollectedAt: collectedAt}, nil
}

func (w *treeWorker) DeriveDesiredState(spec any) (fsmv2.DesiredState, error) {
	if userSpec, ok := spec.(config.UserSpec); ok && strings.Contains(userSpec.Config, "{{") {
		return nil, &config.ConfigError{Field: "config", Err: errors.New(userSpec.Config)}
	}

	return &config.DesiredState{State: "running"}, nil
}

func (w *treeWorker) GetInitialState() fsmv2.State[any, any] {
	return &treeState{worker: w}
}

type treeState struct {
	worker       *treeWorker
	stopTicks    int
	stoppedTicks int
}

func (s *treeState) String() string { return "tree" }

func (s *treeState) LifecyclePhase() config.LifecyclePhase { return config.PhaseRunningHealthy }

func treeIsDeleted(desired fsmv2.DesiredState) bool {
	marked, ok := desired.(fsmv2.Deletable)

	return ok && marked.IsDeleted()
}

func (s *treeState) Next(snapshotAny any) fsmv2.NextResult[any, any] {
	snap := snapshotAny.(fsmv2.Snapshot)

	if s.worker.kind == treeKindParent || s.worker.kind == treeKindMid {
		return s.nextParent(snap)
	}

	return s.nextChild(snap)
}

func (s *treeState) nextChild(snap fsmv2.Snapshot) fsmv2.NextResult[any, any] {
	cfg := s.worker.cfg

	if snap.Desired.IsShutdownRequested() {
		cfg.recordStop(s.worker.name, treeStop{instance: s.worker.instance, deleted: treeIsDeleted(snap.Desired)})
		s.stopTicks++

		if s.stopTicks < cfg.childCleanupTicks {
			return fsmv2.NextResult[any, any]{State: s, Reason: "cleaning up"}
		}

		cfg.recordCleanedUp(s.worker.name)

		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "cleaned up"}
	}

	if snap.Desired.IsDisabled() {
		cfg.childSawDisabled.Store(true)
	}

	if cfg.restartChild.CompareAndSwap(true, false) {
		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRestart, State: s, Reason: "restart"}
	}

	return fsmv2.NextResult[any, any]{State: s, Reason: "running"}
}

// nextParent renders no children in its stop and its disabled state, unless parentStopKeepsSpecs is set for the stop.
// With parentStoppedTicks set, each new parent worker first lists its children disabled, as exampleparent's Stopped state does.
func (s *treeState) nextParent(snap fsmv2.Snapshot) fsmv2.NextResult[any, any] {
	cfg := s.worker.cfg

	specs := cfg.currentSpecs()
	stopTicks := cfg.parentStopTicks

	if s.worker.kind == treeKindMid {
		specs = cfg.midSpecs
		stopTicks = cfg.midStopTicks
	}

	stopChildren := []config.ChildSpec{}
	if cfg.parentStopKeepsSpecs {
		stopChildren = specs
	}

	if snap.Desired.IsShutdownRequested() {
		cfg.recordStop(s.worker.name, treeStop{instance: s.worker.instance, deleted: treeIsDeleted(snap.Desired)})
		s.stopTicks++

		if s.stopTicks < stopTicks {
			return fsmv2.NextResult[any, any]{State: s, Reason: "stopping", Children: stopChildren}
		}

		if cfg.parentWaitsForChildren && cfg.parentChildCount() > 0 {
			return fsmv2.NextResult[any, any]{State: s, Reason: "waiting for children", Children: stopChildren}
		}

		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRemoval, State: s, Reason: "stopped", Children: stopChildren}
	}

	if snap.Desired.IsDisabled() {
		cfg.parentSawDisabled.Store(true)

		return fsmv2.NextResult[any, any]{State: s, Reason: "disabled", Children: []config.ChildSpec{}}
	}

	if s.stoppedTicks < cfg.parentStoppedTicks {
		s.stoppedTicks++

		return fsmv2.NextResult[any, any]{State: s, Reason: "stopped", Children: treeDisabled(specs)}
	}

	if cfg.restartParent.CompareAndSwap(true, false) {
		return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNeedsRestart, State: s, Reason: "restart", Children: specs}
	}

	return fsmv2.NextResult[any, any]{State: s, Reason: "running", Children: specs}
}

func treeDisabled(specs []config.ChildSpec) []config.ChildSpec {
	disabled := make([]config.ChildSpec, 0, len(specs))
	for _, spec := range specs {
		spec.Enabled = false
		disabled = append(disabled, spec)
	}

	return disabled
}

func registerTreeWorkerType(cfg *treeConfig, workerType string, kind treeKind) {
	Expect(factory.RegisterFactoryByType(workerType,
		func(identity deps.Identity, _ deps.FSMLogger, _ deps.StateReader, _ map[string]any) fsmv2.Worker {
			return &treeWorker{cfg: cfg, name: identity.Name, instance: cfg.nextInstance(identity.Name), kind: kind}
		})).To(Succeed())

	Expect(factory.RegisterSupervisorFactoryByType(workerType, func(supervisorConfig any) any {
		return supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisorConfig.(supervisor.Config))
	})).To(Succeed())
}

func newTreeRoot(workerType string, name string, rootConfig supervisor.Config) *treeSupervisor {
	root := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](rootConfig)

	worker, err := factory.NewWorkerByType(workerType, deps.Identity{Name: name}, deps.NewNopFSMLogger(), nil, nil)
	Expect(err).NotTo(HaveOccurred())

	identity := deps.Identity{
		ID:            treeRootID,
		Name:          name,
		WorkerType:    workerType,
		HierarchyPath: treeRootID + "(" + workerType + ")",
	}
	Expect(root.AddWorker(identity, worker)).To(Succeed())

	return root
}

func treeChildSpec() config.ChildSpec {
	return config.ChildSpec{
		Name:       treeChildName,
		WorkerType: treeChildType,
		Enabled:    true,
		UserSpec:   config.UserSpec{Config: "v1"},
	}
}

func treeChildOf(parent *treeSupervisor, name string) *treeSupervisor {
	child, exists := parent.GetChildren()[name]
	if !exists {
		return nil
	}

	return child.(*treeSupervisor)
}

func treeTick(ctx context.Context, s *treeSupervisor, times int) {
	for range times {
		_ = s.TestTick(ctx)
	}
}

func treeTickedParentConfig(store storage.TriangularStoreInterface) supervisor.Config {
	return supervisor.Config{
		WorkerType:              treeParentType,
		Logger:                  deps.NewNopFSMLogger(),
		Store:                   store,
		GracefulShutdownTimeout: 100 * time.Millisecond,
	}
}

func treeRunningParentConfig() supervisor.Config {
	return supervisor.Config{
		WorkerType:              treeParentType,
		Logger:                  deps.NewNopFSMLogger(),
		Store:                   createStoreForWorkerTypes(treeParentType, treeChildType),
		TickInterval:            10 * time.Millisecond,
		GracefulShutdownTimeout: 200 * time.Millisecond,
	}
}
