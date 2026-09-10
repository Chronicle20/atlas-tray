# Theme Selection and Cursor Affordances — Design

Task: task-004-theme-and-cursor-affordances
PRD: `docs/tasks/task-004-theme-and-cursor-affordances/prd.md` (v1, approved)
Status: Proposed
Created: 2026-09-10

---

## 1. Summary

Two independent changes that share a set of files.

**Theming** adds one string to `settings.json`, one bound method to write it,
one React hook to own resolution, and one native-background lookup in
`main.go`. The dark palette and the `@custom-variant dark (&:where(.dark,
.dark *))` rule already exist in `frontend/src/index.css:44,75-94`; nothing
about the CSS layer changes. The whole feature reduces to *who decides whether
`document.documentElement` carries the `dark` class, and when*.

**Cursor affordances** is a mechanical pass over one `cva` base string, two
hand-written Radix class lists, and an audited list of `onClick` sites. It
carries one real behavioural decision (FR-23, `disabled:pointer-events-none`)
and otherwise no architecture.

They are separated below and can be implemented in either order. They touch
`ui/button.tsx` from opposite directions (theming adds a `ThemeToggle` that
*uses* Button; cursors *edits* Button), so cursors-first avoids a trivial
rebase.

---

## 2. Theming architecture

### 2.1 The three layers and who wins

```
settings.json  ──(GetSettings, after mount)──►  authoritative preference
localStorage   ──(synchronous, pre-render)───►  paint-time cache only
"light"        ──(when both absent/garbage)──►  floor
```

`settings.json` is the source of truth (FR-7). `localStorage` under
`atlas-tray-theme` is a *cache of the last known preference*, existing for
exactly one reason: it can be read synchronously before React's first paint,
and a Wails bound method cannot (FR-8). It is never consulted after mount for
anything except the reconciliation comparison in FR-10. Nothing else is ever
written there (NFR-6).

The reconciliation in FR-10 is a genuine correctness requirement, not
belt-and-braces: a user who hand-edits `settings.json` while the app is closed,
or who clears the WebView2 data directory, produces exactly the divergence it
repairs. When they disagree, the file wins, the class is corrected, and the
mirror is rewritten.

### 2.2 Resolution lives in a hook

**Decision: introduce `frontend/src/hooks/use-theme.ts`.** The PRD left this
to design (§7).

`App.tsx` is already 12.9K and carries five `useEffect` blocks plus ten toast
call sites. Theming would add a third distinct concern to it — a `matchMedia`
subscription with a conditional lifecycle, a `localStorage` mirror write, and a
`GetSettings` reconciliation — none of which App.tsx has any reason to know
about. `hooks/use-theme.ts` sits beside the existing `hooks/use-toast.ts` and
follows the same shape (a hook exporting state plus a setter), so it introduces
no new pattern.

The hook's public surface:

```ts
type ThemePreference = "light" | "dark" | "system";
type ResolvedTheme = "light" | "dark";

function useTheme(): {
  preference: ThemePreference;   // what the user chose
  resolved: ResolvedTheme;       // what is on screen right now
  setPreference: (p: ThemePreference) => Promise<void>;
}
```

`resolved` is what `ThemeToggle` renders its trigger icon from (FR-17);
`preference` is what it puts the check mark against (FR-16). Keeping both in
the hook's return is what makes the two requirements separable without
`ThemeToggle` re-deriving `matchMedia` itself.

`setPreference` is the whole FR-19/FR-20 sequence in one place: apply the class,
write the mirror, `await SetTheme(...)`, and rethrow on failure so the caller
can toast. It does **not** revert the visual theme on failure — the session
honours the choice and the toast says it will not survive a restart.

**Alternatives considered.**

| Approach | Why not |
|---|---|
| Inline in `App.tsx` | Cheapest to write, but adds ~50 lines of effect code to the file this repo can least afford to grow, and `ThemeToggle` would need both values threaded as props anyway. |
| `ThemeProvider` React context | The canonical shadcn pattern. Rejected as YAGNI: exactly one consumer (`ThemeToggle`), and the mechanism that actually restyles the app is a CSS class on `<html>`, not context propagation. A provider would wrap the tree to serve a single component. If a second consumer ever appears, promoting the hook to a context is a contained change. |
| State in `App.tsx`, effects in the hook | Splits one lifecycle across two files for no benefit. |

### 2.3 The `matchMedia` listener lifecycle

**Decision (OQ-3): the listener is registered only while the preference is
`"system"`, and torn down otherwise.**

OQ-3 asks whether it should run always, to keep a resolved value current for a
native-background hint. §2.5 chooses the registry read over the hint, which
removes that motivation entirely. Under Light or Dark the OS scheme is
irrelevant to every consumer, so a permanently-mounted listener would be a
subscription whose every firing is discarded.

Implementation is a `useEffect` keyed on `preference`:

```
useEffect(() => {
  if (preference !== "system") return;          // no listener, no cleanup
  const mql = window.matchMedia("(prefers-color-scheme: dark)");
  const onChange = () => applyResolved(mql.matches ? "dark" : "light");
  mql.addEventListener("change", onChange);
  return () => mql.removeEventListener("change", onChange);
}, [preference]);
```

React's dependency-array teardown gives FR-5's "removed when it is not" for
free. Use `addEventListener`, not the deprecated `addListener` — WebView2 is
current Chromium and supports it.

### 2.4 First paint

**Decision: the pre-render block lives in `main.tsx`, above
`createRoot(...).render(...)`, as specified in FR-9.**

`main.tsx` is currently 246 bytes. The theme block roughly triples it and is
still a ten-line file. It runs as a module top-level statement, which is
synchronous with respect to the `render` call below it.

```ts
// Applied before React mounts so a dark-preference user never sees a light
// frame. settings.json is the real source of truth; this mirror exists only
// because reading it is synchronous and a bound method is not.
try {
  const stored = localStorage.getItem("atlas-tray-theme");
  const pref = stored === "dark" || stored === "system" ? stored : "light";
  const dark = pref === "dark" ||
    (pref === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.classList.toggle("dark", dark);
} catch {
  // A localStorage failure is a cosmetic defect (one light frame), never a
  // reason not to render (FR-11).
}
```

The `try` swallowing is deliberate and is the one place in this design where
swallowing is correct — it is scoped to three statements, the failure mode is a
single mis-coloured frame, and FR-10's reconciliation corrects it milliseconds
later. This is worth calling out explicitly because it is adjacent to this
repo's characteristic defect class (a swallowed error surviving as a plausible
zero value that later gets written to disk). It does not qualify: nothing here
writes, and the value it produces is corrected by the authoritative read.

The unrecognized-value coercion (`"blue"` → `"light"`) appears here *and* in Go
(CS-3). That is not duplication of a rule — Go's coercion protects the file,
this one protects the cache, and the two run against different storage.

**Alternatives considered.**

| Approach | Why not |
|---|---|
| Inline `<script>` in `frontend/index.html` | The standard web answer, and marginally earlier than a module. Rejected: it puts logic outside the TypeScript build, so `tsc` — the project's *only* frontend verification (NFR-7) — cannot see it. Vite serves the module immediately from local disk; the gap it would close is not perceptible. |
| Block first render on `GetSettings()` | No mirror, one source of truth, genuinely simpler. Rejected: it trades a possible wrong-coloured frame for a guaranteed empty-window frame on every launch, for every user regardless of preference. Worse against NFR-2. |
| Have Go inject the theme into the served HTML | Removes the mirror entirely and is exactly right in principle. Rejected on Verification-Over-Memory grounds: it needs a Wails v3 alpha asset-middleware API this repo has not used, and this repo's history is largely made of calling alpha APIs that turned out not to exist in that shape. |

### 2.5 Native window background (OQ-1)

**Decision: Go reads the Windows registry behind a build tag. Reject the
persisted `resolvedTheme` hint.**

OQ-1 weighs a `resolvedTheme` hint field against a registry read. The hint is
cheaper and platform-free, but it is a *cache of an OS state that changes while
the app is not running* — precisely the case it is needed for. A System user who
flips Windows to dark overnight gets a white flash on the next launch and a
correct one the launch after. It also adds a second theme-shaped field to
`settings.json` whose relationship to the first has to be explained forever,
and it makes the frontend responsible for keeping a value fresh on Go's behalf
(which is what would have forced OQ-3 the other way).

The registry read answers the question at the moment it is asked and adds no
schema surface:

```
HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize
  AppsUseLightTheme  (REG_DWORD)  0 = dark, 1 = light
```

New files, matching the existing `console_windows.go` / `console_other.go` pair
exactly:

- `theme_windows.go` — `//go:build windows`
- `theme_other.go` — `//go:build !windows`

Both export one function:

```go
// osPrefersDarkTheme reports whether the OS is set to a dark app theme.
// The second return is false when the preference could not be determined,
// in which case callers must treat it as light (FR-13).
func osPrefersDarkTheme() (dark bool, known bool)
```

The non-Windows stub returns `(false, false)`. Absence of the key is `known ==
false`, not an error (NFR-1) — the key is missing on some Windows 10 installs
that have never opened the personalisation page.

**Use `golang.org/x/sys/windows/registry`**, not a hand-rolled
`syscall.NewLazyDLL` on `advapi32`. `golang.org/x/sys v0.31.0` is already in
`go.mod` as an indirect dependency, so this promotes an existing line to direct
and downloads nothing new. `console_windows.go` uses raw `LazyDLL` because
`AllocConsole` has no wrapper worth using; `RegGetValueW` does, and given this
repo's six-commit history of win32 breakage, the typed wrapper is the correct
trade.

`main.go` then replaces the hardcoded `application.NewRGB(255, 255, 255)` at
line 72:

```go
// Settings are already loaded above (main.go:25), so this is a field read.
bg := application.NewRGB(255, 255, 255)
if resolveThemeForStartup(appService.settingsManager.GetTheme()) == "dark" {
    bg = application.NewRGB(10, 10, 11)   // --background, 240 10% 3.9%
}
```

`resolveThemeForStartup` is a small unexported helper in `main.go`: it maps
`"dark"` to dark, `"system"` to `osPrefersDarkTheme()` (defaulting to light when
`known` is false), and everything else to light. It is the Go mirror of the
frontend's `applyResolved`, and the reason it is a named function rather than an
inline expression is that it is the one piece of this feature that is testable
on Linux — `theme_other.go` reports `known == false`, so the Linux test can
pin "system with an unknown OS preference resolves to light", which is FR-13.

`10, 10, 11` is `hsl(240 10% 3.9%)` converted: L=3.9% → 0.039×255 ≈ 9.95, with
the 10% saturation at hue 240 nudging blue one step up. This is documented here
so a later reader does not have to re-derive it, and it must be re-derived if
`--background` in `index.css:76` ever changes.

**FR-14 is accepted as a limitation and recorded here, not worked around.**
Changing the theme at runtime does not repaint the native background. It is
visible only during startup and briefly at window edges during a resize, and it
corrects itself on the next launch. Wails v3 alpha may or may not expose a
setter for this; per the project's Verification-Over-Memory rule, we do not call
an API we have not read in the vendored source, and the payoff — a correct
colour at the edge of a resize, in the same session in which the user just chose
the theme — does not justify the search.

### 2.6 Go-side data model

**Struct change** (`config/models.go`). Note that the PRD's §6 rendering of
`Settings` omits the existing `DebugConsole` field; the real struct keeps it and
`Theme` is appended:

```go
type Settings struct {
	ConfigPath            string      `json:"configPath"`
	Window                WindowState `json:"window"`
	MinimizeToTrayOnClose bool        `json:"minimizeToTrayOnClose"`
	DebugConsole          bool        `json:"debugConsole"`
	Theme                 string      `json:"theme"` // "light" | "dark" | "system"
}
```

`DefaultSettings()` gains `Theme: ThemeLight` (CS-1).

**The single accepted-value list (CS-4) lives in `config/models.go`.** This
placement is forced by the import graph: `config/settings.go` needs it for the
load coercion, `app.go` needs it for `SetTheme` validation, and
`validation/validation.go` needs it for `validateTheme`. `validation` already
imports `config`; `config` importing `validation` would be a cycle. So:

```go
const (
	ThemeLight  = "light"
	ThemeDark   = "dark"
	ThemeSystem = "system"
)

// IsValidTheme reports whether theme is one of the three accepted preferences.
func IsValidTheme(theme string) bool

// NormalizeTheme returns theme when it is valid and ThemeLight otherwise.
// Empty means "written by a build predating this field" (CS-2); anything else
// non-empty means a hand-edited file (CS-3). Both resolve to light rather
// than failing, matching the app's keep-running posture.
func NormalizeTheme(theme string) string
```

`validation.validateTheme` calls `config.IsValidTheme` and reports
`INVALID_THEME` on failure. It is added to `SettingsValidator.ValidateSettings`
(`validation/validation.go:439`) beside the existing `validateConfigPath` and
`validateWindowSettings` calls.

Note the asymmetry, and that it is intentional: `NormalizeTheme` never rejects,
because the load path must not refuse to start; `IsValidTheme` rejects, because
`SetTheme` and `ValidateSettings` must tell the caller they were wrong.

**Version stays at 1.** This is the project owner's call, recorded in the PRD,
and it is defensible because the change is purely additive and `""` is
unambiguous. The cost is that `CS-2`/`CS-3` coercion has to be carried by
`Load()` forever rather than executed once by a migration. That coercion is one
line placed immediately after the existing `ConfigPath` default in
`SettingsManager.Load()` (`config/settings.go:59-66`), inside the same held
lock:

```go
sm.settings.Theme = NormalizeTheme(sm.settings.Theme)
```

It sits *before* the `if !settingsFileExists { return sm.saveLocked() }` branch,
so a first run persists `"light"` explicitly.

One consequence worth naming: the coercion does not itself write. An existing
file with no `theme` key is normalized in memory and only gains `"theme":
"light"` on disk at the next settings write of any kind — which is what the
acceptance criterion says ("after any settings write"), and matches how
`ConfigPath` already behaves.

**`SettingsManager`** gains the mirror pair, shaped like
`SetMinimizeToTrayOnClose`/`GetDebugConsole`:

```go
func (sm *SettingsManager) GetTheme() string          // RLock, return field
func (sm *SettingsManager) SetTheme(theme string) error // validate, Lock, mutate, saveLocked
```

`SetTheme` rejects an invalid value *before* taking the write lock and returns
`fmt.Errorf("invalid theme %q: must be light, dark, or system", theme)`.
Validating in the manager rather than only in `app.go` means the invariant holds
for every caller, including tests and any future non-Wails entry point.

**`app.go`** gains the bound method, following the file's established shape
(nil-manager guard returning `nil`, a `log.Printf`, delegate):

```go
// SetTheme persists the user's theme preference.
func (a *App) SetTheme(theme string) error {
	if a.settingsManager == nil {
		return nil
	}
	log.Printf("Setting theme: %s", theme)
	return a.settingsManager.SetTheme(theme)
}
```

The nil-manager `return nil` is the existing convention (`UpdateWindowState`,
`SetMinimizeToTrayOnClose`, `SetConfigPath` all do it) and the PRD names it
explicitly, so it is kept for consistency — but it is worth being clear-eyed
that it means a `SetTheme` call can report success without persisting anything
when the manager is nil. In practice `NewApp` always constructs one, so this is
unreachable outside a test that deliberately nils it.

**Bindings must be regenerated.** `wails3 generate bindings` after the struct
change, so `frontend/bindings/github.com/Chronicle20/atlas-tray/config/models.ts`
carries `theme` and `.../app/index.ts` exports `SetTheme`. A stale binding
directory is a silent runtime failure, not a build error.

### 2.7 Frontend components

**`components/ui/dropdown-menu.tsx` (new).** A shadcn wrapper over
`@radix-ui/react-dropdown-menu`, added as a dependency (NFR-5 — same family as
the already-present `react-dialog`, `react-label`, `react-toast`, `react-slot`).
Copy the upstream shadcn source and trim it: this app needs `DropdownMenu`,
`DropdownMenuTrigger`, `DropdownMenuContent`, and `DropdownMenuItem` only. The
Sub/Radio/Checkbox/Shortcut exports go unused and should not be carried — the
file that exists is the file that has to be maintained. Follow `ui/dialog.tsx`'s
conventions: `React.forwardRef`, `cn(...)` merging, `displayName` from the
primitive.

The check mark on the active preference (FR-16) is rendered inside the item as a
`lucide-react` `Check`, not via `DropdownMenuRadioGroup`. A radio group would
pull in two more exported components to express a single boolean per row.

**`components/ThemeToggle.tsx` (new).** `variant="ghost" size="icon"` Button as
the trigger via `asChild`, with `Sun`/`Moon` chosen by `resolved` and
`Sun`/`Moon`/`Monitor` on the three items. Keyboard behaviour comes from Radix;
FR-21's requirement is that no custom `onKeyDown` is added that could break it.
An `aria-label` ("Change theme") is needed because the trigger has no text.

Errors are surfaced with `useToast` exactly as App.tsx's ten other call sites
do — `variant: "destructive"`, and a description that says the choice applies to
this session but will not persist (FR-20).

**`App.tsx`** changes are small: call `useTheme()`, render `<ThemeToggle .../>`
in the header `div` at line 288 before the Refresh button, and nothing else. The
`GetSettings` reconciliation lives in the hook, not here.

### 2.8 Data flow

Startup:

```
main.go: settingsManager.Load()  →  NormalizeTheme coercion
main.go: resolveThemeForStartup  →  BackgroundColour (registry read if "system")
         ↓ window created, WebView2 loads
main.tsx: localStorage → class on <html>          [synchronous, pre-render]
         ↓ React mounts
use-theme: GetSettings() → preference             [authoritative]
           if differs from mirror → correct class, rewrite mirror
           if "system" → subscribe to matchMedia
```

User selects Dark:

```
ThemeToggle onSelect → setPreference("dark")
  → classList.toggle("dark", true)        [synchronous, repaints now]
  → localStorage.setItem(...)             [synchronous]
  → await SetTheme("dark")                [async; failure → toast, no revert]
```

NFR-3 falls out of the ordering: the class swap happens before the awaited
round-trip, so the repaint never waits on disk.

---

## 3. Cursor affordances

### 3.1 The `disabled:pointer-events-none` conflict (FR-23 / OQ-2)

**Decision: drop `disabled:pointer-events-none` from `ui/button.tsx`'s base and
add `cursor-pointer disabled:cursor-not-allowed`.** The two are mutually
exclusive — an element with no pointer events cannot show a cursor — and the
PRD names dropping the former as the accepted approach.

OQ-2 asks whether any disabled button relies on pointer-events suppression. The
audit says no. Every disabled button in the app is a native `<button>` with the
`disabled` attribute, and the DOM already blocks click dispatch on those
regardless of CSS:

- `App.tsx:290` Refresh, `disabled={loading}`
- `InstallationItem.tsx:155` Launch, `disabled={isLaunching}`
- the submit buttons in `AddEntryDialog.tsx:398`, `EditEntryDialog.tsx:470`,
  `RenameRegionDialog.tsx:194`

Two consequences to accept knowingly:

1. **Hover styles now apply to disabled buttons.** At `opacity-50` the
   `hover:bg-primary/90` shift is barely perceptible. Not worth suppressing with
   a `disabled:hover:` counter-rule, which would have to be written per variant.
2. **`title` tooltips now appear on disabled buttons.** Only
   `InstallationItem`'s Launch button is both disabled-able and titled, and
   "Launch" appearing while it says "Launching..." is harmless.

**The one real risk: `asChild`.** `Button` with `asChild` renders a `Slot`, and
a non-`<button>` child gets no click suppression from the `disabled` attribute —
dropping `pointer-events-none` would make such an element genuinely clickable
while disabled. Grep finds no `asChild` usage on `Button` today, and
`ThemeToggle`'s trigger (the first one this task adds) is never disabled. Record
it as a constraint: **a disabled `asChild` Button must not be introduced without
revisiting this.**

### 3.2 The `onClick` audit (FR-24, FR-28, FR-29)

Complete inventory from `frontend/src` (`bindings/` excluded), which is the
audit FR-24 requires as work rather than assumption:

| Site | Element | Today | Action |
|---|---|---|---|
| `InstallationItem.tsx:85` | drag handle `<div>` | `cursor-grab active:cursor-grabbing` | **Leave.** FR-27. |
| `InstallationItem.tsx:93` | launch row `<div onClick>` | `cursor-pointer` | Verify it survives; no change. |
| `InstallationItem.tsx:132,147,159` | Edit / Delete / Launch | `Button` | Inherits FR-22. |
| `RegionSection.tsx:91` | expand toggle | bare `<button>`, hand-written class | **Add `cursor-pointer`.** Not a `Button` — FR-28 resolves to "needs the class directly". |
| `RegionSection.tsx:110` | rename | bare `<button>`, hand-written class | **Add `cursor-pointer`.** Same. |
| `App.tsx:290,300,345` | Refresh / Add ×2 | `Button` | Inherits. |
| `AddEntryDialog.tsx:314,356,365,392,398` | browse / remove icon / select file / cancel / submit | `Button` | Inherits. |
| `EditEntryDialog.tsx:372,414,428,437,464,470` | same set | `Button` | Inherits. |
| `DeleteEntryDialog.tsx:116,123` | cancel / confirm | `Button` | Inherits. |
| `RenameRegionDialog.tsx:188,194` | cancel / confirm | `Button` | Inherits. |
| `ui/dialog.tsx:44` | `DialogPrimitive.Close` | hand-written, no cursor | **Add `cursor-pointer`.** FR-25. |
| `ui/toast.tsx:82` | `ToastClose` | hand-written, no cursor | **Add `cursor-pointer`.** FR-26. |

So: one `cva` base string, two Radix class lists, two bare `<button>` tags, and
one already-correct div. Everything else inherits.

`ui/input.tsx:13` and `ui/label.tsx:7` already carry `disabled:cursor-not-allowed`
and `peer-disabled:cursor-not-allowed`. They are correct; the button fix brings
`Button` into line with a convention the repo already had.

FR-29's second half — "no non-interactive element gains `cursor-pointer`" — is
satisfied by construction: the only additions are the four sites above, all of
which have handlers.

### 3.3 Verification of cursors

There is no automated way to assert a computed cursor in this project (no
frontend test runner, and `tsc` cannot see Tailwind semantics). Verification is
the manual Windows pass in the PRD's acceptance criteria, plus the audit table
above serving as the recorded inventory FR-24 asks for.

---

## 4. Dark-mode visual check (FR-30 / FR-31)

Four spots to look at on Windows, with a prediction for each so the check has
something to falsify:

| Spot | Prediction |
|---|---|
| `.exe` icon container, `InstallationItem.tsx:98` `bg-primary/10` | `--primary` inverts to near-white in dark, so the 10% wash becomes a light-grey plate. Extracted icons are usually light-on-transparent and should read fine. Watch for a white-on-white icon. |
| Toast `destructive` variant | `toast.tsx` hardcodes `red-300`/`red-50`/`red-400` on the close button rather than using tokens. These are fixed colours and will not invert; likely acceptable against the destructive background, which is itself a token. |
| Drag handle and hover states | `text-muted-foreground` → `hover:text-foreground` both invert as tokens. Expected fine. |
| Focus rings, `--ring` | Inverts from `240 10% 3.9%` to `240 4.9% 83.9%`. Expected fine. |

Per FR-31, a token is changed only against a named observed defect, recorded in
`audit.md`. Blanket palette tuning is out of scope. If all four pass, that
result is recorded too — "checked, no defect" is the required output.

---

## 5. Testing

Go, all runnable on Linux with `go test -tags=dev ./... -count=1`:

- `config`: `NormalizeTheme` over `""`, `"light"`, `"dark"`, `"system"`,
  `"blue"`, `"LIGHT"` (case-sensitive — `"LIGHT"` is invalid and coerces to
  light); `IsValidTheme` matching; `DefaultSettings().Theme == "light"`.
- `config`: `Load()` on a settings file with no `theme` key yields `"light"`
  (CS-2); on `"theme":"blue"` yields `"light"` **and returns no error** (CS-3) —
  the no-error half is the discriminating assertion, since a test that only
  checks the value passes even if load starts failing.
- `config`: `SetTheme("system")` persists and round-trips through a reload;
  `SetTheme("blue")` returns non-nil **and leaves the stored value unchanged**.
- `validation`: `ValidateSettings` reports `INVALID_THEME` for a bad theme and
  no theme error for each of the three good ones.
- root: `resolveThemeForStartup("system")` returns light on Linux, where
  `theme_other.go` reports `known == false` (FR-13).
- root: `app_test.go` — `SetTheme` delegates and propagates the manager's error.

Not testable on Linux, deferred to the manual Windows pass: the registry read
itself, the native background colour, the absence of a startup flash, live OS
theme switching, and every cursor.

Frontend: `npm run build` (runs `tsc`) is the only gate (NFR-7). Type errors are
treated as test failures. There is no test runner, so `use-theme.ts` is verified
by the manual pass, which is a real limitation of this design and not a gap that
can be closed within this task's scope.

---

## 6. Decisions and open items

**Resolved here:**

- **OQ-1** — Registry read behind `theme_windows.go` / `theme_other.go`, using
  `golang.org/x/sys/windows/registry`. No `resolvedTheme` hint field. (§2.5)
- **OQ-2** — No disabled button relies on `pointer-events-none`. Drop it, add
  `disabled:cursor-not-allowed`. Constraint recorded: no disabled `asChild`
  Button without revisiting. (§3.1)
- **OQ-3** — `matchMedia` listener only under `"system"`, torn down otherwise.
  (§2.3)
- Theme logic goes in `hooks/use-theme.ts`, not `App.tsx` and not a context.
  (§2.2)
- Accepted-value list lives in `config/models.go`, forced by the import graph.
  (§2.6)
- Pre-render block goes in `main.tsx`, not an `index.html` script. (§2.4)

**Accepted limitations, recorded rather than worked around:**

- FR-14: the native background colour does not repaint on a runtime theme
  change; it corrects on next launch.
- `localStorage` can drift from `settings.json`; FR-10 reconciliation repairs it
  after mount, which means one possibly-wrong frame in that case.
- `SetTheme` returns `nil` when `settingsManager` is nil, per existing
  convention — a success report with no write.
- `use-theme.ts` has no automated coverage.

**Files touched:**

Go — `config/models.go`, `config/settings.go`, `validation/validation.go`,
`app.go`, `main.go`, new `theme_windows.go` + `theme_other.go`, `go.mod`
(x/sys promoted to direct), plus tests.

Frontend — new `hooks/use-theme.ts`, new `components/ThemeToggle.tsx`, new
`components/ui/dropdown-menu.tsx`, edits to `main.tsx`, `App.tsx`,
`components/ui/button.tsx`, `components/ui/dialog.tsx`,
`components/ui/toast.tsx`, `components/RegionSection.tsx`, `package.json`,
regenerated `frontend/bindings/`.
