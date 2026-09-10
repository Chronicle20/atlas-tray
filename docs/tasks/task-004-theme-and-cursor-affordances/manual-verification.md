# Manual Windows Verification — Theme and Cursor Affordances

## THIS FILE IS A TEMPLATE

**Nothing in this document has been verified.** Every checklist item below is
unchecked and every result slot reads `NOT YET VERIFIED` because this task was
generated on a WSL/Linux development host, which cannot build, launch, or
render this Windows-only application. `wails3` is not installed on this host
(no `pkg-config`, no GTK/WebKit headers, no passwordless sudo), so `task
build` cannot run here and no part of the app can be exercised here.

This template must be completed by a human on a Windows machine, then
committed with the actual PASS/FAIL results and FR-30 observations filled in.

- **Branch:** `task-004-theme-and-cursor-affordances`
- **Head commit at template creation:** `e9fe00e`

Do not fill in, guess, or infer any result in this file from anywhere other
than direct observation on Windows.

## How to run

From the worktree, on Windows:

```
task build
```

If `task` is unavailable, use `wails3 build` per the repo's `Taskfile.yml`.

Run the resulting built binary and walk each checklist below in order,
recording what was actually observed.

## Step 2: Theme behaviour checklist

For each line, record PASS or FAIL with what was actually seen (not a
prediction).

- [ ] Fresh install (no `settings.json`): opens light, visually identical to
  the current build.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] Existing `settings.json` with no `theme` key: opens light; after any
  settings write the file contains `"theme": "light"`.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] Header shows an icon button opening a three-item menu with a check on
  the active preference.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] Selecting Dark switches the UI immediately, no reload.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] Restart after selecting Dark: opens directly dark, **no visible light
  flash and no white native window background** (this is what FR-12 and
  NFR-2 exist for).
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] Selecting System renders dark when Windows is dark and light when
  Windows is light.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] **HIGHEST-PRIORITY CHECK — registry polarity.** With the app's theme
  preference set to System: (a) set Windows to **dark** mode and confirm the
  app renders **dark**; (b) set Windows to **light** mode and confirm the app
  renders **light**. Do both directions, not just one.
  **Why no test can catch this:** `theme_windows.go`'s `osPrefersDarkTheme`
  reads `AppsUseLightTheme` from the registry and returns `value == 0` as
  dark, a mapping sourced only from a code comment, not a verified constant.
  `theme_test.go` deliberately asserts nothing about this mapping on Windows
  (`TestOSPrefersDarkThemeStub` only pins the non-Windows stub) because the
  real value depends on the machine's personalisation setting. If the
  polarity were reversed, every automated test in this repo — on every
  platform, in CI — would still pass, because none of them read the real
  Windows registry. This checklist item is the only thing that can catch a
  reversed mapping.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] With System selected and the app open, flipping the Windows setting
  switches the app live, no restart.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] Hand-edit `settings.json` to `"theme": "blue"`: the app loads
  successfully and renders light rather than failing to start.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] Keyboard: the trigger is focusable, opens with Enter and Space,
  navigates with arrows, dismisses with Escape (FR-21).
  **Result:** `[ ] NOT YET VERIFIED`

## Step 3: Cursor checklist

- [ ] Any `Button` shows a pointer cursor.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] A disabled button (Refresh while loading, or Launch while launching)
  shows a not-allowed cursor.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] An installation row shows a pointer cursor.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] A region header, the rename button, the dialog close button, and the
  toast close button each show a pointer cursor.
  **Result:** `[ ] NOT YET VERIFIED`

- [ ] The drag handle still shows grab / grabbing, **not** pointer (FR-27).
  **Result:** `[ ] NOT YET VERIFIED`

## Step 4: Dark-mode visual check (FR-30)

Look at each spot in dark mode and record the observation against the
prediction. Per FR-31 (reproduced below), a token is changed **only** against
a named observed defect; blanket palette tuning is out of scope, and "checked,
no defect" is a required output, not a skip.

| Spot | Prediction | Observed |
|---|---|---|
| `.exe` icon container, `InstallationItem.tsx:98` `bg-primary/10` | `--primary` inverts to near-white, so the 10% wash becomes a light-grey plate; extracted icons are usually light-on-transparent and should read fine. Watch for white-on-white. | |
| Toast `destructive` variant | `toast.tsx` hardcodes `red-300`/`red-50`/`red-400` on the close button instead of tokens. Fixed colours, will not invert; likely acceptable against the token-driven destructive background. | |
| Drag handle and hover states | `text-muted-foreground` → `hover:text-foreground`, both tokens; expected fine. | |
| Focus rings, `--ring` | Inverts `240 10% 3.9%` → `240 4.9% 83.9%`; expected fine. | |
| Dropdown menu surface | `--popover` / `--popover-foreground` should invert with the palette. | |

Each `Observed` cell is currently blank and must be filled in from direct
observation on Windows — not inferred from the Prediction column.

## FR-31 (reproduced verbatim in intent)

A token is changed **only** against a named observed defect found during this
walk. Blanket palette tuning is out of scope. "Checked, no defect" is a
required output for each row above — it is not permission to skip a row.

## What CI already covers vs. what only this manual pass can establish

CI (`.github/workflows/pr-build.yml`) builds and tests on `windows-latest`,
and runs `wails3 generate bindings` plus `npm run build` on both
`windows-latest` and `ubuntu-latest`. That proves the code compiles, unit
tests pass, and the frontend type-checks and builds.

CI does **not** prove:

- That the system tray icon actually renders.
- That the theme (light/dark/system) actually applies to the running UI.
- That there is no visible light flash or white native window background on
  a dark-themed restart (FR-12 / NFR-2).
- That any cursor affordance (pointer, not-allowed, grab/grabbing) is
  correct in the rendered UI.
- That keyboard interaction with the theme menu behaves as specified.

Every item in this document exists because it can only be established by a
human looking at the running, built application on Windows.

## Other items this document's checklist cannot exercise directly

Two more spots identified during backend review are covered indirectly by the
checks above but are worth calling out explicitly, since neither can be
reached by anything that runs off Windows:

- **The `known == true` startup path** (`main.go:180`,
  `if dark, known := osPrefersDarkTheme(); known && dark`). On non-Windows
  hosts `osPrefersDarkTheme` always reports `known = false` (see
  `theme_windows.go` stub and `TestOSPrefersDarkThemeStub`), so the branch
  where the registry read actually succeeded and is trusted for startup theme
  resolution never executes anywhere except a real Windows machine. The
  "Fresh install" and "Restart after selecting Dark" items above exercise
  this path, but only on Windows.
- **The native window background colour** (`main.go:76`,
  `application.NewRGB(10, 10, 11)`, selected when startup resolves to dark).
  This is the raw window-chrome colour Wails paints before the WebView2
  content loads, distinct from any CSS token. It can only be seen as the
  "no visible light flash and no white native window background" item above,
  and only by watching the actual window paint on a Windows restart.
