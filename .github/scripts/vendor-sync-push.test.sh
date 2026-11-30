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

# Tests for vendor-sync-push.sh. Each case clones a throwaway repository that
# stands in for origin, changes the clone and runs the script in its umh-core/.
#
# Runnable locally:
#   .github/scripts/vendor-sync-push.test.sh

set -euo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/vendor-sync-push.sh"
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
FAILED=0
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT
MC=vendor/github.com/united-manufacturing-hub/ManagementConsole

# origin: a bare repository with a renovate branch that has every file the
# script commits, and the ignore rule of umh-core/.gitignore.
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
  git branch renovate/all-deps
)
git clone -q --bare "$ROOT/seed" "$ROOT/origin.git"

# Clones origin's renovate branch and changes into the clone's umh-core/.
new_clone() {
  local dir
  dir="$(mktemp -d "$ROOT/clone.XXXXXX")"
  git clone -q -b renovate/all-deps "$ROOT/origin.git" "$dir"
  cd "$dir/umh-core"
}

run() {
  local rc=0
  HEAD_REF=renovate/all-deps PUSH_TOKEN=secret \
    BOT_NAME='umh-release-bot[bot]' BOT_EMAIL='1+umh-release-bot[bot]@users.noreply.github.com' \
    GITHUB_REPOSITORY=owner/repo "$SCRIPT" > "$ROOT/stdout" 2>&1 || rc=$?
  echo "$rc"
}

origin_head() {
  git --git-dir="$ROOT/origin.git" rev-parse renovate/all-deps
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

START="$(origin_head)"

new_clone
check "no changes push nothing" "0 $START" "$(run) $(origin_head)"
check "no changes say so" "1" "$(grep -c 'nothing to push' "$ROOT/stdout")"

new_clone
echo changed > main.go
check "a change outside the regenerated files pushes nothing" "0 $START" "$(run) $(origin_head)"

new_clone
echo new > go.sum
mkdir -p vendor/example.com/dep "$MC/cryptolib"
echo "package dep" > vendor/example.com/dep/d.go
echo "package cryptolib" > "$MC/cryptolib/c.go"
echo changed > main.go
check "regenerated files are pushed" "0" "$(run)"
check "the pushed commit is on top of the branch" "$START" "$(git --git-dir="$ROOT/origin.git" rev-parse renovate/all-deps^)"
check "the pushed commit has only the regenerated files" \
  "umh-core/go.sum|umh-core/vendor/example.com/dep/d.go" \
  "$(git --git-dir="$ROOT/origin.git" diff --name-only renovate/all-deps^ renovate/all-deps | paste -sd '|')"
check "the pushed commit's author and committer are the bot" \
  "umh-release-bot[bot] <1+umh-release-bot[bot]@users.noreply.github.com>|umh-release-bot[bot] <1+umh-release-bot[bot]@users.noreply.github.com>" \
  "$(git --git-dir="$ROOT/origin.git" log -1 --format='%an <%ae>|%cn <%ce>' renovate/all-deps)"
check "the base64 form of the token is masked" "::add-mask::$(printf 'x-access-token:secret' | base64)" \
  "$(grep '::add-mask::' "$ROOT/stdout")"

START="$(origin_head)"
new_clone
mkdir -p vendor/example.com/new
echo "package new" > vendor/example.com/new/n.go
check "a new vendor file alone is pushed" "0 umh-core/vendor/example.com/new/n.go" \
  "$(run) $(git --git-dir="$ROOT/origin.git" diff --name-only "$START" renovate/all-deps)"

START="$(origin_head)"
new_clone
echo "" > .gitignore
mkdir -p "$MC/cryptolib"
echo "package cryptolib" > "$MC/cryptolib/c.go"
echo newer > go.sum
check "a staged Management Console path is refused and nothing is pushed" "1 $START" "$(run) $(origin_head)"
check "the refusal names the staged path" "1" "$(grep -c "^umh-core/${MC}/cryptolib/c.go$" "$ROOT/stdout")"
check "nothing is committed" "$START" "$(git rev-parse HEAD)"

new_clone
echo "" > .gitignore
mkdir -p vendor/github.com/united-manufacturing-hub/managementconsole
echo x > vendor/github.com/united-manufacturing-hub/managementconsole/x.go
check "the staged check ignores case" "1 $START" "$(run) $(origin_head)"

exit "$FAILED"
