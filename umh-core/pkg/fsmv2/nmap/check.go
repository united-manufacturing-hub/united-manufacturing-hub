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

package fsmv2nmap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/dynamicchildren"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/fsmv2client"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/simple"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config/nmapserviceconfig"
)

// checkReadInterval is how often CheckOnce reads the store for the worker's
// first scan. The worker scans once per pollInterval, so reading faster only
// shortens the wait after a scan lands.
const checkReadInterval = 100 * time.Millisecond

// CheckOnce starts an nmap worker for target:port, waits for its first scan and
// removes the worker again, on every return path. ctx bounds the whole check:
// spawning the worker, the scan, and the reads.
//
// name becomes the worker's name, so it must be unique per check: a second
// check under a name still in the store would read the first one's scan. It
// must also differ from the names the connection service gives its nmap
// workers, or the two would overwrite each other's spec.
//
// A closed port is a scan result, not an error: the returned status says
// closed and why. An error means no scan arrived before ctx ended, or the
// worker could not be started or read.
func CheckOnce(ctx context.Context, client *fsmv2client.FSMv2Client, name string, target string, port uint16) (NmapStatus, error) {
	if client == nil {
		return NmapStatus{}, errors.New("the fsmv2 runtime is not running")
	}

	cfgMap, err := cfgFor(config.NmapConfig{
		FSMInstanceConfig: config.FSMInstanceConfig{Name: name},
		NmapServiceConfig: nmapserviceconfig.NmapServiceConfig{Target: target, Port: port},
	})
	if err != nil {
		return NmapStatus{}, err
	}

	ref := dynamicchildren.Ref{WorkerType: WorkerType, Name: name}

	if err := client.Upsert(ref, cfgMap); err != nil {
		return NmapStatus{}, fmt.Errorf("start the nmap worker: %w", err)
	}
	defer client.Delete(ref)

	ticker := time.NewTicker(checkReadInterval)
	defer ticker.Stop()

	for {
		obs, err := fsmv2client.Get[simple.Status[NmapStatus]](ctx, client, ref)

		switch {
		// A poll error (the worker's context cancelled mid-dial) leaves the
		// port state empty; the next poll reports it.
		case err == nil && obs.Status.Result.PortState != "":
			return obs.Status.Result, nil
		// The supervisor has not spawned the worker, or it has not stored its
		// first observation yet.
		case errors.Is(err, fsmv2client.ErrNotFound):
		case err != nil && ctx.Err() == nil:
			return NmapStatus{}, fmt.Errorf("read the nmap worker's scan: %w", err)
		}

		select {
		case <-ctx.Done():
			return NmapStatus{}, fmt.Errorf("no scan of %s:%d arrived in time: %w", target, port, ctx.Err())
		case <-ticker.C:
		}
	}
}
