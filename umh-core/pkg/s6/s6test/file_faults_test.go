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

package s6test_test

import (
	"context"
	"errors"
	"path/filepath"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

const (
	readLimit = 500 * time.Millisecond
	// longerThanAnyLimit is the time limit of a call that is meant to end for
	// another reason.
	longerThanAnyLimit = time.Hour
)

var configEntryNameFileA = filepath.Join(s6.DefaultPaths().Repository, "benthos-a", "data", "config-entry-name")

func readConfigEntryNameError(library s6.Library, name s6.ServiceName) error {
	_, err := library.ReadConfigEntryName(ctx, name)

	return err
}

func readStatusError(library s6.Library, name s6.ServiceName) error {
	_, err := library.ReadStatus(ctx, name, s6.MainSupervisor)

	return err
}

func newServiceWithConfigEntryName(settings s6test.Settings) (*s6test.Fake, s6.Library) {
	GinkgoHelper()

	fake, library := newRunningService(settings)
	Expect(library.WriteConfigEntryName(ctx, serviceA, "dataFlow/a")).To(Succeed())

	return fake, library
}

var _ = Describe("A hung read", func() {
	itInBubble("returns ErrReadHung at the read limit, and the next read of that path at once", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{})
		fake.SetReadsHang(configEntryNameFileA, true)

		started := time.Now()

		Expect(readConfigEntryNameError(library, serviceA)).To(MatchError(s6.ErrReadHung))
		Expect(time.Since(started)).To(Equal(readLimit))

		Expect(readConfigEntryNameError(library, serviceA)).To(MatchError(s6.ErrReadHung))
		Expect(time.Since(started)).To(Equal(readLimit))

		Expect(readStatusError(library, serviceA)).NotTo(HaveOccurred())

		fake.SetReadsHang(configEntryNameFileA, false)
		Expect(library.ReadConfigEntryName(ctx, serviceA)).To(Equal("dataFlow/a"))
	})

	itInBubble("waits for the whole read limit again in a second hang", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{})
		fake.SetReadsHang(configEntryNameFileA, true)
		Expect(readConfigEntryNameError(library, serviceA)).To(MatchError(s6.ErrReadHung))
		fake.SetReadsHang(configEntryNameFileA, false)
		fake.SetReadsHang(configEntryNameFileA, true)

		started := time.Now()

		Expect(readConfigEntryNameError(library, serviceA)).To(MatchError(s6.ErrReadHung))
		Expect(time.Since(started)).To(Equal(readLimit))
	})

	itInBubble("returns at once with BlockingCallsReturnAtOnce", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{BlockingCallsReturnAtOnce: true})
		fake.SetReadsHang(s6test.EveryFile, true)

		started := time.Now()

		Expect(readConfigEntryNameError(library, serviceA)).To(MatchError(s6.ErrReadHung))
		Expect(time.Since(started)).To(BeZero())
	})

	itInBubble("returns its result when the hang ends before the read limit", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{})
		fake.SetReadsHang(configEntryNameFileA, true)

		started := time.Now()

		time.AfterFunc(readLimit/2, func() { fake.SetReadsHang(configEntryNameFileA, false) })

		Expect(library.ReadConfigEntryName(ctx, serviceA)).To(Equal("dataFlow/a"))
		Expect(time.Since(started)).To(Equal(readLimit / 2))
	})

	itInBubble("returns an error that matches ctx.Err() when ctx ends first", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{})
		fake.SetReadsHang(s6test.EveryFile, true)

		short, cancel := context.WithTimeout(ctx, readLimit/2)
		defer cancel()

		_, err := library.ReadConfigEntryName(short, serviceA)
		Expect(err).To(MatchError(context.DeadlineExceeded))
		Expect(err).NotTo(MatchError(s6.ErrReadHung))

		_, err = library.LogConfigEntryNames(short)
		Expect(err).To(MatchError(context.DeadlineExceeded))
	})

	itInBubble("makes Kill return ErrReadHung and end no process", func() {
		fake, library := newRunningService(s6test.Settings{BlockingCallsReturnAtOnce: true})
		pid := runningPID(library, serviceA)

		fake.SetReadsHang(s6test.EveryFile, true)

		Expect(library.Kill(ctx, serviceA, pid)).To(MatchError(s6.ErrReadHung))

		fake.SetReadsHang(s6test.EveryFile, false)
		Expect(runningPID(library, serviceA)).To(Equal(pid))
	})

	itInBubble("in the service directory hangs Processes and ReadLink, which read there too", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.SetReadsHang(s6.DefaultPaths().Repository, true)

		started := time.Now()

		_, err := library.Processes(ctx, serviceA)
		Expect(err).To(MatchError(s6.ErrReadHung))
		Expect(time.Since(started)).To(Equal(readLimit))

		// a fault elsewhere leaves the path blocked
		fake.SetReadsHang(s6.DefaultPaths().LogRoot, true)

		_, err = library.Processes(ctx, serviceA)
		Expect(err).To(MatchError(s6.ErrReadHung))
		Expect(time.Since(started)).To(Equal(readLimit))

		_, err = library.ReadLink(ctx, serviceA)
		Expect(err).To(MatchError(s6.ErrReadHung))
		Expect(library.ReadLink(ctx, serviceB)).To(Equal(s6.LinkState{}))
	})

	itInBubble("of one log directory's config entry name makes LogConfigEntryNames return ErrReadHung", func() {
		fake, library := newRunningService(s6test.Settings{BlockingCallsReturnAtOnce: true})
		fake.SetReadsHang(filepath.Join(s6.DefaultPaths().LogRoot, "benthos-a", "config-entry-name"), true)

		_, err := library.LogConfigEntryNames(ctx)
		Expect(err).To(MatchError(s6.ErrReadHung))
	})
})

var _ = Describe("A failed read", func() {
	itInBubble("returns the error for the path and what is below it only", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{})
		fake.SetReadError(filepath.Dir(configEntryNameFileA), syscall.EIO)

		Expect(readConfigEntryNameError(library, serviceA)).To(MatchError(syscall.EIO))
		Expect(readStatusError(library, serviceA)).NotTo(HaveOccurred())

		fake.SetReadError(filepath.Dir(configEntryNameFileA), nil)
		Expect(readConfigEntryNameError(library, serviceA)).NotTo(HaveOccurred())
	})

	itInBubble("of a log directory's config entry name gives an empty config entry name also for ctx's kind of error while ctx runs", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.SetReadError(filepath.Join(s6.DefaultPaths().LogRoot, "benthos-a"), context.DeadlineExceeded)

		Expect(library.LogConfigEntryNames(ctx)).To(Equal(map[string]string{"benthos-a": ""}))
	})

	itInBubble("in the service directory fails Processes and ReadLink", func() {
		fake, library := newRunningService(s6test.Settings{})
		fake.SetReadError(filepath.Join(s6.DefaultPaths().Repository, "benthos-a"), syscall.EIO)

		_, err := library.Processes(ctx, serviceA)
		Expect(err).To(MatchError(syscall.EIO))

		_, err = library.ReadLink(ctx, serviceA)
		Expect(err).To(MatchError(syscall.EIO))
	})

	itInBubble("of a log directory's config entry name gives an empty config entry name", func() {
		fake, library := newRunningService(s6test.Settings{})
		Expect(library.WriteLogConfigEntryName(ctx, serviceA, "dataFlow/a")).To(Succeed())
		fake.SetReadError(filepath.Join(s6.DefaultPaths().LogRoot, "benthos-a"), syscall.EIO)

		Expect(library.LogConfigEntryNames(ctx)).To(Equal(map[string]string{"benthos-a": ""}))
	})
})

var _ = Describe("A status file of an unknown size", func() {
	itInBubble("fails only the status read", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{})
		fake.SetStatusSizeUnknown(serviceA, s6.MainSupervisor, true)

		Expect(readStatusError(library, serviceA)).To(MatchError(s6.ErrUnknownStatusSize))
		Expect(library.ReadRecentExits(ctx, serviceA)).To(BeEmpty())
		Expect(library.IsSupervisorRunning(ctx, serviceA, s6.MainSupervisor)).To(BeTrue())
		Expect(library.ReadStatus(ctx, serviceA, s6.LogSupervisor)).NotTo(BeZero())
	})
})

var _ = Describe("A failed write", func() {
	itInBubble("returns the error and changes nothing", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{})
		errWrite := errors.New("write failed")
		fake.SetWriteError(s6test.EveryFile, errWrite)

		Expect(library.WriteConfigEntryName(ctx, serviceA, "other")).To(MatchError(errWrite))
		Expect(library.Unlink(ctx, workerIdentity, serviceA)).To(MatchError(errWrite))
		Expect(library.RemoveServiceDir(ctx, serviceA)).To(MatchError(errWrite))
		Expect(library.RemoveLogs(ctx, serviceA)).To(MatchError(errWrite))

		Expect(library.ReadConfigEntryName(ctx, serviceA)).To(Equal("dataFlow/a"))
		Expect(library.Links(ctx)).To(Equal([]string{"benthos-a"}))
		Expect(library.LogDirs(ctx)).To(Equal([]string{"benthos-a"}))
	})
})

var _ = Describe("A full disk", func() {
	itInBubble("refuses new files and links, and allows deletions and existing files", func() {
		fake, library := newServiceWithConfigEntryName(s6test.Settings{})
		fake.SetDiskFull(true)

		Expect(library.WriteConfigEntryName(ctx, serviceB, "dataFlow/b")).To(MatchError(syscall.ENOSPC))
		Expect(library.WriteLogConfigEntryName(ctx, serviceB, "dataFlow/b")).To(MatchError(syscall.ENOSPC))
		Expect(library.Link(ctx, workerIdentity, serviceB)).To(MatchError(syscall.ENOSPC))
		Expect(library.CreateIfMissing(ctx, serviceB, s6.DirService, s6.RunFile)).To(MatchError(syscall.ENOSPC))
		Expect(library.ServiceDirs(ctx)).To(Equal([]string{"benthos-a"}))

		Expect(library.CreateIfMissing(ctx, serviceA, s6.DirService, s6.RunFile)).To(Succeed())
		Expect(library.Unlink(ctx, workerIdentity, serviceA)).To(Succeed())
		Expect(library.RemoveServiceDir(ctx, serviceA)).To(Succeed())
	})
})
