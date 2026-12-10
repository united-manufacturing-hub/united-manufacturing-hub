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

// Package filesystem provides file-tree operations behind the Service interface.
//
// Create a DefaultService for direct filesystem access, or wrap it in a
// BufferedService to cache reads and writes for selected directories.
// MockFileSystem is an in-memory Service for tests. DiskUsage reports the
// used and total bytes of a path's filesystem, with a correction for
// Docker Desktop on macOS.
//
// The package reports measurements and does not judge them: whether a disk is
// nearly full is decided by the component that reads it.
package filesystem
