# task-005-minimize-to-tray — Implementation Context

Companion to `plan.md`. Everything here was read out of the working tree or the
Go module cache at `github.com/wailsapp/wails/v3@v3.0.0-beta.20`, not recalled.

---

## Worktree

- Worktree: `.worktrees/task-005-minimize-to-tray/`
- Branch: `task-005-minimize-to-tray`
- Artifacts: `docs/tasks/task-005-minimize-to-tray/{prd.md,design.md,plan.md,context.md}`

All work happens inside this worktree. Never edit the main checkout for this task.

---

## Files touched

| File | Change | Task |
|---|---|---|
| `config/models.go` | `encoding/json` import; `Settings.MinimizeToTray` field; `DefaultSettings()` seeds `true`; new `Settings.UnmarshalJSON` | 1 |
| `config/models_test.go` | `TestDefaultSettingsMinimizeToTray` | 1 |
| `config/settings_test.go` | `strings` import; three decode/round-trip tests; accessor round-trip test | 1, 2 |
| `config/settings.go` | `GetMinimizeToTray` / `SetMinimizeToTray` | 2 |
| `app.go` | `handleWindowMinimise()` after `HandleWindowClose` | 3 |
| `app_test.go` | `withTempAppData` / `attachRecordingTray` helpers; `TestHandleWindowMinimise`; four-combination matrix; un-skip `TestHandleWindowClose/MinimizeToTrayDisabled` | 3 |
| `minimize.go` **(new)** | `isMinimizeSysCommand`, `minimizeGate`, `intercept`, `hideToTray` | 4 |
| `minimize_test.go` **(new)** | predicate table + pass-through cases | 4 |
| `app_options.go` **(new)** | `windowsAppOptions(gate)` — shared `WindowsOptions` block | 5 |
| `build_dev.go`, `build_production.go` | `createAppWithBuildOptions` gains a `gate` parameter; inline `Windows:` block replaced by the helper | 5 |
| `main.go` | construct the gate before `application.New`; fill `gate.window` / `gate.trayAvailable` after the tray | 5 |
| `README.md` | document the `minimizeToTray` key | 6 |
| `docs/tasks/task-005-minimize-to-tray/windows-verification.md` **(new)** | manual checklist | 6 |

Not touched: `tray/tray.go`, `config/migration.go`, anything under `frontend/`.

---

## Key decisions (from design.md, with the evidence)

**No build-tag pair.** `WndProcInterceptor`'s type is
`func(hwnd uintptr, msg uint32, wParam, lParam uintptr) (uintptr, bool)`
(`pkg/application/application_options.go:276`), `WindowsOptions` lives in an
untagged file, and `WebviewWindow.NativeWindow()` returns `unsafe.Pointer` on
every platform (`webview_window.go:1660`). The only Windows-specific things
needed are two integer ABI constants, declared locally. So `minimize.go` has no
build tag and no stub twin — and the predicate, the tray gate, the HWND guard,
the panic recovery, and the policy are all unit-tested on WSL. This deviates
from PRD §7/§10, which assumed a `SetWindowSubclass` implementation; design §8.1
records the deleted acceptance criteria.

**Interceptor, not subclass, not event.** Wails invokes the interceptor at the
top of the class window procedure for every message before any of its own
handling (`application_windows.go:238-245`), and `shouldReturn=true` makes the
message loop return our code — so neither Wails' `WM_SYSCOMMAND` arm nor
`DefWindowProc` runs. Wails' own `WM_SYSCOMMAND` handling covers only
`SC_KEYMENU` (`webview_window_windows.go:1735-1752`), so consuming
`SC_MINIMIZE` displaces nothing. `events.Windows.WindowMinimise` was rejected
because it fires from the `SIZE_MINIMIZED` arm
(`webview_window_windows.go:1827`), after the taskbar animation.

**`Settings.UnmarshalJSON`, not a `*bool` and not a version bump.** Both of
`MigrationManager`'s decode paths — the wrapper's `Data` field
(`config/migration.go:88`) and the legacy flat decode (`:110`) — funnel through
`Settings.UnmarshalJSON`, so the default is seeded once for every path including
any future third one. A `*bool` would be viral (every read needs a deref; the
nil→true normalisation in `Load()` would not apply to the several tests that use
`MigrationManager` directly). A version-2 migration cannot work at all: a
migration step receives an already-decoded `Settings`
(`config/migration.go:179-192`), so it cannot tell "absent" from "explicitly
false". `CurrentSettingsVersion` stays `1`.

**Seed scope.** `UnmarshalJSON` seeds *only* `MinimizeToTray`. Seeding all of
`DefaultSettings()` would silently change missing-key behaviour for
`MinimizeToTrayOnClose`, `Theme`, and the window geometry.

**`handleWindowMinimise` is unexported.** Its only caller is `minimizeGate` in
package `main`; nothing in the frontend calls it. Precedent: `setQuitFunc`
(`app.go:256-265`). Consequence: **no `wails3 generate bindings` run and no
frontend change in this task.** If the reviewer wants the JS surface symmetric,
that is a one-line rename plus a bindings regeneration and nothing else moves.

**No cleanup path.** We install no callback of our own and own no native
resource, so the PRD's "remove the subclass on shutdown" requirement dissolves.
Post-destroy safety comes from `NativeWindow()` returning `nil` once the window
is destroyed.

**No `UnMinimise()` on restore.** A consumed `SC_MINIMIZE` never reaches
`DefWindowProc`, so no `WM_SIZE`/`SIZE_MINIMIZED` is generated and
`isMinimizing` is never set. Separately, `focus()` — which
`TrayManager.ShowMainWindow()` already calls — calls `unminimise()` when
`isMinimised()` (`webview_window_windows.go:1098-1106`), so the
<kbd>Win</kbd>+<kbd>D</kbd> case self-heals too.

---

## Existing code the plan leans on

- `App.HandleWindowClose()` — `app.go:297-318`. The polarity reference:
  it returns "allow the close"; `handleWindowMinimise` returns "I handled it".
- `App.HideMainWindow()` — `app.go:276-280` → `TrayManager.HideMainWindow()`
  (`tray/tray.go:186-197`), which hides **then** fires the visibility callback.
  That order is what satisfies the responsiveness NFR: the window disappears
  before the settings write.
- `SettingsManager` accessor pattern — `config/settings.go:161-186`
  (`GetMinimizeToTrayOnClose` / `SetMinimizeToTrayOnClose`), including the
  `RWMutex` discipline and `saveLocked()`.
- `NewSettingsManager()` — `config/settings.go:22-26` initialises from
  `DefaultSettings()`, which is why `NewApp()` already reports sensible values
  before `Load()`.
- `saveLocked` → `SaveVersionedSettings` — `config/settings.go:95-113`,
  `config/migration.go:144-160`. Writes `MarshalIndent` with two-space indent,
  which is why the on-disk assertion in Task 1 looks for `"minimizeToTray": false`
  with a space.
- `MigrateSettings` — `config/migration.go:75-122`. Wrapper attempt first;
  `Version == 0` falls through to the flat decode.
- `main.go` wiring order — the `setQuitFunc` / `SetRestartAsAdministratorCallback`
  before `trayManager.Initialize()` comment is the existing precedent for
  load-bearing ordering; the gate's fields follow the same convention.
- `APPDATA`-override test pattern — `config/settings_test.go:17-21` and the
  theme tests at `:256-360`.
- `TestWindowVisibilityToggling` — `app_test.go:50+`. Precedent for driving a
  real `TrayManager` over a zero `application.App` / `application.WebviewWindow`.

---

## Traps

1. **`createAppWithBuildOptions` is defined twice.** `build_dev.go` (`!production`)
   and `build_production.go` (`production`). `go build ./...` only compiles the
   dev one. **`go build -tags=production ./...` is mandatory** after the
   signature change.
2. **`-tags=dev` on every test run.** Without it, the production asset embed is
   selected and nothing builds on a dev host.
3. **Never import `wails/v3/pkg/w32`.** Every file in it is `//go:build windows`;
   importing it from `minimize.go` breaks the Linux build instantly.
4. **`Settings.UnmarshalJSON` intercepts every settings decode in the package.**
   A mistake there shows up in `TestSettingsManager_LoadsVersionedFile` and the
   theme coercion tests. If those regress, fix the hook — do not adjust the old
   tests.
5. **The interceptor runs for every message in the process.** Anything expensive
   or allocating before the `isMinimizeSysCommand` test is a global input-latency
   tax. Keep the cheap test first.
6. **`wParam` must be masked.** `wParam & 0xFFF0`; the low four bits are reserved
   for the system. An unmasked equality silently misses real minimize clicks.
7. **A panic in the interceptor kills a windowless tray app silently.** Recover,
   log, and return "not handled" so the minimize proceeds normally.
8. **`gofmt`.** CI lints on `ubuntu-latest`; a misaligned struct literal fails it.

---

## Verification commands

```bash
go build ./...                               # dev tags
go build -tags=production ./...              # the copy the default command misses
go vet -tags=dev ./...
go test -tags=dev ./... -count=1
go test -tags=dev -race . ./config/ -count=1
gofmt -l .
```

Green here means "compiles and unit tests pass". It does **not** mean the window
vanishes. `docs/tasks/task-005-minimize-to-tray/windows-verification.md` (created
in Task 6) is the required manual pass on real Windows.

---

## Open items carried forward

- **Design §8 deviations** (no build-tag pair; unexported handler; new
  `createAppWithBuildOptions` parameter) are planned as written in the design.
  They delete PRD acceptance criteria — the bindings/`npm run build` items and
  the Windows-tagged-tests / subclass-teardown items. If the reviewer disagrees
  with §8.2 specifically, exporting `HandleWindowMinimise` is a rename plus a
  `wails3 generate bindings` run; nothing else in the plan moves.
- **FR-5** (<kbd>Win</kbd>+<kbd>D</kbd> / <kbd>Win</kbd>+<kbd>M</kbd>) stays out
  of scope: those minimize to the taskbar and must merely not break.
- **No settings UI** for either toggle. Separate task.
