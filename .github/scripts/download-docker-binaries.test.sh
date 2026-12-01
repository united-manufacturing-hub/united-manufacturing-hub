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

# Tests for `make download-docker-binaries` in umh-core/Makefile.
# Runs the real target in a throwaway directory, with stub wget and docker
# commands on PATH, so no network or Docker daemon is needed.
#
# Runnable locally:
#   .github/scripts/download-docker-binaries.test.sh

set -euo pipefail

MAKEFILE="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../umh-core" && pwd)/Makefile"
S6_VERSION="$(sed -n 's/^S6_OVERLAY_VERSION = //p' "$MAKEFILE")"
FAILED=0
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# The stub wget fails, like wget does, for a URL that contains $WGET_FAIL:
# it leaves an empty output file and exits 8 (server error response).
# For a URL that contains $WGET_EMPTY, it exits 0 and leaves an empty file.
mkdir "$TMP/bin"
cat >"$TMP/bin/wget" <<'EOF'
#!/usr/bin/env bash
out="" url=""
while [ $# -gt 0 ]; do
  case "$1" in
    -O) out="$2"; shift 2 ;;
    -*) shift ;;
    *) url="$1"; shift ;;
  esac
done
echo "$url" >>"$STUB_LOG"
: >"$out"
if [ -n "${WGET_FAIL:-}" ] && [[ "$url" == *"$WGET_FAIL"* ]]; then
  echo "HTTP request sent, awaiting response... 618 jwt:expired" >&2
  exit 8
fi
if [ -n "${WGET_EMPTY:-}" ] && [[ "$url" == *"$WGET_EMPTY"* ]]; then
  exit 0
fi
echo "archive" >"$out"
EOF
cat >"$TMP/bin/docker" <<'EOF'
#!/usr/bin/env bash
echo "docker $*" >>"$STUB_LOG"
case "$1" in
  create) echo stub-container ;;
  cp)
    case "$2" in
      *:/benthos) echo "binary" >"$3" ;;
      *:/opt/redpanda) mkdir -p "$3/redpanda" ;;
    esac
    ;;
esac
EOF
chmod +x "$TMP/bin/wget" "$TMP/bin/docker"

check() {
  local name="$1" want="$2" got="$3"
  if [ "$want" = "$got" ]; then
    echo "ok   $name"
  else
    echo "FAIL $name: want '$want', got '$got'"
    FAILED=1
  fi
}

contains() {
  local name="$1" needle="$2" haystack="$3"
  if [[ "$haystack" == *"$needle"* ]]; then
    echo "ok   $name"
  else
    echo "FAIL $name: output does not contain '$needle':"
    # shellcheck disable=SC2001 # indents every line of a multi-line value
    echo "$haystack" | sed 's/^/     /'
    FAILED=1
  fi
}

# Starts a fresh work directory and sets WORK and STUB_LOG.
fresh() {
  WORK="$TMP/work"
  rm -rf "$WORK"
  mkdir "$WORK"
  echo ".docker-cache" >"$WORK/.gitignore"
  export STUB_LOG="$WORK/stub.log"
  : >"$STUB_LOG"
}

# Runs the target and sets OUT and CODE. OUT holds only stdout, because the
# integration tests run `make build` and print only its stdout.
run_target() {
  CODE=0
  OUT="$(cd "$WORK" && PATH="$TMP/bin:$PATH" make -s -f "$MAKEFILE" SRC_ROOT="$WORK" VERSION=test TARGETARCH=amd64 \
    download-docker-binaries 2>/dev/null)" || CODE=$?
}

S6="$TMP/work/.docker-cache/s6-overlay"

# A failed download stops the target and names the file, wherever it is in the list.
for arch in noarch x86_64 aarch64; do
  fresh
  WGET_FAIL="s6-overlay-$arch.tar.xz" run_target
  check "a failed $arch download fails the target" "2" "$CODE"
  contains "a failed $arch download names the file" "s6-overlay-$arch.tar.xz" "$OUT"
  contains "a failed $arch download shows the HTTP error" "618 jwt:expired" "$OUT"
  check "a failed $arch download leaves no version marker" "absent" \
    "$([ -e "$S6/version" ] && echo present || echo absent)"
  check "a failed $arch download stops before Benthos" "0" "$(grep -c '^docker' "$STUB_LOG" || true)"
done

# A download that succeeds but leaves an empty file also fails the target.
fresh
WGET_EMPTY="s6-overlay-x86_64.tar.xz" run_target
check "an empty download fails the target" "2" "$CODE"
contains "an empty download names the file" "s6-overlay-x86_64.tar.xz" "$OUT"
check "an empty download leaves no version marker" "absent" \
  "$([ -e "$S6/version" ] && echo present || echo absent)"

# A cache left by an earlier failed download: the marker matches, but an archive is empty.
# The target downloads s6-overlay again on the first run.
fresh
mkdir -p "$S6"
echo "$S6_VERSION" >"$S6/version"
echo archive >"$S6/s6-overlay-noarch.tar.xz"
: >"$S6/s6-overlay-x86_64.tar.xz"
echo archive >"$S6/s6-overlay-aarch64.tar.xz"
run_target
check "an empty cached archive is downloaded again" "0" "$CODE"
check "an empty cached archive downloads s6-overlay again" "3" \
  "$(grep -c 's6-overlay-.*\.tar\.xz$' "$STUB_LOG" || true)"
check "an empty cached archive is filled" "archive" "$(cat "$S6/s6-overlay-x86_64.tar.xz" 2>/dev/null || true)"

# A clean download succeeds and writes the version marker.
fresh
run_target
check "a clean download succeeds" "0" "$CODE"
contains "a clean download reports success" "All required files are present and up to date" "$OUT"
check "a clean download writes the version marker" "$S6_VERSION" "$(cat "$S6/version" 2>/dev/null || true)"
for arch in noarch x86_64 aarch64; do
  check "a clean download fills s6-overlay-$arch.tar.xz" "archive" "$(cat "$S6/s6-overlay-$arch.tar.xz" 2>/dev/null || true)"
done

# A second run uses the cache.
: >"$STUB_LOG"
run_target
check "a cached run succeeds" "0" "$CODE"
check "a cached run downloads nothing" "0" "$(wc -l <"$STUB_LOG" | tr -d ' ')"

# A stale version marker downloads again.
echo "0.0.0" >"$S6/version"
: >"$STUB_LOG"
run_target
check "a stale version succeeds" "0" "$CODE"
check "a stale version downloads s6-overlay again" "3" "$(grep -c 's6-overlay-.*\.tar\.xz$' "$STUB_LOG" || true)"
check "a stale version updates the marker" "$S6_VERSION" "$(cat "$S6/version")"

exit "$FAILED"
