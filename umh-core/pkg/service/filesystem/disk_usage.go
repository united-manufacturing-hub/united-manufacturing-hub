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

package filesystem

import (
	"context"
	"fmt"

	"github.com/shirou/gopsutil/v4/disk"
)

// oneTB represents one terabyte in bytes.
const oneTB uint64 = 1024 * 1024 * 1024 * 1024

// DiskUsage is the used and total size of a filesystem.
type DiskUsage struct {
	UsedBytes  uint64
	TotalBytes uint64
}

// DiskUsage reads the filesystem that holds path with gopsutil. Docker Desktop
// on macOS runs containers in a LinuxKit VM that may report an unrealistic size
// (more than 10 TB) because of block size translation; there the size is read
// again with statfs.
func (s *DefaultService) DiskUsage(ctx context.Context, path string) (DiskUsage, error) {
	usageStat, err := disk.UsageWithContext(ctx, path)
	if err != nil {
		return DiskUsage{}, err
	}

	usage := DiskUsage{UsedBytes: usageStat.Used, TotalBytes: usageStat.Total}

	if !isDockerDesktopMac() || usage.TotalBytes <= 10*oneTB {
		return usage, nil
	}

	corrected, err := macOSAdjustedDiskUsage(path)
	if err != nil {
		return DiskUsage{}, fmt.Errorf("failed to get macOS-adjusted disk metrics: %w", err)
	}

	return corrected, nil
}
