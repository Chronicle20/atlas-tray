# Backend Audit — fix/ui-and-icon-polish (icons/extractor_windows.go)

- **Scope:** `icons` package — `icons/extractor_windows.go` only (single commit f4d0e9f, diff against `main`)
- **Guidelines Source:** backend-dev-guidelines skill
- **Date:** 2026-09-10
- **Host:** Linux/WSL (Windows-tagged code and win32 behavior NOT executed)
- **Build:** PASS (cross-compile check; native compile blocked by missing pkg-config, not attributable to this change)
- **Tests:** icons 100% pass (non-Windows-tagged only), config/validation unaffected and pass
- **Overall:** NEEDS-WORK

## Build & Test Results

```
$ GOOS=windows go build -tags=dev ./...
(no output — success)

$ GOOS=windows go vet -tags=dev ./icons
(no output — success)

$ go test -tags=dev ./icons/... -count=1
ok  	github.com/Chronicle20/atlas-tray/icons	0.027s

$ go test -tags=dev ./config/... -count=1
ok  	github.com/Chronicle20/atlas-tray/config	0.124s

$ go test -tags=dev ./validation/... -count=1
ok  	github.com/Chronicle20/atlas-tray/validation	0.005s

$ gofmt -l icons/extractor_windows.go
(no output — clean)
```

The root package (`app.go`) and `tray/` were not attempted natively (`pkg-config` missing on this WSL box, per the audited exception). `GOOS=windows go build -tags=dev ./...` was used instead and compiled the whole module, including `icons`, `tray`, and root — this is a stronger signal than the exception requires and is recorded as-is. No Windows-tagged tests were run; nothing that exercises real win32 calls executed on this host.

## Checklist Results

### icons

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| GO-01 | Windows-only code is build-tagged | PASS | `icons/extractor_windows.go:1` — `//go:build windows` |
| GO-02 | Non-Windows stub exists | PASS | `icons/extractor_other.go:1` — `//go:build !windows`, untouched by this diff |
| GO-03 | Stub signatures match | PASS | `extractIconImage(executablePath string) (image.Image, error)` identical at `icons/extractor_windows.go:62` and `icons/extractor_other.go:14` |
| GO-04 | Stubs return errors, not fake success | PASS | `icons/extractor_other.go:15-17` returns `fmt.Errorf(...)`, no synthetic image |
| GO-05 | No runtime OS check where a tag belongs | PASS | No `runtime.GOOS` in `icons/extractor_windows.go`. The only matches repo-wide are test-skip guards in `icons/extractor_test.go:203` and `:497`, which gate test execution, not platform API dispatch |
| GO-G1 | Errors wrapped with `%w` | N/A | The diff adds one new error (`icons/extractor_windows.go:286`, `mask row %d is outside...`) — it originates the error, there is nothing upstream to wrap |
| GO-G2 | No panic reachable from a callback | PASS | New explicit bounds guard `icons/extractor_windows.go:285-287` fails closed (returns an error) before any indexing; the color loop's existing bounds check at `icons/extractor_windows.go:182-184` is untouched and still guards `si`/`si+bytesPerPixel` |
| GO-G4 | Table-driven tests added | **FAIL** | Diff touches only `icons/extractor_windows.go` (`git diff main...fix/ui-and-icon-polish -- icons/extractor_windows_test.go` is empty). No test — table-driven or otherwise — pins the row-orientation fix. `icons/extractor_windows_test.go:16-47` (`TestExtractIconImage_RealExecutable`) is unchanged and only asserts `opaque > 0` (some pixel has alpha), which cannot detect a vertically-mirrored image; it would pass identically under either the old or new indexing |
| GO-G5 | Filesystem tests use `t.TempDir()` | N/A | No filesystem tests touched by this diff |
| GO-15 | No isolation-only tests | N/A | No test files changed; `./icons/...` passes standalone and this diff didn't touch shared-state tests |
| GO-G6 | `gofmt` clean | PASS | `gofmt -l icons/extractor_windows.go` — no output |

### Win32 premise — is `GetBitmapBits` top-down for a DDB from `GetIconInfo`?

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| — | Premise verified against vendored source or in-repo evidence | **FAIL (unverifiable)** | This file calls `GetBitmapBits` via raw `syscall.NewLazyDLL("gdi32.dll")` (`icons/extractor_windows.go:22`), not through `golang.org/x/sys/windows`, `go-ole`, or any wrapped/documented API surface in this module. Searched `$(go env GOPATH)/pkg/mod/golang.org/x/sys*/windows/*.go` for `GetBitmapBits` — zero matches (only unrelated `RT_BITMAP`/`DWMWA_HAS_ICONIC_BITMAP` constants). No vendored source in this repo documents `GetBitmapBits` scanline order for a DDB. The claim rests entirely on the code comment at `icons/extractor_windows.go:172-178`, which is prose asserted by the same commit, not evidence external to it |

This is the single most consequential change in the diff and it is exactly the class of change the guidelines flag as high-risk (`patterns-windows.md`, "Verify Wails APIs against the module source, not memory" — the same discipline applies to any win32 call taken from memory). The stated empirical basis ("user reported extracted installation icons rendering vertically mirrored") is real motivation for investigating, but it is not, by itself, proof that flipping the indexing is the complete or correct fix — it is proof the old code was wrong in the mirrored direction. Nothing in this diff or the existing test suite independently confirms the new direction is right rather than merely "less obviously wrong" (e.g., a non-square icon with an easily recognizable top/bottom would be needed to fully rule out a remaining transpose or stride bug; none was added as a fixture or manual-check artifact).

### Mask guard — can it reject a legitimate 2×height mask?

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| — | New guard doesn't reject icons that previously worked | PASS (conditioned) | `iconToImage` returns an error before `useMask` is ever evaluated if `info.hbmColor == 0` (`icons/extractor_windows.go:128-130`), so `maskAlphaAt` is only reached when a colour bitmap is present. Per the documented `GetIconInfo` contract restated in the comment at `icons/extractor_windows.go:281-284`, when a colour bitmap is present the mask is exactly `height` rows (not `2*height`) — the `2*height` case only applies to monochrome icons with no colour bitmap, which is already excluded by line 128-130. The caller only ever invokes `maskAlphaAt` with `y` in `[0, height)` (loop bound at `icons/extractor_windows.go:171`), matching the new guard at `icons/extractor_windows.go:285-287` exactly. No reachable legitimate call passes an out-of-range `y`. Caveat: this conclusion, like the orientation premise above, is not verified against a vendored source in this repo — it is a widely-documented `GetIconInfo` behavior but is being taken on the comment's word here, not on cited external documentation |

### Premultiplication path

| ID | Check | Status | Evidence |
|----|-------|--------|----------|
| — | Premultiplication unaffected by the row-index change | PASS | `premultiply()` (`icons/extractor_windows.go:256-258`) is untouched by the diff and is only called from the same loop body at `icons/extractor_windows.go:212-214`, whose `si`/`alpha` computation feeds it — the diff changes which row `si` points into, not the byte layout consumed once `si` is known, so straight-to-premultiplied conversion is unaffected. `allAlphaZero` (`icons/extractor_windows.go:262-274`) is untouched by this diff and was already `y*stride` on `main` (`git show main:icons/extractor_windows.go:255-268`) — irrelevant to orientation since it only tests whether any alpha byte anywhere is nonzero, not sensitive to row order |

## Unverifiable on This Host

- Whether extracted icons now render right-side-up on Windows — the actual visual defect this commit fixes. Requires running the built app on Windows against a real `.exe` and comparing to Explorer's rendering.
- The correctness of the `GetBitmapBits` top-down-for-DDB premise itself — no vendored source, no automated test (Windows-tagged or otherwise) pins scanline orientation. Would be verified by: (a) Microsoft's own GDI documentation for `GetBitmapBits`/`CreateDIBSection` behavior, cited explicitly, or (b) a Windows-tagged test that extracts an icon with a known asymmetric top/bottom (e.g., a synthetic .ico built for the test) and asserts pixel positions, or (c) the manual visual check the user already performed, repeated and documented.
- `TestExtractIconImage_RealExecutable` (`icons/extractor_windows_test.go:16-47`) runs only in CI on `windows-latest`; it was not modified by this commit and does not distinguish correct orientation from mirrored orientation.
- `icons/extractor_windows_test.go` and other Windows-tagged tests did not execute on this host.

## Summary

### Blocking (must fix)
- GO-G4: No test (table-driven or otherwise) was added to pin the row-orientation fix. The diff changes pixel-indexing math for the second time in this file's history (the comment it replaces was itself confidently wrong about direction), and the only existing coverage (`TestExtractIconImage_RealExecutable`) cannot detect a mirrored image, so a future regression back to bottom-up indexing would pass CI silently.
- Win32 premise unverifiable: the core claim that `GetBitmapBits` returns top-down scanlines for a DDB from `GetIconInfo` has no vendored-source or in-repo evidence backing it — only a comment written by the same commit and a user's report of the symptom the comment is explaining away. This should be either cited against actual Microsoft documentation in the commit/PR description, or backed by a test that can positively distinguish top-down from bottom-up (not just "some pixel is opaque").

### Non-Blocking (should fix)
- The mask-guard reasoning (no legitimate 2×height mask can reach `maskAlphaAt` given the `hbmColor != 0` precondition) is sound given the stated `GetIconInfo` contract, but that contract is likewise asserted only in a comment, not cited from documentation. Low risk since it's a long-standing, widely-known win32 behavior, but flagged for the same reason as the primary finding: this codebase's history is built on APIs called from memory turning out to have a different shape than assumed.
