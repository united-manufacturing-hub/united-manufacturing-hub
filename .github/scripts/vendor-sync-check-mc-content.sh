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

# Fails if a file in the vendor tree of the umh-core directory it runs in has
# the same content as a Go file of a ManagementConsole module in the module
# cache, whatever its path.
#
# The path checks in vendor-sync-check-mc-absent.sh and vendor-sync-lib.sh
# catch the source where Go puts it. This catches its Go files under any other
# path: go copies source into the vendor tree byte for byte. It compares Go
# files only, so that a LICENSE file a public module shares does not count,
# and skips empty files, because every empty file matches. It compares with the
# versions in the module cache, which are those the regeneration downloaded.
#
# On a match it prints only how many files matched, because the job log is
# public. Find them by running it locally.
#
# Fails, too, if the module cache has no ManagementConsole Go file, because
# then the regeneration did not download what this compares against, or if the
# vendor tree is empty.
#
# Env:  GOMODCACHE  module cache (default: go env GOMODCACHE)
#
# Runnable locally, from umh-core/, after vendor-sync-regenerate.sh:
#   ../.github/scripts/vendor-sync-check-mc-content.sh

set -euo pipefail

export GOTOOLCHAIN=local
modcache="${GOMODCACHE:-$(go env GOMODCACHE)}"
# The module cache escapes upper-case letters as ! and the lower-case letter.
mc_cache="${modcache}/github.com/united-manufacturing-hub/!management!console"

if [ ! -d vendor ]; then
  echo "::error::no vendor directory in $(pwd); refusing" >&2
  exit 1
fi

# A failing find or git fails the assignment, and so the script.
private_hashes=""
if [ -d "$mc_cache" ]; then
  private_hashes="$(find "$mc_cache" -type f -name '*.go' ! -empty \
    -exec git hash-object --no-filters -- {} + | sort -u)"
fi
if [ -z "$private_hashes" ]; then
  echo "::error::the module cache has no Management Console Go file to compare the vendor tree with; refusing" >&2
  exit 1
fi
vendor_hashes="$(find "$(pwd)/vendor" -type f ! -empty \
  -exec git hash-object --no-filters -- {} + | sort)"
if [ -z "$vendor_hashes" ]; then
  echo "::error::the vendor tree has no file to compare; refusing" >&2
  exit 1
fi

matches="$(comm -12 <(printf '%s\n' "$private_hashes") <(printf '%s\n' "$vendor_hashes") | wc -l | tr -d ' ')"

if [ "$matches" -ne 0 ]; then
  echo "::error::the vendor tree has the content of ${matches} Management Console source file(s); refusing to write a patch" >&2
  exit 1
fi
echo "No vendor file has the content of Management Console source."
