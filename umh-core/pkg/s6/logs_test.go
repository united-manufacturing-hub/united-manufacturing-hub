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
	"os"
	"path/filepath"
	"syscall"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func writeLogFile(paths Paths, directory string, file string, content []byte) string {
	path := filepath.Join(paths.LogRoot, directory, file)
	Expect(os.MkdirAll(filepath.Dir(path), 0o755)).To(Succeed())
	Expect(os.WriteFile(path, content, 0o644)).To(Succeed())

	return path
}

// contextEndingAtCall is a context whose Err reports context.Canceled from
// call number endingCall on, so a test can end ctx between two reads.
type contextEndingAtCall struct {
	context.Context

	endingCall int
	calls      int
}

func (c *contextEndingAtCall) Err() error {
	c.calls++
	if c.calls >= c.endingCall {
		return context.Canceled
	}

	return nil
}

var _ = Describe("Log directories", func() {
	ctx := context.Background()

	It("writes the config entry name into a log directory that does not exist yet", func() {
		library, paths := newTestLibrary()

		Expect(library.WriteLogConfigEntryName(ctx, testService, "dataFlow/a")).To(Succeed())

		content, err := os.ReadFile(filepath.Join(paths.LogRoot, "benthos-a", "config-entry-name"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(Equal("dataFlow/a"))
	})

	It("returns the config entry name of every log directory, empty for a missing or unreadable one", func() {
		library, paths := newTestLibrary()
		writeLogFile(paths, "benthos-a", "config-entry-name", []byte("dataFlow/a"))
		writeLogFile(paths, "umh-core", "current", []byte("log line"))
		fifo := filepath.Join(paths.LogRoot, "benthos-b", "config-entry-name")
		Expect(os.MkdirAll(filepath.Dir(fifo), 0o755)).To(Succeed())
		Expect(syscall.Mkfifo(fifo, 0o644)).To(Succeed())

		configEntryNames, err := library.LogConfigEntryNames(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(configEntryNames).To(Equal(map[string]string{"benthos-a": "dataFlow/a", "benthos-b": "", "umh-core": ""}))
	})

	It("fails with ErrReadHung when a config entry name's read passed the read limit", func() {
		library, paths := newTestLibrary()
		writeLogFile(paths, "benthos-a", "config-entry-name", []byte("dataFlow/a"))
		library.limiter.blockedReads[filepath.Join(paths.LogRoot, "benthos-a", "config-entry-name")] = 1

		_, err := library.LogConfigEntryNames(ctx)

		Expect(err).To(MatchError(ErrReadHung))
	})

	It("fails with ctx's error when ctx ends between two config entry name reads", func() {
		library, paths := newTestLibrary()
		writeLogFile(paths, "benthos-a", "config-entry-name", []byte("dataFlow/a"))
		writeLogFile(paths, "benthos-b", "config-entry-name", []byte("dataFlow/b"))
		// call 1 lists the log root, call 2 reads the first config entry name
		endingContext := &contextEndingAtCall{Context: ctx, endingCall: 3}

		configEntryNames, err := library.LogConfigEntryNames(endingContext)

		Expect(err).To(MatchError(context.Canceled))
		Expect(configEntryNames).To(BeNil())
	})

	It("returns no config entry names when the log root is missing", func() {
		library, _ := newTestLibrary()

		configEntryNames, err := library.LogConfigEntryNames(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(configEntryNames).To(BeEmpty())
	})

	It("lists the log directories and removes one with its files", func() {
		library, paths := newTestLibrary()
		writeLogFile(paths, "benthos-b", "current", nil)
		writeLogFile(paths, "benthos-a", "current", nil)

		names, err := library.LogDirs(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(names).To(Equal([]string{"benthos-a", "benthos-b"}))

		Expect(library.RemoveLogs(ctx, testService)).To(Succeed())
		names, err = library.LogDirs(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(names).To(Equal([]string{"benthos-b"}))
	})
})
