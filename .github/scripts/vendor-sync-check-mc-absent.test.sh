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

# Tests for vendor-sync-check-mc-absent.sh, in throwaway git repositories.
#
# Runnable locally:
#   .github/scripts/vendor-sync-check-mc-absent.test.sh

set -euo pipefail

# None of git's repository variables may come from the caller, such as a hook.
# shellcheck disable=SC2046 # one variable name per word
unset $(git rev-parse --local-env-vars)

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPT="$SCRIPT_DIR/vendor-sync-check-mc-absent.sh"
FAILED=0
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
MC=umh-core/vendor/github.com/united-manufacturing-hub/ManagementConsole

# Changes into a new git repository whose umh-core/.gitignore is $1.
new_repo() {
  cd "$(mktemp -d "$ROOT/repo.XXXXXX")"
  git init -q
  mkdir -p umh-core/vendor
  printf '%s' "$1" > umh-core/.gitignore
}

run() {
  local rc=0
  "$SCRIPT" > /dev/null 2>&1 || rc=$?
  echo "$rc"
}

check() {
  local name="$1" want="$2" got="$3"
  if [ "$want" = "$got" ]; then
    echo "ok   $name"
  else
    echo "FAIL $name: want '$want', got '$got'"
    FAILED=1
  fi
}

# The ignore rule umh-core/.gitignore has today.
RULE="$(grep -x 'vendor/github.com/united-manufacturing-hub/ManagementConsole/' \
  "$SCRIPT_DIR/../../umh-core/.gitignore")"
check "umh-core/.gitignore ignores the Management Console source" \
  "vendor/github.com/united-manufacturing-hub/ManagementConsole/" "$RULE"

new_repo "$RULE"
check "absent and ignored passes" "0" "$(run)"

mkdir -p "$MC/cryptolib"
echo "package cryptolib" > "$MC/cryptolib/c.go"
check "present fails, even when ignored" "1" "$(run)"

rm -rf "$MC"
mkdir -p "$MC"
check "an empty directory left behind fails" "1" "$(run)"

new_repo ""
check "absent but no longer ignored fails" "1" "$(run)"

exit "$FAILED"
