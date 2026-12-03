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

# Tests for vendor-sync-resolve-pr.sh, with a stand-in for gh.
#
# Runnable locally:
#   .github/scripts/vendor-sync-resolve-pr.test.sh

set -euo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/vendor-sync-resolve-pr.sh"
FAILED=0
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT

# Stand-in for gh: records its arguments and prints what the real
# `gh api --jq` would, for the pull request or for the comparison with its base
# branch, or fails if FAKE_GH_FAIL is set.
mkdir "$ROOT/bin"
cat > "$ROOT/bin/gh" <<'GH'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$FAKE_GH_ARGS"
if [ -n "${FAKE_GH_FAIL:-}" ]; then
  echo "HTTP 404: Not Found" >&2
  exit 1
fi
case "$2" in
  */compare/*) printf '%s\n' "$FAKE_BASE" ;;
  *) printf '%s\x1frenovate/all-deps\x1f%s\x1f%s\x1f%s\n' "$FAKE_STATE" "$FAKE_SHA" "$FAKE_HEAD_REPO" "$FAKE_BASE_REF" ;;
esac
GH
chmod +x "$ROOT/bin/gh"
export PATH="$ROOT/bin:$PATH"
export GITHUB_REPOSITORY=owner/repo BASE_BRANCH=staging
export FAKE_GH_ARGS="$ROOT/gh-args"
HEAD_SHA=1111111111111111111111111111111111111111
BASE_SHA=2222222222222222222222222222222222222222

# Runs the script for pull request $1 whose head is in repository $2. FAKE_*
# variables the caller sets replace the defaults. Prints its exit code and the
# step outputs it wrote.
run() {
  local rc=0
  : > "$ROOT/output"
  rm -f "$FAKE_GH_ARGS"
  NUMBER="$1" FAKE_HEAD_REPO="$2" GITHUB_OUTPUT="$ROOT/output" \
    FAKE_STATE="${FAKE_STATE:-open}" FAKE_SHA="${FAKE_SHA:-$HEAD_SHA}" \
    FAKE_BASE_REF="${FAKE_BASE_REF:-staging}" FAKE_BASE="${FAKE_BASE-$BASE_SHA}" \
    "$SCRIPT" > "$ROOT/stdout" 2>&1 || rc=$?
  printf '%s %s\n' "$rc" "$(tr '\n' ' ' < "$ROOT/output")"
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

check "a pull request from this repository resolves to its head and merge base" \
  "0 ref=renovate/all-deps sha=${HEAD_SHA} base=${BASE_SHA} " "$(run 42 owner/repo)"
check "it reads the pull request it was given, then where it branched off" \
  "api repos/owner/repo/pulls/42 --jq [.state, .head.ref, .head.sha, .head.repo.full_name, .base.ref] | map(. // \"\") | join(\"\\u001f\")|api repos/owner/repo/compare/staging...${HEAD_SHA} --jq .merge_base_commit.sha" \
  "$(paste -sd '|' - < "$FAKE_GH_ARGS")"
check "a pull request from a fork is refused" "1 " "$(run 42 someone/repo)"
check "a refused pull request is not compared" "1" "$(run 42 someone/repo > /dev/null; wc -l < "$FAKE_GH_ARGS" | tr -d ' ')"
check "a pull request whose fork was deleted is refused" "1 " "$(run 42 '')"
check "the fork check refuses it, not a later one" "1" "$(grep -c 'head is , not owner/repo' "$ROOT/stdout")"
check "a closed pull request is refused" "1 " "$(FAKE_STATE=closed run 42 owner/repo)"
check "a pull request on another base branch is refused" "1 " "$(FAKE_BASE_REF=feature run 42 owner/repo)"
check "a head that is not a commit is refused" "1 " "$(FAKE_SHA=abc123 run 42 owner/repo)"
check "a missing merge base is refused" "1 " "$(FAKE_BASE='' run 42 owner/repo)"
check "a merge base that is not a commit is refused" "1 " "$(FAKE_BASE=null run 42 owner/repo)"
check "a number with a path in it is refused before gh runs" \
  "1  no-gh" "$(run '42/../../x' owner/repo) $([ -e "$FAKE_GH_ARGS" ] || echo no-gh)"
check "an empty number is refused" "1 " "$(run '' owner/repo)"
check "a gh failure fails the script" "1 " "$(FAKE_GH_FAIL=1 run 42 owner/repo)"

exit "$FAILED"
