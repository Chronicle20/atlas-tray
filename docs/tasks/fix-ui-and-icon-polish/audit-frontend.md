# Frontend Audit — fix/ui-and-icon-polish (f4d0e9f)

- **Scope:** `frontend/index.html`, `frontend/public/appicon.png` (added), `frontend/public/wails.png` (deleted), `frontend/src/App.tsx`, `frontend/src/components/InstallationItem.tsx`, `frontend/src/components/RegionSection.tsx`
- **Guidelines Source:** frontend-dev-guidelines skill
- **Date:** 2026-09-10
- **Build (`npm run build`):** BLOCKED (12/12 errors are `TS2307` on ungenerated `bindings/` modules; `wails3` unavailable on this box — pre-existing, not caused by this diff)
- **Tests:** none exist in this project
- **Overall:** PASS (no FAIL checks found; build blocked for the documented pre-existing reason, not a genuine type error)

## Build Results

`tsc && vite build --mode production` produced exactly 12 errors, all `TS2307: Cannot find module '.../bindings/github.com/Chronicle20/atlas-tray/...'`, spanning `App.tsx`, `AddEntryDialog.tsx`, `DeleteEntryDialog.tsx`, `EditEntryDialog.tsx`, `InstallationItem.tsx`, `RegionSection.tsx`, `use-theme.ts`, `useInstallationIcon.ts`. Every one resolves to a binding import; none originate in changed logic. No other diagnostics were emitted. This matches the documented "bindings not generated" condition — confirmed no additional/unexplained type errors exist beyond the 12.

## Checklist Results

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| FE-icon-a11y | Icon-only header buttons remain accessible without visible text | PASS | `frontend/src/App.tsx:380-381` (`title="Restart atlas-tray with administrator rights"` + `aria-label="Restart as administrator"`), `:392-393` (Refresh), `:400-401` (Add installation) — each `size="icon"` button carries both `title` and `aria-label` |
| FE-icon-a11y-consistency | New pattern is consistent with existing icon-only-button precedent | PASS (with note) | `frontend/src/components/ThemeToggle.tsx:56` uses `aria-label="Change theme"` alone (no `title`); the new buttons add `title` on top of `aria-label`, a superset, not a departure. Non-blocking note: `frontend/src/components/InstallationItem.tsx:155` (Edit) and `:170` (Delete) remain `title`-only with no `aria-label`, but those lines are unchanged by this diff — pre-existing inconsistency, not introduced here |
| FE-group-removal | Removing `group` from `InstallationItem`'s root does not orphan a `group-*` utility in that file | PASS | `grep -n "group" frontend/src/components/InstallationItem.tsx` returns zero matches after the diff — no `group-hover:`/`group-*` utility remains anywhere in the file |
| FE-group-scope | `RegionSection`'s own `group` class (a separate element) is unaffected | PASS | `frontend/src/components/RegionSection.tsx:91` (`className="bg-card rounded-lg border group"`) is untouched by this diff; the diff only strips `opacity-0 group-hover:opacity-100` from the rename button at `RegionSection.tsx:114`, which correctly still resolves against the same parent `group` |
| FE-launch-legibility | Launch button still reads correctly once it sits in a persistently-visible cluster | PASS | `frontend/src/components/InstallationItem.tsx:176-187` — Launch keeps its visible text label (`Launch`/`Launching...`) unchanged by this diff; it was never icon-only, so persistent visibility does not create a new unlabeled-icon problem next to Edit/Delete |
| FE-hover-affordance | No hover-only affordance survives on essential row controls (styling guideline: "No hover-only affordances for anything essential; keep actions discoverable") | PASS | `frontend/src/components/InstallationItem.tsx:143-145` removes `opacity-100 group-hover:opacity-100 md:opacity-0`; `frontend/src/components/RegionSection.tsx:114` removes `opacity-0 group-hover:opacity-100` — both changes bring the diff *into* compliance with the styling guideline rather than away from it |
| FE-S6 | No speculative breakpoints added | PASS | The diff only *removes* an `md:` variant (`InstallationItem.tsx` diff, old line: `md:opacity-0`); no new `sm:`/`md:`/`lg:` classes are introduced anywhere in the three changed TSX files |
| FE-wails-png-refs | No remaining reference to `wails.png` outside `docs/` | PASS | `grep -rln "wails\.png" .` (repo root, excluding `.git`) returns exactly one hit: `docs/tasks/task-001-exe-icon-extraction/audit-frontend.md`, a prior audit document under `docs/`. No source, HTML, or config file references it |
| FE-icon-format | Replacement icon file is actually a PNG matching its declared `type` | PASS | `frontend/public/appicon.png` — first 8 bytes are `89 50 4e 47 0d 0a 1a 0a` (PNG magic number), matching `frontend/index.html:2` `type="image/png"` |
| FE-S1 | Classes composed with `cn()` | N/A | No new conditional class-composition logic was introduced in the changed lines; the touched `className` strings in this diff are either literal template strings that predate the diff or a straight removal of tokens, not a new `cn()`-eligible conditional |
| FE-C4 | No data fetching in leaf components | N/A — unaffected | The diff does not touch data flow in `InstallationItem`/`RegionSection`; both remain presentational, receiving `installation`/`region` via props (`frontend/src/components/InstallationItem.tsx:25-36`) |

## Unverified

Runtime behavior is not covered by any automated check in this project (no test runner; `npm run build` currently blocked on ungenerated bindings). A human needs to:
- Confirm the header row visually reads as "one set of equal squares" at 800×600 (the intended effect per the comment at `frontend/src/App.tsx:370-373`).
- Hover and tab through the Edit/Delete/Launch cluster on an `InstallationItem` row to confirm it no longer appears/disappears, and that keyboard focus order through the now-always-rendered controls is sane.
- Confirm the new `/appicon.png` renders correctly as both the in-app header image (`h-12 w-12`) and the browser/webview favicon.
- Confirm tooltips (`title`) actually surface in the Wails webview's native OS on hover (WebView2 tooltip behavior can differ from Chrome).

## Summary

### Blocking (must fix)
- None.

### Non-Blocking (should fix)
- Icon-only buttons in `InstallationItem.tsx` (Edit at line 155, Delete at line 170) carry `title` but no `aria-label`, unlike the new header buttons and `ThemeToggle`, which now set both. Pre-existing, not introduced by this diff, but worth reconciling in a follow-up for consistency across all icon-only buttons in the app.
