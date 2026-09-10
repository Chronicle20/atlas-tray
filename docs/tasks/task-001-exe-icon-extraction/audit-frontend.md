# Frontend Audit — task-001-exe-icon-extraction (icon rendering, commit 8c0c919)

- **Scope:** `frontend/src/hooks/useInstallationIcon.ts` (new), `frontend/src/components/InstallationItem.tsx`, `frontend/src/components/RegionSection.tsx`, `frontend/src/App.tsx`
- **Guidelines Source:** frontend-dev-guidelines skill
- **Date:** 2026-09-10
- **Build (`npm run build`):** BLOCKED — `frontend/bindings/` does not exist (`wails3`/`pkg-config` unavailable in this environment). This is a known open release gate, not an implementer defect.
- **Type check (`npx tsc --noEmit`):** 11 errors, all `TS2307` on binding-module imports, matching the expected count for a bindings-less checkout. Zero non-`TS2307` errors. No new/changed file introduces a type error beyond the missing-bindings noise.
- **Tests:** none exist in this project (per-project convention).
- **Overall:** NEEDS-WORK (build blocked by missing prerequisite, not a source defect; one FAIL, one WARN found in Phase 3)

## Build Results

```
npx tsc --noEmit
src/App.tsx(5,134): error TS2307: Cannot find module '../bindings/.../app'
src/App.tsx(6,38): error TS2307: Cannot find module '../bindings/.../config/models'
src/components/AddEntryDialog.tsx(14,73): error TS2307 ...
src/components/AddEntryDialog.tsx(15,30): error TS2307 ...
src/components/DeleteEntryDialog.tsx(12,54): error TS2307 ...
src/components/DeleteEntryDialog.tsx(13,30): error TS2307 ...
src/components/EditEntryDialog.tsx(14,94): error TS2307 ...
src/components/EditEntryDialog.tsx(15,30): error TS2307 ...
src/components/InstallationItem.tsx(4,30): error TS2307 ...
src/components/RegionSection.tsx(3,30): error TS2307 ...
src/hooks/useInstallationIcon.ts(2,44): error TS2307 ...
```
11 total, 11 are `TS2307` on binding imports across 7 files. Confirmed via
`grep -c "error TS"` = 11 and `grep -c "TS2307"` = 11 — every error is a
missing-bindings error, none is a genuine type defect in the changed code.
`npm run build` cannot proceed past `tsc` for the same reason and was not run
to completion; recorded as `blocked` per the audit brief, not `fail`.

## Filesystem-path-in-`<img src>` check (task-specific gate)

```
grep -rn "<img" frontend/src
frontend/src/App.tsx:288:  <img src="/wails.png" ... />                     — static bundled asset, not a filesystem/installation path
frontend/src/components/InstallationItem.tsx:116: <img src={iconDataURL} ... />  — data URL from the hook, not a path
```
No `<img>` in the diff or elsewhere in `frontend/src` binds `installation.path`
or `installation.icon` (a raw filesystem path) directly to `src`. The prior
implementation (`installation.icon` fed directly to `<img src>`) was replaced;
confirmed via `git show 8c0c919 -- frontend/src/components/InstallationItem.tsx`,
which shows the old `src={installation.icon}` line removed and
`src={iconDataURL}` added. **PASS.**

## Checklist Results

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| FE-B1 | No fetch/axios/react-query | PASS | `grep -rn "fetch(\|axios\|react-query\|@tanstack\|swr" frontend/src/hooks/useInstallationIcon.ts frontend/src/components/InstallationItem.tsx frontend/src/components/RegionSection.tsx frontend/src/App.tsx` — zero matches |
| FE-B2 | Types from generated models | PASS | `frontend/src/components/InstallationItem.tsx:4` imports `Installation` from `../../bindings/.../config/models`; no local `interface Installation` declared in any changed file |
| FE-B3 | Bindings not hand-edited / not in diff | PASS | `git show 8c0c919 --stat` lists only `App.tsx`, `InstallationItem.tsx`, `RegionSection.tsx`, `hooks/useInstallationIcon.ts` — no `frontend/bindings/` path present |
| FE-B4 | Bound call wrapped and errors caught | PASS | `frontend/src/hooks/useInstallationIcon.ts:36-47` — `GetInstallationIconDataURL(region, index).then(...).catch(...)`; promise-chain `.catch` is the async-effect equivalent of try/catch (an `async`/`await` inside `useEffect` would need an IIFE wrapper) and every rejection path is handled |
| FE-B5 | Failures surface as a toast | **WARN** | `frontend/src/hooks/useInstallationIcon.ts:42-46` — catch only `console.warn`s, no toast. This is a literal violation of anti-patterns.md ("every caught error from a bound call needs a destructive toast") and SKILL.md FE-3. It is a **documented, deliberate** exception: one toast per row on a fresh profile (N installations × N icon-fetch failures) would be unusable, and the failure is genuinely non-actionable (no file exists to fix). The hook's own docstring (lines 9-13) states this rationale. Not blocking, but the guidelines have no carved-out exception for background/non-mutation reads — recommend codifying this as an approved pattern in `patterns-bindings.md` so a future reviewer doesn't have to take the comment's word for it. |
| FE-B6 | Pending state cleared in `finally` | N/A | The hook has no separate pending flag — `dataURL` (`null` while loading/failed) is the only state, cleared synchronously to `null` at the top of every effect run (`useInstallationIcon.ts:34`). Not a mutation with a spinner; check does not apply as written. |
| FE-B7 | State re-read after mutation | PASS | `frontend/src/App.tsx:121-123` — `loadConfig()` calls `GetConfig()`, then `setConfig(...)`, then `setIconRefreshToken((token) => token + 1)` in the same try block, on the success path only. `loadConfig()` is invoked from `handleDialogSuccess` (add/edit/delete), `handleReorder`, `handleRenameRegion`, and on mount — so every mutation that could change an icon file re-reads config and bumps the token. |
| FE-B8 | Event listeners unregistered | PASS (pre-existing, unaffected by this diff) | `frontend/src/App.tsx:60-63` and `:99-104` return cleanup functions calling all `Events.On` unregisters; this commit added no new `Events.On` calls |
| **Icon-specific: `iconRefreshToken` threading** | | | |
| — declared | PASS | `frontend/src/App.tsx:24` `const [iconRefreshToken, setIconRefreshToken] = useState(0);` |
| — bumped in `loadConfig` | PASS | `frontend/src/App.tsx:123`, inside the try block after `setConfig`, so every successful reload increments it |
| — passed App → RegionSection | PASS | `frontend/src/App.tsx:342` `iconRefreshToken={iconRefreshToken}` into `<RegionSection>` |
| — RegionSection prop + default | PASS | `frontend/src/components/RegionSection.tsx:31,44` declared optional, defaulted to `0` in destructuring |
| — RegionSection → InstallationItem | PASS | `frontend/src/components/RegionSection.tsx:147` `iconRefreshToken={iconRefreshToken}` |
| — InstallationItem prop + default | PASS | `frontend/src/components/InstallationItem.tsx:22,35` declared optional, defaulted to `0` in destructuring, per FE-C3 |
| — actually in the effect's dependency array | PASS | `frontend/src/hooks/useInstallationIcon.ts:54` `}, [region, index, path, iconPath, refreshToken]);` — `refreshToken` is present and is the 5th positional arg bound to `iconRefreshToken` at the `InstallationItem.tsx:44` call site |
| — same-path re-upload scenario actually refires | PASS (by construction) | Since `refreshToken` is a dependency and `App.tsx:123` increments it on every `loadConfig()` (called after every edit via `handleDialogSuccess` → `App.tsx:~205`), the effect re-runs even when `path`/`iconPath` are byte-identical before and after an `UploadCustomIcon` re-upload. No code path bypasses the bump: `handleDialogSuccess` is the sole success callback wired to `EditEntryDialog`'s `onSuccess` (`App.tsx:377`) and always calls `loadConfig()` (`App.tsx:~217`) |
| **Icon-specific: cancellation / isolation** | | | |
| — stale response can't overwrite newer | PASS | `frontend/src/hooks/useInstallationIcon.ts:32,38,43,49-53` — `cancelled` flag is closed over per effect invocation and checked in both `.then` and `.catch`; the cleanup function sets it before the next effect run starts (React guarantees cleanup-before-next-effect ordering), so a slow response tied to a stale `region/index/path/iconPath/refreshToken` combination cannot write into state after a newer request has started |
| — no state set after unmount | PASS | Same `cancelled` flag guards `setDataURL` in both branches (`useInstallationIcon.ts:38-39,43-44`); React also runs the cleanup on unmount, setting `cancelled = true` before any late resolution |
| — per-row isolation | PASS | `useInstallationIcon` is called once per `InstallationItem` instance (`InstallationItem.tsx:39-45`), each with its own hook-local `dataURL`/`cancelled` closure — a rejection in one row's promise chain touches only that component's state, no shared/module-level cache |
| — failure not mistaken for empty success | PASS | Both the empty-string success case (`url || null` at `useInstallationIcon.ts:39`) and the catch path (`useInstallationIcon.ts:44`) resolve to `dataURL === null`, and the render guard `iconDataURL && !imageError` (`InstallationItem.tsx:114`) treats `null` uniformly as "show fallback" — there is no distinct state that could be misread as "loaded, but blank"; the console.warn (line 45) is the only differentiator, which is consistent with the deliberate swallow-and-log design (see FE-B5) |
| FE-C1 | Explicit props interface | PASS | `InstallationItemProps` (`InstallationItem.tsx:10-23`) includes the new `iconRefreshToken?: number`; `RegionSectionProps` (`RegionSection.tsx:22-33`) likewise |
| FE-C2 | Named function component export | PASS | `export function InstallationItem(...)` (`InstallationItem.tsx:26`), `export function RegionSection(...)` (`RegionSection.tsx:38`) |
| FE-C3 | Boolean/default props in destructuring | PASS | `isDraggable = false` (`InstallationItem.tsx:33`), `isLaunching = false` (`InstallationItem.tsx:34`), `iconRefreshToken = 0` (`InstallationItem.tsx:35`, `RegionSection.tsx:44`) — all defaulted at destructuring, not in the body |
| FE-C4 | No data fetching in leaf components | **borderline / accepted** | `InstallationItem.tsx:39` calls `useInstallationIcon`, which internally calls the bound `GetInstallationIconDataURL` (`useInstallationIcon.ts:2,36`) — this is fetching inside a leaf, which the anti-patterns doc calls out ("A `RegionSection` that calls `GetConfig()` itself produces N calls and inconsistent snapshots"). However this is architecturally different from that anti-pattern: the icon binary cannot live in `Config`/`GetConfig()` (it's derived per-installation from the .exe, is binary/large, and only 1 of N rows is likely visible/interacted with at a time), so per-row fetch-on-demand via a dedicated hook is a defensible exception rather than the condemned "leaf re-fetches the whole config" pattern. Flagging as a deviation from the letter of FE-C4/patterns-components.md ("Feature components are presentational... do not fetch config inside RegionSection or InstallationItem — they receive what they render") that the guidelines do not explicitly carve out. Recommend the same documentation fix as FE-B5. |
| FE-C5 | Dialog state paired with nullable payload | N/A (unchanged by this diff) | `editDialogData` (`App.tsx:32-36`) predates commit 8c0c919 (`git show 8c0c919 -- frontend/src/App.tsx` touches only the icon-token lines); not in scope for this audit |
| FE-C6 | One dialog per operation | N/A | No dialog changes in this diff |
| FE-C7 | Destructive actions confirmed | N/A | No destructive-action changes in this diff |
| FE-C8 | Reordering within-region only | N/A (unchanged) | `RegionSection.tsx` `handleDragEnd` (lines 75-85) was not touched by 8c0c919 |
| FE-C9 | Stable unique `sortableId` | N/A (unchanged) | `sortableId` construction (`RegionSection.tsx:150` uses `${region}-${index}`, same pre-existing scheme) not touched by this diff |
| FE-C10 | Icon fallback rendered | PASS | `InstallationItem.tsx:114-121` — `{iconDataURL && !imageError ? <img .../> : <ImageOff .../>}`; fallback covers both the "still loading / permanently null" case and the `onError` (`handleImageError`, line 65-67) case for a corrupt data URL |
| FE-V1..V6 | Forms/validation | N/A | No files under `src/lib/validation.ts` or dialog form code changed in this diff |
| FE-S1 | Classes via `cn()` | **not exercised** | Neither `InstallationItem.tsx` nor `RegionSection.tsx` uses `cn()` anywhere (pre-existing use of template-literal `className` strings, e.g. `InstallationItem.tsx:90-93`); the new code (`InstallationItem.tsx:113,116-119`) doesn't add new conditional classes, so this diff neither introduces nor fixes a `cn()` violation. Not flagged as a new-code FAIL, but the surrounding file already deviates from FE-7/patterns-styling.md's "class composition goes through `cn()`" — pre-existing, out of this diff's scope. |
| FE-S2 | `className` forwarded last | N/A | Neither component forwards an external `className` prop |
| FE-S3 | shadcn primitives reused | PASS | No hand-rolled button/modal added; `ImageOff` is a `lucide-react` icon used as a glyph, not a fake button |
| FE-S4 | New variants via `cva` | N/A | No variant additions |
| FE-S5 | No inline style objects | PASS | `grep -n "style={{" frontend/src/hooks/useInstallationIcon.ts frontend/src/components/InstallationItem.tsx frontend/src/components/RegionSection.tsx` finds only the pre-existing dnd-kit transform at `InstallationItem.tsx:57-60` (`const style = { transform: CSS.Transform.toString(transform), transition };`), which predates this commit; no new inline style object added |
| FE-S6 | No speculative breakpoints | PASS | `grep -n "sm:\|md:\|lg:" frontend/src/components/InstallationItem.tsx` — the only match, `md:opacity-0` (`InstallationItem.tsx:150`), predates commit 8c0c919 and is unrelated to the icon change |
| FE-8 (SKILL quick-start) | 32×32 icon size | PASS | `InstallationItem.tsx:113,116` container and `<img>` both `w-8 h-8` = 32×32px, matching patterns-styling.md ("Icons render at 32×32 per the requirements") |

## Unverified

Runtime rendering and drag-and-drop behavior are not covered by any automated
check available in this environment (`wails3`/`pkg-config` absent, no test
runner). A human on Windows needs to manually verify:

- An installation with a valid `.exe` icon renders the extracted icon, not the
  `ImageOff` glyph, within a visually reasonable delay.
- An installation with no icon (or a Go-side extraction failure) renders
  `ImageOff` and the app does not show a broken-image glyph or throw.
- Editing an installation's custom icon (same name, new PNG via
  `UploadCustomIcon`) causes the row's icon to visibly update after the dialog
  closes, without a manual refresh — this is the scenario `iconRefreshToken`
  exists to fix and cannot be exercised without a live WebView2 + Go backend.
- DevTools console shows a `console.warn` (not silence, not a red error) for a
  row whose icon fetch fails, confirming the swallow-but-log contract.
- No toast fires for an icon-load failure, confirming the deliberate FE-B5
  deviation behaves as documented rather than as an accidental omission.

## Summary

### Blocking (must fix)
- None. No FAIL-status check was found; the filesystem-path-in-`<img>` gate
  central to this task passes with direct evidence.

### Non-Blocking (should fix)
- **FE-B5 (WARN):** `useInstallationIcon.ts:42-46` swallows the bound-call
  error to `console.warn` with no toast, a literal deviation from
  anti-patterns.md's blanket toast rule. The rationale (per-row toast fatigue
  on a fresh profile, non-actionable failure) is sound and documented in the
  hook's own docstring, but the guideline itself has no carved-out exception
  for this case — recommend adding one to
  `.claude/skills/frontend-dev-guidelines/resources/patterns-bindings.md` so
  future audits don't have to re-litigate it.
- **FE-C4 (borderline):** `InstallationItem.tsx:39` fetches its own icon via
  `useInstallationIcon`, which is fetching-in-a-leaf by the letter of
  patterns-components.md ("do not fetch config inside... InstallationItem").
  The binary/per-row/on-demand nature of icon data makes this defensible, but
  it should also be documented as an approved exception rather than left to
  be re-discovered by every reviewer.
- **FE-S1 (pre-existing, not newly introduced):** `InstallationItem.tsx` and
  `RegionSection.tsx` compose conditional classes with raw template literals
  instead of `cn()` (e.g. `InstallationItem.tsx:90-93`); this diff did not
  introduce or worsen it, flagging for awareness only.
