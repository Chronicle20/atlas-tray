# Backend Audit — task-001-exe-icon-extraction

- **Scope:** `icons/`, `launcher/`, `app.go` (config/ and validation/ audited as regression scope only)
- **Guidelines Source:** backend-dev-guidelines skill
- **Date:** 2026-09-10
- **Host:** Linux/WSL (Windows-tagged code NOT executed)
- **Build:** PASS for `icons`, `launcher`, `config`, `validation`; BLOCKED for repo root and `tray` (pre-existing `pkg-config` gap — environment, not a finding)
- **Tests:** 4 packages passed, 0 failed
- **Overall:** PASS (zero FAIL checks; three non-blocking observations recorded)

## Build & Test Results

```
$ go build -tags=dev ./icons/ ./launcher/ ./config/ ./validation/
(no output, exit 0)

$ GOOS=windows go vet ./icons/ ./launcher/ ./config/ ./validation/
(no output)

$ GOOS=windows go test -tags=dev -c -o /dev/null ./icons/
(no output — the windows-tagged implementation and its tests compile)

$ gofmt -l icons launcher app.go
(no output)

$ go test -tags=dev ./icons/ -count=1
ok  	github.com/Chronicle20/atlas-tray/icons	0.024s
$ go test -tags=dev ./launcher/ -count=1
ok  	github.com/Chronicle20/atlas-tray/launcher	14.733s
$ go test -tags=dev ./config/ -count=1
ok  	github.com/Chronicle20/atlas-tray/config	0.129s
$ go test -tags=dev ./validation/ -count=1
ok  	github.com/Chronicle20/atlas-tray/validation	0.005s

$ go test -tags=dev ./icons/ ./launcher/ ./config/ ./validation/ -count=1
ok  	github.com/Chronicle20/atlas-tray/icons	0.024s
ok  	github.com/Chronicle20/atlas-tray/launcher	14.735s
ok  	github.com/Chronicle20/atlas-tray/config	0.125s
ok  	github.com/Chronicle20/atlas-tray/validation	0.005s
```

Combined and per-package runs agree — no isolation-only test (GO-15).

## Checklist Results

### icons

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-01 | Windows-only code is build-tagged | PASS | `icons/extractor_windows.go:1` carries `//go:build windows`; it is the only file importing `syscall`/`unsafe` (`icons/extractor_windows.go:10-11`). Grep of `icons/extractor.go`, `icons/scale.go`, `icons/extractor_other.go`, and both non-tagged test files returns no `syscall`, `unsafe`, or win32 identifier. |
| GO-02 | Non-Windows stub exists | PASS | `icons/extractor_other.go:1-16`, same package, `//go:build !windows` |
| GO-03 | Stub signatures match | PASS | `extractIconImage(executablePath string) (image.Image, error)` at `icons/extractor_windows.go:62` and `icons/extractor_other.go:14` — identical |
| GO-04 | Stubs return errors, not fake success | PASS | `icons/extractor_other.go:15` returns `nil, fmt.Errorf("icon extraction from executables is only supported on Windows: %s", ...)`. Asserted at `icons/extractor_test.go:199-217` (image must be nil, message must say "Windows"). |
| GO-05 | No runtime OS check where a tag belongs | PASS | Only `runtime.GOOS` uses in changed files are test guards, not API guards: `icons/extractor_test.go:202` (skip on Windows) and `icons/extractor_test.go:496` (skip a chmod-based test on Windows). `icons/extractor_windows.go:9` imports `runtime` for `runtime.KeepAlive` (`:85`), not `GOOS`. |
| GO-C1..C9 | Config schema / persistence | n/a | `git diff --stat afb6a61...HEAD -- config/` is empty — no on-disk config shape changed. The icon cache is a derived artifact under `os.TempDir()`, not user config. |
| GO-V1 | Frontend input validated before use | PASS | No frontend-supplied string reaches the filesystem as a path component: the cache filename is digest + two integers, `icons/extractor.go:238-239`, asserted by regex at `icons/extractor_test.go:364-370` including the "does not leak the executable name" case. Region/index arrive validated at `launcher/manager.go:565-572`. |
| GO-V3 | Validation accumulates errors | n/a | No new validator added to the `validation` package. |
| GO-G1 | Errors wrapped with `%w` | PASS | `icons/extractor.go:72,75,101,312,320,352,355`; `icons/extractor_windows.go:64,69,107,134,159`; `launcher/manager.go:577`. Only `errDegenerateIcon` sentinel wrapping is verified with `errors.Is` at `icons/extractor_test.go:637`. |
| GO-G2 | No panic reachable from a callback | WARN | `icons/extractor.go:307` panics when `IconExtractor.extract` is nil, on the path a bound method reaches (`app.go:365` → `launcher/manager.go:575` → `GetIcon` → `extractFromExecutable`). Mitigations: the field is unexported so no other package can build a zero-value extractor with a usable `cacheDir`, and the only production construction is `launcher/manager.go:163` via `NewIconExtractor` (`icons/extractor.go:58` wires the seam). Deliberate and tested (`icons/extractor_test.go:220-233`). Non-blocking, but it is a panic on the binding path in a package whose guideline is "degrade, don't panic". |
| GO-G4 | Table-driven tests added | PASS | `icons/extractor_test.go:610-648` (`TestCheckIconBounds`, `tests := []struct{...}` + `t.Run`); `icons/extractor_windows_test.go:89-125` (`t.Run` over five system executables); `launcher/icon_test.go:22-46`. Several other new tests are single-case functions rather than tables — acceptable under "table-driven is the default" since the table form is present where a table applies. |
| GO-G5 | Filesystem tests use `t.TempDir()` | PASS | Every new `icons` test allocates `t.TempDir()` — e.g. `icons/extractor_test.go:62,77,105,238,305,324,394,430,466,500,513,528,541,575,631,676`. `icons/extractor_windows_test.go:50,65` likewise. No fixed path, no `%APPDATA%` write. |
| GO-15 | No isolation-only tests | PASS | Per-package and combined runs both green (see Build & Test Results). |
| GO-G6 | `gofmt` clean | PASS | `gofmt -l icons launcher app.go` → no output |

### launcher

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-01..05 | Platform tags | n/a | The diff to `launcher/manager.go` touches only `GetInstallationIconDataURL` (`launcher/manager.go:557-582`); it introduces no platform-specific code. |
| GO-V4 | Arguments parsed, not shelled | PASS | Unchanged by this diff; `parseArguments` still the only argument path (`launcher/manager.go:554`). No new `exec.Command` in the diff. |
| GO-V5 | Launch errors are typed | n/a | No new launch failure path. Icon errors are not launch errors and are correctly plain wrapped errors, `launcher/manager.go:577`. |
| GO-V6 | No orphaned processes | n/a | No process-tracking change. The new test shuts the manager down (`launcher/icon_test.go:20,56`). |
| GO-C9 | Index methods bounds-check | PASS | `launcher/manager.go:566-572` rejects an unknown region and an out-of-range index before touching the extractor; covered by table at `launcher/icon_test.go:22-46`, which also asserts the returned data URL is empty on error (`:42-44`). |
| GO-G1 | Errors wrapped with `%w` | PASS | `launcher/manager.go:577` wraps with `%w` and names the installation; asserted at `launcher/icon_test.go:62-64`. |
| GO-G4 | Table-driven tests added | PASS | `launcher/icon_test.go:22-46` |
| GO-G5 | Filesystem tests use `t.TempDir()` | PASS | `launcher/icon_test.go` writes nothing: both cases fail before the extractor stats a file (unknown region/index) or on a nonexistent path (`:52`), so the shared `os.TempDir()/atlas-tray/icon-cache` from `launcher/manager.go:162` is never created. |

### app.go (binding surface)

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-B1 | Bound methods nil-check their manager | PASS | `app.go:366-368` returns `"installation manager not initialized"` before any dereference |
| GO-B2 | Getters return usable zero values | n/a | `GetInstallationIconDataURL` returns `(string, error)`; no map or slice return was added or changed. |
| GO-B3 | No business logic in `app.go` | PASS | `app.go:365-371` is nil-check + single delegation to `a.installationManager.GetInstallationIconDataURL`. All extraction, scaling, and caching live in `icons`. |
| GO-B4 | Signatures are marshallable | PASS | `app.go:365`: `(region string, installationIndex int) (string, error)` |
| GO-B5 | Bound signature changes are frontend-consistent | PASS | Renamed `GetInstallationIconPath` → `GetInstallationIconDataURL`; the only call site is `frontend/src/hooks/useInstallationIcon.ts:36` with `(region, index)`, imported at `:2`. Grep finds no remaining reference to `GetInstallationIconPath` or `GetInstallationIcon(` anywhere outside gitignored `frontend/bindings/`. |
| GO-B6 | Errors are user-readable | PASS | Outermost strings are prose that names the thing: `app.go:367` `"installation manager not initialized"`; `launcher/manager.go:577` `"failed to get icon for installation '%s'"`; `icons/extractor.go:312` `"cannot read executable %q"`; `icons/extractor.go:72` `"failed to load custom icon %q"`. No raw syscall number or Go internal is the outermost message. |
| GO-B7 | `OnStartup` degrades rather than aborts | PASS (unchanged) | `app.go:58-106` — every failure path logs and continues; `return nil` at `:105`. Compile-time registration assert at `app.go:34`. Not modified by this diff. |
| GO-B8 | `OnShutdown` is defensive | PASS (unchanged) | `app.go:116-140` nil-checks `settingsManager`, `configManager`, `trayManager`. Compile-time assert at `app.go:35`. Not modified by this diff. |

### Plan Global Constraints

| Constraint | Status | Evidence |
|-----------|--------|----------|
| No win32 identifier / `syscall` / `unsafe` in a Linux-compiled file | PASS | See GO-01 above |
| No swallowed errors | PASS with observations | Every error is either returned or logged. Two deliberate log-and-continue sites are documented in place: `icons/extractor.go:341-348` (unreadable cache entry) and `icons/extractor.go:362-363` (cache write failure), the latter covered by `icons/extractor_test.go:490-528`. See Additional Findings for the one un-inspected `Close` error. |
| No substitute images | PASS | `icons/extractor.go:354-356` refuses a degenerate extraction before scaling; `icons/extractor.go:74-76` does the same for a custom icon; `icons/extractor.go:69-73` refuses to fall back to the executable when a configured custom icon fails. Reachability test with a cache assertion at `icons/extractor_test.go:650-687`. |
| Icon size exactly 32x32 | PASS | `icons/extractor.go:78,358` scale to `IconSize32x32.Width`; cache hits are re-verified against 32x32 at `icons/extractor.go:330-340` and a wrong-sized entry is a miss (`icons/extractor_test.go:689-729`). |
| Config schema untouched | PASS | `git diff --stat afb6a61...HEAD -- config/` is empty |
| No new Go module dependencies | PASS | `git diff --stat afb6a61...HEAD -- go.mod go.sum` is empty |

## Additional Findings (outside the numbered checklist)

1. **Un-inspected `Close` error on the cache write path** — `icons/extractor.go:270`. `saveIconToCache` defers `file.Close()` and discards its error, so a write that fails only at close (ENOSPC/EIO flushed late) reports success; `icons/extractor.go:365` then calls `pruneStaleCacheEntries`, deleting a previously good entry in favour of a truncated one. Blast radius is bounded because a truncated PNG cannot decode, so the next call hits the log-and-re-extract branch at `icons/extractor.go:341-348` — the file self-heals and no wrong image is ever served. This is the closest thing in the diff to the codebase's characteristic defect, and it is defused by the read-side check rather than by the write.

2. **The sanctioned-exception branch is untested** — `icons/extractor.go:341-348` is the one place the code deliberately swallows an error, and its own comment says "do not delete the log without noticing that". No test writes a corrupt/undecodable file at the exact `cacheFileName` and asserts that extraction re-runs; grep for `corrupt`/`truncat`/`unreadable` across `icons/*_test.go` returns nothing. The neighbouring wrong-size branch *is* covered (`icons/extractor_test.go:689-729`), which makes the gap look like an oversight rather than a decision. The testing guide asks explicitly for recovery-path coverage.

3. **Pre-existing, out of scope:** `launcher/manager.go:374` calls `process.Cmd.Process.Signal(syscall.SIGTERM)` in an untagged file. It compiles under `GOOS=windows` but is a no-op-with-error on Windows. Not introduced by this branch; recorded so it is not mistaken for a new defect.

## Unverifiable on This Host

Nothing in `icons/extractor_windows.go` executed. The following are static-analysis-only conclusions:

- `ExtractIconExW` returning the primary icon, and the `largeIcon`/`smallIcon` preference at `icons/extractor_windows.go:96-103`.
- The `iconInfo` and `bitmapInfo` struct layouts against real win32 `ICONINFO`/`BITMAP` (`icons/extractor_windows.go:34-51`).
- Handle release on every path (`icons/extractor_windows.go:87,90,123,126`) — no leak measurement was possible.
- Bottom-up row ordering, `bmWidthBytes` stride handling, and BGRA→RGBA channel order (`icons/extractor_windows.go:171-211`).
- The straight-to-premultiplied conversion at `icons/extractor_windows.go:208-211` and `premultiply` (`:252-254`), which lives in a `//go:build windows` file and therefore has no Linux-executable test.
- The AND-mask fallback for sub-32-bpp icons (`icons/extractor_windows.go:149-161`, `:274-287`).
- Every test in `icons/extractor_windows_test.go` (compiles under `GOOS=windows`, did not run).
- That the resulting data URL actually renders in WebView2.

Verifying these requires a Windows run: `go test -tags=dev ./icons/ -count=1` on `windows-latest`, plus the manual checklist in `docs/tasks/task-001-exe-icon-extraction/windows-verification.md`.

## Summary

### Blocking (must fix)

None.

### Non-Blocking (should fix)

- GO-G2: `icons/extractor.go:307` panics on a nil platform seam, on a path reachable from the bound method `app.go:365`. Unreachable by construction today; a returned error would match the package's own "degrade, don't panic" rule.
- Additional Finding 1: `icons/extractor.go:270` discards the `Close` error on the cache write.
- Additional Finding 2: the deliberate error-swallowing branch at `icons/extractor.go:341-348` has no test.
