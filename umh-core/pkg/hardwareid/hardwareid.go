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

// Package hardwareid reads the ID of this umh-core installation from the data
// volume and creates it on the first start.
package hardwareid

import (
	"context"
	"crypto/rand"
	"crypto/sha3"
	"encoding/hex"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/filesystem"
)

// ErrCollection indicates a failure in reading or creating the hardware ID.
var ErrCollection = errors.New("failed to retrieve hardware ID")

const fallbackHWID = "hwid-12345"

// Read returns the hardware ID stored in dataPath/hwid and creates the file
// with a random ID when it does not exist.
func Read(ctx context.Context, fs filesystem.Service, dataPath string, logger *zap.SugaredLogger) (string, error) {
	hwidPath := dataPath + "/hwid"

	exists, err := fs.FileExists(ctx, hwidPath)
	if err != nil {
		return "", fmt.Errorf("error checking if HWID file exists: %w", ErrCollection)
	}

	if exists {
		data, err := fs.ReadFile(ctx, hwidPath)
		if err != nil {
			return "", fmt.Errorf("error reading HWID file: %w", ErrCollection)
		}

		return string(data), nil
	}

	hwid, err := create(ctx, fs, dataPath)
	if err != nil {
		logger.Error("Failed to generate new HWID", zap.Error(err))

		return fallbackHWID, nil
	}

	return hwid, nil
}

// create writes a new hardware ID file with a random hash.
func create(ctx context.Context, fs filesystem.Service, dataPath string) (string, error) {
	err := fs.EnsureDirectory(ctx, dataPath)
	if err != nil {
		return "", fmt.Errorf("error ensuring data directory exists: %w", ErrCollection)
	}

	buffer := make([]byte, 1024)

	_, err = rand.Read(buffer)
	if err != nil {
		return "", fmt.Errorf("error generating random data: %w", ErrCollection)
	}

	hash := sha3.New256()
	_, _ = hash.Write(buffer)
	hwid := hex.EncodeToString(hash.Sum(nil))

	err = fs.WriteFile(ctx, dataPath+"/hwid", []byte(hwid), 0644)
	if err != nil {
		return "", fmt.Errorf("error writing HWID file: %w", ErrCollection)
	}

	return hwid, nil
}
