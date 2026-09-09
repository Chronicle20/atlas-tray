# Windows, Build Tags, and the Tray

This is the highest-risk area of the codebase. The first implementation attempt
spent six consecutive commits on system tray panics before the branch was
abandoned. Read this before touching tray, window, or win32 code.

## Build tag pairs

The repo uses three kinds of tag pair. Know which one you are in.

| Pair | Tags | Purpose |
|------|------|---------|
| `assets.go` / `assets_dev.go` | `!dev` / `dev` | embedded frontend assets vs. dev server |
| `build_production.go` / `build_dev.go` | `production` / `!production` | application options per build type |
| `*_windows.go` / `*_other.go` | `windows` / `!windows` | platform-specific implementations |

**Consequences for testing.** Because `assets.go` under the default tags
expects embedded frontend assets that only exist after a frontend build, tests
must run with `-tags=dev`:

```bash
go test -tags=dev ./... -count=1
```

Omitting the tag produces confusing embed failures that look unrelated to the
change you made.

## Platform-specific code

Every Windows-only implementation needs a non-Windows counterpart so the
package still compiles on the development host:

```go
//go:build windows

package icons

func extractIcon(path string) (*ExtractorResult, error) {
    // win32 calls
}
```

```go
//go:build !windows

package icons

func extractIcon(path string) (*ExtractorResult, error) {
    return nil, fmt.Errorf("icon extraction is only supported on Windows")
}
```

Rules:

- The stub must have the **identical signature** to the real implementation.
- The stub returns a clear error, not a zero value that looks like success.
- Never guard platform code with a runtime `runtime.GOOS == "windows"` check
  where a build tag belongs — the win32 symbols still have to link.
- Windows-only tests carry `//go:build windows` (see
  `tray/windows_compatibility_test.go`). They do not run on WSL, so they are
  not evidence of anything on your machine.

## The tray

`tray.TrayManager` wraps a Wails `*application.SystemTray` plus a reference to
the main window. It owns show/hide/toggle, the context menu, and the quit and
visibility callbacks.

**Tray initialization must never be fatal.** `main.go` treats a failed
`Initialize()` as a warning and shows the window as a fallback, because an app
that is neither in the tray nor on screen is unreachable — the user's only
recourse is Task Manager.

```go
if err := trayManager.Initialize(); err != nil {
    log.Printf("Warning: Failed to initialize system tray: %v", err)
    mainWindow.Show()   // fallback: never leave the user with nothing
}
```

Apply the same defensiveness inside the manager. Wails v3 is pre-1.0 and its
tray API has changed shape between alpha releases; a call that worked in an
earlier alpha may now return a nil handle. Nil-check what the framework hands
back before dereferencing it, and recover rather than propagate a panic out of
a tray callback — a panic on the tray goroutine takes the whole process down
with no visible error.

**Verify Wails APIs against the module source**, not memory. The vendored
version is pinned in `go.mod`; read the actual signatures there. Most of the
historical churn in this repo came from calling an API shape that no longer
existed.

## Icons

`icons` extracts an executable's icon on Windows via win32 and falls back to a
user-supplied PNG when one is configured. Extraction is I/O and syscall heavy —
resolve icons lazily and cache, do not extract on every render pass.

## Process launching

`launcher.InstallationManager` starts child processes and tracks them by ID
with a `ProcessStatus`, monitoring each for termination. Launch failures are
typed (`LaunchError` with a `LaunchErrorType`) so the frontend can distinguish
"file not found" from "access denied".

- Argument strings are parsed by `parseArguments`, which handles quoting and
  escapes. Never hand a raw argument string to the shell.
- The child's working directory is the executable's own directory
  (`getExecutableDirectory`) — games generally require this.
- Concurrent launches of the same installation are supported by design; instance
  counts are tracked per installation.
- `Shutdown()` must leave no orphaned tracked processes.

## What you cannot verify from WSL

Say so explicitly rather than implying otherwise:

- tray icon rendering, menu behavior, click handling
- window show/hide, position and size restoration
- win32 icon extraction
- actually launching a Windows executable

You *can* verify: it compiles, non-Windows-tagged tests pass, and CI on
`windows-latest` is green. That is a compile-and-unit-test signal, not a
working-application signal.
