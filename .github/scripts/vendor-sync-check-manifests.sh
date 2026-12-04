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

# Fails unless go.mod, fsmv2/go.mod and go.work of the umh-core directory it
# runs in differ from those in $BASE only in their require, go and toolchain
# lines, and the go and toolchain lines are not lowered: setup-go installs the
# version they name, and that go runs with the read token.
#
# Renovate changes only those. Every other directive, such as replace or use,
# decides which source `go work vendor` copies into the vendor tree, so a
# change to one is refused before any go command downloads a module, and a
# human makes it.
#
# Env:  BASE  umh-core directory of the pull request's merge base (required)
#
# Runnable locally, from umh-core/:
#   git worktree add /tmp/base "$(git merge-base HEAD origin/staging)"
#   BASE=/tmp/base/umh-core ../.github/scripts/vendor-sync-check-manifests.sh

set -euo pipefail

: "${BASE:?BASE is required}"

head_dir="$PWD"
base_dir="$(cd "$BASE" && pwd)"

# Run go outside both modules, with the installed toolchain, so that neither
# go.mod nor go.work picks the go binary that reads them.
export GOTOOLCHAIN=local GOWORK=off
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
cd "$scratch"

# Prints the directives of manifest $2 in directory $1 that Renovate may not
# change, as sorted JSON. Fails if go cannot read the manifest.
# The caller runs it in an `if`, where set -e is off, hence the `|| return`.
fixed_part() {
  local json
  case "$2" in
    go.work) json="$(go work edit -json "$1/$2")" || return 1 ;;
    *) json="$(go mod edit -json "$1/$2")" || return 1 ;;
  esac
  jq -S 'del(.Require, .Go, .Toolchain)' <<< "$json" || return 1
}

# Prints the go and toolchain versions of manifest $2 in directory $1, one per
# line, without the go prefix of the toolchain.
versions() {
  local json
  case "$2" in
    go.work) json="$(go work edit -json "$1/$2")" || return 1 ;;
    *) json="$(go mod edit -json "$1/$2")" || return 1 ;;
  esac
  jq -r '(.Go // ""), ((.Toolchain // "") | ltrimstr("go"))' <<< "$json" || return 1
}

# True if version $2 is lower than version $1. An unset version is lowest.
lowered() {
  [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -1)" = "$2" ]
}

refused=0
for manifest in go.mod fsmv2/go.mod go.work; do
  if ! head_part="$(fixed_part "$head_dir" "$manifest")"; then
    echo "::error::cannot read ${manifest} of the pull request; refusing" >&2
    refused=1
    continue
  fi
  if ! base_part="$(fixed_part "$base_dir" "$manifest")"; then
    echo "::error::cannot read ${manifest} of the merge base; refusing" >&2
    refused=1
    continue
  fi
  if ! base_versions="$(versions "$base_dir" "$manifest")" ||
     ! head_versions="$(versions "$head_dir" "$manifest")"; then
    echo "::error::cannot read the go and toolchain lines of ${manifest}; refusing" >&2
    refused=1
    continue
  fi
  { read -r base_go; read -r base_toolchain || true; } <<< "$base_versions"
  { read -r head_go; read -r head_toolchain || true; } <<< "$head_versions"
  if lowered "$base_go" "$head_go" || lowered "$base_toolchain" "$head_toolchain"; then
    echo "::error::${manifest} lowers its go or toolchain line; refusing" >&2
    refused=1
  fi
  if [ "$head_part" != "$base_part" ]; then
    echo "::error::${manifest} changes more than require, go and toolchain; refusing. A human regenerates the vendor tree for this change." >&2
    diff <(printf '%s\n' "$base_part") <(printf '%s\n' "$head_part") >&2 || true
    refused=1
  fi
done

if [ "$refused" -ne 0 ]; then
  exit 1
fi
echo "go.mod, fsmv2/go.mod and go.work change only require, go and toolchain."
