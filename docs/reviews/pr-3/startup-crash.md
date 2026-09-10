# Startup crash on Windows — diagnosis

Reported after the first manual run of the built exe: brief flash, no window,
no tray icon, process gone. `%APPDATA%\MapleLauncher\settings.json` was created
with `window.visible=false`; `config.json` was not.

## Root cause

`tray/icon.ico` was a six-image ICO whose entries were all PNG-compressed
(21677 bytes, 6 `ICONDIRENTRY`s, each starting `89 50 4e 47`).

`tray.go` handed those raw bytes to `SetIcon`. Because `Initialize()` runs
before `app.Run()`, the systray had no platform impl yet, so the bytes were
stored (`systemtray.go:135`) and the tray creation deferred
(`application.go:865`). At `Run()` the deferred systray executed:

```
application.go:604          go func() { defer handlePanic(); pending.Run() }()
systemtray_windows.go:245   lo.Must(w32.CreateSmallHIconFromImage(s.parent.icon))
w32/icon.go:63              CreateIconFromResourceEx(&fileData[0], len(fileData), ...)
```

`CreateIconFromResourceEx` takes the resource bits of a **single** image. It
rejects a complete `.ico` container with its `ICONDIR` header and directory
array, and returns NULL. `lo.Must` panics on the resulting error, and the panic
is not survivable:

```
mainthread.go:27       defer handlePanic()
panic_handler.go:102   defaultPanicHandler -> globalApplication.fatal(...)
application.go:428     handleFatalError -> os.Exit(1)
```

It was silent because `build_production.go:12` sets `log.SetOutput(io.Discard)`
and passes `Logger: nil`, which resolves to `slog` over `io.Discard`
(`application.go:64`) — and a tray app has no console. The settings.json written
at `main.go:24` is the last thing that happens before `app.Run()`, which is why
it existed and `config.json` did not.

Wails' own tray icons (`pkg/icons/systray-light.png`) are PNGs. PNG is the
format this path is built for.

## Two further defects found while tracing

Neither caused the crash; both would have surfaced immediately after it.

- **`Windows.DisableQuitOnLastWindowClosed` was never set.** Only the Mac
  equivalent was. `application_windows.go:341` quits the process when the last
  window closes, contradicting `minimizeToTrayOnClose`.
- **Both `mainWindow.Show()` calls in `main.go` were no-ops.** They ran before
  `app.Run()`, where `webview_window.go:455` returns early while
  `globalApplication.impl` is nil. The tray-failure fallback never showed a
  window and a saved-visible session never restored.

## Fixes

| Commit | Change |
|---|---|
| `2410465` | Embed the 32×32 PNG lifted from the ICO; reject a non-PNG icon in `Initialize` before Wails can exit the process |
| `f869075` | Set `Windows.DisableQuitOnLastWindowClosed: true` in both build variants |
| `90ca36a` | Move the visibility decision into a `Common.ApplicationStarted` handler |

## Verification status

`TestTrayIconIsWindowsCompatible` cannot run on the Linux dev host — the `tray`
package needs pkg-config/GTK to compile — so it is verified by CI on Windows.

**Confirmed.** The `CreateIconFromResourceEx` rejection was originally inferred
from the Win32 contract and from Wails' own use of PNGs, not observed. A manual
run of the rebuilt exe settled it: the app starts and the tray icon appears.
Swapping the PNG in for the ICO is what fixed the startup crash.

Nothing here was catchable by CI as it stands: every one of these defects lives
in code that compiles and unit-tests cleanly. The manual Windows checklist in
`requirements-and-correctness.md` remains the only check that would have found
them.
