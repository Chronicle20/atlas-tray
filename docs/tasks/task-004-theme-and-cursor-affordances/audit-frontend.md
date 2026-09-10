# Frontend Audit — task-004-theme-and-cursor-affordances

- **Scope:** `frontend/src/main.tsx`, `frontend/src/App.tsx`, `frontend/src/hooks/use-theme.ts`,
  `frontend/src/components/ThemeToggle.tsx`, `frontend/src/components/ui/dropdown-menu.tsx`,
  `frontend/src/components/ui/button.tsx`, `frontend/src/components/ui/dialog.tsx`,
  `frontend/src/components/ui/toast.tsx`, `frontend/src/components/RegionSection.tsx`,
  `frontend/package.json`
- **Guidelines Source:** frontend-dev-guidelines skill
- **Date:** 2026-09-10
- **Build (`npm run build` / `npx tsc --noEmit`):** BLOCKED — 11 `TS2307` module-resolution
  errors, all on `frontend/bindings/…` imports, no error of any other kind. Matches the
  controller-stated baseline exactly. `wails3` cannot be installed on this host, so
  `frontend/bindings/` cannot be generated. The real gate is CI (`pr-build.yml`).
- **Tests:** none exist in this project
- **Overall:** NEEDS-WORK (one FAIL: FE-B5)

## Build Results

```
src/App.tsx(5,134): error TS2307: Cannot find module '../bindings/…/app'
src/App.tsx(6,38): error TS2307: Cannot find module '../bindings/…/config/models'
src/components/AddEntryDialog.tsx(14,73): error TS2307: …/app
src/components/AddEntryDialog.tsx(15,30): error TS2307: …/config/models
src/components/DeleteEntryDialog.tsx(12,54): error TS2307: …/app
src/components/DeleteEntryDialog.tsx(13,30): error TS2307: …/config/models
src/components/EditEntryDialog.tsx(14,94): error TS2307: …/app
src/components/EditEntryDialog.tsx(15,30): error TS2307: …/config/models
src/components/InstallationItem.tsx(4,30): error TS2307: …/config/models
src/components/RegionSection.tsx(3,30): error TS2307: …/config/models
src/hooks/use-theme.ts(3,39): error TS2307: …/app
```

11 errors, all `TS2307`, all on binding imports. Zero errors in hand-written source.
Confirmed against the expected baseline; the branch adds exactly one new entry
(`use-theme.ts:3`) and introduces no new error class.

### Binding signature check against Go (CI would catch a mismatch; none found)

| Assumed TS shape | Go source | Verdict |
|---|---|---|
| `SetTheme(theme: string): Promise<void>` | `app.go:221` — `func (a *App) SetTheme(theme string) error` | Matches. Error-only return generates a `Promise<void>` that rejects; `use-theme.ts:162` awaits and lets it propagate. |
| `GetSettings(): Promise<Settings \| null>` | `app.go:151` — `func (a *App) GetSettings() *config.Settings` (no error return) | Matches. Pointer return generates a nullable model. `use-theme.ts:101` uses `settings?.theme`, which is exactly the required guard. |
| `Settings.theme: string` | `config/models.go:99` — `Theme string \`json:"theme"\`` | Matches. Wails names the field from the JSON tag. |

No mismatch that CI would surface. Note the second-order consequence: because
`GetSettings` returns no error, the only way the promise at `use-theme.ts:93` rejects is a
Wails transport/IPC failure — which narrows, but does not eliminate, the FE-B5 finding
below.

## Checklist Results

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| FE-B1 | No HTTP or data-fetching library | PASS | Grep for `fetch(`/`axios`/`@tanstack`/`react-query`/`swr` across `frontend/src` returns zero matches. |
| FE-B2 | Types from generated models | PASS | `use-theme.ts:5-6` declares `ThemePreference`/`ResolvedTheme` — string unions with no Go struct counterpart (Go has only the constants at `config/models.go:20-22`). `Settings` is not redeclared; it is consumed off the binding return at `use-theme.ts:93,101`. |
| FE-B3 | Bindings not hand-edited | PASS | `git diff afb6a61..HEAD --stat -- frontend/bindings` is empty. Nothing generated was force-added. |
| FE-B4 | Every bound call awaited in try/catch | PASS | `GetSettings()` — `use-theme.ts:93` inside `try` at 92, `catch` at 109. `SetTheme()` — `use-theme.ts:162` deliberately uncaught in the hook (documented 159-161), caught one frame up at `ThemeToggle.tsx:34` with `catch` at 35. Both call sites covered. |
| FE-B5 | Failures surface as a toast | **FAIL** | `use-theme.ts:112` — `console.error('Failed to read the persisted theme:', error)` with no toast. This is the bare `console.error` the guideline names verbatim (`anti-patterns.md`, "Swallowing a binding error into `console.error`"). The `SetTheme` path is compliant: `ThemeToggle.tsx:37-43` raises a `variant: 'destructive'` toast. Judgement on the parked ruling below. |
| FE-B6 | Pending state cleared in `finally` | n/a | No pending flag is introduced. `setPreference` (`use-theme.ts:145-163`) applies optimistically and has no in-flight state to clear. See non-blocking item on the absent in-flight guard. |
| FE-B7 | State re-read after mutation | WARN | `use-theme.ts:162` awaits `SetTheme(next)` and returns without a `GetSettings()` re-read; local state was set optimistically at 154-157 *before* the call. The guideline's "backend owns the truth" rule is not satisfied literally. Mitigating: the written value comes from a closed three-element union (`use-theme.ts:5`) that Go accepts verbatim (`config/models.go:27-33`), and a rejection is rethrown and toasted. Divergence is not reachable through the UI. |
| FE-B8 | Event listeners unregistered | n/a | No `Events.On` added on this branch. The `matchMedia` subscription — the analogous concern — is torn down at `use-theme.ts:142`. |
| FE-C1 | Explicit props interface | PASS | `ThemeToggle` takes no props (`ThemeToggle.tsx:24`), so there is nothing to type as `any`. `dropdown-menu.tsx:11-12,29-30` type props via `React.ComponentPropsWithoutRef<typeof …>`, the shadcn pattern. No inline `any` anywhere in the new files. |
| FE-C2 | Named function component export | PASS | `ThemeToggle.tsx:24` `export function ThemeToggle()`. `dropdown-menu.tsx:43-48` named export block. No new default export. |
| FE-C3 | Boolean props default in destructuring | PASS | `button.tsx:58` `asChild = false`; `dropdown-menu.tsx:13` `sideOffset = 4`. No defaults assigned in a component body. |
| FE-C4 | No data fetching in leaf components | WARN | `ThemeToggle.tsx:25` calls `useTheme()`, which reaches the bindings directly (`use-theme.ts:93,162`). This is a leaf component owning its own backend read rather than receiving data from `App.tsx` via props. The rule's stated harm — N calls and inconsistent snapshots — does not materialise at one instance, and the choice is documented at `use-theme.ts:66-69`. But the hook holds per-instance state: a second `<ThemeToggle />` would produce a second `GetSettings()`, a second `matchMedia` subscription, and two `preference` values that can disagree. Currently rendered exactly once (`App.tsx:289`). |
| FE-C5 | Dialog state paired with nullable payload | n/a | No dialog state added to `App.tsx`; the only change is the import and `<ThemeToggle />` at `App.tsx:289`. |
| FE-C6 | One dialog component per operation | n/a | No dialog added. |
| FE-C7 | Destructive actions confirmed | n/a | No destructive action added. |
| FE-C8 | Reordering within-region only | n/a | No dnd handler touched. |
| FE-C9 | Stable unique `sortableId` | n/a | No sortable item touched. |
| FE-C10 | Icon fallback rendered | n/a | No icon rendering changed. Pre-existing fallback verified at `InstallationItem.tsx:105`. |
| FE-V1 | TS rules match Go rules | PASS | Accepted values: `use-theme.ts:5,19` (`'light' \| 'dark' \| 'system'`) vs `config/models.go:20-22,27-33` — identical set. Coercion of an unrecognised value to light: `use-theme.ts:26,28` and `main.tsx:15` vs `config.NormalizeTheme` at `config/models.go:44-49` — identical behaviour. TS is neither stricter nor looser. |
| FE-V2 | Errors accumulate | n/a | No validator added to `src/lib/validation.ts`. |
| FE-V3 | Errors rendered per field | n/a | No form field added. |
| FE-V4 | Submit disabled while in flight | n/a | The theme write is not a form submit; it applies optimistically before the round trip by design (`use-theme.ts:151-157`). See the non-blocking ordering item. |
| FE-V5 | Dialog closes only after success | n/a | No dialog submit added. The dropdown's close is Radix-owned and carries no user input to lose. |
| FE-V6 | File selection via backend picker | PASS (scope) | No `<input type="file">` in any file changed on this branch. Pre-existing violations at `AddEntryDialog.tsx:374` and `EditEntryDialog.tsx:446` are untouched by this branch (`git diff afb6a61..HEAD` lists neither file) — out of scope, recorded so they are not lost. |
| FE-S1 | Classes composed with `cn()` | PASS (new code) | `dropdown-menu.tsx:18-21,34-37`; `button.tsx:62`. No conditional class logic added outside `cn()`. |
| FE-S2 | `className` forwarded last | PASS | `dropdown-menu.tsx:20` and `:36` place `className` as the final `cn()` argument. `button.tsx:62` passes `className` as the last key to `buttonVariants`, which `cva` appends last. |
| FE-S3 | shadcn primitives reused | WARN | `RegionSection.tsx:93` and `:112` are hand-rolled `<button>` elements with raw template-literal class strings; this branch modified exactly those two lines to add `cursor-pointer` rather than routing them through `@/components/ui/button`. The hand-rolled markup pre-dates the branch, but the branch touched it and reinforced it. New code is compliant: `ThemeToggle.tsx:53` uses `Button`, and the new primitive `dropdown-menu.tsx` follows the Radix + `cn()` + forwarded-ref pattern. |
| FE-S4 | New variants via `cva` | PASS | The cursor change went into the `cva` base string at `button.tsx:22`, not duplicated as a per-call-site `className`. The three occurrences outside `button.tsx` (`dialog.tsx:44`, `toast.tsx:82`, `dropdown-menu.tsx:35`) are each that primitive's own base class list, which is the correct home; they are not overrides of `Button`. |
| FE-S5 | No inline style objects | PASS (new code) | No `style={{` in `main.tsx`, `use-theme.ts`, `ThemeToggle.tsx`, or `dropdown-menu.tsx`. Pre-existing `style={{ display: 'none' }}` at `AddEntryDialog.tsx:377` and `EditEntryDialog.tsx:449` are untouched by this branch. |
| FE-S6 | No speculative breakpoints | PASS (new code) | Zero `sm:`/`md:`/`lg:` in `ThemeToggle.tsx`, `dropdown-menu.tsx`, `main.tsx`. Pre-existing `md:opacity-0` at `InstallationItem.tsx:127` and `sm:max-w-*` in the dialogs are unchanged. |

## Targeted Verifications Requested by the Controller

### `asChild` / disabled-Button audit (consequence of removing `disabled:pointer-events-none`)

`disabled:pointer-events-none` is confirmed absent from `button.tsx:22`; `disabled:cursor-not-allowed` is present on the same line.

**Every `asChild` in `frontend/src`:** exactly one — `ThemeToggle.tsx:49`,
`<DropdownMenuTrigger asChild>`. Its child is `<Button variant="ghost" size="icon">`
(`ThemeToggle.tsx:53`) with no `asChild` of its own, so `button.tsx:59` resolves `Comp` to
a native `"button"`. Radix's `Slot` merges the trigger's handlers onto that native element.
The child is not disabled. The hazard does not materialise.

**Every disabled Button in the app** — `App.tsx:295`, `InstallationItem.tsx:164`,
`EditEntryDialog.tsx:323,465,471`, `DeleteEntryDialog.tsx:117,124`,
`RenameRegionDialog.tsx:189,195`, `AddEntryDialog.tsx:393,399` — every one renders through
`button.tsx:59` with `asChild` at its default `false`, i.e. a native `<button>` whose
`disabled` attribute blocks the click. **PASS.**

`buttonVariants` is exported (`button.tsx:71`) but has zero consumers outside `button.tsx`
itself, so the base string cannot currently be applied to a non-`<button>` element by that
route either. The comment at `button.tsx:10-16` is the only thing preventing a future
regression; that is a code-review-only guard, not a mechanical one.

### FR-27 — drag handle cursor

`InstallationItem.tsx:85` reads `cursor-grab active:cursor-grabbing p-1 …`. It is **not**
`cursor-pointer` and was not modified by this branch. **PASS.** (`InstallationItem.tsx:93`
carries `cursor-pointer` on the launch region — pre-existing, and correct.)

### OQ-3 — `matchMedia` subscribed only under "system"

`use-theme.ts:127-143`. The effect returns early at 128-130 when `preference !== 'system'`,
so `addEventListener` at 141 is reached only under System; the cleanup at 142 removes it,
and `[preference]` at 143 means a switch away from System tears it down on the same commit.
`addEventListener`/`removeEventListener` are symmetric on the same `onChange` reference
within one effect run. **PASS.**

Subscription churn: `setPreferenceState` is called with an identical value when the
reconciliation agrees with the mirror (`use-theme.ts:104`), which React bails out of, so the
common path does not resubscribe. No churn found.

### NFR-6 — localStorage discipline

Every `localStorage` reference in `frontend/src`: `main.tsx:14` (read) and `use-theme.ts:25`
(read), `:34` (write). Nothing else in the codebase touches it.

- Key is exactly `atlas-tray-theme` at `main.tsx:14` and `use-theme.ts:14`. **PASS.**
- The only value ever written is a `ThemePreference` string (`use-theme.ts:32-34`, parameter
  typed `ThemePreference`). **PASS.**
- Never a source of truth: the read is coerced through `isThemePreference` at
  `use-theme.ts:26` and overwritten by the `settings.json` read at `use-theme.ts:104-108`.
  **PASS.**
- Both read sites coerce garbage to `'light'` identically (`main.tsx:15`, `use-theme.ts:26`),
  and both are wrapped against a throwing `localStorage` (`main.tsx:13/21`,
  `use-theme.ts:24/27`). **PASS.**

### Effect hygiene in `use-theme.ts`

- **Lazy initialisers.** `use-theme.ts:74` passes the `readMirror` reference, `:75` passes a
  thunk. Neither re-reads `localStorage` or calls `matchMedia` on every render. **PASS.**
- **Stale closures.** `onChange` (`use-theme.ts:133-137`) closes over nothing but the two
  setters and the module-level `applyResolved`; there is no captured `preference` to go
  stale. `setPreference` (`:145-163`) closes over nothing mutable, so `[]` at `:163` is
  correct. **PASS.**
- **Dependency arrays.** `[]` at `:121` (mount-only reconciliation, intentional and
  documented at 84-87), `[preference]` at `:143`, `[]` at `:163`. All three are exhaustive
  for what they actually reference. **PASS.**
- **The `32c7183` race fix holds.** `userSelectedRef` is created at `:82`, set to `true` at
  `:149` as the *first* statement of `setPreference` — before any `await`, so it is
  synchronously true by the time control returns to the microtask queue — and checked at
  `:94` after the `GetSettings()` await resolves. A selection made at any point after the
  fetch starts is therefore observed by the guard, and the stale read returns at `:98`
  without touching state. The `cancelled` flag (`:89`, `:94`, `:119`) separately covers
  unmount. I traced the interleavings — selection-before-fetch-resolves,
  selection-after-fetch-resolves, unmount-mid-fetch — and found no path where the
  reconciliation clobbers a user selection. **PASS.**
- **Mount-time apply.** The hook does not call `applyResolved` for the mirror-seeded value;
  it relies on `main.tsx:20` having already applied it. The two derive from the same key
  with the same coercion, and if `main.tsx`'s `try` throws, its implicit result and
  `readMirror`'s fallback are both `'light'`. Consistent — no missing-apply gap found.

## Unverified

No automated check in this project covers runtime behaviour. A human on Windows must click:

- Pick each of Light / Dark / System from the header dropdown and confirm the app repaints
  immediately, the check mark moves, and the trigger icon reflects the *resolved* theme
  (System under a dark OS shows a moon, `ThemeToggle.tsx:30`).
- Restart the app after each selection and confirm no light flash before first paint
  (`main.tsx:13-26`).
- With the preference on System, flip the Windows app-theme setting and confirm the UI
  follows live; then switch to Light, flip the OS setting again, and confirm the UI does
  *not* follow (the OQ-3 teardown).
- Hand-edit `settings.json` while the app is closed, launch, and confirm the file wins over
  the localStorage mirror.
- Hover every clickable element — region header, rename pencil, dialog close X, toast close
  X, dropdown items, all Buttons — and confirm a pointer cursor; hover a disabled Refresh
  button mid-load and confirm `not-allowed` and, critically, that clicking it does nothing.
- Drag an installation and confirm the handle still shows grab/grabbing, not pointer.
- Keyboard-only pass over the dropdown: Enter/Space to open, arrows to move, Enter to
  select, Escape to close.
- The `GetSettings()` failure path (FE-B5) cannot be reached through the UI at all, which is
  itself the argument for and against the parked ruling.

## Summary

### Blocking (must fix)

- **FE-B5:** `frontend/src/hooks/use-theme.ts:112` — the `catch` around `GetSettings()`
  calls `console.error` and raises no toast. This is the exact anti-pattern the guidelines
  name.

### Non-Blocking (should fix)

- **FE-B7:** `use-theme.ts:145-163` — `setPreference` never re-reads `GetSettings()` after
  `SetTheme` resolves. Not reachable as a defect today because the written value is from a
  closed union Go accepts verbatim, but it is the guideline's stated pattern and costs one
  line.
- **FE-C4:** `ThemeToggle.tsx:25` — a leaf component owns a backend read. Safe at one
  instance; `use-theme.ts:66-69` already flags promotion to context if a second consumer
  appears.
- **FE-S3:** `RegionSection.tsx:93,112` — hand-rolled `<button>` elements with raw class
  strings, modified by this branch rather than migrated to `@/components/ui/button`.
  Pre-existing; the branch reinforced them.
- **No in-flight guard on the theme write.** `setPreference` (`use-theme.ts:145-163`) fires
  `SetTheme` with no serialisation and nothing disables the menu while it is in flight.
  Rapidly selecting Dark then Light dispatches two independent writes whose completion order
  against `settings.json` is not guaranteed; the UI would show Light while the file could
  end on Dark, and the divergence survives until the next launch. Low likelihood (a menu
  requires a reopen between selections), cheap to close with a ref-held latest-value check
  or by ignoring a response that is not for the current preference.
- **Inert animation utilities.** `dropdown-menu.tsx:19` uses `animate-in`, `fade-in-0`,
  `zoom-in-95`, `slide-in-from-*`. There is no `tailwind.config.*` in `frontend/`,
  `src/index.css:1` imports only `"tailwindcss"`, and neither `tailwindcss-animate` nor
  `tw-animate-css` is in `package.json`. These classes therefore generate nothing. Purely
  cosmetic — the menu appears without a transition — and it faithfully copies the same dead
  classes already in `dialog.tsx:38` and `toast.tsx:26`. Consistency argues for leaving it;
  honesty argues for deleting all three. Not this branch's debt to pay.

### Out of scope, recorded so they are not lost

These are pre-existing violations in files this branch did **not** modify:

- `AddEntryDialog.tsx:374` and `EditEntryDialog.tsx:446` — `<input type="file">`, which
  FE-V6 forbids outright, each paired with `style={{ display: 'none' }}` (`:377`, `:449`),
  which FE-S5 forbids.
- `InstallationItem.tsx:127` — `md:opacity-0` in a fixed-size webview (FE-S6).

## Judgements on the Two Controller Rulings

### Ruling 1 (PARKED) — `console.error` on the `GetSettings()` reconciliation failure

**My judgement: the ruling stands. Do not block the merge on it. Fix it anyway, because the
fix is three lines and the argument for keeping it is weaker than it looks.**

The justification is sound as far as it goes, and the Go signature strengthens it beyond
what `design.md` claims. `GetSettings` returns `*config.Settings` with **no error**
(`app.go:151`), and it cannot return nil — `:153` returns `DefaultSettings()` when the
manager is missing and `:156` returns the address of a value. So the promise at
`use-theme.ts:93` rejects only on a Wails IPC failure. If the IPC layer is broken, the theme
toast is not the user's problem; nothing on this path writes to disk, and the mirror-seeded
value is correct in every scenario except a hand-edited `settings.json`. The blast radius of
staying silent is genuinely one mis-coloured window in a session that is already broken.

But three things cut the other way.

First, the guideline is not phrased as a default. `SKILL.md` Key Principle 3 and
`anti-patterns.md` state it without exception, and this is the *only* `console.error` on a
bound call introduced by the branch. A checked-in exception to a rule that is otherwise
absolute is what makes the rule negotiable next time — and the next `console.error` will not
come with a design doc.

Second, the "nothing writes to disk" argument has an edge the design doc does not address.
If the reconciliation fails, the hook keeps the mirror value — and the *next* thing the user
does, selecting a theme, calls `SetTheme` at `:162`, which does write. The failure is not
inert; it is a state the app then writes from. It is still the right value, so no corruption
follows, but the reasoning that licenses the silence is narrower than stated.

Third, silence here is precisely the defect class this repo has paid for: a swallowed error
surviving as a plausible value. It is plausible-and-correct today. It is one refactor from
plausible-and-wrong.

The counter-argument I take most seriously is that a toast on IPC failure at mount is noise
the user cannot act on, and that a toast firing during the first paint of a broken session
is worse UX than a wrong shade of grey. That is real. The resolution is not "no toast" but
"a toast that says what happened" — the same shape as `ThemeToggle.tsx:37-43`: the theme is
whatever was cached, it may not match your saved setting, and it will re-read next launch.
That costs nothing and removes the precedent.

If it does not get fixed before merge, it should be a tracked follow-up, not a closed
question.

### Ruling 2 — the duplicated `'atlas-tray-theme'` literal in `main.tsx`

**Agree, without reservation.** Importing `THEME_STORAGE_KEY` from `use-theme.ts`
(`:14`) would pull `react` and the whole hook module into the pre-paint critical path for a
15-character string, defeating the sole purpose of the block at `main.tsx:13-26`. The
duplication is bounded — two sites, both greppable, both commented (`main.tsx:6-12`,
`use-theme.ts:9-13`), and a divergence produces one wrong frame, not data loss.

The coercion logic is duplicated alongside the key (`main.tsx:15` vs `use-theme.ts:26`), and
I checked: the two agree exactly, including the fallback to `'light'`. That is the part
worth watching, since it is logic rather than a constant. It is correct today.
