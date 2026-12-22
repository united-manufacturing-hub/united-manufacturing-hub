# CLAUDE.md

This repository holds two products:

1. **UMH Core** (`umh-core/`): the single-container edge gateway. Most work happens here.
2. **UMH Classic** (`deployment/united-manufacturing-hub/`): the Kubernetes deployment with Helm charts.

Pull requests target `staging`, the default branch. `main` still exists but is no longer used.

## Engineering Handbook

The [UMH Engineering Handbook](https://engineering.umh.app) describes how we build, test and ship. Reviewers check our work against its rules. https://engineering.umh.app/llms.txt lists every page. It also says how to ask the handbook a question.

Before you start any work, such as code, a pull request or a ticket, read every page whose rules apply to it. Ask the handbook about anything those pages do not answer. Before you hand the work to someone else, check it against those pages.

## Terminology

The YAML and the code still use older names than the UI:

- **Bridge** (UI) = `protocolConverter:` (YAML) = protocol converter (code)
- **Stand-alone Flow** (UI) = `dataFlow:` (YAML) = data flow component, DFC (code)

## Build and test

Run everything from `umh-core/`. `make help` lists the common targets.

```bash
go test -tags=test -count=1 ./pkg/<pkg>/...   # one package; without the tag, some tests are skipped silently
make unit-test                                # what CI runs
make vet && make nilaway                      # required in CI
golangci-lint run ./... && (cd fsmv2 && golangci-lint run ./...)   # not in CI, runs on push
make test-no-copy                             # build the image and run it with your current config
```

- `fsmv2/` is its own Go module. A command such as `go test ./...` in `umh-core/` does not reach it.
- `make test` and `make lint` run golangci-lint with `--fix`, so they change files.
- `make cleanup-all` removes every Docker container, image and unnamed volume on your machine, also those of other projects. It also clears the Go caches and deletes everything in `umh-core/data/`, your local instance's config included.
- Unit tests focus on business logic. Do not mock FSM internals.

## Architecture

- `umh-core/fsmv2/` (the FSMv2 framework) and `umh-core/pkg/fsmv2/` (the workers): read `umh-core/fsmv2/CLAUDE.md` before you work in either.
- `umh-core/pkg/fsm/`: the FSMv1 state machines. Legacy.
- `umh-core/pkg/communicator/`: the connection to the Management Console and the action handlers (`actions/`). The package doc of `router/` describes how actions and status travel.
- `umh-core/pkg/config/`: `config.yaml` is the source of truth. umh-core renders every benthos config from it, so an edit to a rendered config is overwritten.
- `umh-core/docs/`: the user documentation, published at docs.umh.app.

## Debugging a running instance

The UI can show a stale status while data flows, so check the logs in `/data/logs/<service>/current` and the Kafka topics (`rpk topic consume`) too. `umh-core/docs/reference/container-layout.md` explains the service names, log files and S6 directories. A benthos-umh service directory holds the rendered config at `config/benthos.yaml`. `umh-core/tools/s6-analyzer` reads the S6 state of a service directory: PID, uptime and exit codes.

## Changelog

Add an entry with `make changelog` in `umh-core/`, which asks for the kind and the text. Without prompts, from `umh-core/`:

```bash
make "$PWD/.tools/changie"   # installs changie
./.tools/changie new --kind fixes --body "..."
```

`umh-core/.changie.yaml` lists the kinds. Which one to use and how to word the entry is on [the handbook's changelog page](https://engineering.umh.app/engineering/development-process/how-to-ship/changelog.md). No Linear IDs in the entry text.

- **Check**: `make lint-changelog-fragments` runs the lint that CI runs.
- **Images and multi-line entries**: indent continuation lines by two spaces, e.g. `--body $'Text\n  ![alt](./changelog-images/name.png)'`.
- **Fixing a released entry**: edit `umh-core/.changelog/<version>.md`, never `umh-core/CHANGELOG.md`, run `make rebuild-changelog` and commit both files. The PR needs the `skip-changelog-guard` label, because CI rejects a change to a released section.
