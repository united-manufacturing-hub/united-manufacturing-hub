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
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"time"
)

// The layouts are those of s6 2.13.1.0, src/libs6/s6_svstatus_pack.c and
// s6_dtally_pack.c. s6 calls them internal data and has changed their size
// without an upgrade note, so a file of another size is reported, not guessed.
// https://github.com/skarnet/s6/blob/v2.13.1.0/src/libs6/s6_svstatus_pack.c

// ErrUnknownStatusSize is the error of a supervise/status file whose size is
// not the one s6 2.13 writes.
var ErrUnknownStatusSize = errors.New("supervise/status has a size that s6 2.13 does not write")

// ErrUnknownDeathTallySize is the error of a death_tally file that is not a
// whole number of the entries s6 2.13 writes.
var ErrUnknownDeathTallySize = errors.New("death_tally has a size that s6 2.13 does not write")

const (
	statusFileSize  = 43
	deathTallyEntry = 14
	taiLabelSize    = 12

	statusFlagPaused    = 1 << 0
	statusFlagFinishing = 1 << 1
	statusFlagWantUp    = 1 << 2
)

// taiMagic is 2^62, the offset of a TAI64 label's seconds; taiMinusUTC is the
// number of seconds TAI is ahead of UTC since 2017, 10 plus 27 leap seconds.
// https://skarnet.org/software/skalibs/libstddjb/tai.html
const (
	taiMagic    = uint64(1) << 62
	taiMinusUTC = 37
)

func parseStatus(content []byte) (Status, error) {
	if len(content) != statusFileSize {
		return Status{}, fmt.Errorf("%w: %d bytes", ErrUnknownStatusSize, len(content))
	}

	flags := content[42]

	return Status{
		Stamp:     taiLabelToTime(content[0:12]),
		PID:       int(binary.BigEndian.Uint64(content[24:32])),
		Paused:    flags&statusFlagPaused != 0,
		Finishing: flags&statusFlagFinishing != 0,
		WantUp:    flags&statusFlagWantUp != 0,
	}, nil
}

func parseDeathTally(content []byte) ([]Exit, error) {
	if len(content)%deathTallyEntry != 0 {
		return nil, fmt.Errorf("%w: %d bytes", ErrUnknownDeathTallySize, len(content))
	}

	exits := make([]Exit, 0, len(content)/deathTallyEntry)

	for offset := 0; offset < len(content); offset += deathTallyEntry {
		entry := content[offset : offset+deathTallyEntry]
		exits = append(exits, Exit{
			Time:     taiLabelToTime(entry[0:taiLabelSize]),
			ExitCode: int(entry[taiLabelSize]),
			Signal:   int(entry[taiLabelSize+1]),
		})
	}

	return exits, nil
}

// taiLabelToTime converts a TAI64N label to UTC. An all-zero label, which s6
// writes for a stamp it never set, is the zero time.
func taiLabelToTime(label []byte) time.Time {
	seconds := binary.BigEndian.Uint64(label[0:8])
	nanoseconds := binary.BigEndian.Uint32(label[8:12])

	if seconds == 0 && nanoseconds == 0 {
		return time.Time{}
	}

	unixSeconds := int64(seconds-taiMagic) - taiMinusUTC

	return time.Unix(unixSeconds, int64(nanoseconds)).UTC()
}

var (
	statusFileName     = FileName{name: "status"}
	deathTallyFileName = FileName{name: "death_tally"}
)

func (l *library) ReadStatus(ctx context.Context, name ServiceName, supervisor Supervisor) (Status, error) {
	path, err := l.filePath(name, superviseDir(supervisor), statusFileName)
	if err != nil {
		return Status{}, err
	}

	content, err := l.readRegularFile(ctx, path)
	if err != nil {
		return Status{}, err
	}

	return parseStatus(content)
}

func (l *library) ReadRecentExits(ctx context.Context, name ServiceName) ([]Exit, error) {
	path, err := l.filePath(name, DirSupervise, deathTallyFileName)
	if err != nil {
		return nil, err
	}

	content, err := l.readRegularFile(ctx, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return parseDeathTally(content)
}

func superviseDir(supervisor Supervisor) Dir {
	if supervisor == LogSupervisor {
		return DirLogSupervise
	}

	return DirSupervise
}
