# Theme Selection and Cursor Affordances — Product Requirements Document

Version: v1
Status: Draft
Created: 2026-09-10
---

## 1. Overview

atlas-tray currently renders in a single light theme. The dark design tokens
already exist in `frontend/src/index.css` — a full shadcn dark palette scoped to
a `.dark` class, with `@custom-variant dark (&:where(.dark, .dark *))` already
pointing Tailwind's `dark:` variant at that class instead of
`prefers-color-scheme`. What is missing is everything around it: a way for the
user to choose a theme, somewhere to persist the choice, and the code that puts
the `.dark` class on the document. This task closes that gap.

The second half of the task is a usability fix that is independent of theming
but touches the same files. Several interactive elements in the UI render as
`<div onClick={...}>` rather than as buttons, so the mouse cursor stays an arrow
over them and nothing signals that they can be clicked. The most prominent is
the installation row itself — the primary action of the entire application. The
base `ui/button` component also omits `cursor-pointer` from its variant classes,
so even genuine buttons rely on browser defaults that Chromium does not supply
for `<button>` elements. This task makes clickability visible everywhere.

Both halves are frontend-weighted, but theming needs a durable home for the
preference, which means a new field in `settings.json`, a bound method to write
it, and validation on the Go side. The application is Windows-only and its
native window background colour is hardcoded to white in `main.go`, which is a
third piece of the theming work that is easy to miss until a dark-mode user sees
a white flash on every launch.

## 2. Goals

Primary goals:

- Let the user choose between Light, Dark, and System themes from the main
  window, and have that choice survive a restart.
- Default to Light so that existing users see no change in appearance unless
  they ask for one.
- Make System follow the OS colour scheme live, without requiring a restart when
  the user flips Windows between light and dark.
- Eliminate the light-coloured flash on startup for users who have chosen Dark.
- Give every clickable element in the UI a cursor that identifies it as
  clickable, and every disabled control a cursor that identifies it as disabled.

Non-goals:

- Theming the native system tray icon or the tray context menu. The tray is
  Windows-native and follows the OS; it is out of scope.
- Custom accent colours, user-supplied palettes, or per-region theming.
- A general settings page or preferences dialog. The theme control is a single
  header affordance; no other setting moves into the UI as part of this task.
- A WCAG contrast audit of the palette. The shadcn default dark tokens are taken
  as-is; only spots that visibly break are fixed (see §4.3).
- Keyboard-shortcut theme switching.

## 3. User Stories

- As a user who works at night, I want to switch the launcher to a dark theme so
  that opening it does not blind me.
- As a Windows user who has set the OS to dark mode, I want the launcher to
  follow that setting automatically so that I do not have to configure it
  separately.
- As a user who has picked Dark, I want the app to open dark, so that I do not
  see a white flash every single launch.
- As a user who changed to Dark and later changed my mind, I want to see all
  three options at once and pick Light directly, rather than clicking through
  states to find it.
- As a user, I want the mouse cursor to change when I hover over something I can
  click, so that I can tell which parts of the launcher are interactive without
  clicking to find out.
- As a user, I want a disabled button to show a "not allowed" cursor so that I
  understand it is unavailable rather than broken.

## 4. Functional Requirements

### 4.1 Theme model and resolution

- **FR-1.** The theme preference is one of exactly three string values:
  `"light"`, `"dark"`, `"system"`.
- **FR-2.** The default value for a fresh install is `"light"`.
- **FR-3.** An existing `settings.json` with no `theme` key is treated as
  `"light"`, preserving the current appearance for existing users.
- **FR-4.** The *resolved* theme is what is actually rendered. `"light"` resolves
  to light, `"dark"` resolves to dark, and `"system"` resolves to whatever
  `window.matchMedia("(prefers-color-scheme: dark)")` reports at that moment.
- **FR-5.** When the preference is `"system"`, a change in the OS colour scheme
  updates the resolved theme live, via a `change` listener on the same
  `MediaQueryList`. The listener is registered when the preference is `"system"`
  and removed when it is not.
- **FR-6.** Applying a resolved theme means adding or removing the `dark` class
  on `document.documentElement`. No other mechanism (inline styles, a React
  context that re-styles components, a second stylesheet) is used, because the
  existing `@custom-variant` already keys off that class.

### 4.2 Persistence and first paint

- **FR-7.** `settings.json` is the durable source of truth for the theme
  preference.
- **FR-8.** The theme preference is mirrored into `localStorage` under the key
  `atlas-tray-theme` on every change. This mirror exists solely so the correct
  theme can be applied synchronously, before React's first paint.
- **FR-9.** Before the React tree renders, code in `frontend/src/main.tsx` reads
  `localStorage`, resolves the theme (consulting `matchMedia` if the value is
  `"system"`), and sets the `dark` class. This runs synchronously, ahead of
  `createRoot(...).render(...)`.
- **FR-10.** After mount, the app calls `GetSettings()` and reconciles: the value
  from `settings.json` wins. If it differs from the `localStorage` mirror (for
  example because the user hand-edited `settings.json`, or `localStorage` was
  cleared), the class is corrected and the mirror is rewritten.
- **FR-11.** An absent, empty, or unrecognized `localStorage` value is treated as
  `"light"` and must not throw. The pre-render code is wrapped so that a
  `localStorage` access failure cannot prevent the app from rendering.

### 4.3 Native window background

- **FR-12.** `main.go` currently hardcodes
  `BackgroundColour: application.NewRGB(255, 255, 255)` at line 72. It must
  instead read the persisted theme before the window is created and choose the
  background colour to match: white (`255, 255, 255`) for a resolved light
  theme, and the dark `--background` equivalent (`10, 10, 11`, from
  `240 10% 3.9%`) for a resolved dark theme.
- **FR-13.** When the persisted preference is `"system"`, Go resolves it the
  same way the frontend would. If the OS preference cannot be determined from
  Go, the light background is used — a white flash is a cosmetic defect, and a
  failure to determine the OS theme must not block window creation.
- **FR-14.** Changing the theme at runtime does **not** repaint the native
  background colour. The native colour is only visible during startup and
  briefly at the edges during a resize; it will match on the next launch. This
  is an accepted limitation and must be recorded in the design doc rather than
  worked around with an unverified Wails v3 API.

### 4.4 Theme control

- **FR-15.** A theme control lives in the main window header in `App.tsx`,
  alongside the existing Add and Refresh buttons.
- **FR-16.** The control is an icon button that opens a dropdown menu with three
  items — Light, Dark, System — each with an icon, and a check mark on the
  currently selected preference.
- **FR-17.** The trigger icon reflects the current *resolved* theme: a sun for
  light, a moon for dark. (`lucide-react` is already a dependency; `Sun`,
  `Moon`, and `Monitor` are available.)
- **FR-18.** The dropdown requires a `dropdown-menu` component, which does not
  currently exist in `frontend/src/components/ui/`. It is added following the
  same shadcn/Radix pattern as the existing `dialog.tsx`, using the
  `@radix-ui/react-dropdown-menu` primitive.
- **FR-19.** Selecting an item applies the resolved theme immediately (optimistic
  UI), writes the `localStorage` mirror, and calls `SetTheme` to persist.
- **FR-20.** If `SetTheme` returns an error, the failure is surfaced through the
  existing `useToast` mechanism, matching how other bound-method failures are
  reported in `App.tsx`. The visual theme is **not** reverted — the user's
  choice is honoured for the session, and the toast tells them it will not
  persist across a restart.
- **FR-21.** The control is keyboard accessible: focusable, openable with Enter
  or Space, navigable with arrow keys, dismissible with Escape. The Radix
  primitive supplies this; the requirement is that it is not broken by custom
  handlers.

### 4.5 Cursor affordances

- **FR-22.** `ui/button.tsx`'s base `cva` string gains `cursor-pointer`. It
  currently has `disabled:pointer-events-none disabled:opacity-50` but no
  positive cursor, so every `Button` in the app shows an arrow.
- **FR-23.** Because `disabled:pointer-events-none` suppresses cursor styling
  entirely on a disabled button, disabled state is expressed with
  `disabled:cursor-not-allowed` and the `pointer-events-none` is reconsidered:
  the two are mutually exclusive, and a "not allowed" cursor is only visible if
  the element still receives pointer events. Resolve this explicitly in design —
  the accepted approach is to drop `disabled:pointer-events-none` in favour of
  `disabled:cursor-not-allowed`, since React's `disabled` attribute already
  blocks the click on a native `<button>`.
- **FR-24.** Every element in `frontend/src/components/` that carries an
  `onClick` but is not a native `<button>` gets `cursor-pointer`. The known
  cases are:
  - `InstallationItem.tsx:92-94` — the installation row (already has
    `cursor-pointer`; verify it survives).
  - Any element found by an audit of `onClick` handlers across
    `frontend/src/components/`. The audit is part of the work, not an
    assumption; the list above is a starting point, not a complete inventory.
- **FR-25.** The dialog close button (`ui/dialog.tsx:44`,
  `DialogPrimitive.Close`) gains `cursor-pointer`. It renders as a button but
  carries a hand-written class list that omits it.
- **FR-26.** The toast close button (`ui/toast.tsx`, `ToastClose`) gains
  `cursor-pointer` for the same reason.
- **FR-27.** The drag handle in `InstallationItem.tsx:85` already uses
  `cursor-grab active:cursor-grabbing`. This is correct and must not be changed
  to `cursor-pointer`.
- **FR-28.** `RegionSection.tsx` region header toggle (line 91) and rename button
  (line 110) are native `<button>` elements and inherit the fix from FR-22 only
  if they use the `Button` component; if they are bare `<button>` tags they need
  the class directly. Verify each.
- **FR-29.** After the pass, no element with a click handler in
  `frontend/src/` renders with the default arrow cursor, and no non-interactive
  element gains `cursor-pointer`.

### 4.6 Dark-mode visual verification

- **FR-30.** The dark palette is taken as-is. The following non-token-driven
  spots must be checked in dark mode and fixed only if visibly broken:
  - Extracted `.exe` icons rendered against the dark card background
    (`InstallationItem.tsx:98`, the `bg-primary/10` icon container).
  - Toast variants, particularly `destructive`.
  - The drag handle and hover states, which use `text-muted-foreground` and
    `hover:text-foreground`.
  - Focus rings (`ring-ring`), which invert between palettes.
- **FR-31.** Any token adjustment made under FR-30 must be justified by a
  specific observed defect, recorded in the design or audit doc. Blanket palette
  tuning is out of scope.

## 5. Binding Surface

### New bound method

```go
// SetTheme persists the user's theme preference. Accepts "light", "dark", or
// "system"; any other value is rejected.
func (a *App) SetTheme(theme string) error
```

- **Argument:** `theme string` — one of `"light"`, `"dark"`, `"system"`.
- **Returns:** `error`. Non-nil when the value is not one of the three accepted
  strings, or when writing `settings.json` fails.
- **Frontend handling:** the returned error is surfaced via `useToast`. Per
  FR-20 the applied theme is not reverted.
- **Nil-manager guard:** like `SetMinimizeToTrayOnClose` and
  `UpdateWindowState`, `SetTheme` returns `nil` when `a.settingsManager` is
  `nil`, matching the existing convention in `app.go`.

### Modified bound method

`GetSettings() *config.Settings` gains a `theme` field in its return value via
the `config.Settings` struct change. Its signature does not change, but the
generated TypeScript model does — **bindings must be regenerated**
(`wails3 generate bindings`), and a stale
`frontend/bindings/github.com/Chronicle20/atlas-tray/config/models.ts` is a
silent runtime failure.

### SettingsManager

A corresponding `SetTheme(theme string) error` on `config.SettingsManager`,
following the shape of the existing `SetMinimizeToTrayOnClose`: take the write
lock, mutate, `saveLocked()`.

## 6. Configuration Schema

### Settings struct change

```go
type Settings struct {
	ConfigPath            string      `json:"configPath"`
	Window                WindowState `json:"window"`
	MinimizeToTrayOnClose bool        `json:"minimizeToTrayOnClose"`
	Theme                 string      `json:"theme"`                 // NEW: "light" | "dark" | "system"
}
```

### Version handling

`CurrentSettingsVersion` stays at **1**. This is a deliberate decision by the
project owner and a departure from the versioned-migration pattern the repo
otherwise follows for schema changes. It is defensible here because the change
is purely additive and the Go zero value (`""`) is unambiguous — it can only
mean "written by a build that predates this field", which is exactly the
population that should resolve to `"light"`.

The consequences that the implementation must therefore handle explicitly, since
no migration step will:

- **CS-1.** `DefaultSettings()` sets `Theme: "light"`.
- **CS-2.** On load, an empty `Theme` is coerced to `"light"` before the settings
  are handed to anything else. This happens in `SettingsManager.Load()`,
  alongside the existing coercion that fills in an empty `ConfigPath`.
- **CS-3.** On load, a *non-empty but unrecognized* `Theme` (a hand-edited file
  containing `"blue"`) is also coerced to `"light"`. It must not fail the load —
  the app's existing posture is to keep running and surface the problem, not to
  refuse to start.
- **CS-4.** The coercion is written once, in one place, and both the load path
  and `SetTheme` validation reference the same list of accepted values.

### Forward compatibility

A settings file written by this version and read by an older build parses fine —
`theme` is simply an unknown field that `encoding/json` drops. Round-tripping
through an older build loses the preference, which is acceptable.

## 7. Component Impact

### Go

| Package | Change |
|---|---|
| `config/models.go` | Add `Theme` to `Settings`; set the default in `DefaultSettings()`. |
| `config/settings.go` | Add `SetTheme`/`GetTheme` to `SettingsManager`; coerce empty and invalid values in `Load()` (CS-2, CS-3). |
| `validation/validation.go` | Add a `validateTheme` to the existing `SettingsValidator` (line 432) so `ValidateSettings` covers the new field, plus an exported helper for the accepted-value list that `SetTheme` and the load coercion share. |
| `app.go` | Add the `SetTheme` bound method. |
| `main.go` | Read the persisted theme before window creation; pick `BackgroundColour` accordingly (FR-12, FR-13). |

Windows-specific detail: resolving `"system"` from Go requires reading the OS
theme, which is a registry read on Windows
(`HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize\AppsUseLightTheme`).
That call belongs behind a `_windows.go` file with a non-Windows stub returning
"light", per the project's platform discipline. It must not leak into a file
Linux compiles.

### Frontend

| File | Change |
|---|---|
| `main.tsx` | Synchronous pre-render theme application from `localStorage` (FR-9, FR-11). |
| `App.tsx` | Theme state, `GetSettings` reconciliation, `matchMedia` listener, render the theme control in the header. |
| `components/ThemeToggle.tsx` (new) | The dropdown control itself. |
| `components/ui/dropdown-menu.tsx` (new) | shadcn/Radix dropdown primitive wrapper. |
| `components/ui/button.tsx` | `cursor-pointer` in the base variant; resolve the `disabled:pointer-events-none` conflict (FR-22, FR-23). |
| `components/ui/dialog.tsx` | `cursor-pointer` on the close button. |
| `components/ui/toast.tsx` | `cursor-pointer` on the close button. |
| `components/InstallationItem.tsx`, `RegionSection.tsx`, and the four dialogs | Cursor audit per FR-24, FR-28. |
| `frontend/bindings/...` | Regenerated. |
| `package.json` | `@radix-ui/react-dropdown-menu` added. |

A theme hook (`hooks/use-theme.ts`) is a reasonable place for the resolution,
`matchMedia` listener, and `localStorage` mirror logic, keeping `App.tsx` from
growing another block of effect code. The design phase decides whether to
introduce it.

## 8. Non-Functional Requirements

- **NFR-1.** Windows 10 and 11. The registry key read for OS theme detection
  exists on both; its absence is treated as light, not as an error.
- **NFR-2.** No perceptible flash of the wrong theme on startup for a user with
  a persisted Dark preference. Verified visually on Windows, not on WSL.
- **NFR-3.** Switching themes is instantaneous from the user's perspective — the
  class swap happens synchronously in the click handler, and the `SetTheme`
  round-trip to disk happens after, without blocking the repaint.
- **NFR-4.** A failed settings write never leaves the UI and the file
  disagreeing silently. Either the write succeeds or the user is told (FR-20).
- **NFR-5.** No new dependency beyond `@radix-ui/react-dropdown-menu`, which is
  from the same family as the already-vendored `@radix-ui/react-dialog` and
  `react-slot`.
- **NFR-6.** The `localStorage` mirror holds only the theme string. It is a
  render-time cache, never a source of truth, and nothing else is stored there.
- **NFR-7.** `npm run build` (which runs `tsc`) passes with no type errors —
  this is the only frontend verification the project has, and a type error is
  treated as a test failure.
- **NFR-8.** `go test -tags=dev ./... -count=1` passes, including new tests for
  the settings coercion and theme validation.

## 9. Open Questions

- **OQ-1.** Does resolving `"system"` from Go at startup (FR-13) justify the
  registry read, or is it simpler for `main.go` to consult only the
  `localStorage`-equivalent — i.e. to store the last *resolved* theme alongside
  the preference, so Go never needs to know what "system" means? The design
  phase should weigh a persisted `resolvedTheme` hint against a Windows registry
  call behind a build tag. The registry read is the assumption baked into this
  PRD; the alternative is cheaper and platform-free.
- **OQ-2.** FR-23 changes disabled-button behaviour by removing
  `disabled:pointer-events-none`. This also re-enables hover styles and tooltips
  on disabled buttons, which may or may not be desirable. Confirm during design
  whether any disabled button in the app currently relies on pointer-events
  suppression.
- **OQ-3.** Whether the `matchMedia` listener should also run when the
  preference is Light or Dark (to keep a resolved value up to date for the
  native background hint in OQ-1) or only under `"system"`.

## 10. Acceptance Criteria

**Theme — behaviour**

- [ ] A fresh install with no `settings.json` opens in the light theme, visually
      identical to the current build.
- [ ] An existing `settings.json` with no `theme` key opens in the light theme
      and, after any settings write, contains `"theme": "light"`.
- [ ] The header shows a theme icon button that opens a three-item menu with a
      check on the active preference.
- [ ] Selecting Dark switches the UI to the dark palette immediately, with no
      reload.
- [ ] Restarting the app after selecting Dark opens directly in dark, with no
      visible light flash — including no white native window background.
- [ ] Selecting System renders dark when Windows is in dark mode and light when
      it is in light mode.
- [ ] With System selected and the app open, flipping the Windows setting
      switches the app live, without a restart.
- [ ] `settings.json` contains the selected value after each change, and the
      value survives a restart.
- [ ] A hand-edited `settings.json` with `"theme": "blue"` loads successfully and
      renders light rather than failing to start.

**Theme — code**

- [ ] `SetTheme` rejects a value outside the three accepted strings with a
      non-nil error, and the frontend surfaces it as a toast.
- [ ] `SettingsValidator.ValidateSettings` reports an invalid theme.
- [ ] The accepted-value list exists in exactly one place.
- [ ] Any Windows-only OS-theme detection lives behind `//go:build windows` with
      a non-Windows stub, and `go build ./...` succeeds on Linux.
- [ ] `frontend/bindings/.../config/models.ts` includes the `theme` field
      (bindings regenerated).

**Cursors**

- [ ] Hovering any `Button` in the app shows a pointer cursor.
- [ ] Hovering a disabled button shows a not-allowed cursor.
- [ ] Hovering an installation row shows a pointer cursor.
- [ ] Hovering a region header, the rename button, the dialog close button, and
      the toast close button each shows a pointer cursor.
- [ ] The drag handle still shows grab / grabbing, not pointer.
- [ ] An audit of every `onClick` in `frontend/src/components/` is recorded, with
      each element either fixed or explicitly noted as already correct.

**Verification**

- [ ] `go test -tags=dev ./... -count=1` passes with output in hand.
- [ ] `go build ./...` passes on Linux.
- [ ] `npm run build` passes with no TypeScript errors.
- [ ] Manual Windows check performed for: startup in each of the three theme
      settings, live OS-theme switching under System, the native window
      background, and cursor behaviour across the elements listed above.
- [ ] Dark-mode visual check of the FR-30 spots recorded, with any fix
      justified by a named defect.
