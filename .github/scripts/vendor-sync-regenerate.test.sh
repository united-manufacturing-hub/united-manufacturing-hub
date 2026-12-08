#!/usr/bin/env bash
# Copyright 2025 UMH Systems GmbH
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Tests for vendor-sync-regenerate.sh, with a stand-in for go.
#
# Runnable locally:
#   .github/scripts/vendor-sync-regenerate.test.sh

set -euo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/vendor-sync-regenerate.sh"
FAILED=0
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT
MC=vendor/github.com/united-manufacturing-hub/ManagementConsole

# Stand-in for go: logs each call with its directory and the git settings it
# sees. `go work vendor` writes the vendor tree, Management Console included.
mkdir "$ROOT/bin"
cat > "$ROOT/bin/go" <<'EOF'
#!/usr/bin/env bash
echo "$(basename "$PWD"): go $*" >> "$FAKE_GO_LOG"
env | grep -E '^(GOPRIVATE|GOTOOLCHAIN|GIT_TERMINAL_PROMPT|GIT_CONFIG_[A-Z_0-9]+)=' | sort >> "$FAKE_GO_ENV"
[ "${FAKE_GO_FAIL:-}" = "$(basename "$PWD"): go $*" ] && exit 1
if [ "$*" = "work vendor" ]; then
  mkdir -p vendor/github.com/united-manufacturing-hub/ManagementConsole/cryptolib vendor/example.com/dep
  echo "package cryptolib" > vendor/github.com/united-manufacturing-hub/ManagementConsole/cryptolib/c.go
  echo "package dep" > vendor/example.com/dep/d.go
  echo "# github.com/united-manufacturing-hub/ManagementConsole/cryptolib" > vendor/modules.txt
fi
EOF
chmod +x "$ROOT/bin/go"
export PATH="$ROOT/bin:$PATH"
# The stand-in records these, so none may come from the caller.
unset GOPRIVATE GOTOOLCHAIN GIT_TERMINAL_PROMPT GITHUB_ACTIONS GIT_CONFIG_PARAMETERS "${!GIT_CONFIG_@}"

check() {
  local name="$1" want="$2" got="$3"
  if [ "$want" = "$got" ]; then
    echo "ok   $name"
  else
    echo "FAIL $name: want '$want', got '$got'"
    FAILED=1
  fi
}

# Changes into a new, empty umh-core directory and runs the script with the
# token $1, CI=$2 and GITHUB_ACTIONS=$2 (both default true). Sets RC to its
# exit code and keeps its stdout in $ROOT/stdout.
run() {
  local dir
  dir="$(mktemp -d "$ROOT/case.XXXXXX")"
  mkdir -p "$dir/umh-core/fsmv2"
  cd "$dir/umh-core"
  export FAKE_GO_LOG="$dir/go.log" FAKE_GO_ENV="$dir/go.env"
  touch "$FAKE_GO_LOG" "$FAKE_GO_ENV"
  RC=0
  MC_READ_TOKEN="$1" CI="${2-true}" GITHUB_ACTIONS="${2-true}" "$SCRIPT" > "$ROOT/stdout" 2>/dev/null || RC=$?
}

AUTH="$(printf 'x-access-token:secret' | base64)"

run secret
check "the script succeeds" "0" "$RC"
check "the Management Console source is deleted" "absent" "$([ -e "$MC" ] && echo present || echo absent)"
check "the rest of the vendor tree stays" "present" "$([ -e vendor/example.com/dep/d.go ] && echo present || echo absent)"
check "vendor/modules.txt stays" "present" "$([ -e vendor/modules.txt ] && echo present || echo absent)"
check "fsmv2 is tidied first, then umh-core, then vendored" \
  "fsmv2: go mod tidy|umh-core: go mod tidy|umh-core: go work vendor" \
  "$(paste -sd '|' - < "$FAKE_GO_LOG")"
check "go sees the token only as a header for the ManagementConsole repository" \
  "GIT_CONFIG_COUNT=1|GIT_CONFIG_KEY_0=http.https://github.com/united-manufacturing-hub/ManagementConsole.extraheader|GIT_CONFIG_VALUE_0=AUTHORIZATION: basic ${AUTH}|GIT_TERMINAL_PROMPT=0|GOPRIVATE=github.com/united-manufacturing-hub/ManagementConsole|GOTOOLCHAIN=local" \
  "$(sort -u "$FAKE_GO_ENV" | paste -sd '|' -)"
check "the base64 form of the token is masked" "::add-mask::${AUTH}" "$(cat "$ROOT/stdout")"

run '' true
check "a missing token in CI fails before go runs" "1 0" "$RC $(wc -l < "$FAKE_GO_LOG" | tr -d ' ')"

# As the Makefile targets run it, with the developer's own git credentials.
run '' ''
check "a missing token outside CI uses git's own credentials" "0" "$RC"
check "go then sees no git settings and may switch toolchains, only the private module is set" \
  "GOPRIVATE=github.com/united-manufacturing-hub/ManagementConsole" \
  "$(sort -u "$FAKE_GO_ENV" | paste -sd '|' -)"
check "the Management Console source is deleted without a token too" "absent" \
  "$([ -e "$MC" ] && echo present || echo absent)"
check "nothing is masked without a token" "" "$(cat "$ROOT/stdout")"

run secret ''
check "a token outside Actions works" "0" "$RC"
check "the credential is not printed outside Actions" "" "$(cat "$ROOT/stdout")"

for call in "fsmv2: go mod tidy" "umh-core: go mod tidy" "umh-core: go work vendor"; do
  FAKE_GO_FAIL="$call" run secret
  check "a failing '${call}' fails the script" "1" "$RC"
done

GOPRIVATE=example.com/mine run '' ''
check "a GOPRIVATE of the developer is kept" \
  "GOPRIVATE=example.com/mine,github.com/united-manufacturing-hub/ManagementConsole" \
  "$(sort -u "$FAKE_GO_ENV" | paste -sd '|' -)"

exit "$FAILED"
