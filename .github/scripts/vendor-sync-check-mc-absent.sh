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

# Fails unless the Management Console source is absent from umh-core's vendor
# tree and git ignores it. Runs in the root of the repository.
#
# The Management Console source must never be committed to this public
# repository. vendor-sync-regenerate.sh deletes it, this checks the working
# tree, and vendor-sync-diff.sh and vendor-sync-push.sh check what is staged.
# Do not weaken any of them.
#
# Runnable locally:
#   .github/scripts/vendor-sync-check-mc-absent.sh

set -euo pipefail

mc=umh-core/vendor/github.com/united-manufacturing-hub/ManagementConsole

if [ -e "$mc" ]; then
  echo "::error::${mc} still exists after regeneration; refusing to commit" >&2
  exit 1
fi
if ! git check-ignore -q "${mc}/cryptolib"; then
  echo "::error::umh-core/.gitignore no longer ignores ${mc}; refusing to commit" >&2
  exit 1
fi
echo "Management Console source absent and ignored."
