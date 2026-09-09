# Testing Conventions

## Running tests

```bash
go test -tags=dev ./... -count=1        # all packages
go test -tags=dev ./config/ -count=1    # one package
```

`-tags=dev` is required (see [patterns-windows.md](patterns-windows.md)).
`-count=1` disables caching. CI runs each package as a separate sequential
invocation:

```bash
go test -tags=dev -v . -count=1
go test -tags=dev -v ./config/ -count=1
go test -tags=dev -v ./icons/ -count=1
go test -tags=dev -v ./launcher/ -count=1
go test -tags=dev -v ./tray/ -count=1
go test -tags=dev -v ./validation/ -count=1
```

This sequencing exists because tests that touch the filesystem and process
tables interfered with each other. If your test only passes in isolation, that
is a bug in the test, not a reason to leave it — the fix is usually a unique
temp directory rather than a shared fixture path.

## Style

Table-driven tests are the default:

```go
func TestValidateName(t *testing.T) {
    tests := []struct {
        name    string
        input   string
        wantErr bool
    }{
        {"valid", "v97", false},
        {"empty", "", true},
        {"too long", strings.Repeat("a", 300), true},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            // ...
        })
    }
}
```

## Filesystem isolation

Anything that reads or writes config must use `t.TempDir()`. Never touch the
real `%APPDATA%` path from a test, and never leave files behind — a test that
writes to a fixed path is the usual cause of the parallel-execution failures
described above.

Cover the recovery paths, not just the happy path: a corrupt config file, a
config at an older schema version, a missing directory, and a config path that
points somewhere unwritable.

## Platform-tagged tests

Tests that exercise win32 or tray behavior carry `//go:build windows` and only
run in CI. When adding one:

- Put it in a `_windows_test.go`-style file with the tag, so the package still
  builds on Linux.
- Do not assume it ran locally. If it is the only coverage for your change,
  report that the change is unverified outside CI.

## Process tests

`launcher` tests spawn real processes. Use a harmless, always-present binary
for the target, assert on tracked state rather than on side effects, and always
shut the manager down in a `t.Cleanup` so no process outlives the test.

## Frontend

There is no test runner in `frontend/package.json`. The only frontend
verification is:

```bash
cd frontend && npm run build      # runs tsc, then vite build
```

Treat a TypeScript error as a test failure. Do not claim frontend tests pass —
there are none to run.

## Before claiming completion

- Run the full suite and paste the actual output.
- Run `go build ./...`.
- Name anything that could not be verified on this host (see the Windows list
  in [patterns-windows.md](patterns-windows.md)).
- Never report a result you did not observe.
