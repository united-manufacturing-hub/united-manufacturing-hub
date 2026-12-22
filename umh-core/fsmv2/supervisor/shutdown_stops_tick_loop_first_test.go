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
	"fmt"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/cse/storage"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/deps"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/factory"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/persistence/memory"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/supervisor"
)

const (
	tickLoopFirstRootType  = "tickloopfirst_root"
	tickLoopFirstChildType = "tickloopfirst_child"

	tickLoopFirstRounds       = 20
	tickLoopFirstChildCount   = 8
	tickLoopFirstTickInterval = 100 * time.Microsecond
)

type tickLoopFirstAction struct {
	name string
}

func (a tickLoopFirstAction) Name() string { return a.name }

func (tickLoopFirstAction) Execute(context.Context, any) error { return nil }

var tickLoopFirstActionCounter atomic.Int64

type tickLoopFirstActingState struct{}

func (tickLoopFirstActingState) String() string { return "running" }

func (tickLoopFirstActingState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s tickLoopFirstActingState) Next(any) fsmv2.NextResult[any, any] {
	action := tickLoopFirstAction{name: fmt.Sprintf("tick-loop-first-action-%d", tickLoopFirstActionCounter.Add(1))}

	return fsmv2.NextResult[any, any]{State: s, Action: action, Reason: "acting"}
}

type tickLoopFirstChildWorker struct {
	id string
}

func (w *tickLoopFirstChildWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return &supervisor.TestObservedState{ID: w.id, CollectedAt: time.Now(), Desired: &supervisor.TestDesiredState{}}, nil
}

func (w *tickLoopFirstChildWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *tickLoopFirstChildWorker) GetInitialState() fsmv2.State[any, any] {
	return tickLoopFirstActingState{}
}

type tickLoopFirstRootWorker struct {
	id            string
	childrenSpecs []config.ChildSpec
}

func (w *tickLoopFirstRootWorker) CollectObservedState(context.Context, fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return &supervisor.TestObservedState{ID: w.id, CollectedAt: time.Now(), Desired: &supervisor.TestDesiredState{}}, nil
}

func (w *tickLoopFirstRootWorker) DeriveDesiredState(any) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running", ChildrenSpecs: w.childrenSpecs}, nil
}

func (w *tickLoopFirstRootWorker) GetInitialState() fsmv2.State[any, any] {
	return shutdownHonoringState{}
}

func startTickLoopFirstTree(recorder *recordingSentryLogger) *supervisor.Supervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState] {
	ctx := context.Background()

	basicStore := memory.NewInMemoryStore()

	for _, workerType := range []string{tickLoopFirstRootType, tickLoopFirstChildType} {
		for _, suffix := range []string{"_identity", "_desired", "_observed"} {
			Expect(basicStore.CreateCollection(ctx, workerType+suffix, nil)).To(Succeed())
		}
	}

	triangularStore := storage.NewTriangularStore(basicStore, deps.NewNopFSMLogger())

	root := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
		WorkerType:   tickLoopFirstRootType,
		Store:        triangularStore,
		Logger:       recorder,
		TickInterval: tickLoopFirstTickInterval,
	})

	childSpecs := make([]config.ChildSpec, 0, tickLoopFirstChildCount)
	for index := range tickLoopFirstChildCount {
		childSpecs = append(childSpecs, config.ChildSpec{
			Name: fmt.Sprintf("child-%d", index), WorkerType: tickLoopFirstChildType, UserSpec: config.UserSpec{}, Enabled: true,
		})
	}

	rootIdentity := deps.Identity{
		ID:            "tick-loop-first-root-worker",
		Name:          "Tick Loop First Root Worker",
		WorkerType:    tickLoopFirstRootType,
		HierarchyPath: "tick-loop-first-root-worker(" + tickLoopFirstRootType + ")",
	}
	Expect(root.AddWorker(rootIdentity, &tickLoopFirstRootWorker{id: rootIdentity.ID, childrenSpecs: childSpecs})).To(Succeed())

	_, saveErr := triangularStore.SaveDesired(ctx, tickLoopFirstRootType, rootIdentity.ID, persistence.Document{
		supervisor.FieldID:  rootIdentity.ID,
		"ShutdownRequested": false,
		"state":             "running",
	})
	Expect(saveErr).ToNot(HaveOccurred())

	_ = root.Start(ctx)

	Eventually(func() bool {
		children := root.GetChildren()
		if len(children) != tickLoopFirstChildCount {
			return false
		}

		for _, child := range children {
			if len(child.ListWorkers()) != 1 {
				return false
			}
		}

		return true
	}, 5*time.Second, time.Millisecond).Should(BeTrue(), "the root never spawned every child with its worker")

	return root
}

var _ = Describe("Shutdown of a parent whose children act on every tick", func() {
	BeforeEach(func() {
		fsmv2.RegisterObservationInterval(tickLoopFirstChildType, time.Millisecond)

		_ = factory.RegisterFactoryByType(tickLoopFirstChildType, func(identity deps.Identity, _ deps.FSMLogger, _ deps.StateReader, _ map[string]any) fsmv2.Worker {
			return &tickLoopFirstChildWorker{id: identity.ID}
		})
		_ = factory.RegisterSupervisorFactoryByType(tickLoopFirstChildType, func(cfg interface{}) interface{} {
			return supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](cfg.(supervisor.Config))
		})
	})

	AfterEach(func() {
		factory.ResetRegistry()
	})

	It("ticks no child after the child's executor stopped", func() {
		recorder := newRecordingSentryLogger()

		for range tickLoopFirstRounds {
			root := startTickLoopFirstTree(recorder)

			root.Shutdown()
		}

		Expect(recorder.sentryErrorEvents()).NotTo(ContainElement("action_enqueue_failed"))
		Expect(recorder.sentryErrorEvents()).NotTo(ContainElement("child_tick_failed"))
	})
})
