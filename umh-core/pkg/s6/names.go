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

package s6

import (
	"errors"
	"fmt"
	"strings"
)

// maxServiceNameLength is the longest name s6-svscan supervises; it skips a
// longer one with only a warning.
const maxServiceNameLength = 251

// The reasons NewServiceName refuses a name.
var (
	ErrNameEmpty      = errors.New("service name is empty")
	ErrNameLeadingDot = errors.New("service name starts with a dot")
	ErrNameCharacter  = errors.New("service name has a character other than an ASCII letter, a digit, - or _")
	ErrNameTooLong    = fmt.Errorf("service name is longer than %d characters", maxServiceNameLength)
)

// A ServiceName is the name of one s6 service directory. Only NewServiceName
// creates one, so a ServiceName never points outside its own directory.
type ServiceName struct {
	name string
}

// NewServiceName checks name and returns it as a ServiceName. It allows only
// ASCII letters, digits, - and _, FSMv1's character set, and refuses a leading
// dot, which s6-svscan skips.
func NewServiceName(name string) (ServiceName, error) {
	if name == "" {
		return ServiceName{}, ErrNameEmpty
	}

	if name[0] == '.' {
		return ServiceName{}, ErrNameLeadingDot
	}

	if len(name) > maxServiceNameLength {
		return ServiceName{}, ErrNameTooLong
	}

	for index := range len(name) {
		if !isServiceNameCharacter(name[index]) {
			return ServiceName{}, fmt.Errorf("%w: %q", ErrNameCharacter, name)
		}
	}

	return ServiceName{name: name}, nil
}

func (n ServiceName) String() string {
	return n.name
}

func isServiceNameCharacter(character byte) bool {
	switch {
	case character >= 'a' && character <= 'z':
		return true
	case character >= 'A' && character <= 'Z':
		return true
	case character >= '0' && character <= '9':
		return true
	case character == '-' || character == '_':
		return true
	}

	return false
}

// ErrFileName is the error of NewFileName for a name that is not one path
// segment.
var ErrFileName = errors.New("file name is not one path segment")

// A FileName is the name of one file inside a subdirectory of a service
// directory. Only NewFileName creates one.
type FileName struct {
	name string
}

// NewFileName checks that name is one path segment: not empty, not . or ..,
// and without / or a NUL byte.
func NewFileName(name string) (FileName, error) {
	if name == "" || name == "." || name == ".." {
		return FileName{}, fmt.Errorf("%w: %q", ErrFileName, name)
	}

	if strings.ContainsAny(name, "/\x00") {
		return FileName{}, fmt.Errorf("%w: %q", ErrFileName, name)
	}

	return FileName{name: name}, nil
}

func (f FileName) String() string {
	return f.name
}
