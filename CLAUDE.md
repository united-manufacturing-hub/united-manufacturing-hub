# CLAUDE.md

This repository holds two products:

1. **UMH Core** (`umh-core/`): the single-container edge gateway. Most work happens here.
2. **UMH Classic** (`deployment/united-manufacturing-hub/`): the Kubernetes deployment with Helm charts.

How we work is in the Engineering Handbook (links below). What umh-core does for users is in `umh-core/docs/`, published at docs.umh.app. This file holds what you need to work in this repository.

## Terminology

The YAML and the code still use older names than the UI:

- **Bridge** (UI) = `protocolConverter:` (YAML) = protocol converter (code)
- **Stand-alone Flow** (UI) = `dataFlow:` (YAML) = data flow component, DFC (code)

## Essential Commands

Run these from `umh-core/` (targets are in `umh-core/Makefile`).

**Build**: `make build` (standard), `make build-debug` (debug), `make build-pprof` (profiling)

**Test**: `make test` (all), `make unit-test`, `make integration-test`, `make benchmark`. One package: `go test -tags=test -count=1 ./pkg/<pkg>/...`

**Dev**: `make test-graphql` (port 8090), `make pod-shell`, `make test-no-copy` (use current config), `make test-debug`

**Clean** (destructive): `make stop-all-pods`, `make cleanup-all`

**MUST run before completing tasks**: `make vet`, `make nilaway` (both required in CI), `golangci-lint run ./...`

**Git**: Default branch is `staging`. Lefthook runs `make vet`, gofmt and license headers on commit; nilaway, golangci-lint and a protobuf sync check (`make build-protobuf`) on push.

## Architecture

- `umh-core/cmd/main.go`: entry point. Reads `/data/config.yaml` and starts the control loop.
- `umh-core/pkg/fsm/`: FSMv1 state machines (Benthos, Redpanda, S6, …). Legacy. The package doc describes the files every component has.
- `umh-core/fsmv2/` (the FSMv2 framework, its own Go module) and `umh-core/pkg/fsmv2/` (the workers). Read `umh-core/fsmv2/CLAUDE.md` before working in either.
- `umh-core/pkg/communicator/`: Management Console connection, action handlers (`actions/`), status subscribers. The package doc of `router/` describes how actions and status travel.
- `umh-core/pkg/config/`: `config.yaml` parsing, templates and variables. `config.yaml` is the source of truth: umh-core renders every benthos config from it.
- `umh-core/docs/`: user-facing GitBook docs (rules in `umh-core/docs/CLAUDE.md`).

## Testing

- Ginkgo v2 with Gomega matchers. Integration tests use Testcontainers.
- Unit tests focus on business logic. Do not mock FSM internals.

## Changelog

Every PR with user-visible changes adds a changelog fragment with `make changelog`, run from `umh-core/`. It asks for the kind and the entry text and writes a file to `umh-core/.changelog/unreleased/`. Without prompts: `./.tools/changie new --kind fixes --body "..."` (run `make changelog` once first to install changie). Which section an entry belongs in and how it is worded are on [the handbook's changelog page](https://engineering.umh.app/engineering/development-process/how-to-ship/changelog.md); `/changelog-entry` drafts one.

- **Kinds**: `action`, `new`, `improvements`, `fixes`, `security`, `earlyaccess`, rendering as `### Action required`, `### New Features`, `### Improvements`, `### Fixes`, `### Security updates` and `### Early access`. No Linear IDs in the entry text.
- **Write the entry only.** `.changie.yaml` supplies each section's heading and, for Security updates and Early access, its opening sentence.
- **Do not edit `umh-core/CHANGELOG.md`**: changie generates it from one `.changelog/<version>.md` per release, and CI fails if they differ.
- **Releases**: a bot keeps a release PR ("Release umh-core vX.Y.Z") open against `staging`. Approving and merging it releases. `umh-core/RELEASING.md` describes the process.
- **Fixing a released entry**: edit `umh-core/.changelog/<version>.md`, run `make rebuild-changelog`, commit both files and add the `skip-changelog-guard` label.
- **Fragment lint**: the `validate-changelog` CI job also lints `umh-core/.changelog/unreleased/` and rejects a markdown heading inside an entry body (after `changie batch` it would become a real heading). `make lint-changelog-fragments` in `umh-core/` runs the same lint locally.
- **Images and multi-line entries**: indent continuation lines by two spaces, e.g. `--body $'Text\n  ![alt](./changelog-images/name.png)'`.

PRs that change code under `umh-core/` must add a fragment or edit a `.changelog/<version>.md`, or CI fails. The `skip-changelog-guard` label bypasses the check (for CI/CD, refactoring, or test-only changes). The check reads labels from the event that started the run, so after adding the label, push a commit to re-run it.

## Reading logs in a running instance

umh-core is one container. S6 supervises every process in it: the agent, Redpanda and one benthos-umh process per flow. Each process logs to `/data/logs/<service>/`: `current` is the live file, `@<timestamp>.s` an archive rotated cleanly, and `@<timestamp>.u` the file that was `current` when the container was killed. The UI can show stale status while data flows, so check the logs and the Kafka topics too (`rpk topic consume`). Service names, rotation and S6 directories: `umh-core/docs/reference/container-layout.md`. A benthos-umh service directory holds the rendered config at `config/benthos.yaml`. `umh-core/tools/s6-analyzer` reads a service directory's S6 state: PID, uptime and exit codes.

## Engineering Handbook

The [UMH Engineering Handbook](https://engineering.umh.app) describes how we build, test and ship. Reviewers check our work against its rules. https://engineering.umh.app/llms.txt lists every page. It also says how to ask the handbook a question.

Before you start any work, such as code, a pull request or a ticket, read every page whose rules apply to it. Ask the handbook about anything those pages do not answer. Before you hand the work to someone else, check it against those pages.
