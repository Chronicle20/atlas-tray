# Minimize to Tray — Design

Task: task-005-minimize-to-tray
PRD: `docs/tasks/task-005-minimize-to-tray/prd.md` (approved)
Status: Draft for review
Created: 2026-09-10
Wails version verified against: `v3.0.0-beta.20` (per `go.mod`)

---

## 1. Summary

The minimize button is intercepted at the Win32 message level and turned into a
hide-to-tray, using the `WndProcInterceptor` hook that Wails already exposes as
a supported application option. No window subclassing, no `comctl32`, no
`syscall.NewCallback`, and — because the interceptor's signature and
`WebviewWindow.NativeWindow()` are platform-neutral Go types — **no new
`_windows.go` / `_other.go` build-tag pair**.

The default-true configuration trap is solved with a custom
`Settings.UnmarshalJSON` that seeds the default *before* decoding, so every
decode path in `MigrationManager` inherits it without a version bump and without
changing the field's type.

Three deviations from the PRD are proposed in §8. They are simplifications, not
scope reductions; each is called out for explicit acknowledgement because two of
them delete PRD acceptance criteria.

---

## 2. Verified findings (Open Questions resolved)

Everything in this section was read out of the module cache at
`$(go env GOMODCACHE)/github.com/wailsapp/wails/v3@v3.0.0-beta.20`, not recalled.

| PRD Q | Finding | Evidence |
|---|---|---|
| Q1 — subclass vs. hook | Neither is needed. Wails exposes `Options.Windows.WndProcInterceptor`, invoked at the top of the class window procedure for **every** message, before any Wails handling. Returning `shouldReturn=true` makes the message loop return our code, so Wails' own `WM_SYSCOMMAND` arm and `DefWindowProc` never run. | `application_options.go:272-276`, `application_windows.go:231-245` |
| Q1 — does it see our window? | Yes. The app registers one window class with `WndProc = syscall.NewCallback(m.wndProc)` and every webview window is created with that class name. | `application_windows.go:214`, `webview_window_windows.go:477-479` |
| Q1 — is `SC_MINIMIZE` free? | Wails' own `WM_SYSCOMMAND` arm handles only `SC_KEYMENU`; `SC_MINIMIZE` falls through to `DefWindowProc`. Consuming it displaces nothing. | `webview_window_windows.go:1735-1752` |
| Q3 — is `UnMinimise()` needed on restore? | No, and it is already handled anyway. A consumed `SC_MINIMIZE` never reaches `DefWindowProc`, so no `WM_SIZE`/`SIZE_MINIMIZED` is generated and `isMinimizing` is never set. Separately, `focus()` — which `TrayManager.ShowMainWindow()` already calls — calls `unminimise()` when `isMinimised()`. So the `Win`+`D` case (FR-5) self-heals on restore too. | `webview_window_windows.go:1827-1839`, `:1098-1106` |
| Q4 — field shape | Presence-aware, via `Settings.UnmarshalJSON`. See §5. | — |
| Q6 — bind `HandleWindowMinimise`? | No. Unexported, per the escape hatch the PRD itself grants. See §8.2. | `app.go:256-265` (`setQuitFunc` precedent) |
| Reentrancy (not in PRD) | Calling `mainWindow.Hide()` from inside the interceptor is safe. `Hide()` → `InvokeSync` → `dispatchOnMainThread`, which has a same-thread fast path that calls the function directly instead of posting it. No deadlock. | `webview_window.go:528-534`, `mainthread.go:23-31`, `application.go:981-987` |
| Cleanup (NFR) | Nothing to clean up. We install no callback of our own and own no native resource, so the PRD's "remove the subclass on shutdown" requirement dissolves. Post-destroy safety comes from `NativeWindow()` returning `nil` once `isDestroyed()`. | `webview_window.go:1659-1665` |
| `pkg/w32` on Linux | `//go:build windows` on every file, so it may not be imported from an untagged file. We therefore declare the two constants we need locally rather than importing `w32`. | `w32/constants.go:1`, `w32/user32.go:1` |

---

## 3. Architecture

```
 Windows message loop (UI thread)
   │
   │  WM_SYSCOMMAND, wParam&0xFFF0 == SC_MINIMIZE
   ▼
 minimizeGate.intercept                 minimize.go        (untagged, unit-tested)
   │  ├─ recover() ──► pass through
   │  ├─ not SC_MINIMIZE for our HWND ──► pass through (shouldReturn=false)
   │  └─ tray unavailable ──► pass through
   ▼
 App.handleWindowMinimise() bool        app.go             (unit-tested)
   │  consults SettingsManager.GetMinimizeToTray()
   ▼
 App.HideMainWindow()  ──►  TrayManager.HideMainWindow()   (unchanged)
   │                          ├─ mainWindow.Hide()          ← window is gone
   │                          └─ windowVisibilityCallback(false)
   ▼                                    │
 return (0, true) — message consumed    ▼
 ⇒ no DefWindowProc, no minimize        App.UpdateWindowVisibility(false) ──► settings.json
   animation, no taskbar button
```

Restore is the existing path, untouched: tray click → `TrayManager.ShowMainWindow()`
→ `Show()` + `Focus()` → visibility callback → `visible: true`.

### Units and their boundaries

| Unit | Purpose | Depends on | Testable on WSL |
|---|---|---|---|
| `isMinimizeSysCommand(msg, wParam)` | Pure predicate over raw message args | nothing | yes |
| `minimizeGate` | Holds the wiring (window, tray availability, app) and owns the interceptor closure | `*App`, `*application.WebviewWindow` | yes, except the HWND compare |
| `App.handleWindowMinimise()` | Policy: consult the setting, hide, report handled | `SettingsManager`, `TrayManager` | yes |
| `config.Settings` + accessors | Persistence and the default-true guarantee | — | yes |

The HWND comparison is the only line whose real behaviour cannot be observed on
Linux, and it is a single equality test.

---

## 4. The interception (`minimize.go`, new, no build tag)

```go
// WM_SYSCOMMAND / SC_MINIMIZE, declared locally rather than imported from
// Wails' pkg/w32, because every file in that package is //go:build windows and
// this file must compile on the Linux dev host. These two values are ABI
// constants, not calls - there is nothing platform-specific to link against.
const (
	wmSysCommand = 0x0112 // WM_SYSCOMMAND
	scMinimize   = 0xF020 // SC_MINIMIZE
	// The low four bits of wParam are reserved for the system's internal use,
	// so a system command must be compared after masking. SC_RESTORE (0xF120)
	// and SC_MAXIMIZE (0xF030) differ above the mask, so this cannot alias them.
	scMask = 0xFFF0
)

// isMinimizeSysCommand reports whether a raw window message is a request to
// minimise. Kept as a free function so the bit twiddling is unit-testable off
// Windows, which is where this repo's win32 mistakes have historically hidden.
func isMinimizeSysCommand(msg uint32, wParam uintptr) bool {
	return msg == wmSysCommand && wParam&scMask == scMinimize
}

// minimizeGate turns the minimise button into a hide-to-tray.
//
// Wiring order is load-bearing: the interceptor closure is handed to
// application.New before the window exists and before the tray is initialised,
// so window and trayAvailable are filled in afterwards. Both writes happen on
// the goroutine that later calls app.Run, and app.Run is what starts pumping
// messages on that same (OS-locked) thread - so the writes are ordered before
// any read. Do not set these from another goroutine.
type minimizeGate struct {
	app           *App
	window        *application.WebviewWindow
	trayAvailable bool
}

// intercept implements application.WindowsOptions.WndProcInterceptor.
//
// This runs for every message the application receives, on the UI thread, so
// the cheap message test comes first and nothing here allocates on the common
// path. Returning shouldReturn=false leaves the message entirely alone.
func (g *minimizeGate) intercept(hwnd uintptr, msg uint32, wParam, lParam uintptr) (uintptr, bool) {
	if !isMinimizeSysCommand(msg, wParam) {
		return 0, false
	}

	// A panic on the UI thread kills a windowless tray app with no visible
	// error. Same reasoning as recoverTrayCallback in tray/tray.go; the
	// difference is the outcome - a recovered panic here must let the minimise
	// proceed normally rather than swallow it.
	handled := false
	func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("Recovered from panic in minimize interceptor: %v", r)
				handled = false
			}
		}()
		handled = g.hideToTray(hwnd)
	}()

	if handled {
		return 0, true
	}
	return 0, false
}

// hideToTray reports whether this SC_MINIMIZE was consumed.
func (g *minimizeGate) hideToTray(hwnd uintptr) bool {
	// FR-6: hiding with no tray icon to restore from would make the app
	// unreachable. Same reasoning as the WindowClosing hook in main.go.
	if !g.trayAvailable || g.app == nil || g.window == nil {
		return false
	}

	// NativeWindow returns nil before the window has an impl and after it is
	// destroyed (webview_window.go:1659). Either way we cannot prove this
	// message is ours, so let Windows minimise normally.
	native := g.window.NativeWindow()
	if native == nil || uintptr(native) != hwnd {
		return false
	}

	return g.app.handleWindowMinimise()
}
```

`unsafe` is imported only for the `unsafe.Pointer` → `uintptr` conversion of a
handle Wails already returned to us; no pointer arithmetic.

### Why not the alternatives

- **`SetWindowSubclass` (comctl32), the PRD's primary plan.** Requires a
  `syscall.NewLazyDLL` load, a `syscall.NewCallback` that must outlive the
  window and then be torn down in the right order, an assumption about comctl32
  v6 in the manifest, and a Windows-only file with a stub twin. It buys nothing
  the supported option does not already give us, and every one of those extra
  moving parts is in the exact class that cost this repo six commits.
- **`SetWindowLongPtr(GWL_WNDPROC)` + `CallWindowProc`.** Both wrappers exist in
  Wails' `w32` (`user32.go:653`, `:673`), so this is cheaper than comctl32 — but
  it still needs `syscall.NewCallback`, a Windows-tagged file, and it silently
  fights anything else that subclasses later.
- **`events.Windows.WindowMinimise` after the fact.** Rejected by the PRD: the
  event is emitted from the `SIZE_MINIMIZED` arm (`webview_window_windows.go:1827`),
  i.e. after Windows has already animated the window into the taskbar. Also, by
  that point `w.isMinimizing` is true and `chromium.Hide()` has run, so restore
  would have to unwind state we never needed to enter.

### Where the interceptor is installed

`createAppWithBuildOptions` builds `application.Options` in both `build_dev.go`
and `build_production.go`, and both already carry an identical copy of the
`Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true}` block
plus its comment. Rather than add a second copy of a second field to each,
extract the shared block:

```go
// app_options.go (new, no build tag)
func windowsAppOptions(gate *minimizeGate) application.WindowsOptions
```

and take the gate as a new parameter:

```go
func createAppWithBuildOptions(appService *App, gate *minimizeGate) *application.App
```

`main.go` then reads:

```go
gate := &minimizeGate{app: appService}
app := createAppWithBuildOptions(appService, gate)
mainWindow := app.Window.NewWithOptions(...)
...
trayErr := trayManager.Initialize()
...
gate.window = mainWindow
gate.trayAvailable = trayErr == nil
```

placed next to the existing `WindowClosing` hook, which is where a reader will
look for the close/minimise pair.

---

## 5. Configuration (the default-true trap)

### Chosen shape: presence-aware decode via `Settings.UnmarshalJSON`

```go
// config/models.go

// UnmarshalJSON decodes settings with defaults pre-seeded, so a key that is
// absent from settings.json keeps its default instead of collapsing to Go's
// zero value.
//
// This exists for MinimizeToTray specifically (FR-14): it defaults to true, and
// without this hook an existing settings.json written before the field was
// introduced would load as false and then be saved back as false - a plausible
// zero value surviving a missing-key path and reaching disk, which is this
// codebase's characteristic defect.
//
// Both of MigrationManager's decode paths - the versioned wrapper's Data field
// and the legacy flat decode (migration.go:88, :110) - go through this method,
// so neither needs its own default handling and a future third path cannot
// forget it.
//
// Any future field whose default is not its zero value MUST be seeded here.
func (s *Settings) UnmarshalJSON(data []byte) error {
	// A distinct type breaks the recursion; it has identical fields and tags.
	type settingsWire Settings

	wire := settingsWire{MinimizeToTray: true}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}

	*s = Settings(wire)
	return nil
}
```

Field and default:

```go
// MinimizeToTray hides the window to the tray when the minimise button is
// pressed, instead of sending it to the taskbar. Distinct from
// MinimizeToTrayOnClose, which governs the close button; all four combinations
// are valid. Defaults to true - see UnmarshalJSON.
MinimizeToTray bool `json:"minimizeToTray"`
```

`DefaultSettings()` sets `MinimizeToTray: true` alongside
`MinimizeToTrayOnClose: true` (`config/models.go:103-117`), which covers the
no-file case (`migration.go:77-80`).

Properties this gives us, matched to the PRD's requirement:

- Key absent → `true`, in the wrapper form and the legacy flat form alike.
- `"minimizeToTray": false` → `false`. The field has no `omitempty`, so
  `SaveVersionedSettings` writes `false` explicitly and the next load sees a
  present key. Round trip holds.
- Field stays `bool`. No call site learns about a pointer, no nil deref, and
  `Settings` remains comparable in tests.
- `CurrentSettingsVersion` stays `1`. No migration step, no forward-compat
  breakage with an older binary reading the same file.

**Deliberately scoped:** the seed contains only `MinimizeToTray`. Seeding the
whole of `DefaultSettings()` would silently change the missing-key behaviour of
`MinimizeToTrayOnClose`, `Theme`, and the window geometry — defensible on its own
merits, out of scope here.

### Rejected

- **Pointer field `*bool`.** Correct but viral: every read needs a deref, the
  nil→`true` normalisation has to live in `SettingsManager.Load()` and so does
  *not* apply to callers that use `MigrationManager` directly (several tests
  do), and it introduces a nil-deref class where the trap it replaces was merely
  a wrong value.
- **Version bump to 2 with a migration step.** A migration receives an already
  decoded `Settings`, so it cannot distinguish "absent" from "explicitly false"
  (`migration.go:179-192`, `:208-218`) — it does not actually solve the problem,
  and it costs forward compatibility.

### Accessors (`config/settings.go`)

Mirror the existing pair at `config/settings.go:162-186` exactly, including the
`RWMutex` discipline — `GetMinimizeToTray` is read from the UI thread inside the
interceptor while `SetMinimizeToTray` writes from a bound method.

```go
func (sm *SettingsManager) GetMinimizeToTray() bool        // RLock
func (sm *SettingsManager) SetMinimizeToTray(bool) error   // Lock + saveLocked
```

---

## 6. App layer (`app.go`)

```go
// handleWindowMinimise reports whether a minimise request was turned into a
// hide-to-tray. true means the caller must swallow the minimise; false means
// let Windows minimise normally.
//
// Note the return value means the opposite of HandleWindowClose's, which
// reports "allow the close". This one reports "I handled it". They are not
// interchangeable.
//
// Unexported for the same reason as setQuitFunc: its only caller is
// minimizeGate in package main, and nothing in the frontend calls it. Exporting
// it would add a method to the generated JS surface that no caller uses, and
// oblige every future signature change to go through `wails3 generate
// bindings`.
func (a *App) handleWindowMinimise() bool {
	if a.settingsManager == nil {
		log.Println("No settings manager available, allowing normal minimise")
		return false
	}

	if !a.settingsManager.GetMinimizeToTray() {
		log.Println("Minimise to tray disabled, allowing normal minimise")
		return false
	}

	a.HideMainWindow()
	log.Println("Window hidden to tray instead of minimising")
	return true
}
```

It cannot fail, so it returns a plain `bool` — the interceptor has no error path
to swallow.

`tray/tray.go` is unchanged. `HideMainWindow` (`tray/tray.go:186-197`) already
hides and then fires the visibility callback in that order, which is what NFR
"responsiveness" requires: the window disappears before the settings write.
`ShowMainWindow` (`:172-184`) already covers FR-7/FR-8, including the `Win`+`D`
residual-minimise case, via the `focus()` → `unminimise()` path cited in §2.

---

## 7. Error handling

| Failure | Behaviour |
|---|---|
| Tray failed to initialise (`trayErr != nil`) | `gate.trayAvailable` stays false; every minimise passes through. App stays reachable (FR-6). |
| `NativeWindow()` returns nil (pre-impl, destroyed) | Pass through. Never guess that an unidentified HWND is ours. |
| Panic inside the gate | Recovered, logged, treated as "not handled" → normal minimise. Never propagates to the UI thread (NFR "no panics"). |
| Settings write fails | Logged as a warning by the existing callback in `main.go`; the hide is already done and is not reversed (FR-12). |
| `minimizeToTray` false | Pass-through no-op (FR-3). |
| Any non-`SC_MINIMIZE` message | Returns `(0, false)` before touching anything (FR-4). |
| `Win`+`D` / `Win`+`M` | No `WM_SYSCOMMAND` arrives; the window legitimately minimises to the taskbar and restores usably (FR-5). |

---

## 8. Deviations from the PRD — require acknowledgement

### 8.1 No `minimize_windows.go` / `minimize_other.go` pair

PRD §7 and §10 require the build-tag pair. It is unnecessary here:
`WndProcInterceptor`'s signature is `(uintptr, uint32, uintptr, uintptr) ->
(uintptr, bool)`, `WindowsOptions` is declared in an untagged file, and
`NativeWindow()` returns `unsafe.Pointer` on every platform. With the two ABI
constants declared locally instead of imported from the Windows-only `w32`
package, `minimize.go` needs no build tag at all.

What this buys: the predicate, the tray gate, the HWND guard, the panic
recovery, and the policy in `app.go` are all compiled *and* unit-tested on the
WSL dev host. The Windows-tagged tests the PRD asks for would have had nothing
left to cover beyond the constants.

Deletes these acceptance criteria: "`minimize_windows.go` is `//go:build
windows`…", "Windows-tagged tests cover `SC_MINIMIZE` consumption and
non-`SC_MINIMIZE` pass-through" (now ordinary WSL tests), and "the subclass is
removed on shutdown" (no subclass exists). Still fully in force: `go build
./...` and `go test -tags=dev ./... -count=1` green on WSL, and every item of
the manual Windows checklist.

### 8.2 `handleWindowMinimise` is unexported, so no bindings regeneration

PRD §5 proposes exporting it for symmetry, and explicitly permits unexported
provided the reason is recorded in a comment — which §6 does. Nothing in the
frontend calls it, and this task adds no UI. Deletes the "Bindings" acceptance
criteria (`wails3 generate bindings`, `npm run build`), because no bound method
changes and no frontend file is touched.

If you would rather keep the JS surface symmetric, say so and it becomes
`HandleWindowMinimise` plus a bindings regeneration step; nothing else in this
design moves.

### 8.3 `createAppWithBuildOptions` gains a parameter, and a shared options helper

Small, additive, and it removes an existing copy-paste between `build_dev.go`
and `build_production.go` — the kind of tidying that belongs to code you are
already editing. Both files must change either way, since that is where
`WindowsOptions` is constructed.

---

## 9. Testing

All of the following run on WSL with `go test -tags=dev ./... -count=1`.

**`config`**

1. Wrapper file with **no** `minimizeToTray` key loads as `true`, other fields intact.
2. Wrapper file with `"minimizeToTray":false` loads as `false`; after `Save()` +
   reload, still `false`. (Discriminating: it fails against the naive
   plain-`bool` implementation on case 1 and against a
   "default-true-on-every-load" implementation on case 2. Neither half is
   redundant.)
3. Legacy flat file migrates to the wrapper with `minimizeToTray` = `true` and
   `configPath`, `window`, `minimizeToTrayOnClose`, `debugConsole`, `theme` all
   preserved.
4. `DefaultSettings()` yields `true`.
5. `GetMinimizeToTray` / `SetMinimizeToTray` round trip.

Use the existing `APPDATA`-override pattern (`config/settings_test.go:18-21`).

**`main` (root package)**

6. `isMinimizeSysCommand` table: `(WM_SYSCOMMAND, 0xF020)` → true;
   `0xF024` (low bits set) → true; `SC_RESTORE`, `SC_MAXIMIZE`, `SC_CLOSE`,
   `SC_KEYMENU` → false; `WM_SIZE` with `wParam` 0xF020 → false.
7. `handleWindowMinimise` with `settingsManager == nil` → false.
8. `handleWindowMinimise` with the setting false → false, **and no hide**.
9. `handleWindowMinimise` with the setting true → true **and the window was
   hidden**. Observed, not assumed: build a `tray.NewTrayManager(&application.App{},
   &application.WebviewWindow{})`, register a visibility callback, and assert it
   received `false`. A zero `WebviewWindow`'s `Hide()` is safe — it sets
   `options.Hidden` and skips `InvokeSync` because `impl` is nil
   (`webview_window.go:528-534`) — which is the same shape
   `TestWindowVisibilityToggling` already relies on. This is what makes the test
   discriminating: without it, a `handleWindowMinimise` that returns `true` and
   forgets to hide passes.
10. `gate.intercept` pass-through cases, which need no HWND: `trayAvailable`
    false → `(0, false)`; `window` nil → `(0, false)`; non-minimise message →
    `(0, false)` without consulting settings.
11. All four combinations of `minimizeToTray` × `minimizeToTrayOnClose` against
    `HandleWindowClose` and `handleWindowMinimise` together.

Note for the implementer: `TestHandleWindowClose/MinimizeToTrayDisabled` is
currently `t.Skip`ped because the test could not override the setting
(`app_test.go:29-34`). It can now be written properly by pointing `APPDATA` at a
`t.TempDir()` and calling the setter; requirement 11 needs that anyway.

**Manual Windows verification — not optional.** None of the above proves the
window actually vanishes. The PRD §10 manual checklist stands in full: no
taskbar flash, no taskbar button while hidden, restore to prior geometry with
focus, `false` setting still minimises to the taskbar, tray-unavailable
fallback, maximise/restore/close/move/resize unaffected, and no panic across
repeated cycles or at exit.

---

## 10. Risks

| Risk | Mitigation |
|---|---|
| The interceptor runs for every message in the process — a slow or allocating implementation is a global input-latency tax. | The `isMinimizeSysCommand` test is two integer comparisons and comes first. Nothing allocates before it passes. |
| A future Wails release changes or drops `WndProcInterceptor` (pre-1.0). | It is a documented option, not an internal. A removal is a compile error, not a silent behaviour change. Re-verify on every Wails bump, as CLAUDE.md's "Verification Over Memory" requires. |
| `SC_MINIMIZE` consumed for the wrong window. | HWND equality against `NativeWindow()`, and pass-through whenever it cannot be resolved. |
| Wiring order (`gate.window`, `gate.trayAvailable` set after `application.New`). | Both are written before `app.Run()` on the goroutine that calls it; the comment on `minimizeGate` states the constraint, matching the existing load-bearing-order comment in `main.go`. |
| A future default-non-zero field forgets the `UnmarshalJSON` seed. | Stated as a MUST in the method's doc comment, next to the code that would need editing. |

---

## 11. Out of scope (restated from the PRD)

Settings UI for either toggle; changes to close-to-tray, the tray menu, or the
tray icon; start-minimised-to-tray; global hotkeys; keeping a taskbar button
while hidden; flash-free handling of `Win`+`D` / `Win`+`M`.
