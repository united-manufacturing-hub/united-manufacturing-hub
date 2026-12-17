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

# Regenerates go.sum and the vendor tree of the umh-core directory it runs in,
# then deletes the Management Console source from the vendor tree.
#
# The one place that strips the Management Console source: the workflow and
# the Makefile targets update-go-dependencies and bump-managementconsole all
# run this.
#
# Env:  MC_READ_TOKEN  token that can read the ManagementConsole repository.
#                      Without it, git uses your own credentials. Required in
#                      CI, where there are none.
#
# Runnable locally, from umh-core/:
#   ../.github/scripts/vendor-sync-regenerate.sh

set -euo pipefail

MC_MODULE=github.com/united-manufacturing-hub/ManagementConsole

if [ -z "${MC_READ_TOKEN:-}" ] && [ "${CI:-}" = true ]; then
  echo "::error::MC_READ_TOKEN is required in CI" >&2
  exit 1
fi

# In CI, the Go that is installed, not one a toolchain line in go.mod
# downloads. Locally, go may switch toolchains as usual.
if [ "${CI:-}" = true ]; then
  export GOTOOLCHAIN=local
fi
export GOPRIVATE="${GOPRIVATE:+${GOPRIVATE},}${MC_MODULE}"

if [ -n "${MC_READ_TOKEN:-}" ]; then
  # Mask the base64 form too: it works as a credential. Only in Actions:
  # elsewhere the line would print it.
  auth="$(printf 'x-access-token:%s' "$MC_READ_TOKEN" | base64 | tr -d '\n')"
  if [ "${GITHUB_ACTIONS:-}" = true ]; then
    echo "::add-mask::${auth}"
  fi
  # As in umh-core/Dockerfile: git sends the token only to the
  # ManagementConsole repository.
  export GIT_TERMINAL_PROMPT=0
  export GIT_CONFIG_COUNT=1
  export GIT_CONFIG_KEY_0="http.https://${MC_MODULE}.extraheader"
  export GIT_CONFIG_VALUE_0="AUTHORIZATION: basic ${auth}"
fi

# Renovate, or the Makefile target that runs this, already chose the versions
# in go.mod. fsmv2 first, because umh-core's go.mod replaces the fsmv2 module
# with ./fsmv2.
(cd fsmv2 && go mod tidy)
go mod tidy
go work vendor

# vendor/modules.txt still lists the Management Console packages and stays
# committed, because umh-core/Dockerfile reads it to fetch them.
rm -rf "vendor/${MC_MODULE}"
