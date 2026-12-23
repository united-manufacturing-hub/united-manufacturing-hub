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
	"os"
	"path/filepath"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var (
	benthosYAML  = FileName{name: "benthos.yaml"}
	serviceLock  = FileName{name: "service-lock"}
	statusName   = FileName{name: "status"}
	testService  = ServiceName{name: "benthos-a"}
	otherService = ServiceName{name: "benthos-b"}
)

func newTestPaths() Paths {
	root := GinkgoT().TempDir()

	return Paths{
		Repository: filepath.Join(root, "services"),
		ScanDir:    filepath.Join(root, "scan"),
		LogRoot:    filepath.Join(root, "logs"),
		ProcRoot:   filepath.Join(root, "proc"),
	}
}

func newTestLibrary() (*library, Paths) {
	paths := newTestPaths()

	return newLibrary(paths), paths
}

// writeRaw puts a file into a service directory without the library.
func writeRaw(paths Paths, name ServiceName, relative string, content []byte) string {
	path := filepath.Join(paths.Repository, name.String(), relative)
	Expect(os.MkdirAll(filepath.Dir(path), 0o755)).To(Succeed())
	Expect(os.WriteFile(path, content, 0o644)).To(Succeed())

	return path
}

var _ = Describe("Files in a service directory", func() {
	ctx := context.Background()

	It("reads back a file written through the library", func() {
		library, _ := newTestLibrary()
		file := ServiceFile{Dir: DirConfig, Name: benthosYAML, Content: []byte("input: {}\n")}

		Expect(library.WriteFile(ctx, testService, file)).To(Succeed())

		content, err := library.ReadFile(ctx, testService, DirConfig, benthosYAML)
		Expect(err).NotTo(HaveOccurred())
		Expect(content).To(Equal(file.Content))
	})

	It("replaces the content of a file that exists", func() {
		library, _ := newTestLibrary()
		Expect(library.WriteFile(ctx, testService, ServiceFile{Dir: DirConfig, Name: benthosYAML, Content: []byte("old")})).To(Succeed())

		Expect(library.WriteFile(ctx, testService, ServiceFile{Dir: DirConfig, Name: benthosYAML, Content: []byte("new")})).To(Succeed())

		content, err := library.ReadFile(ctx, testService, DirConfig, benthosYAML)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(Equal("new"))
	})

	It("writes an executable file with mode 0755 and any other with 0644", func() {
		library, paths := newTestLibrary()
		run := FileName{name: "run"}
		Expect(library.WriteFile(ctx, testService, ServiceFile{Dir: DirService, Name: run, Content: []byte("#!/bin/sh\n"), Executable: true})).To(Succeed())
		Expect(library.WriteFile(ctx, testService, ServiceFile{Dir: DirConfig, Name: benthosYAML, Content: []byte("{}")})).To(Succeed())

		runInfo, err := os.Stat(filepath.Join(paths.Repository, "benthos-a", "run"))
		Expect(err).NotTo(HaveOccurred())
		Expect(runInfo.Mode().Perm()).To(Equal(fs.FileMode(0o755)))

		configInfo, err := os.Stat(filepath.Join(paths.Repository, "benthos-a", "config", "benthos.yaml"))
		Expect(err).NotTo(HaveOccurred())
		Expect(configInfo.Mode().Perm()).To(Equal(fs.FileMode(0o644)))
	})

	It("leaves no other file in the directory after a write", func() {
		library, paths := newTestLibrary()

		Expect(library.WriteFile(ctx, testService, ServiceFile{Dir: DirConfig, Name: benthosYAML, Content: []byte("{}")})).To(Succeed())

		entries, err := os.ReadDir(filepath.Join(paths.Repository, "benthos-a", "config"))
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(1))
	})

	It("reports a missing file as fs.ErrNotExist", func() {
		library, _ := newTestLibrary()

		_, err := library.ReadFile(ctx, testService, DirConfig, benthosYAML)

		Expect(err).To(MatchError(fs.ErrNotExist))
	})

	It("reports a file that is not a regular file as not readable, without blocking", func() {
		library, paths := newTestLibrary()
		fifo := filepath.Join(paths.Repository, "benthos-a", "supervise", "status")
		Expect(os.MkdirAll(filepath.Dir(fifo), 0o755)).To(Succeed())
		Expect(syscall.Mkfifo(fifo, 0o644)).To(Succeed())

		started := time.Now()

		_, err := library.ReadFile(ctx, testService, DirSupervise, statusName)

		Expect(err).To(MatchError(ErrNotRegularFile))
		Expect(time.Since(started)).To(BeNumerically("<", readLimit))
	})

	It("does not follow a symbolic link inside the service directory", func() {
		library, paths := newTestLibrary()
		outside := writeRaw(paths, otherService, "config/secret.yaml", []byte("secret"))
		link := filepath.Join(paths.Repository, "benthos-a", "config", "benthos.yaml")
		Expect(os.MkdirAll(filepath.Dir(link), 0o755)).To(Succeed())
		Expect(os.Symlink(outside, link)).To(Succeed())

		_, err := library.ReadFile(ctx, testService, DirConfig, benthosYAML)

		Expect(err).To(MatchError(ErrNotRegularFile))
	})

	It("creates a missing file empty in CreateIfMissing", func() {
		library, paths := newTestLibrary()

		Expect(library.CreateIfMissing(ctx, testService, DirSupervise, serviceLock)).To(Succeed())

		content, err := os.ReadFile(filepath.Join(paths.Repository, "benthos-a", "supervise", "service-lock"))
		Expect(err).NotTo(HaveOccurred())
		Expect(content).To(BeEmpty())
	})

	It("leaves the content of an existing file unchanged in CreateIfMissing", func() {
		library, paths := newTestLibrary()
		lockFile := writeRaw(paths, testService, "supervise/service-lock", []byte("held"))

		Expect(library.CreateIfMissing(ctx, testService, DirSupervise, serviceLock)).To(Succeed())

		content, err := os.ReadFile(lockFile)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(Equal("held"))
	})

	It("reads back the config entry name written into data/config-entry-name", func() {
		library, paths := newTestLibrary()

		Expect(library.WriteConfigEntryName(ctx, testService, "dataFlow/a")).To(Succeed())

		configEntryName, err := library.ReadConfigEntryName(ctx, testService)
		Expect(err).NotTo(HaveOccurred())
		Expect(configEntryName).To(Equal("dataFlow/a"))
		Expect(filepath.Join(paths.Repository, "benthos-a", "data", "config-entry-name")).To(BeARegularFile())
	})
})

var _ = Describe("Service directories", func() {
	ctx := context.Background()

	It("reports whether a service directory exists", func() {
		library, paths := newTestLibrary()

		exists, err := library.ServiceDirExists(ctx, testService)
		Expect(err).NotTo(HaveOccurred())
		Expect(exists).To(BeFalse())

		writeRaw(paths, testService, "run", nil)
		exists, err = library.ServiceDirExists(ctx, testService)
		Expect(err).NotTo(HaveOccurred())
		Expect(exists).To(BeTrue())
	})

	It("removes a service directory with its files", func() {
		library, paths := newTestLibrary()
		writeRaw(paths, testService, "config/benthos.yaml", nil)
		writeRaw(paths, otherService, "run", nil)

		Expect(library.RemoveServiceDir(ctx, testService)).To(Succeed())

		Expect(filepath.Join(paths.Repository, "benthos-a")).NotTo(BeADirectory())
		Expect(filepath.Join(paths.Repository, "benthos-b")).To(BeADirectory())
	})

	It("lists the service directories by name, and none when the repository is missing", func() {
		library, paths := newTestLibrary()

		names, err := library.ServiceDirs(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(names).To(BeEmpty())

		writeRaw(paths, otherService, "run", nil)
		writeRaw(paths, testService, "run", nil)

		names, err = library.ServiceDirs(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(names).To(Equal([]string{"benthos-a", "benthos-b"}))
	})
})
