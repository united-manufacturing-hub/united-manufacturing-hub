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

# Tests for vendor-sync-check-mc-content.sh. Each case runs the script in a new
# umh-core directory, against a module cache that stands in for the real one.
# Its "private" files are inert placeholders.
#
# Runnable locally:
#   .github/scripts/vendor-sync-check-mc-content.test.sh

set -euo pipefail

# None of git's repository variables may come from the caller, such as a hook.
# shellcheck disable=SC2046 # one variable name per word
unset $(git rev-parse --local-env-vars)

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/vendor-sync-check-mc-content.sh"
FAILED=0
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT

# Two module versions, as the cache holds after a bump, a LICENSE file that a
# public module shares, and an empty file.
MC_CACHE="$ROOT/modcache/github.com/united-manufacturing-hub/!management!console"
mkdir -p "$MC_CACHE/cryptolib@v0.0.1/sub" "$MC_CACHE/shared@v0.0.2"
echo "// placeholder-a" > "$MC_CACHE/cryptolib@v0.0.1/a.go"
echo "// placeholder-b" > "$MC_CACHE/cryptolib@v0.0.1/sub/b.go"
echo "// placeholder-c" > "$MC_CACHE/shared@v0.0.2/c.go"
echo "Apache License" > "$MC_CACHE/cryptolib@v0.0.1/LICENSE"
: > "$MC_CACHE/cryptolib@v0.0.1/empty.go"

check() {
  local name="$1" want="$2" got="$3"
  if [ "$want" = "$got" ]; then
    echo "ok   $name"
  else
    echo "FAIL $name: want '$want', got '$got'"
    FAILED=1
  fi
}

# Changes into a new umh-core directory with a vendor tree of one public file.
# Not in a repository, unless a case makes its parent one.
new_dir() {
  local dir
  dir="$(mktemp -d "$ROOT/case.XXXXXX")/umh-core"
  mkdir -p "$dir/vendor/example.com/dep"
  echo "# example.com/dep v1.0.0" > "$dir/vendor/modules.txt"
  echo "package dep" > "$dir/vendor/example.com/dep/d.go"
  cd "$dir"
}

run() {
  local rc=0
  GOMODCACHE="${1:-$ROOT/modcache}" "$SCRIPT" > "$ROOT/stdout" 2>&1 || rc=$?
  echo "$rc"
}

new_dir
check "a vendor tree without private content passes" "0" "$(run)"

new_dir
cp "$MC_CACHE/cryptolib@v0.0.1/a.go" vendor/example.com/dep/a.go
check "a private file under a public module's path is refused" "1" "$(run)"
check "the refusal says how many private files matched" "1" \
  "$(grep -c '^::error::the vendor tree has the content of 1 Management Console' "$ROOT/stdout")"
check "the output names no path" "0" "$(grep -c -e 'example.com' -e 'a.go' -e 'cryptolib' "$ROOT/stdout" || true)"
check "the output has none of the content" "0" "$(grep -c 'placeholder' "$ROOT/stdout" || true)"

new_dir
cp "$MC_CACHE/cryptolib@v0.0.1/sub/b.go" vendor/example.com/dep/notes.txt
check "a private file is refused whatever its name" "1" "$(run)"
check "by the content check" "1" "$(grep -c '^::error::the vendor tree has the content of 1' "$ROOT/stdout")"

new_dir
cp "$MC_CACHE/shared@v0.0.2/c.go" vendor/modules.txt
check "every ManagementConsole module counts, not only cryptolib" "1" "$(run)"
check "by the content check" "1" "$(grep -c '^::error::the vendor tree has the content of 1' "$ROOT/stdout")"

new_dir
cp "$MC_CACHE/cryptolib@v0.0.1/LICENSE" vendor/example.com/dep/LICENSE
check "a file that is not Go source in the cache does not count" "0" "$(run)"

new_dir
: > vendor/example.com/dep/empty.go
check "an empty file does not count" "0" "$(run)"

new_dir
check "a module cache without ManagementConsole Go files is refused" "1" "$(run "$ROOT/empty-cache")"
check "the refusal says so" "1" "$(grep -c 'module cache has no Management Console Go file' "$ROOT/stdout")"

# git reads relative paths from a repository's root, not from umh-core/.
new_dir
GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git init -q ..
cp "$MC_CACHE/cryptolib@v0.0.1/a.go" vendor/example.com/dep/a.go
check "a private file is refused in a subdirectory of a repository too" "1" "$(run)"
check "by the content check" "1" "$(grep -c '^::error::the vendor tree has the content of 1' "$ROOT/stdout")"

new_dir
rm -rf vendor
check "a missing vendor directory is refused" "1" "$(run)"
check "the refusal says so" "1" "$(grep -c '^::error::no vendor directory' "$ROOT/stdout")"

new_dir
rm -rf vendor/*
check "an empty vendor tree is refused" "1" "$(run)"
check "the refusal says so" "1" "$(grep -c '^::error::the vendor tree has no file' "$ROOT/stdout")"

exit "$FAILED"
