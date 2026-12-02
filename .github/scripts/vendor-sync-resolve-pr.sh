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

# Writes the head branch and commit of pull request $NUMBER to $GITHUB_OUTPUT
# as ref= and sha=.
#
# Fails if the pull request's head is in a fork. The job's `if` lets every
# workflow_dispatch through, so only this stops a run on a fork's pull request.
# It would regenerate the fork's vendor tree with the Management Console read
# token, and push the result to this repository, not the fork.
#
# Env:  NUMBER             number of the pull request (required)
#       GITHUB_REPOSITORY  owner/name of this repository (required)
#       GITHUB_OUTPUT      file the step outputs go to (required)
#       GH_TOKEN           token gh reads the pull request with
#
# Runnable locally:
#   NUMBER=3010 GITHUB_REPOSITORY=united-manufacturing-hub/united-manufacturing-hub \
#     GITHUB_OUTPUT=/dev/stdout .github/scripts/vendor-sync-resolve-pr.sh

set -euo pipefail

: "${NUMBER:?NUMBER is required}"
: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}"
: "${GITHUB_OUTPUT:?GITHUB_OUTPUT is required}"

# A workflow_dispatch input can be any string, and it goes into an API path.
if ! [[ "$NUMBER" =~ ^[1-9][0-9]*$ ]]; then
  echo "::error::'${NUMBER}' is not a pull request number" >&2
  exit 1
fi

pr="$(gh api "repos/${GITHUB_REPOSITORY}/pulls/${NUMBER}" \
  --jq '[.head.ref, .head.sha, .head.repo.full_name] | @tsv')"
IFS=$'\t' read -r ref sha head_repo <<< "$pr"

if [ "$head_repo" != "$GITHUB_REPOSITORY" ]; then
  echo "::error::PR #${NUMBER} head is ${head_repo}, not ${GITHUB_REPOSITORY}; refusing" >&2
  exit 1
fi

echo "ref=${ref}" >> "$GITHUB_OUTPUT"
echo "sha=${sha}" >> "$GITHUB_OUTPUT"
echo "Regenerating go.sum and the vendor tree of PR #${NUMBER}: ${ref} @ ${sha}"
