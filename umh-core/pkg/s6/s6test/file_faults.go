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

package s6test

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"syscall"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// EveryFile is the path that a file fault gets to hit every file.
const EveryFile = "/"

// fileFaults holds the faults of files. A fault of a path also hits every file
// below it. The paths are those of s6.DefaultPaths.
type fileFaults struct {
	hanging     map[string]bool
	readErrors  map[string]error
	writeErrors map[string]error
	diskFull    bool
	// unknownStatus holds the supervisors whose status file has a size that
	// the library does not know.
	unknownStatus map[serviceKey]bool
	// firstReads holds the first read of each path that hangs.
	firstReads map[string]hungRead
}

type hungRead struct {
	started time.Time
	// paths are all paths that the read reads.
	paths []string
}

func newFileFaults() fileFaults {
	return fileFaults{
		hanging:       map[string]bool{},
		readErrors:    map[string]error{},
		writeErrors:   map[string]error{},
		unknownStatus: map[serviceKey]bool{},
		firstReads:    map[string]hungRead{},
	}
}

// SetReadsHang sets whether reads of path hang. When the hang ends, the reads
// that wait return their result.
func (f *Fake) SetReadsHang(path string, hang bool) {
	f.enter()
	defer f.leave()

	f.inject(Action{Detail: fmt.Sprintf("reads of %s hang: %t", path, hang)}, func() {
		delete(f.files.hanging, path)

		if hang {
			f.files.hanging[path] = true
		}

		for readPath, read := range f.files.firstReads {
			if !f.files.readHangs(read.paths) {
				delete(f.files.firstReads, readPath)
			}
		}
	})
}

// SetReadError makes reads of path fail with err, or succeed again when err is
// nil.
func (f *Fake) SetReadError(path string, err error) {
	f.enter()
	defer f.leave()

	f.inject(Action{Detail: fmt.Sprintf("reads of %s fail: %v", path, err)}, func() {
		setError(f.files.readErrors, path, err)
	})
}

// SetWriteError makes writes, links and deletions of path fail with err, or
// succeed again when err is nil.
func (f *Fake) SetWriteError(path string, err error) {
	f.enter()
	defer f.leave()

	f.inject(Action{Detail: fmt.Sprintf("writes of %s fail: %v", path, err)}, func() {
		setError(f.files.writeErrors, path, err)
	})
}

// SetDiskFull sets whether the disk is full. Files and links can then be
// deleted but not created.
func (f *Fake) SetDiskFull(full bool) {
	f.enter()
	defer f.leave()

	f.inject(Action{Detail: fmt.Sprintf("disk full: %t", full)}, func() { f.files.diskFull = full })
}

// SetStatusSizeUnknown sets whether the status file of the supervisor has a
// size that the library does not know.
func (f *Fake) SetStatusSizeUnknown(name s6.ServiceName, kind s6.Supervisor, unknown bool) {
	f.enter()
	defer f.leave()

	fault := Action{Service: name.String(), Supervisor: kind, Detail: fmt.Sprintf("status size unknown: %t", unknown)}
	f.inject(fault, func() {
		f.files.unknownStatus[serviceKey{name: name.String(), kind: kind}] = unknown
	})
}

func setError(errorsByPath map[string]error, path string, err error) {
	delete(errorsByPath, path)

	if err != nil {
		errorsByPath[path] = err
	}
}

// readHangs reports whether one of the paths hangs.
func (ff *fileFaults) readHangs(paths []string) bool {
	for faultPath := range ff.hanging {
		for _, path := range paths {
			if covers(faultPath, path) {
				return true
			}
		}
	}

	return false
}

// readError returns the error of the first path that has one, or nil.
func (ff *fileFaults) readError(paths []string) error {
	for _, path := range paths {
		if err := errorAt(ff.readErrors, "read", path); err != nil {
			return err
		}
	}

	return nil
}

// errorAt returns the error of the longest fault path that covers path.
func errorAt(errorsByPath map[string]error, operation string, path string) error {
	longest := ""

	for faultPath := range errorsByPath {
		if covers(faultPath, path) && len(faultPath) > len(longest) {
			longest = faultPath
		}
	}

	if longest == "" {
		return nil
	}

	return &fs.PathError{Op: operation, Path: path, Err: errorsByPath[longest]}
}

// covers reports whether path is faultPath or below it.
func covers(faultPath string, path string) bool {
	return path == faultPath || strings.HasPrefix(path, strings.TrimSuffix(faultPath, "/")+"/")
}

// awaitRead returns nil once a read of path succeeds. As in the real library,
// a path with a read that passed the read limit gets no second read. The read
// also reads the paths in alsoReads.
func (f *Fake) awaitRead(ctx context.Context, path string, alsoReads ...string) error {
	paths := append([]string{path}, alsoReads...)
	started := f.now
	limit := time.NewTimer(f.settings.ReadLimit)

	defer limit.Stop()

	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}

		if !f.files.readHangs(paths) {
			return f.files.readError(paths)
		}

		firstRead, exists := f.files.firstReads[path]
		if !exists {
			firstRead = hungRead{started: started, paths: paths}
			f.files.firstReads[path] = firstRead
		}

		pathBlocked := started.Sub(firstRead.started) >= f.settings.ReadLimit
		limitPassed := f.now.Sub(started) >= f.settings.ReadLimit

		if pathBlocked || limitPassed || f.settings.BlockingCallsReturnAtOnce {
			return fmt.Errorf("read %s: %w", path, s6.ErrReadHung)
		}

		f.awaitChange(ctx, limit.C)
	}
}

// refuseCreate returns the error of creating path, or nil.
func (f *Fake) refuseCreate(ctx context.Context, path string) error {
	if err := f.refuseChange(ctx, path); err != nil {
		return err
	}

	if f.files.diskFull {
		return &fs.PathError{Op: "write", Path: path, Err: syscall.ENOSPC}
	}

	return nil
}

// refuseChange returns the error of changing or deleting path, or nil.
func (f *Fake) refuseChange(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return errorAt(f.files.writeErrors, "write", path)
}
