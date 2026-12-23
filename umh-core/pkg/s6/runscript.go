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
	"slices"
	"strings"
)

// The run scripts are execline, the language s6 runs them in. A double-quoted
// word in execline is one argument, and inside it only \ and " need escaping.
// s6-supervise starts ./run in the service directory, so the main script
// names the down file and the log subdirectory relative to it.
// https://skarnet.org/software/execline/execline.html
// https://github.com/skarnet/s6/blob/v2.13.1.0/src/supervision/s6-supervise.c#L787

// The reasons RunScript and LogRunScript refuse their input.
var (
	ErrEmptyCommand    = errors.New("run script has no command")
	ErrEnvironmentName = errors.New("environment name is not a letter or _ followed by letters, digits or _")
	ErrScriptValue     = errors.New("run script value holds a NUL byte")
)

// maxLogFileSizeBytes is the largest size s6-log rotates at; it lowers a larger
// one to it, and stops on one that does not fit 32 bits.
// https://github.com/skarnet/s6/blob/v2.13.1.0/src/daemontools-extras/s6-log.c#L808-L812
const maxLogFileSizeBytes = 268435455

// logArchiveCount is how many rotated log files s6-log keeps, as in FSMv1.
const logArchiveCount = 20

// RunScriptConfig is what the main run script starts.
type RunScriptConfig struct {
	// Command is the program and its arguments.
	Command     []string
	Environment map[string]string
	// MemoryLimitBytes is the soft limit s6-softlimit sets on the process's
	// memory, or 0 for none.
	MemoryLimitBytes int64
}

// RunScript returns the main run script of a service. It exits with code 0
// without starting the command while the service directory holds a down file.
func RunScript(config RunScriptConfig) (string, error) {
	if len(config.Command) == 0 {
		return "", ErrEmptyCommand
	}

	var script strings.Builder

	script.WriteString("#!/command/execlineb -P\n")
	script.WriteString("if -n -t { test -e " + DownFile.String() + " }\n")

	names := make([]string, 0, len(config.Environment))
	for name := range config.Environment {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		if !isEnvironmentName(name) {
			return "", fmt.Errorf("%w: %q", ErrEnvironmentName, name)
		}

		value, err := quoteExecline(config.Environment[name])
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&script, "export %s %s\n", name, value)
	}

	if config.MemoryLimitBytes > 0 {
		fmt.Fprintf(&script, "s6-softlimit -m %d\n", config.MemoryLimitBytes)
	}

	script.WriteString("foreground { s6-svwait -u " + dirPaths[DirLog] + " }\n")
	script.WriteString("fdmove -c 2 1\n")

	command, err := quoteExeclineWords(config.Command)
	if err != nil {
		return "", err
	}

	script.WriteString(command + "\n")

	return script.String(), nil
}

// LogRunScript returns the log run script of the service name: s6-log writes
// into the service's log directory under p.LogRoot, keeps 20 rotated files and
// rotates at maxFileSizeBytes, or at s6-log's default when it is 0. s6-log
// raises a size below 4096 to 4096.
func (p Paths) LogRunScript(name ServiceName, maxFileSizeBytes int64) (string, error) {
	if maxFileSizeBytes < 0 || maxFileSizeBytes > maxLogFileSizeBytes {
		return "", fmt.Errorf("%w: %d", ErrLogFileSize, maxFileSizeBytes)
	}

	logDir, err := joinName(p.LogRoot, name)
	if err != nil {
		return "", err
	}

	quotedLogDir, err := quoteExecline(logDir)
	if err != nil {
		return "", err
	}

	directives := fmt.Sprintf("n%d", logArchiveCount)
	if maxFileSizeBytes > 0 {
		directives += fmt.Sprintf(" s%d", maxFileSizeBytes)
	}

	return "#!/command/execlineb -P\n" +
		"fdmove -c 2 1\n" +
		"foreground { mkdir -p " + quotedLogDir + " }\n" +
		"s6-log " + directives + " T " + quotedLogDir + "\n", nil
}

func quoteExeclineWords(words []string) (string, error) {
	quoted := make([]string, 0, len(words))

	for _, word := range words {
		quotedWord, err := quoteExecline(word)
		if err != nil {
			return "", err
		}

		quoted = append(quoted, quotedWord)
	}

	return strings.Join(quoted, " "), nil
}

func quoteExecline(value string) (string, error) {
	if strings.ContainsRune(value, 0) {
		return "", fmt.Errorf("%w: %q", ErrScriptValue, value)
	}

	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)

	return `"` + escaped + `"`, nil
}

func isEnvironmentName(name string) bool {
	if name == "" {
		return false
	}

	for index := range len(name) {
		character := name[index]
		isLetter := character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z'
		isDigit := character >= '0' && character <= '9'

		if isLetter || character == '_' {
			continue
		}

		if isDigit && index > 0 {
			continue
		}

		return false
	}

	return true
}

func (l *library) LogRunScript(name ServiceName, maxFileSizeBytes int64) (string, error) {
	return l.paths.LogRunScript(name, maxFileSizeBytes)
}
