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

# Tests for vendor-sync-diff.sh. Each case runs the script in umh-core/ of a
# throwaway repository.
#
# Runnable locally:
#   .github/scripts/vendor-sync-diff.test.sh

set -euo pipefail

# None of git's repository variables may come from the caller, such as a hook.
# shellcheck disable=SC2046 # one variable name per word
unset $(git rev-parse --local-env-vars)

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/vendor-sync-diff.sh"
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
FAILED=0
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT
MC=vendor/github.com/united-manufacturing-hub/ManagementConsole

# Stands in for the module cache that vendor-sync-check-mc-content.sh compares
# the vendor tree with. The file is an inert placeholder.
export GOMODCACHE="$ROOT/modcache"
MC_CACHE_FILE="$GOMODCACHE/github.com/united-manufacturing-hub/!management!console/cryptolib@v0.0.1/a.go"
mkdir -p "$(dirname "$MC_CACHE_FILE")"
echo "// placeholder" > "$MC_CACHE_FILE"

# A repository with every file the regeneration changes, and the ignore rule
# of umh-core/.gitignore.
git init -q -b staging "$ROOT/seed"
(
  cd "$ROOT/seed"
  mkdir -p umh-core/fsmv2 umh-core/vendor
  for f in go.mod go.sum go.work go.work.sum fsmv2/go.mod fsmv2/go.sum vendor/modules.txt; do
    echo old > "umh-core/$f"
  done
  echo "vendor/github.com/united-manufacturing-hub/ManagementConsole/" > umh-core/.gitignore
  echo code > umh-core/main.go
  git add -A
  git commit -qm init
)

new_repo() {
  local dir
  dir="$(mktemp -d "$ROOT/repo.XXXXXX")"
  git clone -q "$ROOT/seed" "$dir"
  cd "$dir/umh-core"
}

run() {
  local rc=0
  : > "$ROOT/output"
  PATCH="$ROOT/patch" GITHUB_OUTPUT="$ROOT/output" "$SCRIPT" > "$ROOT/stdout" 2>&1 || rc=$?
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

# The files the patch changes.
patched() {
  git -C .. apply --numstat "$ROOT/patch" | cut -f3 | paste -sd '|' -
}

new_repo
echo changed > main.go
check "no regenerated change gives an empty patch" "0 changed=false" "$(run) $(cat "$ROOT/output")"
check "an empty patch is empty" "0" "$(wc -c < "$ROOT/patch" | tr -d ' ')"

new_repo
echo new > go.sum
echo new > fsmv2/go.sum
mkdir -p vendor/example.com/dep "$MC/cryptolib"
echo "package dep" > vendor/example.com/dep/d.go
echo "package cryptolib" > "$MC/cryptolib/c.go"
echo changed > main.go
check "a regenerated change is reported" "0 changed=true" "$(run) $(cat "$ROOT/output")"
check "the patch has only the regenerated files, new vendor files included" \
  "umh-core/fsmv2/go.sum|umh-core/go.sum|umh-core/vendor/example.com/dep/d.go" "$(patched)"

new_repo
echo "" > .gitignore
mkdir -p "$MC/cryptolib"
echo "package cryptolib" > "$MC/cryptolib/c.go"
echo new > go.sum
check "a staged Management Console path is refused" "1" "$(run)"
check "the refusal counts the staged paths" "1" "$(grep -c '^::error::1 ManagementConsole path(s) are staged' "$ROOT/stdout")"
check "the refusal names no private path" "0" "$(grep -c 'cryptolib' "$ROOT/stdout" || true)"
check "no output is written" "" "$(cat "$ROOT/output")"

new_repo
echo "" > .gitignore
mkdir -p vendor/github.com/united-manufacturing-hub/managementconsole
echo x > vendor/github.com/united-manufacturing-hub/managementconsole/x.go
check "the staged check ignores case" "1" "$(run)"

new_repo
echo new > go.sum
echo "previous patch" > "$ROOT/patch"
cp "$MC_CACHE_FILE" vendor/example.com-dep.go
check "a vendor file with Management Console content is refused" "1" "$(run)"
check "the content check refuses it" "1" "$(grep -c '^::error::the vendor tree has the content of 1' "$ROOT/stdout")"
check "no patch is written" "absent" "$([ -e "$ROOT/patch" ] && echo present || echo absent)"
check "no output is written" "" "$(cat "$ROOT/output")"
check "nothing is staged" "" "$(git diff --cached --name-only)"

exit "$FAILED"
