# Frontend Audit (Round 2) — PR #3 (`feature/initial-implementation`)

- **Scope:** `frontend/src/` in `git diff 5a0dd1c..HEAD` — `App.tsx`, `components/{RegionSection,InstallationItem,AddEntryDialog,EditEntryDialog,DeleteEntryDialog,RenameRegionDialog}.tsx`, `components/ui/*.tsx`, `hooks/use-toast.ts`, `lib/{utils,validation}.ts`. `frontend/bindings/` excluded (generated, gitignored, absent in this environment).
- **Guidelines Source:** `.claude/skills/frontend-dev-guidelines/` (SKILL.md + resources/*.md)
- **Date:** 2026-09-09
- **Build (`npm run build`):** BLOCKED (10 × `TS2307`, all from missing `frontend/bindings/`; `wails3` is not installed in this environment)
- **Tests:** none exist in this project. Runtime behavior is unverified.
- **Overall:** NEEDS-WORK (no genuine `src/` type errors found; build gate is blocked, not failed, per task instructions — full static checklist completed)

## Build Results

`npm ci` completed clean (113 packages). `npm run build` (`tsc && vite build`) fails at the `tsc` step with exactly 10 `TS2307: Cannot find module` errors, all pointing at `../[../]bindings/github.com/Chronicle20/atlas-tray/{app,config/models}` imports in `App.tsx:5-6`, `AddEntryDialog.tsx:14-15`, `DeleteEntryDialog.tsx:12-13`, `EditEntryDialog.tsx:14-15`, `InstallationItem.tsx:4`, `RegionSection.tsx:3`. Confirmed `wails3` is absent (`which wails3` → not found) and `frontend/bindings/` does not exist in the worktree. No other `tsc` errors were produced — every reported error is a binding-resolution failure, not a source defect. Per the task's environment note this is recorded as **blocked**, not fail, and the full static FE-* checklist was completed below.

## Verification of the Four Fix Commits

### B2 — Validation parity with Go (`d87085b`)

Re-derived from scratch against `validation/validation.go`, not trusted from the commit message:

- **Byte-length semantics.** `frontend/src/lib/validation.ts:378-380` now measures length with `new TextEncoder().encode(value).length` (UTF-8 byte count), matching Go's `len()` on a UTF-8-encoded string. Applied at:
  - `validation.ts:36` (`byteLength(name) > 100`) vs `validation/validation.go:107` (`len(name) > 100`) — both operate on the **untrimmed** string. Match.
  - `validation.ts:117` (`byteLength(path) > 260`) vs `validation.go:199` (`len(path) > 260`). Match.
  - `validation.ts:141` (`byteLength(args) > 1000`) vs `validation.go:268` (`len(args) > 1000`). Match.
  - `validation.ts:211` (`byteLength(region) > 50`) vs `validation.go:368` (`len(region) > 50`). Match.
- **Executable-extension check removed.** `validation.ts:112-114` now contains only a comment explaining the omission; no extension enforcement remains. Matches Go's deliberately-disabled block at `validation/validation.go:181-196` (commented out, "should be a warning, not an error"). TS no longer rejects a backend-valid path on extension. Confirmed fixed.
- **`INVALID_STRUCTURE` unclosed-quote rule ported.** `validation.ts:180-187` calls `hasValidArgumentStructure` (`validation.ts:383-405`), which mirrors Go's `validateArgumentStructure` (`validation/validation.go:330-357`): same quote-toggle/escape state machine, same `unclosed quote` conclusion. Confirmed present and structurally equivalent.

**Verdict: FE-V1 now PASSES the accept/reject boundary** — no case found where TS validity diverges from Go's for the fields checked. Two **non-blocking** message-count differences were found during the hard re-check (neither changes the pass/fail boolean, both existed before this fix round and are not part of the B2 diff):
  - Dangerous-pattern loop: Go (`validation.go:285-291`) does not `break`, so it can add one error per matching pattern; TS (`validation.ts:167-177`) `break`s after the first match. Same `valid=false` outcome either way, different error count/message set.
  - Args-too-long early return: Go returns immediately after `ARGS_TOO_LONG` (`validation.go:269-271`), skipping the balanced-quotes/dangerous-pattern/structure checks; TS (`validation.ts:141-148`) does not return, so it can accumulate `ARGS_TOO_LONG` plus other errors for the same field. Both sides still resolve to invalid.

### C1 — Rename dialog closes only after `RenameRegion` resolves (`4277a3f`)

- `RenameRegionDialog.tsx:94-104` `handleConfirm` now `await`s `onConfirm(regionName, sanitizedName)` and calls `closeAfterSuccess()` (line 99) only inside the `try` block, after the await resolves. On failure it goes to `catch` (line 100-101) and sets local `error` state — the dialog is never closed, `newName` is not reset (`resetState()` is only invoked from `closeAfterSuccess` and from `handleOpenChange`'s intentional-cancel path, `RenameRegionDialog.tsx:37-49`), so the user's typed input survives a failed rename. Confirmed fixed.
- **Toast count.** `App.tsx:253-282` `handleRenameRegion` raises exactly one destructive toast on failure (`App.tsx:269-273`), then reloads config, then re-throws (`App.tsx:280`) specifically so the dialog's own `catch` can keep it open. The dialog's `catch` (`RenameRegionDialog.tsx:100-101`) only sets local inline error text — it does not raise a second toast. Confirmed exactly one toast per failure.
- **No other dialog has the same anti-pattern.** `AddEntryDialog.tsx:190-191` (`onSuccess(); onOpenChange(false)`, only reached after `await AddInstallation(...)` resolves inside the `try`, `AddEntryDialog.tsx:176`), `EditEntryDialog.tsx:240-241` (after `await UpdateInstallation(...)`, `EditEntryDialog.tsx:238`), `DeleteEntryDialog.tsx:59-60` (after `await DeleteInstallation(...)`, `DeleteEntryDialog.tsx:57`) — all three close only inside the success path. No premature close found.

### C2 — `DeleteCustomIcon` failures surfaced as toast (`fddfaba`)

- `EditEntryDialog.tsx:188-195` (replacing old icon) and `EditEntryDialog.tsx:212-219` (removing custom icon) both now call `onError(...)` in the `catch`, not `console.warn`. `onError` is wired to `App.tsx:382` → `handleDialogError` (`App.tsx:223-229`), which calls `toast({ variant: "destructive", ... })`. Confirmed a real toast reaches the user.
- `DeleteEntryDialog.tsx:46-53` — same pattern, `onError(...)` wired to `App.tsx:394` → the same `handleDialogError`. Confirmed fixed.
- Both call sites correctly treat the icon-delete failure as non-fatal (the primary `DeleteInstallation`/`UpdateInstallation` call still proceeds), matching the code comments' stated intent, while no longer being invisible to the user.

### C3 — Matching sanitizer per field (`246f7e3`)

- `AddEntryDialog.tsx:97-110` and `EditEntryDialog.tsx:130-143` both add a `sanitizeField(field, value)` dispatcher that routes `name` → `sanitizeInstallationName`, `region` → `sanitizeRegionName`, `path` → `sanitizePath`, `args` → `sanitizeArguments`, matching Go's `InputSanitizer` methods 1:1. Confirmed the wrong-sanitizer bug (previously: `sanitizeInstallationName` applied to `region`/`path`/`args`) is gone.
- **Sanitization moved from `onChange` to `onBlur`.** `AddEntryDialog.tsx:112-122` / `EditEntryDialog.tsx:145-155`: `handleFieldChange` now stores the raw keystroke value (comment at `AddEntryDialog.tsx:113-114` explains: sanitizing every keystroke eats interior spaces the user is mid-typing), and `handleFieldBlur` applies `sanitizeField` only on blur. This reasoning holds — `sanitizeInstallationName`/`sanitizeRegionName` collapse `\s+` to a single space (`validation.ts:339`, `:349`) and trim leading/trailing dots/whitespace (`validation.ts:340`, `:350`); running that per keystroke would strip a trailing space the instant it's typed, making "New " become "New" before the user can type the next word. Deferring to blur avoids that without weakening the guideline's "validate on blur and on submit" rule (`patterns-forms-validation.md`).
- **Submit-time coverage confirmed.** Every field is re-sanitized immediately before the bound call regardless of blur history: `AddEntryDialog.tsx:170-176` (`name`, `path`, `args` via matching sanitizers, `region` via `sanitizeRegionName` at the `AddInstallation` call site) and `EditEntryDialog.tsx:224-238` (same, at `UpdateInstallation`). This closes the gap where a user could type a value and hit submit (via Enter or the button) without ever blurring the field — the submit-time sanitization is not conditional on `touched`/blur state, so it is not skippable.

## Full FE-* Checklist

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| FE-B1 | No HTTP/data-fetching library | PASS | `grep -rn "fetch(\|axios\|react-query\|@tanstack\|swr" frontend/src` → zero matches |
| FE-B2 | Types from generated models | PASS | `grep -rn "^interface Installation\b\|^interface Config\b\|^interface WindowState\b" frontend/src` → zero matches; `frontend/src/App.tsx:6` imports `Config, Installation` from `../bindings/.../config/models` |
| FE-B3 | Bindings not hand-edited | N/A | `frontend/bindings/` is absent from this worktree (gitignored, generated by unavailable `wails3`); not present in the diff, nothing to inspect |
| FE-B4 | Bound calls in try/catch | PASS | `frontend/src/App.tsx:145-169` (`LaunchInstallation`), `:232-251` (`ReorderInstallationsInRegion`), `:254-281` (`RenameRegion`); `AddEntryDialog.tsx:149-196`; `EditEntryDialog.tsx:182-246`; `DeleteEntryDialog.tsx:44-65` |
| FE-B5 | Failures surface as toast | **PASS (fixed)** | `EditEntryDialog.tsx:189-195,214-219` and `DeleteEntryDialog.tsx:46-53` now call `onError(...)` → `App.tsx:223-229` `handleDialogError` → `toast({variant:"destructive",...})`. Previously `console.warn`-only. |
| FE-B6 | Pending state cleared in `finally` | PASS | `App.tsx:166-168`, `:136-139`; `AddEntryDialog.tsx:194-196`; `EditEntryDialog.tsx:244-246`; `DeleteEntryDialog.tsx:63-65` |
| FE-B7 | State re-read after mutation | PASS | `App.tsx:199-221` `handleDialogSuccess` calls `loadConfig()`; `:238` (reorder), `:266`/`:277` (rename) |
| FE-B8 | Event listeners unregistered | PASS | `App.tsx:45` (`return unregister`), `:68-71`, `:109-115` (combined cleanups) |
| FE-C1 | Explicit props interface | PASS | `InstallationItem.tsx:10-20`, `RegionSection.tsx:21-31`, `AddEntryDialog.tsx:18-25`, `EditEntryDialog.tsx:18-28`, `DeleteEntryDialog.tsx:15-23`, `RenameRegionDialog.tsx:16-22` |
| FE-C2 | Named function component export | PASS | `export function InstallationItem(...)` `InstallationItem.tsx:22`; similarly all others; `export default App` only `App.tsx:405` |
| FE-C3 | Boolean props default in destructuring | PASS | `InstallationItem.tsx:27` (`isDraggable = false`), `:31` (`isLaunching = false`); `RegionSection.tsx:41` (`existingRegions = []`) |
| FE-C4 | No data fetching in leaf components | PASS | `grep -n "GetConfig\|bindings/" RegionSection.tsx InstallationItem.tsx` → only type imports, no bound calls |
| FE-C5 | Dialog state paired with nullable payload | **FAIL (known-deferred)** | `App.tsx:26-30` `editDialogData` is shared by both Edit (`App.tsx:178-183`) and Delete (`App.tsx:190-195`) handlers; `App.tsx:380`/`:392` wire `onOpenChange` to only the boolean setters, never clearing `editDialogData`. Unchanged from the original audit — explicitly out of scope for this fix round. |
| FE-C6 | One dialog component per operation | PASS | `AddEntryDialog.tsx`, `EditEntryDialog.tsx`, `DeleteEntryDialog.tsx`, `RenameRegionDialog.tsx` — no `mode` prop |
| FE-C7 | Destructive actions confirmed | PASS | `App.tsx:187-197` routes delete through `DeleteEntryDialog`; `DeleteEntryDialog.tsx:105` names the target (`"Are you sure you want to delete "{installation.name}" from {region}?"`) |
| FE-C8 | Reordering is within-region only | PASS | `RegionSection.tsx:123-149` — one `DndContext`/`SortableContext` per region, `sortableItems` scoped to `region` (`:86`) |
| FE-C9 | Stable unique `sortableId` | PASS | `RegionSection.tsx:136` `sortableId={`${region}-${index}`}` — unique across the whole config (region names unique) |
| FE-C10 | Icon fallback rendered | PASS | `InstallationItem.tsx:99-108` — falls back to `"MS"` badge when `installation.icon` absent or `imageError` |
| FE-V1 | TS rules match Go rules | **PASS (fixed)** | See "Verification of the Four Fix Commits" above — byte-length parity, extension check removed, `INVALID_STRUCTURE` ported; no accept/reject boundary divergence found. Two non-blocking message-count differences noted (dangerous-pattern `break`, args-too-long early-return) — pre-existing, not part of the B2 diff, do not change validity outcome. |
| FE-V2 | Errors accumulate | PASS | `AddEntryDialog.tsx:43-85` / `EditEntryDialog.tsx:74-118` `validateForm()` accumulates one error per field into a single object |
| FE-V3 | Errors rendered per field | PASS | `getFieldError(field)` keyed by `validationErrors[field]` — `AddEntryDialog.tsx:244-246`, `EditEntryDialog.tsx:294-296` |
| FE-V4 | Submit disabled while in flight | PASS | `AddEntryDialog.tsx:399` `disabled={loading \|\| !isFormValid()}`; `EditEntryDialog.tsx:471`; `DeleteEntryDialog.tsx:124` `disabled={loading}` |
| FE-V5 | Dialog closes only after success | **PASS (fixed)** | `RenameRegionDialog.tsx:94-104` — see C1 verification above. `AddEntryDialog.tsx:190-191`, `EditEntryDialog.tsx:240-241`, `DeleteEntryDialog.tsx:59-60` were already correct and remain so. |
| FE-V6 | File selection via backend picker | **FAIL (known-deferred)** | `AddEntryDialog.tsx:372-378`, `EditEntryDialog.tsx:444-450` — raw `<input type="file" style={{display:'none'}}>` for icon selection. Executable path correctly uses `OpenFilePickerDialog()` (`AddEntryDialog.tsx:221-230`). Unchanged, explicitly deferred. |
| FE-S1 | Classes composed with `cn()` | **FAIL (known-deferred)** | `App.tsx:307` (template literal); `InstallationItem.tsx:76-78,167`; `AddEntryDialog.tsx:267,291,311,334`; `EditEntryDialog.tsx:321,349,369,392`; `RenameRegionDialog.tsx:150` — none call `cn()` at the use site. `components/ui/*` primitives themselves correctly use `cn()` (e.g. `button.tsx:47`, `input.tsx:13`). Unchanged, explicitly deferred. |
| FE-S2 | `className` forwarded last | PASS | `input.tsx:13` `cn("flex h-10 w-full...", className)`; `button.tsx:47` `cn(buttonVariants({ variant, size, className }))` |
| FE-S3 | shadcn primitives reused | PASS (with known-deferred exception) | Dialogs/buttons/inputs use `@/components/ui/*`; `RegionSection.tsx:91-117` hand-rolled `<button>` toggles for expand/collapse and rename — unchanged, explicitly deferred, not counted as a new FAIL |
| FE-S4 | New variants via `cva` | PASS | `ui/toast.tsx` — `success`/`warning` variants added to the primitive's `cva` config |
| FE-S5 | No inline style objects | **FAIL (known-deferred)** | `AddEntryDialog.tsx:377`, `EditEntryDialog.tsx:449` — `style={{ display: 'none' }}` on the hidden file input, not a dnd-kit transform. Legitimate dnd-kit use: `InstallationItem.tsx:47-50`. Unchanged, explicitly deferred. |
| FE-S6 | No speculative breakpoints | **FAIL (known-deferred)** | `InstallationItem.tsx:127` (`md:opacity-0`); `AddEntryDialog.tsx:250`, `EditEntryDialog.tsx:304`, `DeleteEntryDialog.tsx:74`, `RenameRegionDialog.tsx:130` (`sm:max-w-[...]` on every `DialogContent`). Unchanged, explicitly deferred. |

## Unverified

Runtime behavior is not covered by any automated check in this project (the build itself does not run to completion in this environment). A human needs to manually verify, ideally with `wails3 generate bindings` run and on Windows:

- The rename-dialog failure path end-to-end: trigger a `RenameRegion` rejection (e.g. duplicate name past the sanitizer) and confirm the dialog stays open, the input is intact, and exactly one toast fires.
- The `DeleteCustomIcon`-fails-but-primary-operation-succeeds path in both `EditEntryDialog` and `DeleteEntryDialog` — confirm the user sees both the "operation succeeded" toast and the "icon cleanup failed" toast, in a sane order, without a jarring double-toast experience.
- The onBlur sanitization timing in a live browser: type a name with interior double-spaces, tab away, confirm it collapses to one space and the cursor/focus behavior is not jarring.
- Drag-and-drop reordering, window minimize-to-tray, and window state persistence — none of this changed in this fix round but none of it has ever been runtime-verified.
- Toast stacking/dismissal timing (`hooks/use-toast.ts`).

## Summary

### Newly Found (this round)

None. No new FE-* violations were introduced by the four fix commits. The static checklist surface is unchanged except for the four items the fix round targeted.

### Fixed and Confirmed

- FE-B5 — `EditEntryDialog.tsx:189-195,214-219`, `DeleteEntryDialog.tsx:46-53` now toast `DeleteCustomIcon` failures instead of `console.warn`.
- FE-V1 — `lib/validation.ts` now uses `TextEncoder`-based byte length matching Go's `len()`, drops the executable-extension check Go has disabled, and ports the `INVALID_STRUCTURE` unclosed-quote rule. No accept/reject divergence from `validation/validation.go` found.
- FE-V5 — `RenameRegionDialog.tsx:94-104` awaits `RenameRegion` before closing; failure keeps the dialog open with input intact and raises exactly one toast (from `App.tsx:269-273`).
- FE-C3 (non-checklist correctness bug, batch C) — `sanitizeField` dispatchers in `AddEntryDialog.tsx:97-110` / `EditEntryDialog.tsx:130-143` apply the field-matching sanitizer; sanitization timing moved to `onBlur` with full coverage retained at submit time.

### Known-Deferred (unchanged, non-blocking per fix-plan.md scope)

- FE-S1 — Conditional classes composed without `cn()`: `App.tsx:307`, `InstallationItem.tsx:76-78,167`, `AddEntryDialog.tsx:267,291,311,334`, `EditEntryDialog.tsx:321,349,369,392`, `RenameRegionDialog.tsx:150`.
- FE-S5 — `style={{ display: 'none' }}` on hidden file inputs: `AddEntryDialog.tsx:377`, `EditEntryDialog.tsx:449`.
- FE-S6 — Speculative breakpoints: `InstallationItem.tsx:127` (`md:opacity-0`), `sm:max-w-[...]` on all four `DialogContent` usages.
- FE-C5 — Shared, never-cleared `editDialogData` between Edit and Delete dialogs: `App.tsx:26-30,187-197,378-398`.
- FE-V6 — Raw `<input type="file">` for icon selection instead of the backend file picker: `AddEntryDialog.tsx:372-378`, `EditEntryDialog.tsx:444-450`.
- `RegionSection.tsx:91-117` — hand-rolled `<button>` toggles for expand/collapse and region rename, rather than shadcn `Button` (borderline FE-S3).

### Build Gate

`npm run build` cannot complete in this environment — `wails3` is not installed, so `frontend/bindings/` does not exist and `tsc` fails with 10 `TS2307` errors, all on binding imports. No non-binding `tsc` errors were produced. Recorded as **BLOCKED**, not FAIL, per the task's explicit instruction; this is an environment/tooling gap, not a source defect. A real merge decision needs `wails3 generate bindings && npm run build` run to green before this can be called PASS outright.
