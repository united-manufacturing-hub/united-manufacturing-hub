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
	"sync"
	"time"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

// Settings change how the fake models s6.
type Settings struct{}

// A Fake is an s6.LibraryProvider whose handles share one fake s6 installation.
// Its methods can be called from several goroutines.
type Fake struct {
	settings Settings
	paths    s6.Paths

	mutex sync.Mutex
	// now is the time up to which the state below is current.
	now         time.Time
	serviceDirs map[string]*serviceDir
	logDirs     map[string]*logDir
	actions     []Action
}

// New returns a Fake without services.
func New(settings Settings) *Fake {
	return &Fake{
		settings:    settings,
		paths:       s6.DefaultPaths(),
		serviceDirs: map[string]*serviceDir{},
		logDirs:     map[string]*logDir{},
	}
}

// Library returns a handle whose actions carry identity.
func (f *Fake) Library(identity string) s6.Library {
	return &handle{fake: f, identity: identity}
}

// enter locks the fake and brings its state up to the current time.
func (f *Fake) enter() {
	f.mutex.Lock()
	f.now = time.Now()
}

func (f *Fake) leave() {
	f.mutex.Unlock()
}

// A handle is the s6.Library of one caller.
type handle struct {
	s6.Library

	fake     *Fake
	identity string
}
