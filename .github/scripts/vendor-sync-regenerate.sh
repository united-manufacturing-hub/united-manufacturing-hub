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
# Env:  MC_READ_TOKEN  token that can read the ManagementConsole repository
#                      (required)
#
# Runnable locally, from umh-core/:
#   MC_READ_TOKEN=<token> ../.github/scripts/vendor-sync-regenerate.sh

set -euo pipefail

: "${MC_READ_TOKEN:?MC_READ_TOKEN is required}"

MC_VENDOR_DIR=vendor/github.com/united-manufacturing-hub/ManagementConsole

# Mask the base64 form too: it works as a credential.
auth="$(printf 'x-access-token:%s' "$MC_READ_TOKEN" | base64 | tr -d '\n')"
echo "::add-mask::${auth}"
# As in umh-core/Dockerfile: git sends the token only to the ManagementConsole
# repository.
export GOPRIVATE=github.com/united-manufacturing-hub/ManagementConsole
export GIT_TERMINAL_PROMPT=0
export GIT_CONFIG_COUNT=1
export GIT_CONFIG_KEY_0=http.https://github.com/united-manufacturing-hub/ManagementConsole.extraheader
export GIT_CONFIG_VALUE_0="AUTHORIZATION: basic ${auth}"

# `make update-go-dependencies` without `go get -u`: Renovate already chose the
# versions in go.mod. fsmv2 first, because umh-core's go.mod replaces the fsmv2
# module with ./fsmv2.
(cd fsmv2 && go mod tidy)
go mod tidy
go work vendor

# vendor/modules.txt still lists the Management Console packages and stays
# committed, because umh-core/Dockerfile reads it to fetch them.
rm -rf "$MC_VENDOR_DIR"
