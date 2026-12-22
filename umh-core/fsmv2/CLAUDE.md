# FSMv2

The rules every FSMv2 worker follows are on the handbook page [FSMv2 workers](https://engineering.umh.app/engineering/development-process/how-to-build/coding-standards/architecture/fsmv2-workers.md). Errors follow [Error management](https://engineering.umh.app/engineering/development-process/how-to-build/coding-standards/architecture/error-management.md).

Start with [`README.md`](README.md). It explains the framework, how to create a worker and which example to copy. This file adds what the README does not say.

## Architecture test

After every change to a worker, run the architecture test from `umh-core/`:

```bash
go test -tags=test -count=1 ./pkg/fsmv2/ -ginkgo.focus=Architecture -v
```

Do not filter with `-run Architecture`. The whole Ginkgo suite is one Go test, `TestFsmv2`, so that filter runs no specs and still passes.

The test checks the worker patterns only in `../pkg/fsmv2/workers/`. For a worker in another directory under `../pkg/fsmv2/` it checks only the logging and the error messages.

## Where to read

| Topic | Where |
|---|---|
| A worker that only polls something and reports health | The package doc of `simple/`. `../pkg/fsmv2/cpu/` is an example. |
| Dependencies a worker needs, and worker metrics | [`DEPENDENCIES.md`](DEPENDENCIES.md) |
| Where production sets the dependencies | `../cmd/fsmv2.go` |
| Writing a scenario | `../pkg/fsmv2/scenarios/SCENARIOS.md` |
| Porting an FSMv1 component | `MIGRATION.md` |
