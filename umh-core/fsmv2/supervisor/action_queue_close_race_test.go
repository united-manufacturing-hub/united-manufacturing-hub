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
	"bytes"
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
	queueCloseRaceRootType  = "queuecloserace_root"
	queueCloseRaceChildType = "queuecloserace_child"

	queueCloseRaceChildCount   = 5
	queueCloseRaceTickInterval = 100 * time.Microsecond
	queueCloseRaceDrainBudget  = 50 * time.Millisecond
	queueCloseRaceNextDelay    = 500 * time.Microsecond
	queueCloseRaceCollectDelay = 3 * time.Millisecond
	queueCloseRaceActionDelay  = 5 * time.Millisecond
)

type queueCloseRaceSlowAction struct {
	name string
}

func (a queueCloseRaceSlowAction) Name() string { return a.name }

func (queueCloseRaceSlowAction) Execute(_ context.Context, _ any) error {
	time.Sleep(queueCloseRaceActionDelay)

	return nil
}

var queueCloseRaceActionCounter atomic.Int64

func nextQueueCloseRaceAction() queueCloseRaceSlowAction {
	return queueCloseRaceSlowAction{name: fmt.Sprintf("queue-close-race-action-%d", queueCloseRaceActionCounter.Add(1))}
}

type queueCloseRaceChildWorker struct {
	id string
}

func (w *queueCloseRaceChildWorker) CollectObservedState(_ context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	time.Sleep(queueCloseRaceCollectDelay)

	return &supervisor.TestObservedState{ID: w.id, CollectedAt: time.Now(), Desired: &supervisor.TestDesiredState{}}, nil
}

func (w *queueCloseRaceChildWorker) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running"}, nil
}

func (w *queueCloseRaceChildWorker) GetInitialState() fsmv2.State[any, any] {
	return actsOnEveryTickState{}
}

type actsOnEveryTickState struct{}

func (actsOnEveryTickState) String() string { return "running" }

func (actsOnEveryTickState) LifecyclePhase() config.LifecyclePhase {
	return config.PhaseRunningHealthy
}

func (s actsOnEveryTickState) Next(_ any) fsmv2.NextResult[any, any] {
	time.Sleep(queueCloseRaceNextDelay)

	return fsmv2.NextResult[any, any]{Signal: fsmv2.SignalNone, State: s, Action: nextQueueCloseRaceAction(), Reason: "acting"}
}

type queueCloseRaceRootWorker struct {
	id            string
	childrenSpecs []config.ChildSpec
}

func (w *queueCloseRaceRootWorker) CollectObservedState(_ context.Context, _ fsmv2.DesiredState) (fsmv2.ObservedState, error) {
	return &supervisor.TestObservedState{ID: w.id, CollectedAt: time.Now(), Desired: &supervisor.TestDesiredState{}}, nil
}

func (w *queueCloseRaceRootWorker) DeriveDesiredState(_ interface{}) (fsmv2.DesiredState, error) {
	return &config.DesiredState{State: "running", ChildrenSpecs: w.childrenSpecs}, nil
}

func (w *queueCloseRaceRootWorker) GetInitialState() fsmv2.State[any, any] {
	return shutdownHonoringState{}
}

type lockFreeClosedChannelCounter struct {
	closedChannelPanics atomic.Int64
}

func (w *lockFreeClosedChannelCounter) Write(line []byte) (int, error) {
	if bytes.Contains(line, []byte("send on closed channel")) {
		w.closedChannelPanics.Add(1)
	}

	return len(line), nil
}

func (w *lockFreeClosedChannelCounter) Sync() error { return nil }

var _ = Describe("Action queue close during a parent's shutdown", func() {
	BeforeEach(func() {
		_ = factory.RegisterFactoryByType(queueCloseRaceChildType, func(identity deps.Identity, _ deps.FSMLogger, _ deps.StateReader, _ map[string]any) fsmv2.Worker {
			return &queueCloseRaceChildWorker{id: identity.ID}
		})
		_ = factory.RegisterSupervisorFactoryByType(queueCloseRaceChildType, func(cfg interface{}) interface{} {
			return supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](cfg.(supervisor.Config))
		})
	})

	AfterEach(func() {
		factory.ResetRegistry()
	})

	It("closes a child worker's action queue without racing the parent's tick that enqueues into it", func() {
		ctx := context.Background()

		basicStore := memory.NewInMemoryStore()

		for _, workerType := range []string{queueCloseRaceRootType, queueCloseRaceChildType} {
			for _, suffix := range []string{"_identity", "_desired", "_observed"} {
				Expect(basicStore.CreateCollection(ctx, workerType+suffix, nil)).To(Succeed())
			}
		}

		triangularStore := storage.NewTriangularStore(basicStore, deps.NewNopFSMLogger())

		logWriter := &lockFreeClosedChannelCounter{}

		root := supervisor.NewSupervisor[*supervisor.TestObservedState, *supervisor.TestDesiredState](supervisor.Config{
			WorkerType:              queueCloseRaceRootType,
			Store:                   triangularStore,
			Logger:                  deps.NewJSONFSMLogger(logWriter, deps.LevelWarn),
			TickInterval:            queueCloseRaceTickInterval,
			GracefulShutdownTimeout: queueCloseRaceDrainBudget,
		})

		childSpecs := make([]config.ChildSpec, 0, queueCloseRaceChildCount)
		for index := range queueCloseRaceChildCount {
			childSpecs = append(childSpecs, config.ChildSpec{
				Name: fmt.Sprintf("child-%d", index), WorkerType: queueCloseRaceChildType, UserSpec: config.UserSpec{}, Enabled: true,
			})
		}

		rootIdentity := deps.Identity{
			ID:            "queue-close-race-root-worker",
			Name:          "Queue Close Race Root Worker",
			WorkerType:    queueCloseRaceRootType,
			HierarchyPath: "queue-close-race-root-worker(" + queueCloseRaceRootType + ")",
		}
		rootWorker := &queueCloseRaceRootWorker{id: rootIdentity.ID, childrenSpecs: childSpecs}
		Expect(root.AddWorker(rootIdentity, rootWorker)).To(Succeed())

		_, saveErr := triangularStore.SaveDesired(ctx, queueCloseRaceRootType, rootIdentity.ID, persistence.Document{
			supervisor.FieldID:  rootIdentity.ID,
			"ShutdownRequested": false,
			"state":             "running",
		})
		Expect(saveErr).ToNot(HaveOccurred())

		runCtx, cancel := context.WithCancel(context.Background())
		defer cancel()

		_ = root.Start(runCtx)
		defer root.Shutdown()

		Eventually(func() bool {
			children := root.GetChildren()
			if len(children) != queueCloseRaceChildCount {
				return false
			}

			for _, child := range children {
				if len(child.ListWorkers()) != 1 {
					return false
				}
			}

			return true
		}, 5*time.Second, 10*time.Millisecond).Should(BeTrue(), "the root never spawned every child with its worker")

		time.Sleep(100 * time.Millisecond)

		root.Shutdown()

		Expect(logWriter.closedChannelPanics.Load()).To(BeZero(), "a child's tick sent an action on its closed queue")
	})
})
