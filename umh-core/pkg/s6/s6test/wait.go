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
	"time"
)

// awaitChange unlocks the fake until another call may have changed it, limit
// fires or ctx ends. The caller then checks again what it waits for.
func (f *Fake) awaitChange(ctx context.Context, limit <-chan time.Time) {
	if f.changed == nil {
		f.changed = make(chan struct{})
	}

	changed := f.changed

	f.mutex.Unlock()

	select {
	case <-changed:
	case <-limit:
	case <-ctx.Done():
	}

	f.enter()
}

// wakeWaiters ends every awaitChange that has not returned yet.
func (f *Fake) wakeWaiters() {
	if f.changed != nil {
		close(f.changed)
		f.changed = nil
	}
}
