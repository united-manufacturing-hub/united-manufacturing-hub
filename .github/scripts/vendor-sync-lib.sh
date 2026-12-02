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

# Sourced by vendor-sync-diff.sh and vendor-sync-push.sh, which run in
# umh-core/.

# The files the regeneration may change, relative to umh-core/.
# shellcheck disable=SC2034 # used by the scripts that source this file
VENDOR_SYNC_PATHS=(go.mod go.sum go.work go.work.sum vendor/ fsmv2/go.mod fsmv2/go.sum)

# Fails if a staged path contains ManagementConsole, in any case.
# vendor-sync-check-mc-absent.sh checks the working tree; this checks the index.
vendor_sync_refuse_staged_mc() {
  local names staged
  # Not inside the `if`: there, a failing git diff would pass the check.
  # --no-renames lists the source of a rename too.
  names="$(git diff --cached --no-renames --name-only)"
  if staged="$(grep -i 'ManagementConsole' <<< "$names")"; then
    echo "::error::a ManagementConsole path is staged; refusing to commit" >&2
    printf '%s\n' "$staged" >&2
    exit 1
  fi
}
