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

# Writes the git identity of the GitHub App $SLUG to $GITHUB_OUTPUT as name=
# and email=.
#
# The email must NOT be listed in gitIgnoredAuthors in renovate.json5:
# commits pushed with it must count as foreign, so Renovate pushes nothing
# further to the branch. See the comment in renovate.json5 for why.
#
# Env:  SLUG           slug of the GitHub App, e.g. umh-release-bot (required)
#       GITHUB_OUTPUT  file the step outputs go to (required)
#       GH_TOKEN       token gh looks up the App's bot user with
#
# Runnable locally:
#   SLUG=umh-release-bot GITHUB_OUTPUT=/dev/stdout .github/scripts/vendor-sync-bot-identity.sh

set -euo pipefail

: "${SLUG:?SLUG is required}"
: "${GITHUB_OUTPUT:?GITHUB_OUTPUT is required}"

id="$(gh api "/users/${SLUG}%5Bbot%5D" --jq .id)"
case "$id" in
  '' | *[!0-9]*)
    echo "::error::unexpected bot user id: $id" >&2
    exit 1
    ;;
esac
echo "name=${SLUG}[bot]" >> "$GITHUB_OUTPUT"
echo "email=${id}+${SLUG}[bot]@users.noreply.github.com" >> "$GITHUB_OUTPUT"
