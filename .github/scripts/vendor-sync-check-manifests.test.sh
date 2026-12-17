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

# Tests for vendor-sync-check-manifests.sh. Each case copies a base umh-core
# directory, changes its manifests with the commands in $1 and runs the script
# in the copy. Needs go.
#
# Runnable locally:
#   .github/scripts/vendor-sync-check-manifests.test.sh

set -euo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/vendor-sync-check-manifests.sh"
FAILED=0
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT

# The layout of umh-core: a root module that replaces fsmv2 with ./fsmv2, and
# a go.work that uses both.
mkdir -p "$ROOT/base/fsmv2"
cat > "$ROOT/base/go.mod" <<'EOF'
module example.com/root

go 1.21

require (
	example.com/dep v1.0.0
	example.com/root/fsmv2 v0.0.0
)

replace example.com/root/fsmv2 => ./fsmv2
EOF
cat > "$ROOT/base/fsmv2/go.mod" <<'EOF'
module example.com/root/fsmv2

go 1.21

require example.com/dep v1.0.0
EOF
cat > "$ROOT/base/go.work" <<'EOF'
go 1.21

use (
	.
	./fsmv2
)
EOF

check() {
  local name="$1" want="$2" got="$3"
  if [ "$want" = "$got" ]; then
    echo "ok   $name"
  else
    echo "FAIL $name: want '$want', got '$got'"
    FAILED=1
  fi
}

# Runs the script in a copy of the base, changed by the commands in $1; prints
# its exit code and keeps its output in $ROOT/stdout.
run() {
  local dir rc=0
  dir="$(mktemp -d "$ROOT/head.XXXXXX")"
  cp -R "$ROOT/base/." "$dir"
  if ! (
    set -e
    cd "$dir"
    export GOTOOLCHAIN=local GOWORK=off
    eval "$1"
  ); then
    echo setup-failed
    return
  fi
  (cd "$dir" && BASE="$ROOT/base" "$SCRIPT") > "$ROOT/stdout" 2>&1 || rc=$?
  echo "$rc"
}

check "unchanged manifests pass" "0" "$(run ':')"
check "a new version of a requirement passes" "0" "$(run 'go mod edit -require=example.com/dep@v1.2.0')"
check "a new requirement passes" "0" "$(run 'go mod edit -require=example.com/other@v1.0.0')"
check "a new requirement in fsmv2 passes" "0" "$(run 'cd fsmv2 && go mod edit -require=example.com/dep@v1.2.0')"
check "a new go line passes" "0" "$(run 'go mod edit -go=1.22 && go work edit -go=1.22 go.work')"
check "a new toolchain line passes" "0" "$(run 'go mod edit -toolchain=go1.22.1 && go work edit -toolchain=go1.22.1 go.work')"

check "a new replace in go.mod is refused" "1" "$(run 'go mod edit -replace=example.com/dep=./elsewhere')"
check "the refusal names go.mod" "1" "$(grep -c '::error::go.mod changes' "$ROOT/stdout")"
check "a changed replace in go.mod is refused" "1" "$(run 'go mod edit -replace=example.com/root/fsmv2=./other')"
check "a dropped replace in go.mod is refused" "1" "$(run 'go mod edit -dropreplace=example.com/root/fsmv2')"
check "a replace in fsmv2/go.mod is refused" "1" "$(run 'cd fsmv2 && go mod edit -replace=example.com/dep=../elsewhere')"
check "the refusal names fsmv2/go.mod" "1" "$(grep -c '::error::fsmv2/go.mod changes' "$ROOT/stdout")"
check "a renamed module is refused" "1" "$(run 'go mod edit -module=example.com/renamed')"
check "an exclude is refused" "1" "$(run 'go mod edit -exclude=example.com/dep@v1.1.0')"
check "a retract is refused" "1" "$(run 'go mod edit -retract=v1.0.0')"
check "a lowered go line is refused" "1" "$(run 'go mod edit -go=1.20')"
check "the refusal says so" "1" "$(grep -c '::error::go.mod lowers its go or toolchain line' "$ROOT/stdout")"
check "a lowered go line in go.work is refused" "1" "$(run 'go work edit -go=1.20 go.work')"
cp "$ROOT/base/go.mod" "$ROOT/go.mod.saved"
(cd "$ROOT/base" && GOTOOLCHAIN=local GOWORK=off go mod edit -toolchain=go1.21.5)
check "a lowered toolchain line is refused" "1" "$(run 'go mod edit -toolchain=go1.21.1')"
check "a dropped toolchain line is refused" "1" "$(run 'go mod edit -toolchain=none')"
check "a raised toolchain line passes" "0" "$(run 'go mod edit -toolchain=go1.22.0')"
mv "$ROOT/go.mod.saved" "$ROOT/base/go.mod"
check "a godebug line is refused" "1" "$(run 'go mod edit -godebug=default=go1.20')"
check "a tool line is refused" "1" "$(run 'go mod edit -go=1.24 -tool=example.com/dep/cmd')"
check "an ignore line is refused" "1" "$(run 'go mod edit -go=1.25 -ignore=./testdata')"

check "a replace in go.work is refused" "1" "$(run 'go work edit -replace=example.com/dep=./elsewhere go.work')"
check "the refusal names go.work" "1" "$(grep -c '::error::go.work changes' "$ROOT/stdout")"
check "a new use in go.work is refused" "1" "$(run 'mkdir other && go work edit -use=./other go.work')"
check "a dropped use in go.work is refused" "1" "$(run 'go work edit -dropuse=./fsmv2 go.work')"

check "a missing go.work is refused" "1" "$(run 'rm go.work')"
check "the refusal names go.work" "1" "$(grep -c '::error::cannot read go.work of the pull request' "$ROOT/stdout")"
check "a missing fsmv2/go.mod is refused" "1" "$(run 'rm fsmv2/go.mod')"
check "the refusal says it cannot read it" "1" "$(grep -c '::error::cannot read fsmv2/go.mod of the pull request' "$ROOT/stdout")"
mv "$ROOT/base/fsmv2/go.mod" "$ROOT/fsmv2.go.mod.saved"
check "a go.mod missing on both sides is refused" "1" "$(run ':')"
mv "$ROOT/fsmv2.go.mod.saved" "$ROOT/base/fsmv2/go.mod"
check "a go.mod go cannot parse is refused" "1" "$(run 'echo "not a go.mod" > go.mod')"
check "every manifest is checked, not only the first refused one" "2" \
  "$(run 'go mod edit -replace=example.com/dep=./a; go work edit -replace=example.com/dep=./b go.work' > /dev/null; grep -c '^::error::' "$ROOT/stdout")"

mv "$ROOT/base/go.work" "$ROOT/go.work.saved"
check "a base without go.work is refused" "1" "$(run "cp '$ROOT/go.work.saved' go.work")"
check "the refusal names the merge base" "1" "$(grep -c '::error::cannot read go.work of the merge base' "$ROOT/stdout")"
mv "$ROOT/go.work.saved" "$ROOT/base/go.work"

exit "$FAILED"
