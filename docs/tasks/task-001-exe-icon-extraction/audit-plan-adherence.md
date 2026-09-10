# Plan Audit — task-001-exe-icon-extraction

**Plan Path:** `docs/tasks/task-001-exe-icon-extraction/plan.md`
**Spec:** `docs/tasks/task-001-exe-icon-extraction/design.md` (binding authority)
**PRD:** `docs/tasks/task-001-exe-icon-extraction/prd.md` (§10 acceptance criteria)
**Audit Date:** 2026-09-10
**Branch:** `task-001-exe-icon-extraction`
**Base:** `afb6a61` (main)
**Commits audited:** `aeb2293`, `1c45382`, `1a8a7bd`, `5d357fa`, `b3d8410`, `e8d8081`, `00c6804`, `8c0c919`, `6460b0c`, `49fbb09`

## Executive Summary

All seven plan tasks are implemented. Every step of Tasks 1-6 has file-level
evidence; Task 7 is implemented except for its one step that cannot be executed
on this host (the manual Windows run), which is deliberately and visibly left
open. The four declared divergences are all present exactly as described and I
agree with each. I found three further divergences from the literal plan text
that the brief did not list — the dropped device-context dance in
`icons/extractor_windows.go`, the added `premultiply()` on the 32-bpp path, and
two extra Windows-tagged tests. The first and third are unambiguous
improvements; the second is a substantive, unverifiable-on-Linux judgment call
that is correctly and explicitly flagged as checklist item 8. One documentation
nit and one bookkeeping gap (no plan checkbox ticked) are the only defects.
Go builds and tests pass for all four buildable packages.

**Recommendation:** READY_TO_MERGE, gated on the Windows checklist being run.

## Task Completion

| # | Task / Step | Status | Evidence |
|---|---|---|---|
| 1.1-1.4 | `ScaleToFit` + six geometry/premultiply tests | DONE | `icons/scale.go:22-112`; `icons/scale_test.go:20,41,65,80,99,173`; commit `aeb2293` |
| 1.5 | Vet both platforms | DONE | re-verified: `GOOS=windows go vet ./icons/…` clean |
| 1.6 | Commit | DONE | `aeb2293` |
| 2.1 | `extractor_other.go` stub, `//go:build !windows`, errors without image | DONE | `icons/extractor_other.go:1,14-16` |
| 2.2-2.3 | Rewritten `extractor_test.go` through injected `extract` stub | DONE | `icons/extractor_test.go:61-346`; `countingExtract` at `:22` |
| 2.4 | `extract` seam field, corrected `GetIcon` precedence, `GetIconPath`/placeholder/PE code deleted | DONE | `icons/extractor.go:41-50` (field), `:52-60` (wiring), `:62-86` (precedence), `:296-374` |
| 2.5 | Delete `GetInstallationIconPath` from `launcher` and `app` | DONE | diff `afb6a61..HEAD -- launcher/manager.go app.go`; replaced in place by the data-URL method |
| 2.6 | Tests pass | DONE | `go test -tags=dev -race ./icons/ ./launcher/` — ok |
| 2.7 | Dead-code grep is empty | DONE | grep for `createPlaceholderIcon\|ExtractIconFromPE\|readPEResources\|parseICO\|FindBestIcon\|PE_SIGNATURE\|ICONDIRENTRY\|GetIconPath\|GetInstallationIconPath` returns nothing outside `/bindings/` |
| 2.8-2.9 | Vet, commit | DONE | `1a8a7bd` |
| 3.1-3.4 | Digest cache: `cacheKey`, `cacheFileName`, `cacheGlob`, load/save/prune, mtime+size invalidation, unwritable-cache tolerance | DONE | `icons/extractor.go:228-294`, `:305-374`; tests `icons/extractor_test.go:349,372,389,424,461,495` |
| 3.5 | Commit | DONE | `5d357fa` |
| 4.1-4.3 | `GetIconDataURL` + tests | DONE | `icons/extractor.go:93-105`; `icons/extractor_test.go:536,571` |
| 4.4 | `InstallationManager.GetInstallationIconDataURL` | DONE | `launcher/manager.go` (replaces the deleted path method); `launcher/icon_test.go:13,49` |
| 4.5 | Bound `App.GetInstallationIconDataURL` | DONE | `app.go` (in the deleted method's position) |
| 4.6 | Tests pass | DONE | see Build & Test Results |
| 4.7 | Regenerate bindings | NOT_APPLICABLE (environment) | `wails3` is not on PATH; `frontend/bindings/` is gitignored (`.gitignore:47`) and absent. Plan itself instructs "report that as a blocker rather than hand-editing"; nothing was hand-edited. Must be proven by CI — see Action Item 2. |
| 4.8 | Commit | DONE | `b3d8410` |
| 5.1-5.2 | Windows-tagged test file | DONE (exceeded) | `icons/extractor_windows_test.go:16,49` (plan-mandated) plus `:64,89` (added — see D7) |
| 5.3 | `extractor_windows.go`, `//go:build windows`, `ExtractIconExW`, handle release on every path | DONE with divergences | `icons/extractor_windows.go:1,62-111,115-216,219-245`; see D5/D6 |
| 5.4 | Compiles for Windows, vet clean | DONE | `GOOS=windows go vet ./icons/…` clean; `GOOS=windows go test -tags=dev -c` compiles |
| 5.5 | Non-Windows build still clean | DONE | `go build -tags=dev ./icons/ …` OK |
| 5.6 | No `syscall`/`unsafe` in a Linux-compiled `icons/` file | DONE | grep hits only `launcher/manager.go:13` and `launcher/shutdown_test.go` (pre-existing `syscall.SIGTERM` usage, unrelated to this task); no `icons/` file |
| 5.7 | Commit | DONE | `e8d8081`, `00c6804` |
| 6.1 | `useInstallationIcon` hook, cancellation, `console.warn` not toast | DONE | `frontend/src/hooks/useInstallationIcon.ts:22-57` (cancel flag `:32,52`; warn `:45`) |
| 6.2 | `InstallationItem` renders the data URL, `ImageOff` glyph, `object-contain`, `imageError` reset | DONE | `frontend/src/components/InstallationItem.tsx:1-4,18,31-43,112-123` |
| 6.3 | Thread `iconRefreshToken` through `RegionSection` | DONE | `frontend/src/components/RegionSection.tsx:28,44,144`; only one `InstallationItem` call site (`:136`) |
| 6.4 | `App.tsx` owns and bumps the token | DONE | `frontend/src/App.tsx` (state near `:16`, bump in `loadConfig` at `:120`, prop at `:339`) |
| 6.5 | No filesystem path in an `<img src>` | DONE | remaining `installation.icon` uses are the hook argument (`InstallationItem.tsx:43`), Edit-dialog upload state, and a Delete-dialog "Custom Icon: Yes" text label (`DeleteEntryDialog.tsx:95-97`) — no `<img>` |
| 6.6 | `npm run build` | PARTIAL (environment) | `wails3` absent ⇒ no `frontend/bindings/`; `npx tsc --noEmit` emits exactly 11 `TS2307` unresolved-bindings errors across 7 files and nothing else. No type error attributable to this task's code. |
| 6.7 | Commit | DONE | `8c0c919` |
| 7.1 | Full WSL verification suite | DONE (partial by environment) | Re-run at audit time; repo root and `tray` do not build here (pre-existing `pkg-config` gap) |
| 7.2 | README icon claims reinstated | DONE | `README.md:11`, `:195-201`, `:217-221` — all three edits match the plan text verbatim |
| 7.3-7.4 | Manual Windows check performed and recorded | DEFERRED (by design, declared) | `docs/tasks/task-001-exe-icon-extraction/windows-verification.md:3` — `## STATUS: NOT YET PERFORMED — ACCEPTANCE GATE OPEN`; 8 items, all `_NOT RUN_` |
| 7.5 | Commit | DONE | `6460b0c`, `49fbb09` |

**Completion rate:** 7/7 tasks; 45/47 plan steps executed on this host.
**Skipped without approval:** 0.
**Partial:** 2, both environmental (Task 4 step 7 / Task 6 step 6, the same missing `wails3`).

## Declared Divergences — Verification

**D1 — `launcher.GetInstallationIcon` deleted despite `plan.md:915` saying to leave it alone.**
CONFIRMED and CLEAN. Removed in `49fbb09` (`launcher/manager.go`, −26 lines).
No callers remain anywhere (`grep 'GetInstallationIcon\b'` over `*.go`/`*.ts`/`*.tsx`
excluding `/bindings/` is empty). The `icons` import is still required and used
(`launcher/manager.go:17,31,163,664`), so no unused import was left; `go build`
and `go vet` for both `GOOS` confirm. `RefreshInstallationIcons` and
`GetIconExtractor` are untouched, as the plan required. **I agree with the
ruling.** The method was unbound, uncalled, and returned `*icons.ExtractorResult`
carrying an `image.Image` — a type Wails cannot marshal — so keeping it would
have preserved a binding-shaped trap that the plan's own dead-code goal (FR-7/8)
exists to eliminate. Deleting it is more faithful to the spec than the plan line
that guarded it.

**D2 — extra test `TestScaleToFit_PremultipliedBlendAtPartialCoverageBoundary`.**
CONFIRMED as described. The plan-mandated
`TestScaleToFit_NoDarkHaloFromTransparentPixels` is present and byte-for-byte
unchanged from `plan.md:191-213` (`icons/scale_test.go:99-125`). The added test
(`icons/scale_test.go:140-171`, commit `1c45382`) uses a 33→32 source ratio and
asserts a `straddled` flag, failing the test outright if no destination pixel
lands on a fractional coverage weight — so it genuinely cannot pass vacuously.
Its stated discrimination claim (a w² vs w bug survives an exact 2× downscale)
is correct. Net addition, no regression.

**D3 — `errDegenerateIcon` / `checkIconBounds` / cache-hit bounds check.**
CONFIRMED. `icons/extractor.go:107-128` (guard), `:74-76` (custom-icon path),
`:354-356` (extracted path), `:324-348` (cache-hit bounds check with a log line
on mismatch). Reachability is tested, not just unit-tested:
`TestGetIcon_DegenerateExtractedIconErrorsAndIsNotCached`
(`icons/extractor_test.go:625`) asserts the cache directory is left *empty*, and
`TestExtractFromExecutable_WrongSizedCacheEntryIsAMiss` (`:659`) asserts the
extract count is 1. This closes exactly the defect class CLAUDE.md names — a
plausible zero value written to disk. Sound addition.

**D4 — Task 7 manual verification deliberately unsigned.**
CONFIRMED, and I am *not* reporting it as skipped work. The banner is
unambiguous (`windows-verification.md:3`), the completion procedure is written
down (`:15-27`), and no item is pre-ticked.
**Coverage assessment: adequate, and better than the plan asked for.** The plan
specified 7 items; the file has 8. Items 1-7 map one-to-one onto plan Task 7
step 3 and onto PRD §10's manual criteria, including the two traps the plan
called out by name (item 2 forbids `notepad.exe` and requires a 24-bpp/palettised
client; item 3 requires *no* toast, "not one, and not one per row"; item 7 names
the GDI/User object columns and the twenty-refresh protocol). Item 8, added in
`49fbb09`, is the only item covering the 32-bpp path and is the correct response
to D6 below. The one thing the checklist does not independently cover is the
"distinct error per case" clause of PRD §10 — but that is covered by automated
tests (`icons/extractor_test.go:106,128,151`), so it is not a gap.

## Undeclared Divergences From The Plan Text

**D5 — the device-context dance was removed (Task 5, step 3).** `plan.md:1755-1795`
prescribes `GetDC`/`CreateCompatibleDC`/`SelectObject`/restore/`DeleteDC` around
`GetBitmapBits`, and devotes a comment to the reference implementation's missing
`SelectObject` restore. The implementation acquires no DC at all
(`icons/extractor_windows.go:219-245`, commit `00c6804`) and documents why at
`:231-237`. **This is correct.** `GetBitmapBits` takes an `HBITMAP` and copies
from the bitmap object; it neither requires nor consults a DC. Removing it
deletes two OS handles per bitmap (four per icon on the mask path) and the whole
class of leak the plan's comment was worried about. Strictly better than the
plan. Note the `procGetDC`/`procReleaseDC`/`procCreateCompatibleDC`/`procDeleteDC`/
`procSelectObject` lazy-proc vars are correctly gone too (`:19-24`) — no dead
declarations left behind.

**D6 — a `premultiply()` step was added on the 32-bpp path (Task 5, step 3).**
The plan copies BGRA bytes straight into `image.RGBA` (`plan.md:1700-1730`); the
implementation multiplies every colour channel by alpha
(`icons/extractor_windows.go:208-211`, helper at `:252-254`). The reasoning at
`:194-207` is coherent — `image.RGBA` is defined as premultiplied and
`ScaleToFit` documents a premultiplied input contract — and the AND-mask path is
provably unaffected (`premultiply(c,255)==c`, `premultiply(c,0)==0`). **But the
premise is an assumption, not a verified fact:** whether a win32 icon colour
bitmap from `GetIconInfo` carries straight or already-premultiplied alpha is
exactly the kind of API-shape claim CLAUDE.md's "Verification Over Memory" rule
exists for, and if it is already premultiplied this darkens every
semi-transparent pixel. To the implementer's credit this is not hidden: it is
called out verbatim as checklist item 8 (`windows-verification.md:83-100`), the
only item exercising the 32-bpp branch, with a concrete side-by-side protocol
and an explicit "any such darkening is a FAIL and means the premultiply step
must be removed." Correctly handled — but it means the Windows check is now
load-bearing for a code path, not just for polish.

**D7 — two extra Windows-tagged tests.** `TestExtractIconImage_NonPEFileErrors`
(`icons/extractor_windows_test.go:64`) and
`TestExtractIconImage_SystemExecutablesAreErrorOrRealIcon` (`:89`) beyond the
plan's two. The latter closes the PRD FR-6 "non-PE file" criterion that the plan
traced to Task 5 but wrote no test for. Net addition.

**D8 (minor, doc-only) — stale API names in a comment.** `icons/scale.go:19-21`
says callers passing win32 data "as extracted directly from `GetDIBits`/
`DrawIconEx` output" can feed it straight through. Neither API is used anywhere
in the repo (the extractor uses `GetBitmapBits`), and the sentence's advice is
also now contradicted by D6, which converts rather than feeding through. The
sentence is not in the plan text and should be corrected or dropped.

**D9 (bookkeeping) — no plan checkbox was ticked.** All 47 `- [ ]` items in
`plan.md` remain unchecked (0 `- [x]`). The work was done; only the tracking
markers were not updated. Same for PRD §10's 17 boxes. Cosmetic, but it makes
`plan.md` read as untouched work to anyone who greps it.

## Acceptance Criteria Traceability (PRD §10 / plan's final table)

| Criterion | Task | Verdict | Evidence |
|---|---|---|---|
| `extractor_windows.go` exists, `//go:build windows`, `ExtractIconExW`, all handles released | 5 | MET (D5/D6 noted) | `icons/extractor_windows.go:1,76-91,122-127`; no DC acquired at all |
| `extractor_other.go` exists, `//go:build !windows`, errors without an image | 2 | MET | `icons/extractor_other.go:1,14-16`; test `icons/extractor_test.go:201` |
| Placeholder/PE code gone, no unused imports or dead constants | 2 | MET | grep empty; `icons/extractor.go:3-15` import block carries no `encoding/binary`/`image/color`/`unsafe`; vet clean both platforms |
| `extractFromExecutable` errors for nonexistent / non-PE / icon-less / non-Windows | 2, 5 | MET | nonexistent `icons/extractor.go:310-313` + test `:128`; non-Windows `extractor_other.go:15` + test `:201`; non-PE + icon-less `extractor_windows_test.go:64,89` (Windows-only, unrun) |
| Unreadable custom icon errors and names the path | 2 | MET | `icons/extractor.go:70-76`; test `icons/extractor_test.go:106` asserts extract call count is 0, so it discriminates "did not fall through" |
| SHA-256 cache filenames; mtime/size change is a miss | 3 | MET | `icons/extractor.go:228-245`; tests `:349,372,424,461` |
| `GetInstallationIconDataURL` bound, decodable 32x32 PNG data URL, distinct error per case | 4 | MET | `app.go`, `launcher/manager.go`, `icons/extractor.go:93-105`; tests `icons/extractor_test.go:536,571`, `launcher/icon_test.go:13,49` |
| `GetInstallationIconPath` gone from `App` and `InstallationManager` | 2 | MET | grep empty |
| `InstallationItem.tsx` renders the data URL; no filesystem path in any `<img src>` | 6 | MET | `InstallationItem.tsx:112-123`; grep of `installation.icon` reviewed, no `<img>` binding |
| Failed icon shows a glyph and raises no toast | 6, 7 | MET in code; unverified at runtime | `useInstallationIcon.ts:42-47` (`console.warn`, no toast import); `InstallationItem.tsx:121` `ImageOff`; runtime proof = checklist item 3 |
| Custom PNG overrides the extracted icon | 2, 7 | MET in code; unverified at runtime | `icons/extractor.go:69-83`; test `:77` asserts extract count 0; runtime proof = checklist item 4 |
| Custom icon upload updates the row without restart | 6, 7 | MET in code; unverified at runtime | `App.tsx:120` bump, `useInstallationIcon.ts:54` dep array; runtime proof = checklist item 5 |
| `-race` tests pass on WSL; `npm run build` type-checks | 7 | PARTIAL | Go: PASS (below). Frontend: cannot complete — see Action Item 2 |
| Bindings regenerated; frontend builds against them | 4, 6 | UNVERIFIABLE here | `wails3` absent; `frontend/bindings/` gitignored and missing. CI must prove it |
| Manual Windows check completed and recorded | 7 | OPEN (by design) | `windows-verification.md:3` |
| README icon claims updated | 7 | MET | `README.md:11,195-201,217-221` |

## Build & Test Results

| Package | Build | Tests (`-tags=dev -race -count=1`) | Notes |
|---|---|---|---|
| `icons` | PASS | PASS (1.08s) | 25 Linux-visible tests |
| `launcher` | PASS | PASS (15.75s) | includes `launcher/icon_test.go` |
| `config` | PASS | PASS (1.18s) | untouched by this task |
| `validation` | PASS | PASS (1.02s) | untouched by this task |
| repo root, `tray` | N/A | N/A | pre-existing `pkg-config` gap on this host; not caused by this branch |
| `frontend` | PARTIAL | N/A | `npx tsc --noEmit` → exactly 11 `TS2307` unresolved-bindings errors in 7 files, all from the missing generated `frontend/bindings/`. Zero errors attributable to this task's TypeScript. |

Cross-compilation and formatting: `GOOS=windows go vet ./icons/ ./launcher/ ./config/ ./validation/` clean;
`GOOS=windows go test -tags=dev -c -o /dev/null ./icons/` compiles (proves
`extractor_windows.go` and its Windows-tagged tests build);
`gofmt -l icons launcher config validation app.go` prints nothing.

**Windows-only verification outstanding:**
1. All 8 items of `docs/tasks/task-001-exe-icon-extraction/windows-verification.md`.
2. `icons/extractor_windows_test.go` (4 tests) — never executed on this host; CI on `windows-latest` is the first place they run.
3. Item 8 specifically (32-bpp straight-vs-premultiplied alpha) is load-bearing for a code path, not cosmetic — see D6.

## Overall Assessment

- **Plan Adherence:** FULL. Every divergence is either declared, an improvement
  with a written rationale in the code, or environmental.
- **Recommendation:** READY_TO_MERGE — conditional on the Windows checklist. The
  branch is internally consistent, honestly documented, and the open gate is
  visible rather than papered over.

## Action Items

1. **Run `windows-verification.md` on a real Windows machine before calling
   task-001 done.** Prioritise item 8 (D6): if the 32-bpp branch shows darkened
   or halo'd edges against Explorer, delete the `premultiply` calls at
   `icons/extractor_windows.go:208-210` and keep the straight copy the plan
   specified. (Blocking — this is the acceptance gate, by design.)
2. **Confirm on CI that `wails3 generate bindings` emits
   `GetInstallationIconDataURL` and no longer emits `GetInstallationIconPath`,
   and that `npm run build` then passes.** Neither could be checked here.
   (Blocking for the PR, non-blocking for the code.)
3. **Fix `icons/scale.go:19-21`** — it cites `GetDIBits`/`DrawIconEx`, neither of
   which this repo uses, and its "feed straight through" advice contradicts the
   premultiply step now in `extractor_windows.go`. (Minor, doc-only.)
4. **Tick the boxes.** Mark the 47 completed items in `plan.md` and the satisfied
   items in PRD §10, leaving the manual-Windows entries unchecked. (Cosmetic.)
