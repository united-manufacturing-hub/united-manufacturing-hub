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

SRC_ROOT := $(shell git rev-parse --show-toplevel)

.PHONY: build run clean test help test-graphql

# Show available commands and common usage patterns
help: ## Display available make targets and usage information
	@echo "🏭 UMH Core - Build & Test Commands"
	@echo "=================================="
	@echo ""
	@echo "📊 QUICK START - GraphQL API Demo:"
	@echo "   make test-graphql    # Start GraphQL server with simulator data (port 8090)"
	@echo ""
	@echo "🔨 BUILD COMMANDS:"
	@echo "   make build          # Build Docker image"
	@echo "   make build-debug    # Build with debug support"
	@echo "   make build-pprof    # Build with profiling support"
	@echo ""
	@echo "🧪 TEST COMMANDS:"
	@echo "   make test-graphql      # GraphQL API with real-time simulator data (recommended)"
	@echo "   make test-dfc          # Data Flow Components"
	@echo "   make test-redpanda     # Redpanda message broker"
	@echo "   make test-connection   # Connection services"
	@echo "   make test-debug        # Debug configuration"
	@echo ""
	@echo "📝 CHANGELOG COMMANDS:"
	@echo "   make changelog                          # Add a changelog fragment for your PR"
	@echo "   make release-changelog VERSION=X.Y.Z    # Batch the fragments into a release (release PRs only)"
	@echo "   make rebuild-changelog                  # Regenerate CHANGELOG.md after editing .changelog/X.Y.Z.md"
	@echo "   make lint-changelog-fragments           # Lint .changelog/unreleased like CI does (clones changelog.umh.app on first run)"
	@echo ""
	@echo "📖 DOCS COMMANDS:"
	@echo "   make docs-lint      # Check the docs terminology with Vale (in Docker)"
	@echo ""
	@echo "🛠️  UTILITY COMMANDS:"
	@echo "   make pod-shell      # Shell into running container"
	@echo "   make stop-all-pods  # Stop all UMH Core containers"
	@echo "   make dump-metrics   # Save metrics to file"
	@echo "   make cleanup-all    # Clean all Docker resources"
	@echo ""
	@echo "💡 NOTES:"
	@echo "   • All test commands run in Docker containers"
	@echo "   • Containers auto-cleanup on restart"
	@echo "   • Check 'docker logs umh-core' for troubleshooting"
	@echo "   • GraphQL playground available at http://localhost:8090/"
	@echo "   • Full GraphQL docs: pkg/communicator/graphql/README.md"
	@echo ""

IMAGE_NAME = umh-core
TAG = latest

# Default to the architecture of the host
TARGETARCH := $(shell go env GOARCH)

# Default values for go tools
GINKGO_VERSION = v2.23.4
NILAWAY_VERSION = v0.0.0-20260808063849-8649a03c818a
LEFTHOOK_VERSION = v1.13.2
GOLANGCI_LINT_VERSION = v2.5.0
GOTESTSUM_VERSION = v1.13.0
DLV_VERSION = v1.25.1
CHANGIE_VERSION = v1.26.0
# Keep in step with the version in .github/workflows/docs-lint.yml.
VALE_VERSION = v3.28.1

# Default values for build arguments
S6_OVERLAY_VERSION = 3.2.0.2
# GitHub's release downloads fail now and then, for example with "618 jwt:expired".
# curl retries each s6-overlay archive from its github.com URL, which hands out a new
# download link each time. wget's --tries would reuse the expired link.
# An attempt takes at most 2 minutes, and curl starts no retry after 5 minutes.
# --retry-all-errors needs curl 7.71 or later.
S6_CURL = curl -fSL --no-progress-meter --connect-timeout 20 --max-time 120 \
	--retry 10 --retry-all-errors --retry-delay 5 --retry-max-time 300
REDPANDA_VERSION = 24.3.18
# The files download-docker-binaries requires in each extracted /opt/redpanda. The image's
# bin/redpanda is a wrapper script that starts libexec/redpanda.
REDPANDA_BINARIES = bin/redpanda libexec/redpanda
## Benthos version is a tag or a sha-<commit hash> (e.g. 0.9.4 or sha-a51a685) to be used in the docker image
## Each benthos-umh release opens a PR (author umh-cross-repo-automation) that bumps this value. Review that PR instead of bumping by hand, and add a changelog fragment to it.
BENTHOS_UMH_VERSION = 0.21.1
BUF_VERSION = 1.55.1
PROTOC_GEN_GO_VERSION = 1.36.6


# Note: Redpanda allocates 2GB of memory per core.
# Additionally 1.5GB (or 7% of the total memory, whichever is greater) are required to be available, after this allocation to make seastar happy.
# If you change this, you need to update the integration_test.go file.
MEMORY = 4096m
CPUS = 2

# Determine version based on git
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "v0.0.0-dev")

install:
	sudo chown vscode:vscode data || true
	sudo chown vscode:vscode tmp || true
	go install go.uber.org/nilaway/cmd/nilaway@$(NILAWAY_VERSION)
	go install github.com/onsi/ginkgo/v2/ginkgo@$(GINKGO_VERSION)
	go install github.com/evilmartians/lefthook@$(LEFTHOOK_VERSION)
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	go install gotest.tools/gotestsum@$(GOTESTSUM_VERSION)

# Changelog tooling. changie is pinned and installed into .tools/ on first use.
TOOLS_BIN_DIR := $(CURDIR)/.tools
CHANGIE := $(TOOLS_BIN_DIR)/changie

# changelog.umh.app holds the changelog scripts; cloned by lint-changelog-fragments on
# first use. The validate-changelog CI job checks it out at ../changelog-scripts, so
# the clone never runs there.
CHANGELOG_SCRIPTS_DIR ?= ../changelog-scripts

$(CHANGIE):
	@GOBIN=$(TOOLS_BIN_DIR) go install github.com/miniscruff/changie@$(CHANGIE_VERSION)

.PHONY: changelog release-changelog rebuild-changelog lint-changelog-fragments

# Prompts for kind and body and writes a fragment to .changelog/unreleased/.
changelog: $(CHANGIE)
	@$(CHANGIE) new

# Moves the fragments into .changelog/<version>.md and regenerates CHANGELOG.md.
# Fails if that version file already exists. The heading has no "v", so VERSION=v0.45.1 becomes 0.45.1.
# VERSION must be passed explicitly: the git-describe default above is not a release version.
release-changelog: $(CHANGIE)
ifeq ($(origin VERSION),file)
	$(error VERSION is required. Usage: make release-changelog VERSION=0.45.1)
endif
	@$(CHANGIE) batch $(patsubst v%,%,$(VERSION))
	@$(CHANGIE) merge

# Regenerates CHANGELOG.md from .changelog/ after a released .changelog/<version>.md was edited.
rebuild-changelog: $(CHANGIE)
	@$(CHANGIE) merge

# Lints .changelog/unreleased the way the validate-changelog CI job does. Rejects a
# markdown heading inside an entry body: changie writes the body's lines as they are,
# so the heading would become a real one in the released changelog, where nothing can
# tell it from a legitimate heading. lint-fragments.ts lives in changelog.umh.app and
# imports its `yaml` devDependency, so the target installs that repository's
# dependencies before running it.
lint-changelog-fragments:
	@test -d $(CHANGELOG_SCRIPTS_DIR) || \
		git clone --depth 1 git@github.com:united-manufacturing-hub/changelog.umh.app.git $(CHANGELOG_SCRIPTS_DIR)
	@npm ci --prefix $(CHANGELOG_SCRIPTS_DIR)
	@$(CHANGELOG_SCRIPTS_DIR)/node_modules/.bin/tsx \
		$(CHANGELOG_SCRIPTS_DIR)/.github/scripts/lint-fragments.ts --fragments-dir $(CURDIR)/.changelog/unreleased

# Checks the docs terminology with the Vale rules in docs/.vale/. Runs Vale in
# Docker, so it needs no local install.
.PHONY: docs-lint

docs-lint:
	docker run --rm -v "$(CURDIR)/docs:/docs" -w /docs jdkato/vale:$(VALE_VERSION) .

download-docker-binaries:
	@mkdir -p .docker-cache/s6-overlay .docker-cache/benthos .docker-cache/redpanda
	@echo "Downloading binaries with caching..."

	@# Each block below downloads again if its version marker is stale or its files are missing or empty.
	@# A download that still fails after its retries stops the target and removes what that block downloaded so far.
	@# The version marker is written last, so the next run downloads again instead of using a broken cache.
	@S6_DIR=.docker-cache/s6-overlay; \
	if [ "$$(cat $$S6_DIR/version 2>/dev/null)" != "$(S6_OVERLAY_VERSION)" ] \
		|| [ ! -s $$S6_DIR/s6-overlay-noarch.tar.xz ] \
		|| [ ! -s $$S6_DIR/s6-overlay-x86_64.tar.xz ] \
		|| [ ! -s $$S6_DIR/s6-overlay-aarch64.tar.xz ]; then \
		rm -f $$S6_DIR/*.tar.xz $$S6_DIR/version; \
		for f in s6-overlay-noarch.tar.xz s6-overlay-x86_64.tar.xz s6-overlay-aarch64.tar.xz; do \
			if ! $(S6_CURL) -o $$S6_DIR/$$f "https://github.com/just-containers/s6-overlay/releases/download/v$(S6_OVERLAY_VERSION)/$$f" \
				|| [ ! -s $$S6_DIR/$$f ]; then \
				echo "Error: Failed to download $$f for s6-overlay $(S6_OVERLAY_VERSION), see the curl output above."; \
				rm -f $$S6_DIR/*.tar.xz; \
				exit 1; \
			fi; \
		done; \
		echo "$(S6_OVERLAY_VERSION)" > $$S6_DIR/version; \
	fi

	@BENTHOS_DIR=.docker-cache/benthos; \
	IMAGE=ghcr.io/united-manufacturing-hub/benthos-umh:$(BENTHOS_UMH_VERSION); \
	if [ "$$(cat $$BENTHOS_DIR/version 2>/dev/null)" != "$(BENTHOS_UMH_VERSION)" ] \
		|| [ ! -s $$BENTHOS_DIR/benthos-linux-amd64 ] \
		|| [ ! -s $$BENTHOS_DIR/benthos-linux-arm64 ]; then \
		rm -f $$BENTHOS_DIR/benthos-linux-* $$BENTHOS_DIR/version; \
		for arch in amd64 arm64; do \
			echo "Extracting the Benthos binary from $$IMAGE for $$arch..."; \
			CONTAINER=""; \
			if docker pull --platform linux/$$arch $$IMAGE \
				&& CONTAINER=$$(docker create --platform linux/$$arch $$IMAGE); then \
				docker cp $$CONTAINER:/benthos $$BENTHOS_DIR/benthos-linux-$$arch \
					|| rm -f $$BENTHOS_DIR/benthos-linux-$$arch; \
			fi; \
			[ -n "$$CONTAINER" ] && docker rm -v $$CONTAINER > /dev/null; \
			if [ ! -s $$BENTHOS_DIR/benthos-linux-$$arch ]; then \
				echo "Error: Failed to extract the Benthos binary from $$IMAGE for $$arch, see the docker output above."; \
				rm -f $$BENTHOS_DIR/benthos-linux-*; \
				exit 1; \
			fi; \
		done; \
		echo "$(BENTHOS_UMH_VERSION)" > $$BENTHOS_DIR/version; \
	fi

	@# Checks the binaries, not only the directory: a copy that stopped halfway can leave a
	@# directory with missing or empty files. Older versions of this target wrote the version
	@# marker before copying, so such a directory can sit next to a matching marker.
	@REDPANDA_DIR=.docker-cache/redpanda; \
	IMAGE=redpandadata/redpanda:v$(REDPANDA_VERSION); \
	redpanda_extracted() { \
		for f in $(REDPANDA_BINARIES); do [ -s $$REDPANDA_DIR/$$1/redpanda/$$f ] || return 1; done; \
	}; \
	if [ "$$(cat $$REDPANDA_DIR/version 2>/dev/null)" != "$(REDPANDA_VERSION)" ] \
		|| ! redpanda_extracted amd64 \
		|| ! redpanda_extracted arm64; then \
		rm -rf $$REDPANDA_DIR/amd64 $$REDPANDA_DIR/arm64 $$REDPANDA_DIR/version; \
		for arch in amd64 arm64; do \
			echo "Extracting Redpanda from $$IMAGE for $$arch..."; \
			mkdir -p $$REDPANDA_DIR/$$arch; \
			CONTAINER=""; \
			if docker pull --platform linux/$$arch $$IMAGE \
				&& CONTAINER=$$(docker create --platform linux/$$arch $$IMAGE); then \
				docker cp $$CONTAINER:/opt/redpanda $$REDPANDA_DIR/$$arch/ \
					|| rm -rf $$REDPANDA_DIR/$$arch/redpanda; \
			fi; \
			[ -n "$$CONTAINER" ] && docker rm -v $$CONTAINER > /dev/null; \
			if ! redpanda_extracted $$arch; then \
				echo "Error: Failed to extract Redpanda from $$IMAGE for $$arch. Missing or empty: $(REDPANDA_BINARIES). See the docker output above."; \
				rm -rf $$REDPANDA_DIR/amd64 $$REDPANDA_DIR/arm64; \
				exit 1; \
			fi; \
		done; \
		echo "$(REDPANDA_VERSION)" > $$REDPANDA_DIR/version; \
	fi

	@# Backstop: the blocks above already check their own files, so these checks only fail on a bug in them.
	@echo "Verifying downloaded files..."
	@for f in \
		.docker-cache/s6-overlay/s6-overlay-noarch.tar.xz \
		.docker-cache/s6-overlay/s6-overlay-x86_64.tar.xz \
		.docker-cache/s6-overlay/s6-overlay-aarch64.tar.xz \
		.docker-cache/benthos/benthos-linux-amd64 \
		.docker-cache/benthos/benthos-linux-arm64 \
		$(foreach arch,amd64 arm64,$(foreach f,$(REDPANDA_BINARIES),.docker-cache/redpanda/$(arch)/redpanda/$(f))); \
	do \
		if [ ! -s $$f ]; then \
			echo "Missing or empty required file: $$f"; \
			rm -rf .docker-cache/redpanda; \
			rm -rf .docker-cache/benthos; \
			rm -rf .docker-cache/s6-overlay; \
			exit 1; \
		fi; \
	done

	@# Ensure .docker-cache is in the .gitignore file
	@if ! grep -q ".docker-cache" .gitignore; then \
		echo ".docker-cache" >> .gitignore; \
	fi

	@echo "All required files are present and up to date"

# Re-records the benthosmetrics /metrics fixture from the pinned benthos-umh
# image, using the capture config beside it, and writes the version it used to
# testdata/VERSION. The fixture spec fails until the fixture is re-recorded
# after a version bump, and then on any series the bump renames.
.PHONY: benthosmetrics-fixture

benthosmetrics-fixture:
	docker run -d --name benthosmetrics-fixture -p 4195:4195 \
		-v $(PWD)/pkg/benthosmetrics/testdata/capture.yaml:/benthos.yaml:ro \
		ghcr.io/united-manufacturing-hub/benthos-umh:$(BENTHOS_UMH_VERSION)
	sleep 35
	curl -fsS localhost:4195/metrics > pkg/benthosmetrics/testdata/metrics.txt.tmp || \
		{ rm -f pkg/benthosmetrics/testdata/metrics.txt.tmp; docker rm -f benthosmetrics-fixture; exit 1; }
	mv pkg/benthosmetrics/testdata/metrics.txt.tmp pkg/benthosmetrics/testdata/metrics.txt
	echo $(BENTHOS_UMH_VERSION) > pkg/benthosmetrics/testdata/VERSION
	docker rm -f benthosmetrics-fixture

.PHONY: build build-pprof build-debug build-depot

# ============== SHARED BUILD ARGS (single source of truth) ==============
# Used by both local builds (make build) and CI builds (make build-depot)
VERSION_ARGS = \
	--build-arg S6_OVERLAY_VERSION=$(S6_OVERLAY_VERSION) \
	--build-arg BENTHOS_UMH_VERSION=$(BENTHOS_UMH_VERSION) \
	--build-arg REDPANDA_VERSION=$(REDPANDA_VERSION) \
	--build-arg DLV_VERSION=$(DLV_VERSION) \
	--build-arg APP_VERSION=$(VERSION)

# ============== LOCAL BUILD (single-arch, --load) ==============
COMMON_ARGS = \
	--platform linux/$(TARGETARCH) \
	--build-arg TARGETARCH=$(TARGETARCH) \
	$(VERSION_ARGS)

ROOT_DIR := $(shell git rev-parse --show-toplevel)
MC_PATH := $(ROOT_DIR)/../ManagementConsole

# MANAGEMENTCONSOLE selects the Management Console module:
#   false  the open-source image, without the module (default);
#   true   the official image, with the module at the version go.mod pins. It
#          needs a read token for the private module in MC_READ_TOKEN, which
#          reaches the build only as the secret github_token;
#   local  a development image, with the module from the checkout at MC_PATH.
#          CI refuses it.
MANAGEMENTCONSOLE ?= false
comma := ,
MC_BUILD_ARGS = --build-arg MANAGEMENTCONSOLE=$(MANAGEMENTCONSOLE) \
	$(if $(filter true,$(MANAGEMENTCONSOLE)),--secret id=github_token$(comma)env=MC_READ_TOKEN,) \
	$(if $(filter local,$(MANAGEMENTCONSOLE)),--build-context mc=$(MC_PATH),)
ifeq ($(CI)-$(MANAGEMENTCONSOLE),true-local)
$(error MANAGEMENTCONSOLE=local is for development only; CI builds use true or false)
endif

define DOCKER_BUILD
	docker buildx build $(COMMON_ARGS) $(EXTRA_ARGS) \
		$(MC_BUILD_ARGS) \
		--progress=plain --load -f Dockerfile \
		-t $(IMAGE_NAME):$(TAG) .
endef

# ============== CI BUILD (multi-arch, --push via Depot) ==============
CI_ARGS = \
	--platform linux/amd64,linux/arm64 \
	$(VERSION_ARGS)

# TAGS should be passed as: TAGS="-t ghcr.io/.../umh-core:tag1 -t ghcr.io/.../umh-core:tag2"
define DEPOT_BUILD
	depot build $(CI_ARGS) $(EXTRA_ARGS) \
		$(MC_BUILD_ARGS) \
		--project $(DEPOT_PROJECT_ID) \
		--push \
		--progress=plain -f Dockerfile \
		$(TAGS) .
endef

# Check for CI, add junit report if in CI
ifeq ($(CI), true)
    INTEGRATION_REPORT_FLAG := --junit-report=integration-test-report.xml -ldflags="-X 'github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/version.AppVersion=$(VERSION)'"
else
    INTEGRATION_REPORT_FLAG :=
endif

UNIT_LABEL_FILTER := !integration && !redpanda-extended && !tls && !live
# Explicit list: excludes integration/ (requires Docker; has its own make target)
UNIT_TEST_PKGS := ./cmd/... ./internal/... ./pkg/... ./test/...
# Package that runs its Ginkgo suite in parallel (--procs); must be kept separate
UNIT_TEST_PKGS_PARALLEL := ./pkg/fsmv2/scenarios/...
# All unit-test packages except the parallel ones (evaluated on first use)
UNIT_TEST_PKGS_SERIAL = $(shell go list -tags=test ./cmd/... ./internal/... ./pkg/... ./test/... | grep -v 'fsmv2/scenarios' | tr '\n' ' ')
# The fsmv2 module (./fsmv2) is its own Go module, so umh-core's ./... does not
# reach it. vet, lint, nilaway, test, unit-test and benchmark also run there.
FSMV2_DIR := fsmv2

build:
build-pprof:       EXTRA_ARGS := --build-arg PPROF=true
build-debug:       EXTRA_ARGS := --build-arg DEBUG=true

# Local builds (existing behavior preserved)
build build-pprof build-debug: build-protobuf download-docker-binaries
	$(call DOCKER_BUILD)

# CI build using Depot (multi-arch)
# Note: Skips build-protobuf since pb.go files are committed to repo
# Usage: make build-depot DEPOT_PROJECT_ID=xxx TAGS="-t ghcr.io/.../umh-core:v1.0.0" VERSION=v1.0.0
# Release images always link the Management Console module.
build-depot: MANAGEMENTCONSOLE := true
build-depot: download-docker-binaries
	$(call DEPOT_BUILD)

FOSSA_DEPS_PATH := $(SRC_ROOT)/.fossa-vendored

# Regenerates fossa-deps.yml in .fossa-vendored/ at repo root.
# Kept out of umh-core/ so the source-level FOSSA scan does not pick it up.
.PHONY: fossa-deps
fossa-deps:
	@mkdir -p $(FOSSA_DEPS_PATH)
	@printf '%s\n' \
		'# Copyright 2025 UMH Systems GmbH' \
		'#' \
		'# Licensed under the Apache License, Version 2.0 (the "License");' \
		'# you may not use this file except in compliance with the License.' \
		'# You may obtain a copy of the License at' \
		'#' \
		'#     http://www.apache.org/licenses/LICENSE-2.0' \
		'#' \
		'# Unless required by applicable law or agreed to in writing, software' \
		'# distributed under the License is distributed on an "AS IS" BASIS,' \
		'# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.' \
		'# See the License for the specific language governing permissions and' \
		'# limitations under the License.' \
		'' \
		'# Generated via "make fossa-deps" — do not edit by hand.' \
		'custom-dependencies:' \
		'  - name: redpanda' \
		'    version: "$(REDPANDA_VERSION)"' \
		'    license: "BUSL-1.1"' \
		'    metadata:' \
		'      homepage: https://redpanda.com' \
		'      description: Kafka-compatible streaming broker (raw COPY into image)' \
		'  - name: s6-overlay' \
		'    version: "$(S6_OVERLAY_VERSION)"' \
		'    license: "ISC"' \
		'    metadata:' \
		'      homepage: https://github.com/just-containers/s6-overlay' \
		'      description: Process supervisor init (tarball extracted)' \
		> $(FOSSA_DEPS_PATH)/fossa-deps.yml

FLAVOR ?=                         # empty → normal build
BUILD_TARGET = $(if $(FLAVOR),build-$(FLAVOR),build)
S6_PERSIST ?=                     # empty → temp directory (default), true → persistent /data/services

# Common Docker environment variables - only pass if S6_PERSIST is exactly "true"
DOCKER_ENV = $(if $(filter true,$(S6_PERSIST)),-e S6_PERSIST_DIRECTORY=true,)

stop-and-remove-umh-core-latest:
	docker stop $(IMAGE_NAME) || true
	docker rm $(IMAGE_NAME) || true
	docker rmi $(IMAGE_NAME):$(TAG) || true

# Cleanup Docker, Go build cache and test cache
cleanup-ci:
	echo "Docker cleanup - removing everything"
	echo " - Running containers:"
	docker ps -a || true
	echo " - Stopping all containers"
	docker stop $$(docker ps -aq) 2>/dev/null || true
	echo " - Removing all containers"
	docker rm $$(docker ps -aq) 2>/dev/null || true
	echo " - Removing all images"
	docker rmi $$(docker images -q) 2>/dev/null || true
	echo " - Pruning Docker build cache"
	docker builder prune -a -f || true
	echo " - Pruning Docker system"
	docker system prune -a -f --volumes || true
	echo " - Cleaning Go build cache"
	go clean -cache -modcache || true
	echo " - Cleaning Go test cache"
	go clean -testcache || true

cleanup-tmp:
	rm -rf ./tmp/*

cleanup-data:
	rm -rf ./data/*

cleanup-all: cleanup-ci cleanup-tmp cleanup-data

vet:
	go vet -tags=test ./...
	cd $(FSMV2_DIR) && go vet -tags=test ./...

lint:
	golangci-lint run --fix ./...
	cd $(FSMV2_DIR) && golangci-lint run --fix ./...

nilaway:
	# See lefthook.yaml for more details
	nilaway \
		-include-pkgs="github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core" \
		-exclude-pkgs="github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/service/redpanda" \
		-exclude-errors-in-files="integration/" \
		./...
	cd $(FSMV2_DIR) && nilaway \
		-include-pkgs="github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core" \
		./...

# Meta target for vet, nilaway and lint
vet-nilaway-lint: vet nilaway lint

test: vet-nilaway-lint
	go test -race -v -tags=test ./...
	cd $(FSMV2_DIR) && go test -race -v -tags=test ./...

unit-test:
ifeq ($(CI), true)
	FAILED=0; \
	gotestsum --junitfile unit-test-report.xml -- -race -v -tags=test -count=1 -failfast -p 4 \
		$(UNIT_TEST_PKGS_SERIAL) \
		-args -ginkgo.label-filter='$(UNIT_LABEL_FILTER)' -ginkgo.no-color || FAILED=1; \
	(cd $(FSMV2_DIR) && gotestsum --junitfile ../unit-test-report-fsmv2.xml -- -race -v -tags=test -count=1 -failfast -p 4 \
		./... \
		-args -ginkgo.label-filter='$(UNIT_LABEL_FILTER)' -ginkgo.no-color) || FAILED=1; \
	go run github.com/onsi/ginkgo/v2/ginkgo run --procs=30 --race --tags=test \
		--label-filter='$(UNIT_LABEL_FILTER)' --junit-report=unit-test-report-parallel.xml \
		--no-color \
		$(UNIT_TEST_PKGS_PARALLEL) || FAILED=1; \
	exit $$FAILED
else
	go test -race -v -tags=test -count=1 -failfast -p 4 \
		$(UNIT_TEST_PKGS_SERIAL) \
		-args -ginkgo.label-filter='$(UNIT_LABEL_FILTER)'
	cd $(FSMV2_DIR) && go test -race -v -tags=test -count=1 -failfast -p 4 ./... \
		-args -ginkgo.label-filter='$(UNIT_LABEL_FILTER)'
	go run github.com/onsi/ginkgo/v2/ginkgo run --procs=30 --race --tags=test \
		--label-filter='$(UNIT_LABEL_FILTER)' \
		$(UNIT_TEST_PKGS_PARALLEL)
endif

# Sequential fallback using ginkgo directly (no fail-fast, full failure report, covers ./...)
unit-test-fail-slow: vet-nilaway-lint
	go run github.com/onsi/ginkgo/v2/ginkgo -r --tags=test --race --label-filter='$(UNIT_LABEL_FILTER)' ./...

benchmark:
	@echo "Running benchmarks..."
	go test -race -bench=. -benchmem ./...
	cd $(FSMV2_DIR) && go test -race -bench=. -benchmem ./...

benchmark-config:
	@echo "Running config package benchmarks..."
	cd pkg/config && go test -bench=. -benchmem

# More specific benchmarks can be added as needed
benchmark-s6:
	@echo "Running S6 benchmarks..."
	cd pkg/service/s6 && go test -bench=. -benchmem

# More specific benchmarks can be added as needed
benchmark-s6-parse-log:
	@echo "Running S6 parseLogLine benchmarks..."
	cd pkg/service/s6 && go test -bench=ParseLogLine -benchmem

benchmark-benthos-metrics:
	@echo "Running Benthos metrics benchmarks..."
	cd pkg/service/benthos_monitor && go test -bench=. -benchmem

benchmark-redpanda-metrics:
	@echo "Running Redpanda metrics benchmarks..."
	cd pkg/service/redpanda_monitor && go test -bench=. -benchmem

benchmark-s6-time:
	@echo "Running S6 time benchmarks..."
	cd pkg/service/s6 && go test -bench=. -benchmem

benchmark-encoding:
	@echo "Running encoding benchmarks..."
	cd pkg/communicator/pkg/encoding && go test -bench=. -benchmem -benchtime=10s -count=1

# Meta target to setup the environment for the tests
pre-test: build-protobuf stop-all-pods

# - Injects VERSION via ldflags into AppVersion for proper error identification in Sentry
# - CI test failures SHOULD be reported to Sentry (unlike local dev failures)
# - Helps identify flaky tests by consistently tracking failures in CI pipelines
# - Outputs JUnit report for PR test result reporting
# - INTEGRATION_PROCS sets how many specs run at once; each runs its own umh-core container (2 CPUs, 4 GB)
INTEGRATION_PROCS ?= 2
integration-test: pre-test
	VERSION=$(VERSION) go run github.com/onsi/ginkgo/v2/ginkgo -r --tags=test --label-filter='integration' --fail-fast --procs=$(INTEGRATION_PROCS) $(INTEGRATION_REPORT_FLAG) ./...

redpanda-extended-test: pre-test
	go run github.com/onsi/ginkgo/v2/ginkgo -r --tags=test --label-filter='redpanda-extended' --fail-fast --timeout=1.5h ./...

badssl-test: pre-test
	go run github.com/onsi/ginkgo/v2/ginkgo -r --tags=test --label-filter='tls' --fail-fast ./...

# vendor-sync-regenerate.sh tidies, vendors and strips the Management Console
# source, as the Renovate vendor sync does. It uses MC_READ_TOKEN if set, and
# your git credentials otherwise, and the installed Go (GOTOOLCHAIN=local).
VENDOR_SYNC_REGENERATE := $(ROOT_DIR)/.github/scripts/vendor-sync-regenerate.sh

update-go-dependencies:
	go get -u ./...
	cd $(FSMV2_DIR) && go get -u ./...
	$(VENDOR_SYNC_REGENERATE)

MC_MODULE := github.com/united-manufacturing-hub/ManagementConsole

# moves the module pin to REF, a ManagementConsole commit on staging or a tag
bump-managementconsole:
	@test -n "$(REF)" || { echo "usage: make bump-managementconsole REF=<commit or tag>"; exit 1; }
	@status="$$(gh api repos/united-manufacturing-hub/ManagementConsole/compare/staging...$(REF) --jq .status)"; \
	  [ "$$status" = "behind" ] || [ "$$status" = "identical" ] || { echo "$(REF) is not on ManagementConsole staging"; exit 1; }
	GOPRIVATE=$(MC_MODULE) go get $(MC_MODULE)/cryptolib@$(REF)
	version="$$(go list -m -f '{{.Version}}' $(MC_MODULE)/cryptolib)"; \
	  go mod edit -replace=$(MC_MODULE)/shared@v0.0.0=$(MC_MODULE)/shared@$$version
	$(VENDOR_SYNC_REGENERATE)

# Print version variables for use in other scripts/tools
print-versions:
	@echo "S6_OVERLAY_VERSION=$(S6_OVERLAY_VERSION)"
	@echo "BENTHOS_UMH_VERSION=$(BENTHOS_UMH_VERSION)"
	@echo "REDPANDA_VERSION=$(REDPANDA_VERSION)"
	@echo "DLV_VERSION=$(DLV_VERSION)"

# Print the Go version
## Used by go-analysis.yml
print-golang-version:
	@echo "$(GOLANG_VERSION)"

# Print the Nilaway version
## Used by go-analysis.yml
print-nilaway-version:
	@echo "$(NILAWAY_VERSION)"

## Install buf for protobuf generation
install-buf:
	@echo "Installing buf via Go..."
	@go install github.com/bufbuild/buf/cmd/buf@v$(BUF_VERSION)
	@echo "Buf installed via Go"

## Generate go files from protobuf for topic browser
build-protobuf: install-buf
	@echo "Installing protobuf dependencies..."
	@go install google.golang.org/protobuf/cmd/protoc-gen-go@v$(PROTOC_GEN_GO_VERSION)
	@echo "Generating Go from protobuf..."
	@mkdir -p pkg/communicator/models/topicbrowser/pb
	@rm -f pkg/communicator/models/topicbrowser/pb/topic_browser_data.pb.go || true
	buf generate \
		--template='{"version":"v1","plugins":[{"plugin":"go","out":"pkg/communicator/models/topicbrowser/pb","opt":["paths=source_relative"]}]}' \
		pkg/communicator/models/topicbrowser/proto
	@echo "Go protobuf files generated successfully."

###############################################################################
# Build flavors and configuration options:                                    #
#                                                                             #
# FLAVOR - controls build type:                                              #
#   make test-dfc              → uses normal  image (build)                  #
#   make test-dfc FLAVOR=pprof → uses pprof   image (build-pprof)            #
#   make test-dfc FLAVOR=debug → uses delve   image (build-debug)            #
#                                                                             #
# S6_PERSIST - controls S6 directory persistence:                            #
#   make test-dfc              → uses /tmp/umh-core-services (default)       #
#   make test-dfc S6_PERSIST=true → uses /data/services (for debugging)     #
#                                                                             #
# Can be combined:                                                           #
#   make test-dfc FLAVOR=debug S6_PERSIST=true                              #
###############################################################################
# To extract pprof data use:
# http://localhost:6060/debug/pprof/profile?seconds=20
# And open it with flamegraph.com

test-empty: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-empty.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		$(IMAGE_NAME):$(TAG)

test-clean-install: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-e API_URL=https://management.umh.app/api \
		-e RELEASE_CHANNEL=enterprise \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		$(IMAGE_NAME):$(TAG)

test-comm: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-comm.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		-e AUTH_TOKEN=$(AUTH_TOKEN) \
		-e LOGGING_LEVEL=DEBUG \
		$(IMAGE_NAME):$(TAG)

test-benthos: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-benthos.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-e LOGGING_LEVEL=DEBUG \
		$(DOCKER_ENV) \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		$(IMAGE_NAME):$(TAG)

test-benthos-single: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-benthos-single.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-e LOGGING_LEVEL=DEBUG \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		$(IMAGE_NAME):$(TAG)

test-redpanda: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-redpanda.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-e LOGGING_LEVEL=DEBUG \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		$(IMAGE_NAME):$(TAG)

test-dfc: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-dataflow.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		-e LOGGING_LEVEL=DEBUG \
		$(DOCKER_ENV) \
		$(IMAGE_NAME):$(TAG)


test-protocolconverter: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-protocolconverter.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		-e LOGGING_LEVEL=DEBUG \
		$(DOCKER_ENV) \
		$(IMAGE_NAME):$(TAG)

test-protocolconverter-templated: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-protocolconverter-templated.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		-e LOGGING_LEVEL=DEBUG \
		$(IMAGE_NAME):$(TAG)

test-connection: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-connection.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		-e LOGGING_LEVEL=DEBUG \
		$(IMAGE_NAME):$(TAG)

# GraphQL API Demo: Complete GraphQL server with real-time simulator data
#
# USAGE: cd umh-core && make test-graphql
#
# This target starts UMH Core with GraphQL API enabled and built-in simulator providing real data.
# Perfect for quick testing and development without requiring MQTT/Redis infrastructure.
#
# FEATURES:
# - GraphQL server on port 8090 with Gin framework
# - Real-time UNS topics from built-in simulator (enabled by default in example)
# - GraphiQL Playground for interactive querying
# - CORS enabled for web development
# - No external dependencies required
# - To disable simulator: set agent.simulator=false in config.yaml
#
# ENDPOINTS:
# - http://localhost:8090/graphql    - GraphQL API endpoint
# - http://localhost:8090/           - GraphiQL Playground (interactive UI)
# - http://localhost:8081/metrics    - Prometheus metrics
#
# SAMPLE QUERIES:
# - All topics: { topics { topic metadata { key value } } }
# - With events: { topics { topic lastEvent { ... on TimeSeriesEvent { producedAt stringValue } } } }
# - Filtered:   { topics(filter: {text: "topic1"}) { topic } }
# - Limited:    { topics(limit: 3) { topic } }
# - Single:     { topic(topic: "uns.topic1") { topic } }
#
# TROUBLESHOOTING:
# - If GraphQL server doesn't start, check internal logs: /data/logs/umh-core/current
# - Look for "Starting GraphQL server on port 8090" in logs
# - Ensure ports 8090 and 8081 are not in use
# - Container must have config.yaml with graphql.enabled=true
# - Example config has simulator=true for immediate demo data
# - Set agent.simulator=false to disable simulator in production
#
# TECHNICAL NOTES:
# - Built-in simulator generates realistic UNS topics with proper structure
# - Simulator automatically populates topic browser cache every second
# - GraphQL schema supports both time series and relational events
# - Server uses graceful shutdown with 3-second timeout
# - See pkg/communicator/graphql/README.md for detailed documentation
test-graphql: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-graphql.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-e LOGGING_LEVEL=DEBUG \
		-p 8081:8080 \
		-p 8090:8090 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		$(IMAGE_NAME):$(TAG)

test-debug: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-benthos-broken.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		-e LOGGING_LEVEL=DEBUG \
		$(IMAGE_NAME):$(TAG)

test-allow-insecure-tls: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	@cp $(PWD)/examples/example-config-empty.yaml $(PWD)/data/config.yaml
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		-e LOGGING_LEVEL=DEBUG \
		-e ALLOW_INSECURE_TLS=true \
		$(IMAGE_NAME):$(TAG)

# This run configuration allows easy start without overwriting the config.yaml
test-no-copy: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-e LOGGING_LEVEL=DEBUG \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		-p 8090:8090 \
		$(IMAGE_NAME):$(TAG)

# This test runs the UMH Core instance with a proxy (on the host machine) to the backend.
# On the host install mitmproxy (for example via brew install mitmproxy)
# Then run mitmweb --listen-port 6060
test-mitm: stop-and-remove-umh-core-latest $(BUILD_TARGET)
	@mkdir -p $(PWD)/data
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-e LOGGING_LEVEL=DEBUG \
		-e HTTP_PROXY=http://host.docker.internal:6060 \
		-e HTTPS_PROXY=https://host.docker.internal:6060 \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		$(IMAGE_NAME):$(TAG)


pod-shell:
	docker exec -it $(IMAGE_NAME) /bin/bash

stop-all-pods:
	# Stops all pods starting with $(IMAGE_NAME)
	docker ps -q --filter "name=$(IMAGE_NAME)*" | xargs -r docker stop
	# Remove all pods starting with $(IMAGE_NAME) (also show stopped pods)
	docker ps -a -q --filter "name=$(IMAGE_NAME)*" | xargs -r docker rm

push:
	@echo "Pushing $(IMAGE_NAME):$(TAG) to registry"
	@if [ -z "$(REGISTRY)" ]; then \
		echo "Error: REGISTRY environment variable is not set"; \
		exit 1; \
	fi
	docker tag $(IMAGE_NAME):$(TAG) $(REGISTRY)/$(IMAGE_NAME):$(TAG)
	docker push $(REGISTRY)/$(IMAGE_NAME):$(TAG)

# Push with platform-specific tag (used in CI)
push-platform:
	@echo "Pushing $(IMAGE_NAME):$(TAG) for $(TARGETARCH) to registry"
	@if [ -z "$(REGISTRY)" ]; then \
		echo "Error: REGISTRY environment variable is not set"; \
		exit 1; \
	fi
	@if [ -z "$(TAG)" ]; then \
		echo "Error: TAG environment variable is not set"; \
		exit 1; \
	fi
	@PLATFORM_SHORT="$(TARGETARCH)"; \
	PLATFORM_TAG="$(TAG)-$${PLATFORM_SHORT}"; \
	echo "Tagging $(IMAGE_NAME):$(TAG) as $(REGISTRY)/$(IMAGE_NAME):$${PLATFORM_TAG}"; \
	docker tag $(IMAGE_NAME):$(TAG) $(REGISTRY)/$(IMAGE_NAME):$${PLATFORM_TAG}; \
	echo "Pushing $(REGISTRY)/$(IMAGE_NAME):$${PLATFORM_TAG}"; \
	docker push $(REGISTRY)/$(IMAGE_NAME):$${PLATFORM_TAG}

# Build and push in one command (for CI)
build-push: build push-platform

# Retrieve metrics from the UMH Core instance and save them to a file
dump-metrics:
	curl -s http://localhost:8081/metrics > metrics.txt

run:
	@echo "Running $(IMAGE_NAME):$(TAG)"
	docker rm -f $(IMAGE_NAME)
	docker run \
		--name $(IMAGE_NAME) \
		-v $(PWD)/data:/data \
		-p 8081:8080 \
		-p 4195:4195 \
		-p 6060:6060 \
		-p 40000:40000 \
		--memory $(MEMORY) \
		--cpus $(CPUS) \
		$(IMAGE_NAME):$(TAG)
