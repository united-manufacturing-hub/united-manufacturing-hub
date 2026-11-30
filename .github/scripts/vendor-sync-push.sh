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

# Commits the regenerated go.mod, go.sum and vendor tree of the umh-core
# directory it runs in, and pushes the commit to $HEAD_REF. Does nothing if
# none of them changed.
#
# Env:  HEAD_REF           branch to push to (required)
#       PUSH_TOKEN         token that can push to this repository (required)
#       BOT_NAME           commit author name (required)
#       BOT_EMAIL          commit author email (required)
#       GITHUB_REPOSITORY  owner/name of this repository (required)
#
# Runnable locally, from umh-core/:
#   HEAD_REF=<branch> PUSH_TOKEN=<token> BOT_NAME=<name> BOT_EMAIL=<email> \
#     GITHUB_REPOSITORY=<owner/name> ../.github/scripts/vendor-sync-push.sh

set -euo pipefail

: "${HEAD_REF:?HEAD_REF is required}"
: "${PUSH_TOKEN:?PUSH_TOKEN is required}"
: "${BOT_NAME:?BOT_NAME is required}"
: "${BOT_EMAIL:?BOT_EMAIL is required}"
: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}"

paths=(go.mod go.sum go.work go.work.sum vendor/ fsmv2/go.mod fsmv2/go.sum)

git add -- "${paths[@]}"

# vendor-sync-check-mc-absent.sh checks the working tree; this checks what is
# staged.
if staged="$(git diff --cached --name-only | grep -i 'ManagementConsole')"; then
  echo "::error::a ManagementConsole path is staged; refusing to commit" >&2
  printf '%s\n' "$staged" >&2
  exit 1
fi

# Checks the index, not the working tree, so that new vendor files count too.
if git diff --cached --quiet; then
  echo "Vendor tree already consistent - nothing to push."
  exit 0
fi

# After checkout, only this step has the push token in its environment, so
# `make vet` does not. Mask the base64 form too: it works as a credential.
auth="$(printf 'x-access-token:%s' "$PUSH_TOKEN" | base64 | tr -d '\n')"
echo "::add-mask::${auth}"
export GIT_CONFIG_COUNT=1
export GIT_CONFIG_KEY_0="http.https://github.com/${GITHUB_REPOSITORY}.extraheader"
export GIT_CONFIG_VALUE_0="AUTHORIZATION: basic ${auth}"

export GIT_AUTHOR_NAME="$BOT_NAME" GIT_AUTHOR_EMAIL="$BOT_EMAIL"
export GIT_COMMITTER_NAME="$BOT_NAME" GIT_COMMITTER_EMAIL="$BOT_EMAIL"
git commit -q -m "[renovate]chore(deps): regenerate go.sum and vendor tree"
git push origin "HEAD:${HEAD_REF}"
echo "Pushed. CI now runs on the pushed commit."
