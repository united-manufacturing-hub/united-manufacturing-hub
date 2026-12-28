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

# The fixed identity the vendor sync pushes as:
# 357304046+umh-release-bot[bot]@users.noreply.github.com. It must NOT be
# listed in gitIgnoredAuthors in renovate.json5; see the comment there for why.
SLUG="umh-release-bot"
ID="357304046"
EMAIL="${ID}+${SLUG}[bot]@users.noreply.github.com"

# Stand-in for gh: prints the bot user's id if asked for $SLUG[bot].
# STUB_ID overrides what the lookup returns, for the failure cases.
mkdir "$ROOT/bin"
cat > "$ROOT/bin/gh" <<EOF
#!/usr/bin/env bash
[ "\$*" = "api /users/${SLUG}%5Bbot%5D --jq .id" ] || exit 1
echo "\${STUB_ID:-${ID}}"
EOF
chmod +x "$ROOT/bin/gh"

rc=0
PATH="$ROOT/bin:$PATH" SLUG="$SLUG" GITHUB_OUTPUT="$ROOT/output" \
  "$SCRIPT_DIR/vendor-sync-bot-identity.sh" || rc=$?

# gitIgnoredAuthors must not appear in renovate.json5 as a property name,
# quoted or unquoted, whatever value it carries (globs and regexes
# included): the vendor-sync bot's commit must count as a foreign commit so
# Renovate pushes nothing further to the branch. Full-line comments are
# stripped first: the rule comment in the file names gitIgnoredAuthors
# followed by a colon, and comment-only references must not fail the check.
# The second grep requires the colon of an assignment, so a mere mention in
# a value does not fail it either. grep -c exits 1 when it finds nothing;
# || true keeps that from failing this script under set -e however the
# result is used, so no match passes.
check "renovate.json5 sets no gitIgnoredAuthors" "0" \
  "$(grep -vE '^[[:space:]]*//' "$SCRIPT_DIR/../../renovate.json5" \
    | grep -cE "[\"']?gitIgnoredAuthors[\"']?[[:space:]]*:" || true)"
check "the script succeeds" "0" "$rc"
check "the name is the App's bot user" "name=${SLUG}[bot]" "$(sed -n 1p "$ROOT/output")"
check "the email is the App's bot user" "email=${EMAIL}" "$(sed -n 2p "$ROOT/output")"

# A 200 reply without an id makes gh print null; the script must abort instead
# of composing a broken email.
rc=0
PATH="$ROOT/bin:$PATH" SLUG="$SLUG" GITHUB_OUTPUT="$ROOT/output" STUB_ID="null" \
  "$SCRIPT_DIR/vendor-sync-bot-identity.sh" || rc=$?
check "a non-numeric bot user id aborts the script" "1" "$rc"

exit "$FAILED"
