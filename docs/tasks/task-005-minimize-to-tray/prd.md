# Minimize to Tray — Product Requirements Document

Version: v1
Status: Draft
Created: 2026-09-10
---

## 1. Overview

atlas-tray already treats the window's **close** button as "hide to tray": a hook
on `events.Common.WindowClosing` registered in `main.go` calls
`App.HandleWindowClose()`, which consults `settings.minimizeToTrayOnClose` and
cancels the close when the setting is true. The tray icon then becomes the only
way back into the app.

The **minimize** button has no such treatment. Pressing it sends the window to
the Windows taskbar, so a user who minimizes ends up with the app present in two
places at once — a taskbar button *and* a tray icon — which is exactly the
duplication the tray was meant to eliminate. For a launcher that is expected to
sit idle in the background most of the time, minimize is the more natural gesture
than close, and it is the one that currently does the wrong thing.

This task makes the minimize button hide the window to the tray, behind a new,
independently configurable setting. The implementation must be flash-free: the
window must not visibly animate into the taskbar before disappearing, which means
intercepting the minimize *before* Windows performs it rather than reacting to
the `WindowMinimise` event that Wails emits after the fact.

## 2. Goals

Primary goals:

- Pressing the window's minimize button hides the app to the system tray instead
  of placing it in the taskbar, when the new setting is enabled.
- The transition is flash-free: no visible minimize animation, no taskbar button
  appearing and then vanishing.
- Restoring from the tray returns the window to its previous size and position
  with keyboard focus, and leaves Windows with no residual minimized state.
- Minimize-to-tray and close-to-tray are separately configurable, so a user can
  have one without the other.
- Existing `settings.json` files migrate forward with the new setting enabled,
  without losing any existing field.
- The Windows-specific interception lives behind `//go:build windows` with a
  non-Windows stub, so the Linux/WSL dev build keeps compiling.

Non-goals:

- Building a Settings UI. Like `minimizeToTrayOnClose` today, the new setting is
  editable only by hand in `settings.json`. Exposing both toggles in the
  frontend is a separate task.
- Changing the close-to-tray behavior, the tray context menu, or the tray icon.
- A "start minimized to tray" launch option.
- Global hotkeys or per-installation window behavior.
- Keeping a taskbar button alive while hidden to tray. Hidden means tray-only,
  matching the existing close path.

## 3. User Stories

- As a user who keeps the launcher running all day, I want the minimize button to
  tuck the app into the tray so that my taskbar isn't cluttered with a window I
  only touch a few times a day.
- As a user who minimizes the launcher, I want the window to vanish cleanly
  rather than flashing down to the taskbar first, so the app feels deliberate
  rather than glitchy.
- As a user restoring the launcher from the tray, I want it to come back exactly
  where and how I left it, with focus, so I can click a launch button
  immediately.
- As a user who prefers a taskbar button, I want to turn minimize-to-tray off in
  `settings.json` without also losing close-to-tray.
- As an existing user upgrading, I want my current settings preserved and the new
  behavior on by default, so nothing I previously configured is lost.

## 4. Functional Requirements

### 4.1 Minimize interception

- **FR-1.** When the user presses the window's minimize button and
  `settings.minimizeToTray` is `true`, the window MUST be hidden to the tray:
  the window is not visible, the taskbar button is gone, and the tray icon
  remains.
- **FR-2.** The minimize MUST be intercepted before Windows carries it out. The
  `SC_MINIMIZE` system command (`WM_SYSCOMMAND`, `wParam & 0xFFF0 ==
  SC_MINIMIZE`) MUST be consumed rather than forwarded to the default window
  procedure, so no minimize animation runs and the window never enters the
  `WS_MINIMIZE` state.
- **FR-3.** With `settings.minimizeToTray` set to `false`, minimize MUST behave
  exactly as it does today: the window minimizes to the taskbar and the
  interception is a no-op pass-through.
- **FR-4.** The interception MUST NOT alter any other `WM_SYSCOMMAND` command
  (`SC_MAXIMIZE`, `SC_RESTORE`, `SC_CLOSE`, `SC_MOVE`, `SC_SIZE`,
  `SC_KEYMENU`, …); all non-`SC_MINIMIZE` commands are forwarded unchanged.
- **FR-5.** Minimize requests that do not arrive as `SC_MINIMIZE` — notably
  <kbd>Win</kbd>+<kbd>D</kbd> (show desktop) and <kbd>Win</kbd>+<kbd>M</kbd>,
  which the shell performs without a `WM_SYSCOMMAND` to the window — are out of
  scope for flash-free handling. The app MUST NOT break under them: it may
  legitimately end up minimized to the taskbar, and restoring it from there MUST
  produce a usable window.
- **FR-6.** If the tray is unavailable (`trayErr != nil` in `main.go`), the
  interception MUST be disabled entirely and minimize MUST fall through to normal
  taskbar behavior. Hiding a window with no tray icon to restore it from would
  make the app unreachable — the same reasoning the close hook already applies.

### 4.2 Restore

- **FR-7.** Selecting the tray icon (or its Show menu item) after a tray-minimize
  MUST show the window at the position and size recorded in
  `settings.window`, and give it keyboard focus.
- **FR-8.** After restore, `WebviewWindow.IsMinimised()` MUST report `false`, and
  the window MUST accept input immediately — no click-through-to-nothing, no
  window that repaints only after being dragged.
- **FR-9.** Restore MUST route through the existing
  `TrayManager.ShowMainWindow()` path so that the window visibility callback
  fires and visibility state stays consistent with the close-to-tray path.

### 4.3 Persistence

- **FR-10.** Hiding to tray via minimize MUST set `settings.window.visible` to
  `false`, through the same
  `TrayManager.SetWindowVisibilityCallback` → `App.UpdateWindowVisibility` path
  the close route already uses.
- **FR-11.** Restoring from the tray MUST set `settings.window.visible` back to
  `true`.
- **FR-12.** A failure to persist visibility MUST NOT block or reverse the
  show/hide. It is logged as a warning, matching the existing callback in
  `main.go`.

### 4.4 Configuration

- **FR-13.** A new boolean setting `minimizeToTray` controls this behavior. It is
  independent of `minimizeToTrayOnClose`; all four combinations of the two are
  valid and MUST behave as specified.
- **FR-14.** `minimizeToTray` defaults to `true` for new installs and for
  existing settings files that do not contain the key.
- **FR-15.** An existing `settings.json` MUST load with every other field intact
  after the new key is introduced, whether it is the versioned wrapper form or
  the legacy flat form that `MigrationManager` upgrades.

## 5. Binding Surface

One new bound method on `App`, plus one unexported helper.

```go
// HandleWindowMinimise reports whether a minimize request should be turned into
// a hide-to-tray. Returns true when the window was hidden to the tray (the
// caller must swallow the minimize), false when the minimize should proceed
// normally.
func (a *App) HandleWindowMinimise() bool
```

Semantics, mirroring `HandleWindowClose` but with the return value inverted in
meaning (that inversion must be stated in the doc comment, because
`HandleWindowClose` returns "allow the close" and this returns "I handled it"):

| Condition | Return | Side effect |
|---|---|---|
| `a.settingsManager == nil` | `false` | none; log |
| `minimizeToTray` is `false` | `false` | none; log |
| `minimizeToTray` is `true` | `true` | `a.HideMainWindow()` |

Error cases the caller must handle: none — the method cannot fail. It returns a
plain `bool`, not `(bool, error)`, so the Wails binding generator produces a
straightforward JS signature and the win32 caller has no error path to swallow.

Note that this method is bound (exported on `App`) for symmetry with
`HandleWindowClose` and so it is reachable from the frontend and from tests, but
its only production caller is the Windows message hook in `main.go`. If the
design phase concludes it should not be part of the JS surface, it may be made
unexported — but then, like `setQuitFunc`, the reason must be recorded in a
comment.

Bindings MUST be regenerated (`wails3 generate bindings`) after adding the
method. A stale `frontend/bindings/github.com/Chronicle20/atlas-tray/` is a
silent runtime failure.

## 6. Configuration Schema

### New field

`config.Settings` (`config/models.go:85`) gains:

```go
// MinimizeToTray hides the window to the tray when the minimize button is
// pressed, instead of sending it to the taskbar. Distinct from
// MinimizeToTrayOnClose, which governs the close button.
MinimizeToTray bool `json:"minimizeToTray"`
```

`DefaultSettings()` sets it to `true`, alongside the existing
`MinimizeToTrayOnClose: true`.

### The default-true trap

**This is the highest-risk requirement in the task.** `CurrentSettingsVersion`
stays at `1`, so there is no numbered migration step that runs for existing
files. An existing `settings.json` with no `minimizeToTray` key unmarshals into
a `Settings` whose `MinimizeToTray` is the Go zero value `false` — silently
producing the opposite of FR-14, and then writing that `false` to disk at the
next settings save of any kind. A plausible zero value surviving a missing-key
path and reaching disk is this codebase's characteristic defect; it must be
designed against explicitly, not assumed away.

Two viable shapes, to be chosen in the design phase:

1. **Pointer field.** `MinimizeToTray *bool` on the wire struct, normalized to a
   concrete `true` on load when nil. Unambiguous, but changes the field's type
   everywhere it is read.
2. **Presence-aware normalization.** Decode into a shape that records whether the
   key was present (custom `UnmarshalJSON`, or a decode into
   `map[string]json.RawMessage` before the typed decode), then apply the default
   only when it was absent. Follows the precedent of the `NormalizeTheme` call in
   `SettingsManager.Load()`, which likewise fixes up a field on every load
   without a version bump (`config/settings.go`, the CS-2/CS-3 comment).

Whichever is chosen, the requirement is the same: **a settings file lacking the
key MUST load as `true`, and a settings file containing `"minimizeToTray":false`
MUST load as `false` and stay `false` across a save/reload round trip.** Both
cases need their own test.

### Migration

- Versioned wrapper files (`{"version":1,"data":{…}}`) without the key: load with
  `minimizeToTray` = `true`, every other field preserved.
- Legacy flat files: `MigrationManager.MigrateSettings()` upgrades them to the
  wrapper form as it does today, and the same default applies.
- Files that already contain the key: value honored verbatim, in both forms.
- No bump to `CurrentSettingsVersion` is required by this change. If the design
  phase concludes a bump is warranted, the migration step must preserve
  `configPath`, `window`, `minimizeToTrayOnClose`, `debugConsole`, and `theme`.

### Accessors

`SettingsManager` gains `GetMinimizeToTray() bool` and
`SetMinimizeToTray(bool) error`, mirroring the existing
`GetMinimizeToTrayOnClose` / `SetMinimizeToTrayOnClose` pair, including the
`sync.RWMutex` discipline — these are read from the win32 message hook and
written from the bound surface, on different goroutines.

## 7. Component Impact

| Component | Change |
|---|---|
| `config/models.go` | New `MinimizeToTray` field (or pointer form); `DefaultSettings()` sets `true`. |
| `config/settings.go` | `GetMinimizeToTray` / `SetMinimizeToTray`; default-on-missing normalization in `Load()`. |
| `config/migration.go` | Preserve the new field across the flat→wrapper migration; apply the default when absent. |
| `app.go` | New `HandleWindowMinimise()`; doc comment covering the inverted return relative to `HandleWindowClose`. |
| `main.go` | Wire the minimize interception after the tray is initialized, gated on `trayErr != nil` (FR-6), next to the existing `WindowClosing` hook. |
| **new** `minimize_windows.go` | `//go:build windows`. Subclasses the main window's procedure via `NativeWindow()` + `comctl32!SetWindowSubclass`, consumes `SC_MINIMIZE` when `HandleWindowMinimise()` returns true, forwards everything else. Must remove the subclass on shutdown. |
| **new** `minimize_other.go` | `//go:build !windows`. No-op stub with the identical signature so the WSL build and `go vet` stay green. |
| `tray/tray.go` | Likely unchanged — `ShowMainWindow`/`HideMainWindow` already do the right thing. If restore leaves residual minimized state (FR-8), an `UnMinimise()` call is added to `ShowMainWindow`. |
| `frontend/` | No changes. No new UI; bindings are regenerated only because a bound method was added. |

## 8. Non-Functional Requirements

- **Windows compatibility.** Windows 10 1809+ and Windows 11, matching the
  existing support surface documented in `docs/WINDOWS_COMPATIBILITY_TESTING.md`.
  `SetWindowSubclass` requires comctl32 v6, which the app already depends on via
  its manifest; if that assumption does not hold, the design must say so and fall
  back rather than crash.
- **No panics.** The tray/win32 surface in this repo has a history of startup
  panics (six consecutive commits in the first implementation attempt). The
  window procedure runs on the UI thread; a panic there takes down the app. The
  subclass callback MUST recover, log, and forward to the default proc, following
  the existing `recoverTrayCallback` pattern in `tray/tray.go`.
- **Clean shutdown.** The subclass MUST be removed before the window is
  destroyed. A dangling subclass callback invoked after teardown is a crash on
  exit.
- **Responsiveness.** Hide-to-tray MUST be perceptually immediate. The settings
  write that records `visible: false` MUST NOT block the hide — the window
  disappears first, persistence follows.
- **Failure surfacing.** A failure to install the subclass is logged and degrades
  to normal taskbar minimize. It MUST NOT block startup and MUST NOT surface a
  dialog; the app remains fully usable, just without the new behavior.
- **Dev-host buildability.** `go build ./...` and `go test -tags=dev ./...` MUST
  pass on Linux/WSL. No win32 call may leak into a file Linux compiles.
- **Test discipline.** Tests exercising the message-hook behavior are
  Windows-tagged. Green tests on WSL prove only that the config and `app.go`
  layers are correct — they say nothing about whether minimize actually hides the
  window.

## 9. Open Questions

1. **Subclass vs. message hook.** `SetWindowSubclass` (comctl32) is the
   conventional approach, but Wails beta.20 owns the window procedure and may or
   may not tolerate a subclass cleanly. The design phase must verify this against
   the vendored `webview_window_windows.go` rather than assuming — the
   `WM_SYSCOMMAND` handling at `webview_window_windows.go:1735` and the
   `SIZE_MINIMIZED` path at `:1827` are the relevant prior art.
2. **Documented fallback.** If subclassing proves unworkable, the fallback is a
   hook on `events.Windows.WindowMinimise` that calls `Hide()` + `UnMinimise()`
   after the fact. This yields a brief taskbar flash, which the user explicitly
   rejected as the primary approach — so falling back is a scope decision to
   escalate, not one to make silently during implementation.
3. **Wails `Hide()` and `WS_MINIMIZE`.** If the minimize is fully consumed, the
   window never enters the minimized state and `Hide()` alone should suffice.
   Needs confirmation on real Windows that no `UnMinimise()` is required on the
   restore path (FR-8).
4. **Field shape for the default-true trap.** Pointer vs. presence-aware
   normalization (§6). Decide in design; both need the same two tests.
5. **`Win`+`D` interaction.** FR-5 leaves this as taskbar-minimize. Whether that
   inconsistency is acceptable long-term, or whether a later task should also
   catch `WM_SIZE`/`SIZE_MINIMIZED` as a backstop, is unresolved.
6. **Should `HandleWindowMinimise` be bound at all?** §5 proposes exported for
   symmetry; the counter-argument is that nothing in the frontend calls it.

## 10. Acceptance Criteria

Config layer (testable on WSL):

- [ ] `config.Settings` has a `minimizeToTray` JSON field; `DefaultSettings()`
      yields `true`.
- [ ] A settings file with **no** `minimizeToTray` key loads as `true`. (test)
- [ ] A settings file with `"minimizeToTray":false` loads as `false` and is still
      `false` after a save/reload round trip. (test)
- [ ] A legacy flat settings file migrates to the versioned wrapper with
      `minimizeToTray` = `true` and every pre-existing field preserved
      (`configPath`, `window`, `minimizeToTrayOnClose`, `debugConsole`,
      `theme`). (test)
- [ ] `GetMinimizeToTray` / `SetMinimizeToTray` exist and hold the
      `SettingsManager` mutex correctly.

App layer (testable on WSL):

- [ ] `App.HandleWindowMinimise()` returns `false` with a nil settings manager.
      (test)
- [ ] Returns `false` and does not hide when `minimizeToTray` is `false`. (test)
- [ ] Returns `true` and hides when `minimizeToTray` is `true`. (test)
- [ ] All four combinations of `minimizeToTray` × `minimizeToTrayOnClose` produce
      the specified close and minimize outcomes. (test)

Platform layer:

- [ ] `minimize_windows.go` is `//go:build windows`; `minimize_other.go` is
      `//go:build !windows` with an identical signature.
- [ ] `go build ./...` and `go test -tags=dev ./... -count=1` pass on WSL.
- [ ] Windows-tagged tests cover `SC_MINIMIZE` consumption and non-`SC_MINIMIZE`
      pass-through.
- [ ] The subclass callback recovers from panics and forwards to the default
      proc.
- [ ] The subclass is removed on shutdown.

Bindings:

- [ ] `wails3 generate bindings` run; `frontend/bindings/` committed and current.
- [ ] `npm run build` (which runs `tsc`) passes.

Manual Windows verification (required — CI green does not cover any of this):

- [ ] Minimize button hides the app to the tray with **no** visible taskbar flash
      or minimize animation.
- [ ] While hidden, there is no taskbar button; the tray icon is present.
- [ ] Tray click restores the window at its prior size and position, focused and
      immediately interactive.
- [ ] With `minimizeToTray` set to `false`, minimize goes to the taskbar as
      before.
- [ ] With the tray unavailable, minimize goes to the taskbar and the app stays
      reachable.
- [ ] Maximize, restore, close, move, and resize are all unaffected.
- [ ] Quitting while tray-minimized and relaunching behaves per `window.visible`
      = `false` (starts hidden to tray).
- [ ] No panic on startup, on repeated minimize/restore cycles, or on exit.
