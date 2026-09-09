# Anti-Patterns

Each of these has actually cost this project time.

## Calling a Wails v3 API from memory

Wails v3 is pre-1.0. Tray, window, and application APIs changed shape between
alpha releases, and the repo's history is full of commits titled "fix system
tray implementation following official Wails v3 pattern". Read the pinned
module source before calling an API you have not just read.

## Letting a panic reach the tray goroutine

The app runs with no console. A panic in a tray callback kills the process
silently, and the user's only symptom is that the icon vanished. Nil-check what
the framework returns and recover at the callback boundary.

## Treating tray initialization failure as fatal

If the tray fails and the window is not shown, the application is running,
invisible, and unreachable. Always fall back to showing the window.

## `runtime.GOOS == "windows"` instead of a build tag

A runtime check does not prevent win32 symbols from being linked into a Linux
build. Use `//go:build windows` with a stub of identical signature.

## A platform stub that returns success

```go
//go:build !windows
func extractIcon(path string) (*ExtractorResult, error) {
    return &ExtractorResult{}, nil   // WRONG — looks like it worked
}
```

Return an explicit error. A stub that fakes success turns a compile-time
platform gap into a silent runtime one.

## Running tests without `-tags=dev`

Produces embed errors about missing frontend assets that look like they have
nothing to do with your change. Costs ten minutes every time.

## Changing a bound signature without regenerating bindings

Both sides compile. The frontend calls an undefined function at runtime. Run
`wails3 generate bindings` before testing the frontend. The output is
gitignored — regenerate it, don't commit it.

## Business logic in `app.go`

`app.go` is the binding surface. Logic there is untestable except through the
frontend and invisible to the package that owns the concept. Push it down.

## Sorting a region's installations

Order within a region is user-controlled via drag and drop and is persisted.
Sorting it destroys user intent. Regions themselves *are* sorted
alphabetically — do not confuse the two.

## Leaving an empty region behind

Removing the last installation from a region must delete the region key. An
empty region renders as a stray empty header in the UI.

## Overwriting a config file you failed to parse

The config is hand-editable and may have been written by an older build. On a
parse failure, migrate, then attempt backup recovery, then surface the error —
never silently save an empty config over it.

## Deferring persistence to shutdown

The user quits from the tray, or the OS kills the process. `OnShutdown` is not
guaranteed to run. Persist user-visible mutations immediately.

## Returning Go internals as user-facing errors

Bound method errors are rendered as toasts. "invalid memory address or nil
pointer dereference" is not a message a user can act on. Wrap with `%w` for
debugging; keep the outermost message human.

## Returning a nil map from a bound getter

The frontend iterates the result without a guard. Return `make(config.Config)`,
not nil.

## Claiming Windows behavior works from WSL

You can claim it compiles and that non-Windows tests pass. Tray rendering,
window state, icon extraction, and process launching are unverified until they
run on Windows. Say which is which.
