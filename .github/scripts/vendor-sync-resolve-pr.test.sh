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

# Stand-in for gh: records its arguments and prints the pull request's head
# as the real `gh api --jq` would, or fails if FAKE_GH_FAIL is set.
mkdir "$ROOT/bin"
cat > "$ROOT/bin/gh" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" > "$FAKE_GH_ARGS"
if [ -n "${FAKE_GH_FAIL:-}" ]; then
  echo "HTTP 404: Not Found" >&2
  exit 1
fi
printf 'renovate/all-deps\tabc123\t%s\n' "$FAKE_HEAD_REPO"
EOF
chmod +x "$ROOT/bin/gh"
export PATH="$ROOT/bin:$PATH"
export GITHUB_REPOSITORY=owner/repo
export FAKE_GH_ARGS="$ROOT/gh-args"

# Runs the script for pull request $1 whose head is in repository $2; prints
# its exit code and the step outputs it wrote.
run() {
  local rc=0
  : > "$ROOT/output"
  rm -f "$FAKE_GH_ARGS"
  NUMBER="$1" FAKE_HEAD_REPO="$2" GITHUB_OUTPUT="$ROOT/output" \
    "$SCRIPT" > /dev/null 2>&1 || rc=$?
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

check "a pull request from this repository resolves to its head" \
  "0 ref=renovate/all-deps sha=abc123 " "$(run 42 owner/repo)"
check "it reads the pull request it was given" \
  "api repos/owner/repo/pulls/42 --jq [.head.ref, .head.sha, .head.repo.full_name] | @tsv" \
  "$(cat "$FAKE_GH_ARGS")"
check "a pull request from a fork is refused" "1 " "$(run 42 someone/repo)"
check "a pull request whose fork was deleted is refused" "1 " "$(run 42 '')"
check "a number with a path in it is refused before gh runs" \
  "1  no-gh" "$(run '42/../../x' owner/repo) $([ -e "$FAKE_GH_ARGS" ] || echo no-gh)"
check "an empty number is refused" "1 " "$(run '' owner/repo)"
check "a gh failure fails the script" "1 " "$(FAKE_GH_FAIL=1 run 42 owner/repo)"

exit "$FAILED"
