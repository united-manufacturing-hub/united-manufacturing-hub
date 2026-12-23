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
	"maps"
	"slices"

	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6test"
)

const workerIdentity = "benthos-a-worker"

var (
	ctx      = context.Background()
	serviceA = mustServiceName("benthos-a")
	serviceB = mustServiceName("benthos-b")
)

func mustServiceName(name string) s6.ServiceName {
	serviceName, err := s6.NewServiceName(name)
	if err != nil {
		panic(err)
	}

	return serviceName
}

// sortedKeys gives specs that a map holds the same order in every run.
func sortedKeys[V any](byKey map[string]V) []string {
	return slices.Sorted(maps.Keys(byKey))
}

func mustFileName(name string) s6.FileName {
	fileName, err := s6.NewFileName(name)
	if err != nil {
		panic(err)
	}

	return fileName
}

// writeServiceFiles writes the files that every service of umh-core has.
func writeServiceFiles(library s6.Library, name s6.ServiceName) {
	writeFile(library, name, s6.DirService, "run", "#!/command/execlineb -P\nbenthos\n")
	writeFile(library, name, s6.DirService, "lock-fd", "3\n")
	writeFile(library, name, s6.DirLog, "run", "#!/command/execlineb -P\ns6-log\n")
	writeFile(library, name, s6.DirLog, "lock-fd", "3\n")
	Expect(library.CreateIfMissing(ctx, name, s6.DirSupervise, mustFileName("service-lock"))).To(Succeed())
	Expect(library.CreateIfMissing(ctx, name, s6.DirLogSupervise, mustFileName("service-lock"))).To(Succeed())
}

func linkAndRescan(library s6.Library, name s6.ServiceName) {
	Expect(library.Link(ctx, workerIdentity, name)).To(Succeed())
	Expect(library.Rescan(ctx)).To(Succeed())
}

func newFake(settings s6test.Settings) (*s6test.Fake, s6.Library) {
	fake := s6test.New(settings)

	return fake, fake.Library(workerIdentity)
}

func writeFile(library s6.Library, name s6.ServiceName, dir s6.Dir, fileName string, content string) {
	Expect(library.WriteFile(ctx, name, s6.ServiceFile{
		Dir:        dir,
		Name:       mustFileName(fileName),
		Content:    []byte(content),
		Executable: fileName == s6.RunFile.String(),
	})).To(Succeed())
}
