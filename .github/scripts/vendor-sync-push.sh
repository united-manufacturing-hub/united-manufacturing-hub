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

# Applies $PATCH, written by vendor-sync-diff.sh, to the umh-core directory it
# runs in, commits it and pushes the commit to $HEAD_REF.
#
# The patch comes from another job, as an artifact. This refuses it if it
# changes anything but the regenerated files or adds a ManagementConsole path,
# so that a patch that job did not write cannot push anything else.
#
# Env:  PATCH              patch to apply (required)
#       HEAD_REF           branch to push to (required)
#       PUSH_TOKEN         token that can push to this repository (required)
#       BOT_NAME           commit author name (required)
#       BOT_EMAIL          commit author email (required)
#       GITHUB_REPOSITORY  owner/name of this repository (required)
#
# Runnable locally, from umh-core/ of a clean checkout of the commit the patch
# was made from. Not the checkout vendor-sync-diff.sh ran in: that one has the
# patch staged, and the script refuses a staged index.
#   PATCH=/tmp/vendor-sync.patch HEAD_REF=<branch> PUSH_TOKEN=<token> \
#     BOT_NAME=<name> BOT_EMAIL=<email> GITHUB_REPOSITORY=<owner/name> \
#     ../.github/scripts/vendor-sync-push.sh

set -euo pipefail

: "${PATCH:?PATCH is required}"
: "${HEAD_REF:?HEAD_REF is required}"
: "${PUSH_TOKEN:?PUSH_TOKEN is required}"
: "${BOT_NAME:?BOT_NAME is required}"
: "${BOT_EMAIL:?BOT_EMAIL is required}"
: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}"

# shellcheck source=SCRIPTDIR/vendor-sync-lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/vendor-sync-lib.sh"

# git commit commits the whole index, so anything staged before would go in.
if ! git diff --cached --quiet; then
  echo "::error::the index already has staged changes; refusing to commit them" >&2
  git diff --cached --name-only | grep -vi 'ManagementConsole' >&2 || true
  exit 1
fi

if [ ! -s "$PATCH" ]; then
  echo "Vendor tree already consistent - nothing to push."
  exit 0
fi

# From the root, so that a patch that changes files outside umh-core/ applies
# and is refused below, instead of being skipped in silence.
patch="$(realpath "$PATCH")"
git -C "$(git rev-parse --show-toplevel)" apply --index --binary "$patch"

# Compared by name, not with pathspecs: the pathspec go.mod also matches
# go.mod/x.go. --no-renames lists the source of a rename too, so a patch
# cannot move main.go into vendor/.
prefix="$(git rev-parse --show-prefix)"
regenerated() {
  local p
  for p in "${VENDOR_SYNC_PATHS[@]}"; do
    case "$p" in
      */) [[ "$1" == "${prefix}${p}"* ]] && return 0 ;;
      *) [[ "$1" == "${prefix}${p}" ]] && return 0 ;;
    esac
  done
  return 1
}
# First, so that the list of refused files below never names a private path.
vendor_sync_refuse_staged_mc

names="$(git diff --cached --no-renames --name-only)"
mapfile -t files <<< "$names"
outside=""
for f in "${files[@]}"; do
  regenerated "$f" || outside+="${f}"$'\n'
done
if [ -n "$outside" ]; then
  echo "::error::the patch changes files that are not regenerated; refusing to commit" >&2
  printf '%s' "$outside" >&2
  exit 1
fi

# Mask the base64 form too: it works as a credential.
auth="$(printf 'x-access-token:%s' "$PUSH_TOKEN" | base64 | tr -d '\n')"
echo "::add-mask::${auth}"
export GIT_CONFIG_COUNT=1
export GIT_CONFIG_KEY_0="http.https://github.com/${GITHUB_REPOSITORY}.extraheader"
export GIT_CONFIG_VALUE_0="AUTHORIZATION: basic ${auth}"

export GIT_AUTHOR_NAME="$BOT_NAME" GIT_AUTHOR_EMAIL="$BOT_EMAIL"
export GIT_COMMITTER_NAME="$BOT_NAME" GIT_COMMITTER_EMAIL="$BOT_EMAIL"
git commit -q -m "[renovate]chore(deps): regenerate go.sum and vendor tree"
git push origin "HEAD:refs/heads/${HEAD_REF}"
echo "Pushed. CI now runs on the pushed commit."
