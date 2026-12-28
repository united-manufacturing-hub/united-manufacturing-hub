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

# Tests for vendor-sync-bot-identity.sh, with a stand-in for gh.
#
# Runnable locally:
#   .github/scripts/vendor-sync-bot-identity.test.sh

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FAILED=0
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT

check() {
  local name="$1" want="$2" got="$3"
  if [ "$want" = "$got" ]; then
    echo "ok   $name"
  else
    echo "FAIL $name: want '$want', got '$got'"
    FAILED=1
  fi
}

# The identity the vendor sync pushes as, e.g.
# 357304046+umh-release-bot[bot]@users.noreply.github.com. It must NOT be
# listed in gitIgnoredAuthors in renovate.json5: its commit has to count as a
# foreign commit so Renovate leaves the branch alone.
SLUG="umh-release-bot"
ID="357304046"
EMAIL="${ID}+${SLUG}[bot]@users.noreply.github.com"

# Stand-in for gh: prints the bot user's id if asked for $SLUG[bot].
mkdir "$ROOT/bin"
cat > "$ROOT/bin/gh" <<EOF
#!/usr/bin/env bash
[ "\$*" = "api /users/${SLUG}%5Bbot%5D --jq .id" ] || exit 1
echo ${ID}
EOF
chmod +x "$ROOT/bin/gh"

rc=0
PATH="$ROOT/bin:$PATH" SLUG="$SLUG" GITHUB_OUTPUT="$ROOT/output" \
  "$SCRIPT_DIR/vendor-sync-bot-identity.sh" || rc=$?

# grep -c exits 1 when it finds nothing, which would kill this script under
# set -e, so a missing email must count as success here.
check "renovate.json5 ignores no bot identity" "0" \
  "$(grep -c -o '"[0-9]*+[a-z-]*\[bot\]@users.noreply.github.com"' \
    "$SCRIPT_DIR/../../renovate.json5" || true)"
check "the script succeeds" "0" "$rc"
check "the name is the App's bot user" "name=${SLUG}[bot]" "$(sed -n 1p "$ROOT/output")"
check "the email is the App's bot user" "email=${EMAIL}" "$(sed -n 2p "$ROOT/output")"

exit "$FAILED"
