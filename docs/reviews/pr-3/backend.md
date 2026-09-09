# Backend Audit — PR #3 (feature/initial-implementation)

- **Scope:** Everything in `git diff 5a0dd1c..HEAD` touching `.go` files: `app.go`, `main.go`, `assets.go`/`assets_dev.go`, `build_dev.go`/`build_production.go`, `config/`, `launcher/`, `tray/`, `icons/`, `validation/`, plus root test files (`app_test.go`, `first_run_test.go`). The `Onboard Claude Code tooling` commit (86cc2fb) was excluded — it adds no Go code.
- **Guidelines Source:** backend-dev-guidelines skill
- **Date:** 2026-09-09
- **Host:** Linux/WSL (Windows-tagged code NOT executed)
- **Build:** FAIL
- **Tests:** 73 passed (config, launcher, icons, validation, run standalone), 0 explicit test failures, but **2 of 6 required test targets never ran** (root package `.` and `tray/` both fail at build/setup, before any test executes)
- **Overall:** FAIL

## Build & Test Results

Per the mandatory gate:

```
go build ./...
```
```
assets.go:12:12: pattern all:frontend/dist: no matching files found
```
This alone is expected/benign — `assets.go` is `//go:build !dev` and legitimately needs a built frontend (see `.claude/skills/backend-dev-guidelines/resources/patterns-windows.md`). Re-ran with the mandated tag:

```
go build -tags=dev ./...
```
```
assets_dev.go:10:12: pattern frontend/dist/placeholder.json: no matching files found
```

This is **not** a platform or tag-discipline problem — `frontend/dist/placeholder.json` is simply absent from the repository at HEAD, even though `assets_dev.go:10` (`//go:embed frontend/dist/placeholder.json`) requires it to exist for the `dev`-tagged build to compile on *any* OS, including the `windows-latest` runner CI actually uses (`.github/workflows/pr-build.yml` runs `go test -tags=dev -v . -count=1` before the `Build frontend` step, so the placeholder is required there too).

Root-caused via git history:

```
git log --diff-filter=D --oneline --all -- frontend/dist/placeholder.json
549a6b5 Implement: Setup application icon and metadata [#1]
```
```
git show 549a6b5 -- frontend/dist/placeholder.json
diff --git a/frontend/dist/placeholder.json b/frontend/dist/placeholder.json
deleted file mode 100644
index f2ed685..0000000
--- a/frontend/dist/placeholder.json
+++ /dev/null
@@ -1 +0,0 @@
-{"placeholder": "This file ensures the embed directive works during development builds"}
```

Commit `549a6b5` ("Cleaned up development placeholder files") deleted the exact file `assets_dev.go:10` embeds, and `assets_dev.go` was not updated to match. `.gitignore` still carries a rule that presumes the file exists (`frontend/dist/*` / `!frontend/dist/placeholder.json`, `.gitignore:33-34`), so the deletion was almost certainly unintentional. Every commit after `549a6b5` in the PR range inherits this break — HEAD does not compile under the command the guidelines and CI both mandate.

Per-target results:

| Target | `go build -tags=dev` | `go test -tags=dev -count=1` |
|---|---|---|
| `.` (root: `main.go`, `app.go`, `assets_dev.go`, `app_test.go`, `first_run_test.go`) | **FAIL** — `assets_dev.go:10:12: pattern frontend/dist/placeholder.json: no matching files found` | not run (setup failed) |
| `./config/...` | ok | ok — 28/28 subtests pass |
| `./launcher/...` | ok | ok — 24/24 subtests pass (14.2s, spawns real processes) |
| `./icons/...` | ok | ok — 11/11 subtests pass |
| `./validation/...` | ok | ok — 10/10 subtests pass |
| `./tray/...` | **FAIL** — `exec: "pkg-config": executable file not found in $PATH` (transitively via `github.com/wailsapp/wails/v3/pkg/application`, imported at `tray/tray.go:7`) | not run (build failed) |

The `tray` failure is a host-tooling gap, not a code defect: CI's `ubuntu-latest` lint job explicitly installs `libgtk-3-dev libwebkit2gtk-4.1-dev` (`.github/workflows/pr-build.yml`, "Install Linux dependencies for Wails" step) before touching Go at all; this audit host has neither those packages nor `pkg-config`, and no passwordless sudo is available to install them. This is recorded under "Unverifiable on This Host," not as a FAIL — it is plausible `tray` compiles fine in CI. The root-package failure above is a genuine, host-independent regression.

`gofmt -l .` → no output (exit 0). Formatting is clean.

## Why Phase 3 (mechanical checklist) was not run

Per audit protocol: "If build or tests fail, the audit overall status is automatically `fail`. Record the errors and DO NOT proceed to Phase 3," with the carve-out that only *platform-tag* build failures (GO-01..GO-05) justify continuing. The root-package failure here is not a platform-tag failure — it fails identically on Windows CI and Linux, for every OS, because a file required by `//go:embed` was deleted from the repository. This is "the code is broken," which the task brief explicitly instructs to "record and stop per Phase 1." The full per-package GO-B/GO-C/GO-V/GO-G checklist was therefore **not executed** against `app.go`, `main.go`, `config/`, `launcher/`, `icons/`, `validation/`. A small number of checks that are verifiable by static inspection alone (not requiring a successful build) are recorded below for completeness; everything else is unassessed and must not be read as a pass.

## Checklist Results (partial — build-gate failure halted the full pass)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-01/02/03/04/05 | Windows-only code build-tagged, stub present, matching signature, non-fake-success stub, no runtime.GOOS | NOT EVALUATED | Blocked — full Phase 3 skipped per protocol |
| GO-B1..B8 | Binding surface (`app.go`) | NOT EVALUATED | Blocked — full Phase 3 skipped per protocol |
| GO-B5 | Bindings regenerated and committed | FAIL (structural) | `frontend/bindings/` does not exist anywhere in the working tree (`ls frontend/bindings` → "No such file or directory") and is explicitly excluded via `.gitignore` ("# Generated TypeScript bindings (auto-generated by Wails)" / `frontend/bindings/`). `app.go` (837 new lines, entirely new bound surface) has never had its generated bindings committed at all, in direct contradiction of `.claude/skills/backend-dev-guidelines/resources/patterns-bindings.md` ("Run this and commit the output whenever you: add, remove, or rename a bound method... Treat regeneration as part of the change, not a follow-up."). This is evaluable without a successful `go build` since it is a repository-content check, so it is recorded as an exception to the "not evaluated" default above. |
| GO-C1..C9 | Config & persistence | NOT EVALUATED | Blocked — full Phase 3 skipped per protocol |
| GO-V1..V6 | Validation & launching | NOT EVALUATED | Blocked — full Phase 3 skipped per protocol |
| GO-G1 | Errors wrapped with `%w` | NOT EVALUATED | Blocked |
| GO-G2 | No panic reachable from callback | NOT EVALUATED | Blocked |
| GO-G3 | Tray init failure non-fatal | NOT EVALUATED | Blocked |
| GO-G4 | Table-driven tests | NOT EVALUATED | Blocked (though `testing-guide.md` style is visibly followed in the packages that did run — `config/config_test.go`, `launcher/manager_test.go`, etc. use `tests := []struct{...}` + `t.Run`, observed incidentally while collecting pass counts; not exhaustively audited) |
| GO-G5 | `t.TempDir()` for filesystem tests | NOT EVALUATED | Blocked |
| GO-15 | No isolation-only tests | NOT EVALUATED | Cannot be assessed — the combined run never reaches the tests in question because the root package fails at setup before any test executes |
| GO-G6 | `gofmt` clean | PASS | `gofmt -l .` produced no output (exit 0) |

## Unverifiable on This Host

- **Tray/window/win32 behavior** — `tray/` does not even build here (missing `pkg-config`/GTK/webkit dev libraries that CI installs explicitly). No tray, window, or icon-extraction behavior was exercised, statically or dynamically.
- **Whether `go build ./...` / `go test -tags=dev ./... -count=1` actually pass on `windows-latest`** — plausible that Windows CI has a different `frontend/dist/placeholder.json` state (e.g. if a later CI-only step regenerates it), but nothing in the repository or workflow file recreates that file, so this audit treats the failure as real and host-independent unless disproven on an actual Windows/CI run.
- **`icons` win32 extraction, `launcher` real Windows process launches** — not exercised; only the non-Windows-tagged unit tests ran.

## Summary

### Blocking (must fix)

- **Build-breaking regression, root package**: `assets_dev.go:10` embeds `frontend/dist/placeholder.json`, which commit `549a6b5` deleted without updating the embed directive or `.gitignore`. `go build -tags=dev ./...` and `go test -tags=dev ./... -count=1` — the exact commands mandated by the guidelines and by `.github/workflows/pr-build.yml` — fail before a single test runs. This is the single highest-priority fix; nothing else in the ~18k-line diff can be meaningfully re-audited until it is restored (or `assets_dev.go` is changed to not require it).
- **GO-B5 (structural): no committed bindings** — `frontend/bindings/` is gitignored and absent from the tree entirely, despite `app.go` defining an entirely new bound surface in this PR. This contradicts the explicit "commit the output" instruction in `patterns-bindings.md`. Either the guideline is wrong for this repo's actual CI-generates-at-build-time design, or the repo is violating its own documented workflow — this needs to be resolved one way or the other before the binding-surface checklist (GO-B1..B8) can be meaningfully judged on a future pass, since there is no artifact to check staleness against.

### Non-Blocking (should fix)

- None recorded — Phase 3 was not executed, so no non-blocking findings were collected. Re-run the full checklist once the build gate above is fixed.
