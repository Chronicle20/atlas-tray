# Task 004 — Implementation Context

Companion to `plan.md`. Everything here was read out of the source in this
worktree at planning time, not recalled. Line numbers are from
`85134a1` on `task-004-theme-and-cursor-affordances`.

## Where the work lands

### Go

| File | State today | Change |
|---|---|---|
| `config/models.go` | Version consts at 8-12; `Settings` at 46-58 (4 fields: `ConfigPath`, `Window`, `MinimizeToTrayOnClose`, `DebugConsole`); `DefaultSettings()` at 61-74 | Add `Theme`, `ThemeLight/Dark/System`, `IsValidTheme`, `NormalizeTheme` |
| `config/settings.go` | `Load()` 32-74, `ConfigPath` default at 56-66, first-run save branch at 68-71; `GetDebugConsole` 165-171; `SetMinimizeToTrayOnClose` 173-180 | Coercion line in `Load()` before the first-run branch; `GetTheme`/`SetTheme` after `SetMinimizeToTrayOnClose` |
| `validation/validation.go` | `SettingsValidator` at 431; `ValidateSettings` at 439-450 calls `validateConfigPath` + `validateWindowSettings` | Add `validateTheme` + the call |
| `app.go` | `GetSettings` 151-157; `SetMinimizeToTrayOnClose` 206-213 | Add `SetTheme` |
| `main.go` | `BackgroundColour: application.NewRGB(255, 255, 255)` at line 72; settings loaded at line 25 | Add `resolveThemeForStartup`; compute the colour before `NewWithOptions` |
| `theme_windows.go` / `theme_other.go` | do not exist | New pair, mirroring `console_windows.go` / `console_other.go` |
| `go.mod` | `golang.org/x/sys v0.31.0 // indirect` | Promoted to direct by `go mod tidy` |

### Frontend

| File | State today | Change |
|---|---|---|
| `frontend/src/main.tsx` | 246 bytes, 10 lines, just `createRoot().render()` | Pre-render theme block above the render call |
| `frontend/src/App.tsx` | Header action `div` at ~288 holds Refresh (290) and Add Installation (300) | Import + render `<ThemeToggle />` as the first child |
| `frontend/src/hooks/use-theme.ts` | does not exist | New; sits beside `hooks/use-toast.ts` |
| `frontend/src/components/ThemeToggle.tsx` | does not exist | New |
| `frontend/src/components/ui/dropdown-menu.tsx` | does not exist | New, 4 exports only |
| `frontend/src/components/ui/button.tsx` | `cva` base at line 8, has `disabled:pointer-events-none disabled:opacity-50`, no cursor | `cursor-pointer` in, `disabled:pointer-events-none` out, `disabled:cursor-not-allowed` in |
| `frontend/src/components/ui/dialog.tsx` | `DialogPrimitive.Close` className at line 44 | `cursor-pointer` |
| `frontend/src/components/ui/toast.tsx` | `ToastClose` className at line 82 | `cursor-pointer` |
| `frontend/src/components/RegionSection.tsx` | bare `<button>` at 91 (expand) and 110 (rename) | `cursor-pointer` on both |
| `frontend/package.json` | 4 `@radix-ui/*` deps, no dropdown-menu | Add `@radix-ui/react-dropdown-menu` |

## Environment traps found while planning

These are the things that will bite an implementer who assumes a normal setup.

1. **`frontend/bindings/` is gitignored** (`.gitignore:46-47`) and **does not
   exist** in this worktree or in the main checkout. Nothing in
   `frontend/src` typechecks until it is generated: `App.tsx` imports
   `../bindings/github.com/Chronicle20/atlas-tray/app`.
2. **`wails3` is not on PATH** on this host (`which wails3` → not found; `~/go/bin`
   holds only `gofumpt`, `golangci-lint`, and two MCP servers). Plan Task 7
   installs it pinned to `v3.0.0-alpha.24`, matching `go.mod`.
3. **`frontend/node_modules` does not exist.** `npm install` before anything
   frontend.
4. **`task` is not on PATH either**, so `task build` is Windows-only in practice.
5. **`-tags=dev` is mandatory** for `go test`. Without it the production asset
   tags demand embedded frontend assets that only exist after a frontend build.
6. `GOOS=windows go build ./...` is the *only* local check that compiles
   `theme_windows.go`. Without it a typo in the registry call first surfaces in
   CI.

## Decisions inherited from design (do not re-litigate)

- **Hook, not context** (`hooks/use-theme.ts`). One consumer; the mechanism that
  restyles the app is a CSS class on `<html>`, not context propagation.
- **`matchMedia` listener only under `"system"`** (OQ-3). Under Light/Dark every
  firing would be discarded.
- **Registry read, not a persisted `resolvedTheme` hint** (OQ-1). The hint would
  be a cache of an OS state that changes while the app is not running — exactly
  the case it is needed for.
- **`golang.org/x/sys/windows/registry`, not `syscall.NewLazyDLL`.** Already in
  `go.mod`; `RegGetValueW` has a wrapper worth using, unlike `AllocConsole`.
- **Pre-render block in `main.tsx`, not an `index.html` `<script>`.** An inline
  script is invisible to `tsc`, the project's only frontend verification.
- **`CurrentSettingsVersion` stays 1.** Owner's call. Cost: `Load()` carries the
  coercion forever instead of a one-time migration.
- **Accepted-value list in `config/models.go`.** Forced by the import graph —
  `validation` imports `config`, so the reverse is a cycle.
- **Drop `disabled:pointer-events-none` from Button.** It and
  `disabled:cursor-not-allowed` are mutually exclusive. Audited: every disabled
  button in the app is a native `<button>` with the `disabled` attribute, which
  the DOM already blocks clicks on.

## Live constraints an implementer can violate by accident

- **No disabled `asChild` Button.** `Slot` renders a non-`<button>` child that
  gets no click suppression from the `disabled` attribute, so with
  `pointer-events-none` gone it would be genuinely clickable while disabled.
  `ThemeToggle`'s trigger uses `asChild` but is never disabled.
- **Do not "fix" `InstallationItem.tsx:85`** to `cursor-pointer`. It is
  `cursor-grab active:cursor-grabbing` and that is correct (FR-27).
- **Only one new npm dependency** is permitted (NFR-5).
- **Do not hand-write files under `frontend/bindings/`.** They are generated and
  gitignored; a hand-written stub diverges silently.
- **Do not reach for a Wails v3 API to repaint the native background** at
  runtime. FR-14 accepts the limitation; this repo's history is largely made of
  calling alpha APIs that turned out not to exist in that shape.

## Test-fixture ripple effects

Adding a required-valid field to `config.Settings` breaks two kinds of existing
test. Fix the fixtures, not the assertions:

- `config/settings_format_test.go` (three tests at lines 18, 58, 115 set
  `APPDATA` and inspect the written JSON) will now see a `"theme"` key. Update
  the expected body to include `"theme": "light"`.
- Any `validation` test that builds a `config.Settings` without a `Theme` now
  collects one extra `INVALID_THEME` error. Set `Theme: config.ThemeLight` on
  the fixture rather than loosening an error-count assertion.

The established settings-test pattern is: `os.MkdirTemp`, save and `defer`
restore `APPDATA`, point `APPDATA` at the temp dir, then
`NewSettingsManager().Load()`. `getSettingsPath()` resolves
`%APPDATA%/MapleLauncher/settings.json`.

## Discriminating assertions (the ones that actually fail on a bug)

The design calls these out explicitly, and they are the difference between a
test that measures something and a test that passes either way:

- **CS-3 load coercion:** assert `Load()` returns **no error** *and* the value is
  light. Checking only the value passes even if `Load()` starts failing
  outright, because a fresh `SettingsManager` already defaults to light.
- **`SetTheme("blue")`:** assert it errors **and** that the previously stored
  value is unchanged. Without the second half, a `SetTheme` that mutates then
  errors would pass.
- **`resolveThemeForStartup("system")` on Linux:** the stub reports
  `known == false`, which is what pins FR-13. This is the only part of the
  native-background feature testable off Windows.

This repo's characteristic defect class is a swallowed error surviving as a
plausible zero value that something later writes to disk. The one deliberate
swallow in this task — the `try/catch` in `main.tsx` — does not qualify: it is
scoped to three statements, nothing in it writes, and FR-10's reconciliation
corrects its output milliseconds later. Every *other* swallow introduced here
should be treated as a finding.

## Verification commands

```bash
go test -tags=dev ./... -count=1        # full suite
go test -tags=dev -race ./config/ -count=1   # per-package, as CI runs it
go build ./...                          # Linux compile
GOOS=windows go build ./...             # compiles theme_windows.go
gofumpt -l . && golangci-lint run       # lint/format (CI: ubuntu-latest)
cd frontend && npm install && npm run build   # tsc + vite; only FE gate
wails3 generate bindings                # after the Settings struct change
```

Not verifiable on this host, deferred to Task 14 on Windows: the registry read,
the native background colour, the absence of a startup flash, live OS-theme
switching, every cursor, and the dark-mode visual check. `use-theme.ts` has no
automated coverage at all — a real limitation of this design, not a gap that can
be closed inside this task's scope.

## Dependency order

Tasks 1 → 2 → 3 are a chain in `config`/`validation`. Task 4 is independent of
1-3. Tasks 5 and 6 need 1-4. Task 7 needs 1-6 and gates 8-13 (bindings). Task 9
(cursors) is independent of everything except Task 8's `npm install` and could
be done first if a rebase is preferred. Tasks 10 → 11 → 12 → 13 are a chain.
Task 14 needs all of it, on Windows.
