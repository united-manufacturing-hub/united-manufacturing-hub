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

# Writes the head branch and commit of pull request $NUMBER, and the commit
# where it branched off $BASE_BRANCH, to $GITHUB_OUTPUT as ref=, sha= and
# base=.
#
# Fails, and the job then creates no token, unless the pull request is open,
# its head is in this repository and it targets $BASE_BRANCH. A pull request
# from a fork would get its vendor tree regenerated with the Management
# Console read token and pushed to this repository. On a workflow_dispatch,
# only this checks it. On a pull_request, GitHub gives a fork's run no secrets,
# and the job's `if` skips it.
#
# Env:  NUMBER             number of the pull request (required)
#       BASE_BRANCH        branch the pull request must target (required)
#       GITHUB_REPOSITORY  owner/name of this repository (required)
#       GITHUB_OUTPUT      file the step outputs go to (required)
#       GH_TOKEN           token gh reads the pull request with
#
# Runnable locally:
#   NUMBER=3010 BASE_BRANCH=staging \
#     GITHUB_REPOSITORY=united-manufacturing-hub/united-manufacturing-hub \
#     GITHUB_OUTPUT=/dev/stdout .github/scripts/vendor-sync-resolve-pr.sh

set -euo pipefail

: "${NUMBER:?NUMBER is required}"
: "${BASE_BRANCH:?BASE_BRANCH is required}"
: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}"
: "${GITHUB_OUTPUT:?GITHUB_OUTPUT is required}"

# A workflow_dispatch input can be any string, and it goes into an API path.
if ! [[ "$NUMBER" =~ ^[1-9][0-9]*$ ]]; then
  echo "::error::'${NUMBER}' is not a pull request number" >&2
  exit 1
fi

# Separated by the unit separator, not a tab: read collapses empty fields
# between whitespace separators, such as the head repository of a deleted fork.
pr="$(gh api "repos/${GITHUB_REPOSITORY}/pulls/${NUMBER}" \
  --jq '[.state, .head.ref, .head.sha, .head.repo.full_name, .base.ref] | map(. // "") | join("\u001f")')"
IFS=$'\x1f' read -r state ref sha head_repo base_ref <<< "$pr"

if [ "$head_repo" != "$GITHUB_REPOSITORY" ]; then
  echo "::error::PR #${NUMBER} head is ${head_repo}, not ${GITHUB_REPOSITORY}; refusing" >&2
  exit 1
fi
if [ "$state" != open ]; then
  echo "::error::PR #${NUMBER} is ${state}, not open; refusing" >&2
  exit 1
fi
if [ "$base_ref" != "$BASE_BRANCH" ]; then
  echo "::error::PR #${NUMBER} targets ${base_ref}, not ${BASE_BRANCH}; refusing" >&2
  exit 1
fi
if ! [[ "$sha" =~ ^[0-9a-f]{40}$ ]]; then
  echo "::error::PR #${NUMBER} head '${sha}' is not a commit; refusing" >&2
  exit 1
fi

# The manifests are compared with this commit, not with the tip of
# $BASE_BRANCH, so that a later change on $BASE_BRANCH does not count as the
# pull request's.
base="$(gh api "repos/${GITHUB_REPOSITORY}/compare/${BASE_BRANCH}...${sha}" \
  --jq '.merge_base_commit.sha')"
if ! [[ "$base" =~ ^[0-9a-f]{40}$ ]]; then
  echo "::error::cannot find where PR #${NUMBER} branched off ${BASE_BRANCH}; refusing" >&2
  exit 1
fi

{
  echo "ref=${ref}"
  echo "sha=${sha}"
  echo "base=${base}"
} >> "$GITHUB_OUTPUT"
echo "Regenerating go.sum and the vendor tree of PR #${NUMBER}: ${ref} @ ${sha}, branched off ${BASE_BRANCH} @ ${base}"
