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

# --- Build Stage ---
# Global, so that FROM managementconsole-${MANAGEMENTCONSOLE} resolves. false builds
# the open-source image, true the official image, local a development image.
ARG MANAGEMENTCONSOLE=false

# --- Cache Stage ---
FROM scratch AS cache
COPY .docker-cache/s6-overlay/ /s6-overlay/
COPY .docker-cache/benthos/ /benthos/
COPY .docker-cache/redpanda/amd64/ /redpanda/amd64/
COPY .docker-cache/redpanda/arm64/ /redpanda/arm64/


# --- Downloader Stage (using cached files) ---
# Unpacks s6-overlay, benthos and redpanda into /rootfs, which the runner copies
# onto its own root. Nothing else from this stage reaches the final image.
FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS downloader
RUN apk add --no-cache xz
RUN mkdir -p /rootfs/usr/local/bin /rootfs/opt

ARG S6_OVERLAY_VERSION=MUST_BE_SET_BY_MAKEFILE
ARG BENTHOS_UMH_VERSION=MUST_BE_SET_BY_MAKEFILE
ARG REDPANDA_VERSION=MUST_BE_SET_BY_MAKEFILE
ARG DLV_VERSION=MUST_BE_SET_BY_MAKEFILE
ARG TARGETARCH

# Copy cached files from cache stage
COPY --from=cache /s6-overlay/s6-overlay-noarch.tar.xz /tmp/

# s6-overlay noarch
RUN tar -C /rootfs -Jxpf /tmp/s6-overlay-noarch.tar.xz && rm /tmp/s6-overlay-noarch.tar.xz

# s6-overlay arch-specific
COPY --from=cache /s6-overlay/s6-overlay-aarch64.tar.xz /s6-overlay/s6-overlay-aarch64.tar.xz
COPY --from=cache /s6-overlay/s6-overlay-x86_64.tar.xz /s6-overlay/s6-overlay-x86_64.tar.xz
RUN S6_ARCH=$([ "${TARGETARCH}" = "arm64" ] && echo "aarch64" || echo "x86_64") && \
    cp /s6-overlay/s6-overlay-${S6_ARCH}.tar.xz /tmp/ && \
    tar -C /rootfs -Jxpf /tmp/s6-overlay-${S6_ARCH}.tar.xz && rm /tmp/s6-overlay-${S6_ARCH}.tar.xz

# Note: syslogd overlay is NOT installed because it requires root privileges
# (creates /var/log/syslogd, drops privileges via s6-applyuidgid). umh-core
# logs to stdout/stderr (container best practice), so syslog emulation is not needed.

# Benthos installation
COPY --from=cache /benthos/benthos-linux-amd64 /benthos/benthos-linux-amd64
COPY --from=cache /benthos/benthos-linux-arm64 /benthos/benthos-linux-arm64
RUN case "${TARGETARCH}" in \
    "amd64") BENTHOS_ARCH="amd64" ;; \
    "arm64") BENTHOS_ARCH="arm64" ;; \
    *) echo "Unsupported architecture: ${TARGETARCH}" && exit 1 ;; \
    esac && \
    cp /benthos/benthos-linux-${BENTHOS_ARCH} /rootfs/usr/local/bin/benthos && \
    chmod +x /rootfs/usr/local/bin/benthos

# Redpanda installation
COPY --from=cache /redpanda/${TARGETARCH}/ /rootfs/opt/
RUN chmod +x /rootfs/opt/redpanda/bin/redpanda

# Cleanup all the files we don't need
RUN rm -rf /s6-overlay /benthos /redpanda

# Debian, not Alpine: the debug (-race) and pprof builds use cgo, and the
# binary they produce must run on the glibc of the UBI runner. Bookworm's glibc
# (2.36) is older than UBI 10's (2.39), so the binary finds every symbol it needs.
# The image ships gcc, the C library headers and git.
FROM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS build-base
WORKDIR /go/src/github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core
# Copy dependency manifests first — only invalidated when deps change
COPY ./go.mod ./go.sum ./go.work ./go.work.sum ./
# Copy vendored dependencies — invalidated only when vendor/ changes
COPY ./vendor ./vendor
COPY ./fsmv2 ./fsmv2

# Open-source build: no Management Console module.
FROM build-base AS managementconsole-false

# Official build: fetch the Management Console module at the version go.mod
# pins and add its source to vendor/. Only the parts of the module that the
# binary uses are fetched: those vendor/modules.txt lists packages for. Each
# download must match its go.sum line, or the build fails. The read token
# comes in as the build secret github_token and is sent only as an HTTP header
# inside this step, so it reaches no layer and no log.
FROM build-base AS managementconsole-true
RUN --mount=type=secret,id=github_token,required=true \
    set -eu; \
    auth="$(printf 'x-access-token:%s' "$(cat /run/secrets/github_token)" | base64 | tr -d '\n')"; \
    export GOPRIVATE=github.com/united-manufacturing-hub/ManagementConsole GIT_TERMINAL_PROMPT=0 \
    GIT_CONFIG_COUNT=1 \
    GIT_CONFIG_KEY_0=http.https://github.com/united-manufacturing-hub/ManagementConsole.extraheader \
    GIT_CONFIG_VALUE_0="AUTHORIZATION: basic ${auth}"; \
    modules="$(awk ' \
    /^# github.com\/united-manufacturing-hub\/ManagementConsole\// { m = $2; v = ($4 == "=>") ? $6 : $3; next } \
    /^# / { m = ""; next } \
    m != "" && $1 !~ /^#/ { print m "@" v; m = "" }' vendor/modules.txt)"; \
    [ -n "$modules" ] || { echo "vendor/modules.txt lists no Management Console package"; exit 1; }; \
    for mv in $modules; do \
    path="${mv%@*}"; version="${mv#*@}"; \
    json="$(go mod download -json "$mv")"; \
    dir="$(printf '%s\n' "$json" | sed -n 's/^[[:space:]]*"Dir": "\(.*\)",$/\1/p')"; \
    sum="$(printf '%s\n' "$json" | sed -n 's/^[[:space:]]*"Sum": "\(.*\)",$/\1/p')"; \
    want="$(awk -v p="$path" -v v="$version" '$1 == p && $2 == v { print $3 }' go.sum)"; \
    [ -n "$dir" ] && [ -n "$want" ] && [ "$sum" = "$want" ] \
    || { echo "$mv does not match go.sum"; exit 1; }; \
    mkdir -p "vendor/$path"; \
    cp -R "$dir/." "vendor/$path/"; \
    done

# Local development build: the Management Console module from a local checkout
# (--build-context mc=...). The Makefile refuses it in CI.
FROM build-base AS managementconsole-local
COPY --from=mc cryptolib ./vendor/github.com/united-manufacturing-hub/ManagementConsole/cryptolib
COPY --from=mc shared ./vendor/github.com/united-manufacturing-hub/ManagementConsole/shared

FROM managementconsole-${MANAGEMENTCONSOLE} AS build
ARG MANAGEMENTCONSOLE=false
ARG S6_OVERLAY_VERSION=MUST_BE_SET_BY_MAKEFILE
ARG BENTHOS_UMH_VERSION=MUST_BE_SET_BY_MAKEFILE
ARG REDPANDA_VERSION=MUST_BE_SET_BY_MAKEFILE
ARG APP_VERSION=MUST_BE_SET_BY_MAKEFILE
ARG DEBUG=false
ARG PPROF=false
ARG DLV_VERSION=MUST_BE_SET_BY_MAKEFILE
# Delve is a debugger for Go (https://github.com/go-delve/delve/), used for
# remote debugging of the debug image. Built static, so it runs on the runner.
RUN if [ "$DEBUG" = "true" ]; then \
    cd /tmp && CGO_ENABLED=0 GOBIN=/go/bin go install github.com/go-delve/delve/cmd/dlv@${DLV_VERSION}; \
    fi
# Copy source code — most frequently changing layer
COPY ./cmd ./cmd
COPY ./pkg ./pkg
COPY ./internal ./internal
RUN echo "GOOS: ${GOOS:-$(go env GOOS)}, GOARCH: ${GOARCH:-$(go env GOARCH)}"
RUN echo "Go version: $(go version)"
# An image built with the Management Console module must link it. The build
# fails when the module's package that checks incoming messages is not part of
# the binary.
RUN if [ "$MANAGEMENTCONSOLE" != "false" ]; then \
    go list -mod=vendor -tags managementconsole -deps ./cmd \
    | grep -qx 'github.com/united-manufacturing-hub/ManagementConsole/cryptolib/syncengine/instance/gatekeeper' \
    || { echo "the Management Console module is not linked: its message check package is missing"; exit 1; }; \
    fi
# CGO_ENABLED=1 is needed for the race detector to work
RUN --mount=type=cache,target=/root/.cache/go-build \
    if [ "$MANAGEMENTCONSOLE" != "false" ]; then BASE_TAGS="managementconsole"; else BASE_TAGS=""; fi; \
    if [ "$DEBUG" = "true" ]; then \
    CGO_ENABLED=1 go build \
    -race \
    -tags "$BASE_TAGS" \
    -gcflags="all=-N -l" \
    -ldflags "-X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants.S6OverlayVersion=${S6_OVERLAY_VERSION} \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants.BenthosVersion=${BENTHOS_UMH_VERSION} \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants.RedpandaVersion=${REDPANDA_VERSION} \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/version.AppVersion=${APP_VERSION}" \
    -o /go/bin/umh-core ./cmd; \
    elif [ "$PPROF" = "true" ]; then \
    CGO_ENABLED=1 go build -mod=vendor -tags "${BASE_TAGS:+$BASE_TAGS,}pprof" \
    -ldflags "-s -w \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants.S6OverlayVersion=${S6_OVERLAY_VERSION} \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants.BenthosVersion=${BENTHOS_UMH_VERSION} \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants.RedpandaVersion=${REDPANDA_VERSION} \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/version.AppVersion=${APP_VERSION}" \
    -o /go/bin/umh-core ./cmd; \
    else \
    CGO_ENABLED=0 go build -mod=vendor -tags "$BASE_TAGS" \
    -ldflags "-s -w \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants.S6OverlayVersion=${S6_OVERLAY_VERSION} \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants.BenthosVersion=${BENTHOS_UMH_VERSION} \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants.RedpandaVersion=${REDPANDA_VERSION} \
    -X github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/version.AppVersion=${APP_VERSION}" \
    -o /go/bin/umh-core ./cmd; \
    fi

# --- Final Stage ---
# Red Hat UBI 10 minimal, not Alpine: Alpine 3.24 ships coreutils 9.11, which
# has CVE-2026-56391 and CVE-2026-56392, and has no fixed package. Red Hat
# fixed both (RHSA-2026:67886).
FROM registry.access.redhat.com/ubi10/ubi-minimal:10.3@sha256:aebb7daff686a9f738ef94f0727a933de3280ecece334b0c235bbeffe8824332 AS runner

# Tools the runtime calls, beyond what the base image ships (bash, curl,
# coreutils-single, findutils):
#   gzip and xxd         the benthos and redpanda monitor scripts
#   util-linux-core      flock, for the S6 supervisor lock check
#   tzdata               time zones for a TZ the user sets
#   vim-minimal          vi, for editing /data/config.yaml in the container
# The upgrade installs the fixes Red Hat released after the base image.
RUN microdnf -y upgrade --refresh --nodocs --setopt=install_weak_deps=0 && \
    microdnf -y install --nodocs --setopt=install_weak_deps=0 \
    gzip xxd util-linux-core tzdata vim-minimal && \
    microdnf clean all

# coreutils provides date with nanoseconds (date +%s%9N) for the monitor scripts.
# 9.5-14.el10_3 carries the fixes for CVE-2026-56391 and CVE-2026-56392 that
# RHSA-2026:67886 ships for RHEL 10.2. The floor fails the build rather than
# ship an older version.
RUN evr="$(rpm -q --qf '%{EVR}' coreutils-single)" && \
    [ "$(rpm --eval "%{lua:print(rpm.vercmp('${evr}', '9.5-14.el10_3'))}")" -ge 0 ] \
    || { echo "coreutils-single ${evr} is older than 9.5-14.el10_3"; exit 1; }

# s6-overlay, benthos and redpanda
COPY --from=downloader /rootfs/ /

# Copy built application, and dlv in a debug build
COPY --from=build /go/bin/ /usr/local/bin/

# Create non-root user and set ownership at build-time. The base image has no
# useradd, so the user is written to /etc/passwd and /etc/group directly.
RUN ! grep -qE '^[^:]*:[^:]*:1000:' /etc/passwd /etc/group && \
    echo 'umhuser:x:1000:1000::/home/umhuser:/bin/sh' >> /etc/passwd && \
    echo 'umhuser:x:1000:' >> /etc/group && \
    mkdir -p /home/umhuser && chown 1000:1000 /home/umhuser && \
    mkdir -p /data/logs /data/logs/umh-core /data/services /data/benthos /data/redpanda/coredump && \
    chown -R umhuser:umhuser /data

# Set ownership of S6 overlay config for non-root operation
# Note: /run permissions handled by S6_YES_I_WANT_A_WORLD_WRITABLE_RUN_BECAUSE_KUBERNETES=1
RUN chown -R umhuser:umhuser /etc/s6-overlay

RUN chmod +x /usr/local/bin/umh-core && \
    ls -la /usr/local/bin/umh-core && \
    test -x /usr/local/bin/umh-core || (echo "Binary not executable" && exit 1)

# Copy s6 service configuration
COPY ./s6-base/s6-rc.d /etc/s6-overlay/s6-rc.d/

# Copy S6 initialization scripts for permission checks
COPY ./cont-init.d /etc/cont-init.d/

# Use either standard or debug service based on DEBUG flag
ARG DEBUG=false
RUN if [ "$DEBUG" = "true" ]; then \
    # Use debug service instead of regular service
    cp -f /etc/s6-overlay/s6-rc.d/umh-core-debug/run /etc/s6-overlay/s6-rc.d/umh-core/run && \
    rm -rf /etc/s6-overlay/s6-rc.d/umh-core-debug; \
    chmod +x /etc/s6-overlay/s6-rc.d/umh-core/run; \
    else \
    # Use regular service
    rm -rf /etc/s6-overlay/s6-rc.d/umh-core-debug; \
    chmod +x /etc/s6-overlay/s6-rc.d/umh-core/run; \
    fi

# Set environment variables and volume
# S6_SYNC_DISKS=1: Sync the disks to ensure that the data is persisted, this is needed for the redpanda service
ENV S6_YES_I_WANT_A_WORLD_WRITABLE_RUN_BECAUSE_KUBERNETES=1 \
    S6_KEEP_ENV=1 \
    S6_BEHAVIOUR_IF_STAGE2_FAILS=2 \
    S6_CMD_WAIT_FOR_SERVICES=1 \
    S6_SERVICES_READYTIME=50 \
    S6_SYNC_DISKS=1 \
    PATH="/opt/redpanda/bin:$PATH"
VOLUME ["/data"]

# Fix /tmp permissions for non-root user (umhuser, UID 1000).
# Docker's COPY --from does not preserve top-level directory permissions,
# causing /tmp to have mode 0755 instead of standard 1777.
# This is a known Docker BuildKit behavior documented in:
# - https://github.com/moby/moby/issues/38710
# - https://github.com/moby/buildkit/issues/3602
# The chmod restores standard Linux /tmp permissions (sticky bit + world-writable).
RUN chmod 1777 /tmp

# Switch to non-root user - S6 overlay will run as umhuser (UID 1000)
USER umhuser:umhuser

ENTRYPOINT ["/init"]
CMD []
