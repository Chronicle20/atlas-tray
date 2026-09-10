# Plan Audit — task-004-theme-and-cursor-affordances

**Plan Path:** `docs/tasks/task-004-theme-and-cursor-affordances/plan.md`
**Audit Date:** 2026-09-10
**Branch:** `task-004-theme-and-cursor-affordances`
**Base Branch:** `main` (merge base `afb6a61`, head `97d1420`)
**Scope:** plan adherence only. Guideline conformance is covered by the two reviewers running in parallel.

## Executive Summary

All 13 implementable tasks (T1–T13) are genuinely implemented in code, with file:line
evidence for every one. Nothing was silently skipped, stubbed, or deferred. Task 14 is
manual Windows verification and is correctly left as an unfilled template — the file
contains no fabricated PASS/FAIL results and no filled FR-30 observations, confirming
controller ruling 1.

Verification run on this host: `go test -tags=dev -race ./config/ ./validation/ ./launcher/ ./icons/ -count=1`
PASS (4/4), `GOOS=windows go build ./...` PASS, `GOOS=windows go vet -tags=dev ./...`
clean, `gofmt -l .` clean, `npx tsc --noEmit` at exactly the expected 11-error `TS2307`
baseline with no other error class. The root `main` package cannot be built or tested
natively (`pkg-config` absent) — I attempted an independent scratch-copy reproduction and
it also fails, because `app.go` itself imports Wails; those tests are compile-verified
only and gated on CI.

Verdict: **FULL plan adherence. READY_TO_MERGE** subject to CI green and the outstanding
manual Windows pass.

## Task Completion

| # | Task | Status | Evidence |
|---|------|--------|----------|
| 1 | Theme constants + normalization in `config` | DONE | `config/models.go:20-22` (`ThemeLight/Dark/System`), `:27-34` `IsValidTheme`, `:44-49` `NormalizeTheme`, `:99` `Theme string \`json:"theme"\``, `:115` `Theme: ThemeLight` in `DefaultSettings()`. Tests `config/models_test.go:397,419,443` (3 funcs). Commit `9d18647`. |
| 2 | Load coercion + `GetTheme`/`SetTheme` | DONE | `config/settings.go:72` coercion inside `Load()` before the `!settingsFileExists` branch; `:190-195` `GetTheme` (RLock); `:200-211` `SetTheme` (validate-before-lock, `saveLocked`). Tests `config/settings_test.go:256,295,329,360` (4 funcs). Commit `2bde553`. |
| 3 | `validateTheme` in `SettingsValidator` | DONE | `validation/validation.go:449-450` wired into `ValidateSettings`; `:492-495` `validateTheme` emitting `Field: "theme"`, `Code: "INVALID_THEME"`. Test `validation/validation_test.go:728`. Existing fixture repaired at `:497` (`Theme: config.ThemeLight`) rather than by loosening an assertion, as the plan required. Commit `745efde`. |
| 4 | OS theme detection behind a build tag | DONE | `theme_windows.go:1` `//go:build windows`, `:22-39` registry read of `AppsUseLightTheme`; `theme_other.go:1` `//go:build !windows`, `:8-10` stub returning `(false, false)`. `go.mod:5-8` — `golang.org/x/sys v0.31.0` promoted to a direct `require`, version unchanged. Test `theme_test.go:14`. `GOOS=windows go build ./...` exits 0, so `theme_windows.go` really compiles. Commit `8a354ee`. |
| 5 | `SetTheme` bound method on `App` | DONE | `app.go:221-228` — nil-manager convention, `log.Printf`, delegates to `settingsManager.SetTheme`. Tests `app_test.go` (3 `TestApp_SetTheme*` funcs). Commit `639b3f0`. |
| 6 | Native window background from persisted theme | DONE | `main.go:173-186` `resolveThemeForStartup` (never returns `"system"`); background selection block before `NewWithOptions` with `application.NewRGB(10, 10, 11)` for dark; `BackgroundColour: backgroundColour` replaces the hardcoded white. `config` import added. Test `theme_test.go:35`. Commit `4fba59a`. |
| 7 | Full Go verification + binding regeneration | PARTIAL (blocked, correctly reported) | No commit, as expected. Go verification re-run by this audit (below). Binding generation is genuinely blocked: `frontend/bindings/` does not exist and `wails3` cannot be installed on this host. Plan Step 6 required this be *reported as blocked, not passing* — `manual-verification.md:8-10` does exactly that. CI regenerates bindings on both runners (`.github/workflows/pr-build.yml:60,132`). |
| 8 | `@radix-ui/react-dropdown-menu` + component | DONE | `frontend/package.json:17` — sole new dependency (NFR-5 held). `frontend/src/components/ui/dropdown-menu.tsx:1-48` — exactly the four exports, `forwardRef` + `cn` + `displayName` per plan. Popover tokens confirmed present in both palettes: `frontend/src/index.css:52-53` (`:root`) and `:80-81` (`.dark`). Commit `1212d07`. |
| 9 | Cursor affordances pass | DONE | `ui/button.tsx:22` — `cursor-pointer` added, `disabled:pointer-events-none` removed, `disabled:cursor-not-allowed` added, with the mandated rationale comment at `:8-21`. `ui/dialog.tsx:44`, `ui/toast.tsx:82`, `RegionSection.tsx:93,112` each gained `cursor-pointer`. FR-27 held: `InstallationItem.tsx:85` still `cursor-grab active:cursor-grabbing`. Commit `e93ff24`. |
| 10 | Pre-render theme application | DONE | `frontend/src/main.tsx:13-26` — synchronous `localStorage` read of `atlas-tray-theme`, resolution incl. `matchMedia`, `classList.toggle('dark', …)`, narrow `try/catch` swallow with the documented justification. `@custom-variant dark (&:where(.dark, .dark *));` confirmed at `index.css:44`. Commit `10b0772`. |
| 11 | `useTheme` hook | DONE | `frontend/src/hooks/use-theme.ts:1-166` — all three exported types/consts, mirror read/write, `resolve`, `applyResolved`, mount reconciliation against `GetSettings()` (`:88-121`), `matchMedia` subscription registered **only** under `"system"` with teardown (`:127-143`, satisfying OQ-3), `setPreference` applying optimistically then `await SetTheme(next)` with no revert (FR-20). Fix commit `32c7183` adds `userSelectedRef` (`:82`, checked at `:94`, set at `:149`) closing the reconcile-vs-selection race. Commits `d6571f1` + `32c7183`. |
| 12 | `ThemeToggle` component | DONE | `frontend/src/components/ThemeToggle.tsx:1-71` — three options with icons, trigger icon from **resolved** not preference (`:30`, FR-17), `Check` on the active row (`:65`, FR-16), `aria-label="Change theme"` (`:53`, FR-21), destructive toast on `SetTheme` failure naming the session-only consequence (`:37-43`, FR-20). Commit `5387e43`. |
| 13 | Wire into header + full frontend build | DONE (build step blocked) | `frontend/src/App.tsx:11` import, `:290` `<ThemeToggle />` rendered as first child of the header action `div`, before Refresh. Commit `e9fe00e`. Step 3 (`npm run build`) is blocked by the missing bindings tree, per Task 7 Step 6 — correctly not claimed as passing. |
| 14 | Manual Windows verification | DEFERRED (correctly, and non-fabricated) | `manual-verification.md` — verified line by line: 14 checklist items, all `- [ ]`, all `**Result:** [ ] NOT YET VERIFIED`; the FR-30 table at `:101-107` has an empty `Observed` cell on all five rows. No PASS, no FAIL, no invented observation anywhere in the file. Commit `97d1420`. |

**Completion Rate:** 13/13 implementable tasks (100%); 14/14 counting T14 as legitimately deferred.
**Skipped without approval:** 0
**Partial implementations:** 0 (T7's binding-generation half is environment-blocked and explicitly reported as such, which is the plan's own prescribed outcome)

## Cross-Task Requirements (the gaps between tasks)

These are the checks the plan's per-task structure could not catch on its own.

1. **Accepted-value list in exactly one place (CS-4).** HELD. `grep '"light"|"dark"|"system"' --include='*.go'` over non-test Go returns exactly one definition site — `config/models.go:20-22`. Every other hit (`config/settings.go:70,189`, `app.go:215-216`, `main.go:173`, `theme_other.go:6`, `config/models.go:96`) is a code comment. `app.go` does not re-validate; `validation/validation.go:493` calls `config.IsValidTheme`. No `config` → `validation` import exists, so no cycle.

2. **Every FR claimed by the plan is satisfied by some commit.** Swept FR-1 through FR-31 against the diff. FR-1–FR-3 (T1/T2), FR-4–FR-6 (T11 `resolve`/`applyResolved`, `index.css:44`), FR-7–FR-11 (T2/T10/T11), FR-12–FR-14 (T4/T6, FR-14 documented as accepted at `main.go` background block), FR-15–FR-21 (T8/T12/T13), FR-22–FR-29 (T9, FR-29 inverse re-verified below), FR-30–FR-31 (T14 template, manual). No FR falls between tasks unimplemented.

3. **FR-29 inverse — no non-interactive element gained a pointer.** Re-ran the grep myself. `cursor-pointer` appears at exactly the seven predicted sites and nowhere else: `ui/button.tsx:22` (base), `ui/dialog.tsx:44`, `ui/toast.tsx:82`, `ui/dropdown-menu.tsx:35`, `RegionSection.tsx:93`, `RegionSection.tsx:112`, `InstallationItem.tsx:93` (pre-existing, has `onClick`). No stray hits.

4. **The recorded constraint "no disabled `asChild` Button".** HELD. `grep -rn asChild frontend/src` returns `button.tsx:54,58,59` (the prop's own definition) and `ThemeToggle.tsx:49` (`DropdownMenuTrigger asChild` over a `Button` that is never disabled). The removal of `disabled:pointer-events-none` at `button.tsx:22` is therefore safe as reasoned.

5. **NFR-6 — nothing else in localStorage.** HELD. `grep -rn localStorage frontend/src` returns only `main.tsx:14` and `use-theme.ts:25,34`, all on the `atlas-tray-theme` key.

6. **NFR-5 — one new dependency.** HELD. `git diff` on `frontend/package.json` shows a single added line.

7. **Plan checkboxes vs. code.** No step was checked off without code — because **no** step was checked off at all: `plan.md` contains 83 `- [ ]` and 0 `- [x]`. The commit map is the real completion record. This is a bookkeeping gap, not an implementation gap; the inverse failure mode (checked box, missing code) does not occur anywhere.

## Build & Test Results

Commands run from the worktree root on this WSL/Linux host.

| Target | Build | Tests | Notes |
|---|---|---|---|
| `./config` | PASS | PASS | `ok github.com/Chronicle20/atlas-tray/config 1.184s` (`-tags=dev -race`) |
| `./validation` | PASS | PASS | `ok … /validation 1.018s` |
| `./launcher` | PASS | PASS | `ok … /launcher 15.756s` |
| `./icons` | PASS | PASS | `ok … /icons 1.067s` |
| `.` (root `main`) | NOT RUNNABLE HERE | NOT RUN | `exec: "pkg-config": executable file not found in $PATH` on `wails/v3/internal/operatingsystem` and `.../assetserver/webview`. Compile-verified instead: `GOOS=windows go vet -tags=dev ./...` exits 0 with no output, which type-checks `app_test.go`, `theme_test.go`, `first_run_test.go`. See finding I-1. |
| `./tray` | not exercised | not exercised | Untouched by this branch; Windows-tagged. |
| `GOOS=windows go build ./...` | PASS | — | exit 0. The only check that compiles `theme_windows.go`. |
| `gofmt -l .` | PASS | — | no output |
| `frontend` `npx tsc --noEmit` | BASELINE | — | Exactly 11 errors, all `TS2307`, all "Cannot find module '…/bindings/…'". Error-code histogram: `11 error TS2307`, nothing else. Matches the stated baseline precisely. |
| `frontend` `npm run build` | BLOCKED | — | Requires the generated bindings tree; not claimed as passing. |

`golangci-lint` and `gofumpt` (plan T7 Step 3) were not available to this audit; `gofmt -l .`
is clean, and CI covers lint on `ubuntu-latest`.

**Windows-only verification outstanding:**
- Every item in `manual-verification.md` (theme behaviour ×9, cursor ×5, FR-30 table ×5).
- `theme_windows.go`'s runtime behaviour — the registry read is compile-verified, never executed.
- The FR-12/NFR-2 claim (no white flash on a dark restart) is the single highest-value
  unverified item on the branch: it is the entire justification for Task 6.

## Findings

### Informational

**I-1 — Root `main` package tests are compile-verified only, not executed, and cannot be executed here.**
Controller ruling 3 states main-package tests were verified via scratch-copy temp packages.
I attempted to reproduce that independently: copying `app.go`, `app_test.go`, `theme_other.go`
and `theme_test.go` into a temp module with a `replace` back to the worktree still fails with
the same `pkg-config` error, because `app.go` itself imports Wails. So any scratch copy that
does run must have excluded or stubbed `app.go`, which means it did not exercise
`TestApp_SetThemeDelegates` / `PropagatesError` / `NilManager` against the real `app.go`.
My positive evidence is narrower and I state it as such: `GOOS=windows go vet -tags=dev ./...`
exits clean, proving those tests compile against the real sources. Their assertions are first
actually executed by CI at `.github/workflows/pr-build.yml:69` on `windows-latest`. This is an
environment limitation, not a defect, and it is not a reason to withhold merge — but the plan's
T5 Step 5 and T7 Steps 1–2 should be understood as CI-satisfied rather than locally satisfied.

**I-2 — `use-theme.ts`'s own types are inside the tsc blind spot.**
`use-theme.ts:3` is one of the 11 baseline `TS2307` errors. That means `settings?.theme` at
`:101` is currently typed `any`, so the local typecheck cannot confirm the generated `Settings`
model actually carries a `theme` field, nor that `SetTheme` exists on the app bindings. Plan
T11 Step 2 called for grepping the generated tree to confirm exactly this and could not run.
The `isThemePreference` guard at `:102` means a missing field degrades to `'light'` rather than
crashing, so the blast radius is bounded — but "the frontend calls a bound method that exists"
is genuinely unproven until CI's `npm run build` runs after `wails3 generate bindings`.

### Minor

**M-1 — Two `ValidateSettings` fixtures now pass for a broader reason than intended.**
`validation/validation_test.go:503` ("Invalid window dimensions") and `:518` ("Empty config
path") leave `Theme` unset, so each now accumulates an `INVALID_THEME` error in addition to
the defect it was written to catch. Because both assert only `expectError: true`, they would
still pass if their original defect stopped being detected. Nothing was loosened and the plan's
prohibition (do not weaken assertions to absorb the new error) was respected — the single
positive fixture was repaired correctly at `:497`. But these two cases lost some discriminating
power. Setting `Theme: config.ThemeLight` on both would restore it.

**M-2 — The accepted-value list is single-sourced in Go but triple-sourced in TypeScript.**
`main.tsx:15` hand-rolls `stored === 'dark' || stored === 'system'` independently of
`use-theme.ts:19`'s `isThemePreference`, and hardcodes the string `'atlas-tray-theme'` rather
than importing the exported `THEME_STORAGE_KEY` from `use-theme.ts:14`. The implementation
matches the plan verbatim, so this is adherence-clean, but it is a real drift surface: adding a
fourth preference, or renaming the storage key, requires edits in two files with nothing to
catch a miss. Worth a comment cross-reference at minimum.

**M-3 — Dependency version drift from the plan text (benign).**
The plan specified `@radix-ui/react-dropdown-menu@^2.1.15`; `frontend/package.json:17` records
`^2.1.24`. Caret-compatible, same major/minor line, still the only new dependency. No action needed.

### Confirmations of Controller Rulings

- **Ruling 1 (T14 template).** Confirmed by direct inspection of all 136 lines. Zero PASS/FAIL
  marks, zero filled `Observed` cells, and the file leads with an explicit "THIS FILE IS A
  TEMPLATE / Nothing in this document has been verified" banner plus a "do not infer any result"
  instruction at `:18-19`. No fabrication.
- **Ruling 2 (tsc baseline).** Confirmed exactly: 11 errors, all `TS2307`, all bindings-module.
- **Ruling 3 (root package).** Confirmed, and sharpened — see I-1.
- **Ruling 4 (parked `console.error`).** Present at `use-theme.ts:112`, matching the plan text
  verbatim. Out of scope for this audit; not re-litigated.

## Overall Assessment

- **Plan Adherence:** FULL
- **Recommendation:** READY_TO_MERGE (conditional on CI green — which is where binding
  generation, `npm run build`, and the root-package tests actually execute — and on the manual
  Windows pass being completed before the feature is called done per CLAUDE.md)

## Action Items

1. Complete `manual-verification.md` on a Windows host and commit the real results. FR-12/NFR-2
   (no white flash on dark restart) is the priority item.
2. Confirm CI is green on both `windows-latest` and `ubuntu-latest`; that run is the first real
   execution of `npm run build` against generated bindings and of the root-package tests.
3. (Optional, M-1) Add `Theme: config.ThemeLight` to the two negative fixtures at
   `validation/validation_test.go:503,518` to restore their discriminating power.
4. (Optional, M-2) Cross-reference `main.tsx:14-15` to `THEME_STORAGE_KEY` / `isThemePreference`
   in `use-theme.ts`, or note the intentional duplication in a comment.
5. (Optional) Tick the `plan.md` checkboxes, or add a completion note mapping tasks to commits,
   so the plan document stops reading as untouched work.
