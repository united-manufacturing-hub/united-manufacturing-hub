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
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	. "github.com/onsi/gomega"
)

// These tests run under testing/synctest: time.Sleep advances a fake clock,
// so a read that sleeps 2 s takes no real time.
// https://pkg.go.dev/testing/synctest

const testReadLimit = 500 * time.Millisecond

const statusPath = "/services/benthos-a/supervise/status"

type countingRead struct {
	duration time.Duration
	calls    atomic.Int32
}

func (r *countingRead) read() (string, error) {
	r.calls.Add(1)
	time.Sleep(r.duration)

	return "content", nil
}

// newTestLimiter returns a limiter whose blocked reads have all returned when
// the test ends: synctest fails a test that ends with goroutines still blocked.
func newTestLimiter(t *testing.T) *readLimiter {
	t.Helper()
	t.Cleanup(func() { time.Sleep(time.Minute) })

	return newReadLimiter(testReadLimit)
}

func sleepingRead(duration time.Duration) func() (string, error) {
	read := &countingRead{duration: duration}

	return read.read
}

func TestAReadWithinTheLimitReturnsItsResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		limiter := newTestLimiter(t)

		content, err := limitedRead(t.Context(), limiter, statusPath, sleepingRead(100*time.Millisecond))

		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(content).To(Equal("content"))
	})
}

func TestAReadPastTheLimitReturnsErrReadHungAtTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		limiter := newTestLimiter(t)
		started := time.Now()

		_, err := limitedRead(t.Context(), limiter, statusPath, sleepingRead(2*time.Second))

		g.Expect(err).To(MatchError(ErrReadHung))
		g.Expect(time.Since(started)).To(Equal(testReadLimit))
	})
}

func TestAReadEndsAtAContextDeadlineBeforeTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		limiter := newTestLimiter(t)

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		started := time.Now()

		_, err := limitedRead(ctx, limiter, statusPath, sleepingRead(2*time.Second))

		g.Expect(err).To(MatchError(context.DeadlineExceeded))
		g.Expect(err).NotTo(MatchError(ErrReadHung))
		g.Expect(time.Since(started)).To(Equal(100 * time.Millisecond))
	})
}

func TestAReadEndedByCtxBeforeTheLimitDoesNotRefuseTheNextRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		limiter := newTestLimiter(t)

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		_, err := limitedRead(ctx, limiter, statusPath, sleepingRead(300*time.Millisecond))
		g.Expect(err).To(MatchError(context.DeadlineExceeded))

		content, err := limitedRead(t.Context(), limiter, statusPath, sleepingRead(0))
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(content).To(Equal("content"))
	})
}

func TestAReadEndedByCtxCountsAsHungOnceItPassesTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		limiter := newTestLimiter(t)

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		_, err := limitedRead(ctx, limiter, statusPath, sleepingRead(2*time.Second))
		g.Expect(err).To(MatchError(context.DeadlineExceeded))

		time.Sleep(testReadLimit)
		synctest.Wait()

		secondRead := &countingRead{}
		_, err = limitedRead(t.Context(), limiter, statusPath, secondRead.read)
		g.Expect(err).To(MatchError(ErrReadHung))
		g.Expect(secondRead.calls.Load()).To(BeZero())
	})
}

func TestAPathWhoseReadPassedTheLimitIsRefusedWithoutANewRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		limiter := newTestLimiter(t)
		_, err := limitedRead(t.Context(), limiter, statusPath, sleepingRead(2*time.Second))
		g.Expect(err).To(MatchError(ErrReadHung))

		secondRead := &countingRead{}
		started := time.Now()
		_, err = limitedRead(t.Context(), limiter, statusPath, secondRead.read)

		g.Expect(err).To(MatchError(ErrReadHung))
		g.Expect(time.Since(started)).To(BeZero())
		g.Expect(secondRead.calls.Load()).To(BeZero())
	})
}

func TestAPathIsReadAgainOnceItsBlockedReadReturns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		limiter := newTestLimiter(t)
		_, err := limitedRead(t.Context(), limiter, statusPath, sleepingRead(2*time.Second))
		g.Expect(err).To(MatchError(ErrReadHung))

		time.Sleep(2 * time.Second)
		synctest.Wait()

		content, err := limitedRead(t.Context(), limiter, statusPath, sleepingRead(0))
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(content).To(Equal("content"))
	})
}

func TestOverlappingReadsOfOnePathBothFinish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		limiter := newTestLimiter(t)
		firstDone := make(chan error, 1)

		go func() {
			_, err := limitedRead(t.Context(), limiter, statusPath, sleepingRead(200*time.Millisecond))
			firstDone <- err
		}()

		synctest.Wait()

		_, secondErr := limitedRead(t.Context(), limiter, statusPath, sleepingRead(200*time.Millisecond))

		g.Expect(secondErr).NotTo(HaveOccurred())
		g.Expect(<-firstDone).NotTo(HaveOccurred())
	})
}

func TestAPathStaysRefusedUntilEveryBlockedReadOfItReturned(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		limiter := newTestLimiter(t)
		firstDone := make(chan error, 1)

		go func() {
			_, err := limitedRead(t.Context(), limiter, statusPath, sleepingRead(2*time.Second))
			firstDone <- err
		}()

		synctest.Wait()

		_, err := limitedRead(t.Context(), limiter, statusPath, sleepingRead(3*time.Second))
		g.Expect(err).To(MatchError(ErrReadHung))
		g.Expect(<-firstDone).To(MatchError(ErrReadHung))

		// The first read has returned, the second is still blocked.
		time.Sleep(2 * time.Second)
		synctest.Wait()

		thirdRead := &countingRead{}
		_, err = limitedRead(t.Context(), limiter, statusPath, thirdRead.read)
		g.Expect(err).To(MatchError(ErrReadHung))
		g.Expect(thirdRead.calls.Load()).To(BeZero())
	})
}
