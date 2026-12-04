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

# Writes the regenerated go.mod, go.sum and vendor files of the umh-core
# directory it runs in to $PATCH as a binary patch, and changed=true or
# changed=false to $GITHUB_OUTPUT.
#
# Before it writes anything, vendor-sync-check-mc-content.sh refuses a vendor
# tree that has Management Console Go source under any path, because the patch
# is uploaded as an artifact, which anyone can download.
#
# The push job applies the patch. It runs in another job, so that the push
# token is never on the runner that held the Management Console source, and it
# checks the patch again before it commits it.
#
# Env:  PATCH          file the patch goes to (required)
#       GITHUB_OUTPUT  file the step outputs go to (required)
#       GOMODCACHE     module cache (default: go env GOMODCACHE)
#
# Runnable locally, from umh-core/, after vendor-sync-regenerate.sh:
#   PATCH=/tmp/vendor-sync.patch GITHUB_OUTPUT=/dev/stdout ../.github/scripts/vendor-sync-diff.sh

set -euo pipefail

: "${PATCH:?PATCH is required}"
: "${GITHUB_OUTPUT:?GITHUB_OUTPUT is required}"

# shellcheck source=SCRIPTDIR/vendor-sync-lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/vendor-sync-lib.sh"

# Nothing is written to $PATCH unless this passes.
rm -f "$PATCH"
"$(dirname "${BASH_SOURCE[0]}")/vendor-sync-check-mc-content.sh"

# Staging first makes new vendor files part of the patch.
git add -- "${VENDOR_SYNC_PATHS[@]}"
# The patch is uploaded as an artifact, which anyone can download.
vendor_sync_refuse_staged_mc

git diff --cached --binary -- "${VENDOR_SYNC_PATHS[@]}" > "$PATCH"
if [ -s "$PATCH" ]; then
  echo "changed=true" >> "$GITHUB_OUTPUT"
else
  echo "changed=false" >> "$GITHUB_OUTPUT"
  echo "Vendor tree already consistent - nothing to push."
fi
