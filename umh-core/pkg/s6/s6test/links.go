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
	"io/fs"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6"
)

func (f *Fake) linkPath(name s6.ServiceName) (string, error) {
	return joinName(f.paths.ScanDir, name)
}

// linkedDir returns the service directory that the link of name leads to, or
// nil.
func (f *Fake) linkedDir(name string) *serviceDir {
	if !f.links[name] {
		return nil
	}

	return f.serviceDirs[name]
}

func (h *handle) ReadLink(ctx context.Context, name s6.ServiceName) (s6.LinkState, error) {
	path, err := h.fake.linkPath(name)
	if err != nil {
		return s6.LinkState{}, err
	}

	target, err := h.fake.servicePath(name)
	if err != nil {
		return s6.LinkState{}, err
	}

	h.fake.enter()
	defer h.fake.leave()

	// the real library reads the target only when the link exists
	var alsoReads []string
	if h.fake.links[name.String()] {
		alsoReads = append(alsoReads, target)
	}

	if err := h.fake.awaitRead(ctx, path, alsoReads...); err != nil {
		return s6.LinkState{}, err
	}

	return s6.LinkState{
		Exists:       h.fake.links[name.String()],
		TargetExists: h.fake.linkedDir(name.String()) != nil,
	}, nil
}

func (h *handle) Links(ctx context.Context) ([]string, error) {
	return readPath(ctx, h.fake, h.fake.paths.ScanDir, func() ([]string, error) {
		return sortedNames(h.fake.links), nil
	})
}

func (h *handle) Link(ctx context.Context, requestedBy string, name s6.ServiceName) error {
	path, err := h.fake.linkPath(name)
	if err != nil {
		return err
	}

	action := Action{Kind: ActionLink, RequestedBy: requestedBy, Service: name.String()}
	refusal := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}

		if h.fake.links[name.String()] {
			return &fs.PathError{Op: "symlink", Path: path, Err: fs.ErrExist}
		}

		return h.fake.refuseCreate(ctx, path)
	}

	return h.change(action, refusal, func() {
		h.fake.links[name.String()] = true
	})
}

func (h *handle) Unlink(ctx context.Context, requestedBy string, name s6.ServiceName) error {
	path, err := h.fake.linkPath(name)
	if err != nil {
		return err
	}

	action := Action{Kind: ActionUnlink, RequestedBy: requestedBy, Service: name.String()}

	refusal := func() error { return h.fake.refuseChange(ctx, path) }

	return h.change(action, refusal, func() {
		delete(h.fake.links, name.String())
	})
}
