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

package hardwareid_test

import (
	"context"
	"errors"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/hardwareid"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
)

const (
	dataPath = "/test-data"
	hwidPath = dataPath + "/hwid"
)

var errSimulated = errors.New("simulated failure")

func fileExistsReturns(exists bool) func(context.Context, string) (bool, error) {
	return func(_ context.Context, path string) (bool, error) {
		return path == hwidPath && exists, nil
	}
}

var _ = Describe("Read", func() {
	var (
		mockFS *filesystem.MockFileSystem
		ctx    context.Context
	)

	BeforeEach(func() {
		mockFS = filesystem.NewMockFileSystem()
		ctx = context.Background()
	})

	It("returns the ID stored in the file", func() {
		mockFS.WithFileExistsFunc(fileExistsReturns(true))
		mockFS.WithReadFileFunc(func(_ context.Context, path string) ([]byte, error) {
			if path == hwidPath {
				return []byte("stored-hwid"), nil
			}

			return nil, errSimulated
		})

		id, err := hardwareid.Read(ctx, mockFS, dataPath)
		Expect(err).NotTo(HaveOccurred())
		Expect(id).To(Equal("stored-hwid"))
	})

	It("writes a new ID to the file when it does not exist", func() {
		var written []byte

		mockFS.WithFileExistsFunc(fileExistsReturns(false))
		mockFS.WithEnsureDirectoryFunc(func(_ context.Context, _ string) error { return nil })
		mockFS.WithWriteFileFunc(func(_ context.Context, path string, data []byte, _ os.FileMode) error {
			if path != hwidPath {
				return errSimulated
			}

			written = data

			return nil
		})

		id, err := hardwareid.Read(ctx, mockFS, dataPath)
		Expect(err).NotTo(HaveOccurred())
		Expect(id).To(HaveLen(64))
		Expect(string(written)).To(Equal(id))
	})

	It("returns no ID and the cause when the file cannot be created", func() {
		mockFS.WithFileExistsFunc(fileExistsReturns(false))
		mockFS.WithEnsureDirectoryFunc(func(_ context.Context, _ string) error { return errSimulated })

		id, err := hardwareid.Read(ctx, mockFS, dataPath)
		Expect(err).To(MatchError(hardwareid.ErrCollection))
		Expect(err).To(MatchError(errSimulated))
		Expect(id).To(BeEmpty())
	})

	It("returns no ID and the cause when the new ID cannot be written", func() {
		mockFS.WithFileExistsFunc(fileExistsReturns(false))
		mockFS.WithEnsureDirectoryFunc(func(_ context.Context, _ string) error { return nil })
		mockFS.WithWriteFileFunc(func(_ context.Context, _ string, _ []byte, _ os.FileMode) error { return errSimulated })

		id, err := hardwareid.Read(ctx, mockFS, dataPath)
		Expect(err).To(MatchError(hardwareid.ErrCollection))
		Expect(err).To(MatchError(errSimulated))
		Expect(id).To(BeEmpty())
	})

	It("returns an error when the file cannot be read", func() {
		mockFS.WithFileExistsFunc(fileExistsReturns(true))
		mockFS.WithReadFileFunc(func(_ context.Context, _ string) ([]byte, error) { return nil, errSimulated })

		_, err := hardwareid.Read(ctx, mockFS, dataPath)
		Expect(err).To(MatchError(hardwareid.ErrCollection))
	})
})
