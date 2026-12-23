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
	"io/fs"
	"slices"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The fixtures follow s6 2.13.1.0: s6_svstatus_pack.c and s6_dtally_pack.c.
// A TAI64N label is 8 bytes of 2^62 + TAI seconds and 4 bytes of nanoseconds;
// TAI is 37 s ahead of UTC since 2017.
var (
	// 2026-12-23T10:00:00Z plus 123456789 ns.
	taiAtTen = []byte{0x40, 0, 0, 0, 0x6b, 0x2b, 0x9b, 0xc5, 0x07, 0x5b, 0xcd, 0x15}
	// 2026-12-23T10:00:05Z.
	taiFiveSecondsLater = []byte{0x40, 0, 0, 0, 0x6b, 0x2b, 0x9b, 0xca, 0, 0, 0, 0}
	zeroTAI             = make([]byte, 12)

	tenOClock = time.Date(2026, 12, 23, 10, 0, 0, 123456789, time.UTC)
)

func statusFile(stamp []byte, pid uint64, flags byte) []byte {
	pidBytes := []byte{0, 0, 0, 0, byte(pid >> 24), byte(pid >> 16), byte(pid >> 8), byte(pid)}
	processGroup := make([]byte, 8)
	waitStatus := []byte{0, 0}

	return slices.Concat(stamp, zeroTAI, pidBytes, processGroup, waitStatus, []byte{flags})
}

var _ = Describe("The supervise/status parser", func() {
	It("reads a status file written by s6 2.13, with TAI-UTC removed from the stamp", func() {
		const wantUp = 1 << 2

		status, err := parseStatus(statusFile(taiAtTen, 4242, wantUp))

		Expect(err).NotTo(HaveOccurred())
		Expect(status).To(Equal(Status{Stamp: tenOClock, PID: 4242, WantUp: true}))
	})

	It("reads the file s6 writes after a finish script exits 125 as PID 0 and not wanted up", func() {
		const ready = 1 << 3

		status, err := parseStatus(statusFile(taiAtTen, 0, ready))

		Expect(err).NotTo(HaveOccurred())
		Expect(status.PID).To(BeZero())
		Expect(status.WantUp).To(BeFalse())
	})

	It("reads the paused and finishing flags", func() {
		const paused, finishing = 1 << 0, 1 << 1

		status, err := parseStatus(statusFile(taiAtTen, 4242, paused|finishing))

		Expect(err).NotTo(HaveOccurred())
		Expect(status.Paused).To(BeTrue())
		Expect(status.Finishing).To(BeTrue())
	})

	It("reports a status file of another size as unknown", func() {
		_, err := parseStatus(make([]byte, 35))

		Expect(err).To(MatchError(ErrUnknownStatusSize))
	})
})

var _ = Describe("The death_tally parser", func() {
	It("reads the entries in the order s6 wrote them", func() {
		const sigkill = 9

		exitedWithOne := slices.Concat(taiAtTen, []byte{1, 0})
		killed := slices.Concat(taiFiveSecondsLater, []byte{128 + sigkill, sigkill})

		exits, err := parseDeathTally(slices.Concat(exitedWithOne, killed))

		Expect(err).NotTo(HaveOccurred())
		Expect(exits).To(Equal([]Exit{
			{Time: tenOClock, ExitCode: 1},
			{Time: time.Date(2026, 12, 23, 10, 0, 5, 0, time.UTC), ExitCode: 128 + sigkill, Signal: sigkill},
		}))
	})

	It("refuses a file that is not a whole number of entries", func() {
		_, err := parseDeathTally(make([]byte, 15))

		Expect(err).To(MatchError(ErrUnknownDeathTallySize))
	})
})

var _ = Describe("ReadStatus and ReadRecentExits", func() {
	ctx := context.Background()

	It("reports a missing supervise/status as fs.ErrNotExist", func() {
		library, _ := newTestLibrary()

		_, err := library.ReadStatus(ctx, testService, MainSupervisor)

		Expect(err).To(MatchError(fs.ErrNotExist))
	})

	It("reads the main supervisor's supervise/status and the log supervisor's log/supervise/status", func() {
		library, paths := newTestLibrary()
		writeRaw(paths, testService, "supervise/status", statusFile(taiAtTen, 100, 0))
		writeRaw(paths, testService, "log/supervise/status", statusFile(taiAtTen, 200, 0))

		mainStatus, err := library.ReadStatus(ctx, testService, MainSupervisor)
		Expect(err).NotTo(HaveOccurred())
		Expect(mainStatus.PID).To(Equal(100))

		logStatus, err := library.ReadStatus(ctx, testService, LogSupervisor)
		Expect(err).NotTo(HaveOccurred())
		Expect(logStatus.PID).To(Equal(200))
	})

	It("reports a status file of another size as unknown", func() {
		library, paths := newTestLibrary()
		writeRaw(paths, testService, "supervise/status", make([]byte, 35))

		_, err := library.ReadStatus(ctx, testService, MainSupervisor)

		Expect(err).To(MatchError(ErrUnknownStatusSize))
	})

	It("reads the exits from supervise/death_tally, and none when the file is missing", func() {
		library, paths := newTestLibrary()

		exits, err := library.ReadRecentExits(ctx, testService)
		Expect(err).NotTo(HaveOccurred())
		Expect(exits).To(BeEmpty())

		writeRaw(paths, testService, "supervise/death_tally", slices.Concat(taiAtTen, []byte{1, 0}))
		exits, err = library.ReadRecentExits(ctx, testService)
		Expect(err).NotTo(HaveOccurred())
		Expect(exits).To(Equal([]Exit{{Time: tenOClock, ExitCode: 1}}))
	})
})
