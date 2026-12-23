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

package s6

import (
	"context"
	"os/exec"
	"syscall"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type sentSignal struct {
	pid    int
	signal syscall.Signal
}

var _ = Describe("Kill", func() {
	ctx := context.Background()

	It("kills a running process with SIGKILL", func() {
		library, paths := newTestLibrary()
		process := startLockHolder(writeRaw(paths, testService, "supervise/service-lock", nil))

		Expect(library.Kill(ctx, testService, process.Process.Pid)).To(Succeed())

		err := process.Wait()

		var exitErr *exec.ExitError
		Expect(err).To(BeAssignableToTypeOf(exitErr))
		Expect(process.ProcessState.Sys().(syscall.WaitStatus).Signal()).To(Equal(syscall.SIGKILL))
	})

	It("counts a process that has already exited as killed", func() {
		library, _ := newTestLibrary()
		exited := exec.Command("true")
		Expect(exited.Run()).To(Succeed())

		Expect(library.Kill(ctx, testService, exited.Process.Pid)).To(Succeed())
	})

	It("returns every other error of the kill", func() {
		library, _ := newTestLibrary()
		library.signal = func(int, syscall.Signal) error { return syscall.EPERM }

		Expect(library.Kill(ctx, testService, 4242)).To(MatchError(syscall.EPERM))
	})

	DescribeTable("refuses a PID below 2 with ErrPID and sends no signal",
		func(pid int) {
			library, _ := newTestLibrary()

			var sent []sentSignal

			library.signal = func(pid int, signal syscall.Signal) error {
				sent = append(sent, sentSignal{pid: pid, signal: signal})

				return nil
			}

			Expect(library.Kill(ctx, testService, pid)).To(MatchError(ErrPID))
			Expect(sent).To(BeEmpty())
		},
		Entry("s6-svscan", 1),
		Entry("the caller's process group", 0),
		Entry("every process", -1),
	)
})
