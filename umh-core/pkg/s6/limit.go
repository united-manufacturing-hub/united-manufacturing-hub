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
	"fmt"
	"sync"
	"time"
)

// Go cannot interrupt an open, read or stat that blocks on a regular file, and
// files have no deadlines. A read past its limit therefore keeps its goroutine
// until the kernel answers, and the limiter starts no new read of that path
// meanwhile, so a hung disk leaves at most one blocked read per path.
// https://pkg.go.dev/os#File.SetDeadline

// readLimit is how long one read may take. It is a placeholder until the load
// test at 200 flows has measured the slowest successful read.
const readLimit = 500 * time.Millisecond

type readLimiter struct {
	limit time.Duration

	mutex sync.Mutex
	// blockedReads counts, per path, the reads that passed the limit and have
	// not returned yet.
	blockedReads map[string]int
}

func newReadLimiter(limit time.Duration) *readLimiter {
	return &readLimiter{limit: limit, blockedReads: map[string]int{}}
}

type readResult[T any] struct {
	value T
	err   error
}

type pendingRead[T any] struct {
	result chan readResult[T]
	// abandoned is guarded by the limiter's mutex.
	abandoned bool
}

// limitedRead runs read and returns its result, or ErrReadHung once the read
// limit passes or ctx ends, whichever comes first. path names what read reads;
// a path whose earlier read passed the limit and has not returned yet gets
// ErrReadHung at once, without a new read.
func limitedRead[T any](ctx context.Context, limiter *readLimiter, path string, read func() (T, error)) (T, error) {
	var zero T

	if err := ctx.Err(); err != nil {
		return zero, fmt.Errorf("read %s: %w", path, err)
	}

	if limiter.isBlocked(path) {
		return zero, fmt.Errorf("read %s: %w", path, ErrReadHung)
	}

	pending := &pendingRead[T]{result: make(chan readResult[T], 1)}
	go runRead(limiter, path, pending, read)

	timer := time.NewTimer(limiter.limit)
	defer timer.Stop()

	select {
	case result := <-pending.result:
		return result.value, result.err
	case <-timer.C:
	case <-ctx.Done():
	}

	return abandonRead(limiter, path, pending)
}

func runRead[T any](limiter *readLimiter, path string, pending *pendingRead[T], read func() (T, error)) {
	value, err := read()

	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	pending.result <- readResult[T]{value: value, err: err}

	if pending.abandoned {
		limiter.releaseLocked(path)
	}
}

// abandonRead returns the result when the read finished while the caller's
// timer fired; otherwise it counts the read as blocked.
func abandonRead[T any](limiter *readLimiter, path string, pending *pendingRead[T]) (T, error) {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	select {
	case result := <-pending.result:
		return result.value, result.err
	default:
	}

	pending.abandoned = true
	limiter.blockedReads[path]++

	var zero T

	return zero, fmt.Errorf("read %s: %w", path, ErrReadHung)
}

func (l *readLimiter) isBlocked(path string) bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	return l.blockedReads[path] > 0
}

func (l *readLimiter) releaseLocked(path string) {
	l.blockedReads[path]--
	if l.blockedReads[path] == 0 {
		delete(l.blockedReads, path)
	}
}
