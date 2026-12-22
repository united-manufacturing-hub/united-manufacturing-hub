// Copyright 2026 UMH Systems GmbH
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

package config

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
)

var _ = Describe("a config read that failed when the config manager was created", func() {
	var (
		configManager *FileConfigManager
		writes        int
	)

	BeforeEach(func() {
		onDisk := filepath.Join(GinkgoT().TempDir(), "config.yaml")
		Expect(os.WriteFile(onDisk, []byte("agent:\n  metricsPort: 8080\n"), 0o600)).To(Succeed())
		info, err := os.Stat(onDisk)
		Expect(err).NotTo(HaveOccurred())

		writes = 0
		mockFS := filesystem.NewMockFileSystem()
		mockFS.WithFileExistsFunc(func(context.Context, string) (bool, error) { return true, nil })
		mockFS.WithStatFunc(func(context.Context, string) (os.FileInfo, error) { return info, nil })
		mockFS.WithReadFileFunc(func(context.Context, string) ([]byte, error) {
			return nil, context.DeadlineExceeded
		})
		mockFS.WithWriteFileFunc(func(context.Context, string, []byte, os.FileMode) error {
			writes++

			return nil
		})

		configManager = NewFileConfigManager()
		configManager.WithFileSystemService(mockFS)
		DeferCleanup(configManager.Stop)

		configManager.cacheMu.Lock()
		configManager.cacheConfig = FullConfig{}
		configManager.cacheRawConfig = ""
		configManager.cacheError = errors.New("failed to read config file: context deadline exceeded")
		configManager.cacheModTime = info.ModTime()
		configManager.cacheMu.Unlock()
	})

	It("returns the error, not an empty config, while the file is unchanged", func() {
		_, err := configManager.GetConfig(context.Background(), 0)

		Expect(err).To(HaveOccurred())
	})

	It("does not write the config back at startup, which would remove every flow", func() {
		_, err := configManager.GetConfigWithOverwritesOrCreateNew(context.Background(), FullConfig{})

		Expect(err).To(HaveOccurred())
		Expect(writes).To(BeZero())
	})
})
