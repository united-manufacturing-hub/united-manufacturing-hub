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

# Tests for vendor-sync-push.sh. Each case writes a patch, clones a throwaway
# repository that stands in for origin and runs the script in the clone's
# umh-core/.
#
# Runnable locally:
#   .github/scripts/vendor-sync-push.test.sh

set -euo pipefail

# None of git's repository variables may come from the caller, such as a hook.
# shellcheck disable=SC2046 # one variable name per word
unset $(git rev-parse --local-env-vars)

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

# Writes the staged changes of a scratch clone, made by the commands in $1, to
# $ROOT/patch, as vendor-sync-diff.sh does. Takes any change, so a test can
# write a patch that vendor-sync-diff.sh would not.
make_patch() {
  local dir
  dir="$(mktemp -d "$ROOT/scratch.XXXXXX")"
  git clone -q -b renovate/all-deps "$ROOT/origin.git" "$dir"
  (cd "$dir/umh-core" && eval "$1" && git add -A -f . .. && git diff --cached --binary > "$ROOT/patch")
}

run() {
  local rc=0
  PATCH="$ROOT/patch" HEAD_REF=renovate/all-deps PUSH_TOKEN=secret \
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

: > "$ROOT/patch"
new_clone
check "an empty patch pushes nothing" "0 $START" "$(run) $(origin_head)"
check "an empty patch says so" "1" "$(grep -c 'nothing to push' "$ROOT/stdout")"

make_patch 'echo new > go.sum'
new_clone
echo changed > go.mod
git add go.mod
check "a change staged before the script runs is refused, even to a regenerated file" "1 $START" "$(run) $(origin_head)"
check "the refusal names the staged file" "1" "$(grep -c '^umh-core/go.mod$' "$ROOT/stdout")"

make_patch 'echo new > go.sum; mkdir -p vendor/example.com/dep; echo "package dep" > vendor/example.com/dep/d.go'
new_clone
echo changed > main.go
check "the patch is pushed" "0" "$(run)"
check "the pushed commit is on top of the branch" "$START" "$(git --git-dir="$ROOT/origin.git" rev-parse renovate/all-deps^)"
check "the pushed commit has only the patch's files, new vendor files included" \
  "umh-core/go.sum|umh-core/vendor/example.com/dep/d.go" \
  "$(git --git-dir="$ROOT/origin.git" diff --name-only renovate/all-deps^ renovate/all-deps | paste -sd '|' -)"
check "the pushed commit's author and committer are the bot" \
  "umh-release-bot[bot] <1+umh-release-bot[bot]@users.noreply.github.com>|umh-release-bot[bot] <1+umh-release-bot[bot]@users.noreply.github.com>" \
  "$(git --git-dir="$ROOT/origin.git" log -1 --format='%an <%ae>|%cn <%ce>' renovate/all-deps)"
check "the base64 form of the token is masked" "::add-mask::$(printf 'x-access-token:secret' | base64)" \
  "$(grep '::add-mask::' "$ROOT/stdout")"

START="$(origin_head)"
make_patch 'echo new > go.sum; echo evil > main.go'
new_clone
check "a patch that changes a file in umh-core/ that is not regenerated is refused" "1 $START" "$(run) $(origin_head)"
check "the refusal names the file" "1" "$(grep -c '^umh-core/main.go$' "$ROOT/stdout")"
check "nothing is committed" "$START" "$(git rev-parse HEAD)"

make_patch 'echo new > go.sum; mkdir -p ../.github/scripts; echo evil > ../.github/scripts/x.sh'
new_clone
check "a patch that changes a file outside umh-core/ is refused" "1 $START" "$(run) $(origin_head)"
check "the refusal names the file" "1" "$(grep -c '^.github/scripts/x.sh$' "$ROOT/stdout")"

make_patch 'rm go.mod; mkdir go.mod; echo evil > go.mod/x.go'
new_clone
check "a patch that puts a file under a directory named like a regenerated file is refused" "1 $START" "$(run) $(origin_head)"
check "the refusal names the file" "1" "$(grep -c '^umh-core/go.mod/x.go$' "$ROOT/stdout")"

make_patch 'mkdir -p vendor/example.com/dep; git mv main.go vendor/example.com/dep/main.go'
new_clone
check "a patch that renames a file that is not regenerated into vendor/ is refused" "1 $START" "$(run) $(origin_head)"
check "the refusal names the rename source" "1" "$(grep -c '^umh-core/main.go$' "$ROOT/stdout")"

make_patch 'mkdir -p pkg/vendor; echo evil > pkg/vendor/x.go'
new_clone
check "a vendor/ directory other than umh-core/vendor/ is refused" "1 $START" "$(run) $(origin_head)"

make_patch 'mkdir -p pkg/x; echo evil > pkg/x/go.sum'
new_clone
check "a go.sum other than the regenerated ones is refused" "1 $START" "$(run) $(origin_head)"

make_patch 'mkdir -p pkg/ManagementConsole/cryptolib; echo "package cryptolib" > pkg/ManagementConsole/cryptolib/c.go'
new_clone
check "a ManagementConsole path outside vendor/ is refused" "1 $START" "$(run) $(origin_head)"
check "the refusal names no private path" "0" "$(grep -c 'cryptolib' "$ROOT/stdout" || true)"

make_patch "echo new > go.sum; mkdir -p $MC/cryptolib; echo 'package cryptolib' > $MC/cryptolib/c.go"
new_clone
check "a patch that adds a Management Console path is refused" "1 $START" "$(run) $(origin_head)"
check "the refusal counts the path and names none" "1 0" \
  "$(grep -c '^::error::1 ManagementConsole path(s) are staged' "$ROOT/stdout") $(grep -c 'cryptolib' "$ROOT/stdout" || true)"

make_patch 'mkdir -p vendor/github.com/united-manufacturing-hub/managementconsole; echo x > vendor/github.com/united-manufacturing-hub/managementconsole/x.go'
new_clone
check "the Management Console check ignores case" "1 $START" "$(run) $(origin_head)"

exit "$FAILED"
