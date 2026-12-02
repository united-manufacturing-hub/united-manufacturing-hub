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
REDPANDA_VERSION="$(sed -n 's/^REDPANDA_VERSION = //p' "$MAKEFILE")"
FAILED=0
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# The stub wget fails, like wget does, for a URL that contains $WGET_FAIL:
# it leaves an empty output file and exits 8 (server error response).
# With $WGET_FAIL_TIMES set, it fails only the first that many requests for that URL.
# For a URL that contains $WGET_EMPTY, it exits 0 and leaves an empty file.
mkdir "$TMP/bin"
cat >"$TMP/bin/wget" <<'STUB'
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
if [ -n "${WGET_FAIL:-}" ] && [[ "$url" == *"$WGET_FAIL"* ]] \
  && { [ -z "${WGET_FAIL_TIMES:-}" ] || [ "$(grep -cF "$WGET_FAIL" "$STUB_LOG")" -le "$WGET_FAIL_TIMES" ]; }; then
  echo "$url:" >&2
  echo "2026-12-01 10:44:32 ERROR 618: jwt:expired." >&2
  exit 8
fi
if [ -n "${WGET_EMPTY:-}" ] && [[ "$url" == *"$WGET_EMPTY"* ]]; then
  exit 0
fi
echo "archive" >"$out"
STUB

# The stub docker fails `docker pull` and `docker create` when their arguments
# contain $DOCKER_FAIL, for example "linux/arm64 redpandadata/redpanda", like
# docker does for an image it could not pull. `docker cp` fails without a
# container, and `docker rm -v` without one. For a source path that contains
# $DOCKER_CP_FAIL, `docker cp` copies part of the files and fails. Otherwise it fakes the files that the target copies out of the images.
cat >"$TMP/bin/docker" <<'STUB'
#!/usr/bin/env bash
echo "docker $*" >>"$STUB_LOG"
case "$1" in
  pull | create)
    if [ -n "${DOCKER_FAIL:-}" ] && [[ "$*" == *"$DOCKER_FAIL"* ]]; then
      echo "Error response from daemon: net/http: TLS handshake timeout" >&2
      exit 1
    fi
    if [ "$1" = create ]; then echo stub-container; fi
    ;;
  cp)
    if [ -n "${DOCKER_CP_FAIL:-}" ] && [[ "$2" == *"$DOCKER_CP_FAIL"* ]]; then
      case "$2" in
        *:/benthos) echo "part" >"$3" ;;
        *:/opt/redpanda) mkdir -p "$3/redpanda" ;;
      esac
      echo "Error response from daemon: unexpected EOF" >&2
      exit 1
    fi
    case "$2" in
      :*) echo "Error: no container given" >&2; exit 1 ;;
      *:/benthos) echo "binary" >"$3" ;;
      *:/opt/redpanda)
        mkdir -p "$3/redpanda/bin" "$3/redpanda/libexec"
        echo "wrapper" >"$3/redpanda/bin/redpanda"
        echo "binary" >"$3/redpanda/libexec/redpanda"
        ;;
    esac
    ;;
  rm)
    if [ $# -lt 3 ]; then echo "docker: 'docker rm' requires at least 1 argument" >&2; exit 1; fi
    ;;
esac
STUB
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

WORK="$TMP/work"
CACHE="$WORK/.docker-cache"
S6="$CACHE/s6-overlay"

# Starts a fresh work directory and sets STUB_LOG.
fresh() {
  rm -rf "$WORK"
  mkdir "$WORK"
  # The target adds .docker-cache to the .gitignore in its directory if it is missing.
  echo ".docker-cache" >"$WORK/.gitignore"
  export STUB_LOG="$WORK/stub.log"
  : >"$STUB_LOG"
}

# Runs the target and sets OUT (stdout and stderr, as the integration tests print it) and CODE.
# S6_DOWNLOAD_RETRY_SECONDS=0 skips the wait between download retries.
run_target() {
  CODE=0
  OUT="$(cd "$WORK" && PATH="$TMP/bin:$PATH" make -s -f "$MAKEFILE" SRC_ROOT="$WORK" VERSION=test TARGETARCH=amd64 S6_DOWNLOAD_RETRY_SECONDS=0 \
    download-docker-binaries 2>&1)" || CODE=$?
}

# Prints whether the version marker of a cache directory exists.
marker() {
  [ -e "$CACHE/$1/version" ] && echo present || echo absent
}

s6_downloads() {
  grep -c 's6-overlay-.*\.tar\.xz$' "$STUB_LOG" || true
}

# A failed download stops the target and names the file, wherever it is in the list.
for arch in noarch x86_64 aarch64; do
  fresh
  WGET_FAIL="s6-overlay-$arch.tar.xz" run_target
  check "a failed $arch download fails the target" "2" "$CODE"
  contains "a failed $arch download names the file" "Failed to download s6-overlay-$arch.tar.xz" "$OUT"
  contains "a failed $arch download shows the HTTP error" "618: jwt:expired" "$OUT"
  check "a failed $arch download leaves no version marker" "absent" "$(marker s6-overlay)"
  check "a failed $arch download stops before Benthos" "0" "$(grep -c '^docker' "$STUB_LOG" || true)"
done

# A failed download is requested again from github.com, up to S6_DOWNLOAD_ATTEMPTS times.
S6_ATTEMPTS="$(sed -n 's/^S6_DOWNLOAD_ATTEMPTS ?= //p' "$MAKEFILE")"
fresh
WGET_FAIL="s6-overlay-x86_64.tar.xz" run_target
check "a download that always fails is tried S6_DOWNLOAD_ATTEMPTS times" "$S6_ATTEMPTS" \
  "$(grep -c '^https://github.com/.*/s6-overlay-x86_64.tar.xz$' "$STUB_LOG" || true)"
check "a download that always fails fails the target" "2" "$CODE"
contains "a download that always fails names the attempts" "after $S6_ATTEMPTS attempts" "$OUT"
check "a download that always fails removes the other archives" "" "$(ls "$S6"/*.tar.xz 2>/dev/null || true)"

# A broken S6_DOWNLOAD_ATTEMPTS value gives up instead of retrying forever.
fresh
CODE=0
OUT="$(cd "$WORK" && WGET_FAIL="s6-overlay-x86_64.tar.xz" PATH="$TMP/bin:$PATH" \
  timeout 30 make -s -f "$MAKEFILE" S6_DOWNLOAD_RETRY_SECONDS=0 S6_DOWNLOAD_ATTEMPTS= download-docker-binaries 2>&1)" || CODE=$?
check "an empty S6_DOWNLOAD_ATTEMPTS fails the target instead of looping" "2" "$CODE"

fresh
WGET_FAIL="s6-overlay-x86_64.tar.xz" WGET_FAIL_TIMES=2 run_target
check "a download that fails twice and then succeeds passes the target" "0" "$CODE"
contains "a retried download says it retries" "Download of s6-overlay-x86_64.tar.xz failed (attempt 2 of $S6_ATTEMPTS)" "$OUT"
check "a download that fails twice is requested three times" "3" "$(grep -c 's6-overlay-x86_64.tar.xz$' "$STUB_LOG" || true)"
check "a retried download fills the archive" "archive" "$(cat "$S6/s6-overlay-x86_64.tar.xz" 2>/dev/null || true)"
check "a retried download writes the version marker" "present" "$(marker s6-overlay)"

# A download that succeeds but leaves an empty file also fails the target.
fresh
WGET_EMPTY="s6-overlay-x86_64.tar.xz" run_target
check "an empty download fails the target" "2" "$CODE"
contains "an empty download names the file" "s6-overlay-x86_64.tar.xz" "$OUT"
check "an empty download leaves no version marker" "absent" "$(marker s6-overlay)"

# CI retries the target when it fails, so a failed run must not leave a cache that
# breaks the next one. Each case fails once, then runs again with a healthy source.
fresh
WGET_FAIL="s6-overlay-x86_64.tar.xz" run_target
: >"$STUB_LOG"
run_target
check "a re-run after a failed s6-overlay download succeeds" "0" "$CODE"
check "a re-run after a failed s6-overlay download downloads s6-overlay again" "3" "$(s6_downloads)"

for failure in \
  "benthos amd64 ghcr.io/united-manufacturing-hub/benthos-umh" \
  "benthos arm64 ghcr.io/united-manufacturing-hub/benthos-umh" \
  "redpanda amd64 redpandadata/redpanda" \
  "redpanda arm64 redpandadata/redpanda"; do
  read -r dir arch image <<<"$failure"
  fresh
  DOCKER_FAIL="linux/$arch $image" run_target
  check "a failed $dir $arch pull fails the target" "2" "$CODE"
  contains "a failed $dir $arch pull names the image and architecture" "from $image:" "$OUT"
  check "a failed $dir $arch pull names the architecture in the error" "1" "$(grep -c "^Error: .* for ${arch}[.,]" <<<"$OUT" || true)"
  contains "a failed $dir $arch pull points to the docker output" "docker output above" "$OUT"
  contains "a failed $dir $arch pull shows the docker error" "TLS handshake timeout" "$OUT"
  check "a failed $dir $arch pull leaves no $dir version marker" "absent" "$(marker "$dir")"
  : >"$STUB_LOG"
  run_target
  check "a re-run after a failed $dir $arch pull succeeds" "0" "$CODE"
  check "a re-run after a failed $dir $arch pull keeps the s6-overlay cache" "0" "$(s6_downloads)"
done

# A copy that fails halfway leaves a partial file or directory. It must not count as downloaded.
for failure in "benthos :/benthos" "redpanda :/opt/redpanda"; do
  read -r dir source <<<"$failure"
  fresh
  DOCKER_CP_FAIL="$source" run_target
  check "a failed $dir copy fails the target" "2" "$CODE"
  contains "a failed $dir copy shows the docker error" "unexpected EOF" "$OUT"
  check "a failed $dir copy leaves no $dir version marker" "absent" "$(marker "$dir")"
  : >"$STUB_LOG"
  run_target
  check "a re-run after a failed $dir copy succeeds" "0" "$CODE"
done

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
check "an empty cached archive downloads s6-overlay again" "3" "$(s6_downloads)"
check "an empty cached archive is filled" "archive" "$(cat "$S6/s6-overlay-x86_64.tar.xz" 2>/dev/null || true)"

# A Redpanda cache left by an interrupted copy: the marker matches, but a binary is empty.
# Older versions of the target wrote the marker before copying.
fresh
RP="$CACHE/redpanda"
for arch in amd64 arm64; do
  mkdir -p "$RP/$arch/redpanda/bin" "$RP/$arch/redpanda/libexec"
  echo wrapper >"$RP/$arch/redpanda/bin/redpanda"
  echo binary >"$RP/$arch/redpanda/libexec/redpanda"
done
: >"$RP/arm64/redpanda/libexec/redpanda"
echo "$REDPANDA_VERSION" >"$RP/version"
run_target
check "an empty cached Redpanda binary is extracted again" "0" "$CODE"
check "an empty cached Redpanda binary is filled" "binary" "$(cat "$RP/arm64/redpanda/libexec/redpanda" 2>/dev/null || true)"

# A clean download succeeds and writes the version markers.
fresh
run_target
check "a clean download succeeds" "0" "$CODE"
contains "a clean download reports success" "All required files are present and up to date" "$OUT"
check "a clean download writes the s6-overlay version marker" "$S6_VERSION" "$(cat "$S6/version" 2>/dev/null || true)"
check "a clean download writes the Benthos version marker" "present" "$(marker benthos)"
check "a clean download writes the Redpanda version marker" "present" "$(marker redpanda)"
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
check "a stale version downloads s6-overlay again" "3" "$(s6_downloads)"
check "a stale version updates the marker" "$S6_VERSION" "$(cat "$S6/version")"

exit "$FAILED"
