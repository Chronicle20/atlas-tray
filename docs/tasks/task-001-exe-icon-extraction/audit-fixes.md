# task-001 — audit fix wave (pre-PR polish)

Closes three non-blocking findings from `audit-backend.md` and
`audit-plan-adherence.md`. No feature behaviour changed; the only behavioural
change is that a cache write which fails at `Close()` is now reported as a
failure instead of a success.

## Finding 1 — `icons/extractor.go`: `defer file.Close()` discarded its error

`saveIconToCache` deferred `Close` and returned `nil`, so a write that only
fails when the file is closed (full disk, quota, writeback error) was reported
as a complete write. `extractFromExecutable` then ran
`pruneStaleCacheEntries`, deleting the executable's other cache entries in
favour of the truncated file — this codebase's characteristic defect class
(a swallowed error surviving as a plausible value written to disk).

Fix:

- `saveIconToCache` now closes explicitly and returns
  `failed to close cache file: %w` on a close error. On an encode failure it
  still closes (logging a close error there, since the encode error is the
  diagnosis) and returns the encode error.
- The cache write stays best-effort: `extractFromExecutable` logs the failure
  and returns the icon it already has (FR-13). The only change on the caller
  side is that the failure is now *seen*, so the `else` branch — the prune —
  does not run. `pruneStaleCacheEntries`' doc comment now records that it is
  reached only after a complete write, so a failed write cannot discard a good
  entry.
- The truncated file is deliberately left in place: a PNG cut short of its
  IEND chunk cannot decode, so the read path treats it as a miss and
  re-extracts, and removing it would require a second write to the same
  failing directory. This is documented on the function.

Reaching that branch needs a `Close` that fails while `Write` succeeds, which
no portable temp-directory operation can provoke. A second seam was added,
mirroring the package's existing `extract` seam:

```go
createCacheFile func(string) (io.WriteCloser, error) // defaults to os.Create
```

`saveIconToCache` falls back to the production seam when the field is nil
rather than dereferencing nil, because this path runs under a tray callback
where a panic kills the process with no visible error.

## Finding 2 — the corrupt-cache-entry branch had no test

`icons/extractor.go`'s deliberately-swallowed-error branch
(`log.Printf("icons: ignoring unreadable cache entry ...")`) had no coverage;
only the neighbouring wrong-size branch did.

Added `TestExtractFromExecutable_CorruptCacheEntryIsAMiss`: plants a PNG
truncated to half its length at the exact cache path, asserts extraction really
runs (`extract` call count is 1), that a 32x32 icon comes back, and that the
corrupt entry was replaced by a decodable 32x32 PNG rather than left to force a
fresh extraction on every call.

## Finding 3 — `icons/scale.go` doc comment was inaccurate

The comment cited `GetDIBits`/`DrawIconEx`, neither of which this code path
uses, and told callers that win32 icon data can be fed through unconverted —
which contradicts the `premultiply()` step in `icons/extractor_windows.go`.

Rewritten against `icons/extractor_windows.go`. The premultiplied-alpha input
contract is kept as the leading statement; the win32 references now describe
what `extractIconImage` actually does (a 32-bpp colour bitmap carries *straight*
alpha and is premultiplied per component during conversion; the AND-mask path
yields only alpha 0 or 255, for which that conversion is zero or the identity).
No code changed in `scale.go`.

## Not fixed, by instruction

`icons/extractor.go`'s panic on a nil `extract` seam — unreachable by
construction, deliberately tested. Left as is.

## Mutation testing

Mutations were applied in a scratch copy of the package outside the worktree
(`/tmp/icons-mut`, stdlib-only so it builds as its own module), never in the
worktree. `git status` after the run shows only the three intended files
modified.

| # | Mutation | Grep proof it landed | Result | Ratio |
|---|----------|----------------------|--------|-------|
| 1 | Revert Finding 1: restore `defer file.Close()` and drop the explicit close check in `saveIconToCache` | `152: defer file.Close()` (inside `saveIconToCache`) | FAIL — `extractor_test.go:767: previous cache entry ".../cache/icon_5780d2062680a97c_1_1.png" was pruned after a failed write: ... no such file or directory` | 1/1 caught |
| 2 | `loadCachedIcon` returns a blank 32x32 RGBA instead of the decode error (the substitute-image defect) | `if derr != nil { return image.NewRGBA(image.Rect(0, 0, 32, 32)), nil }` inside `loadCachedIcon` | FAIL — `extractor_test.go:809: extract called 0 times, want 1 (a corrupt cache entry must be treated as a miss)` | 1/1 caught |
| 3 | Disable the nil-seam fallback in `saveIconToCache` (`if create == nil` → `if false`) | `287: if false {` | FAIL — `panic: runtime error: invalid memory address or nil pointer dereference` (a panic, **not** an assertion failure; reported honestly as a reachability test, not a behavioural one) | 1/1 reached |

Mutation 3's test (`TestSaveIconToCache_NilSeamFallsBackToDisk`) exists to
reach the defensive branch, and its mutant fails by panicking rather than by
assertion. It is listed for completeness, not as evidence of a discriminating
behavioural assertion.

## Verification (actual output)

```
$ go build -tags=dev ./icons/ ./launcher/ ./config/ ./validation/
OK

$ go test -tags=dev -race ./icons/ -count=1        (packages run separately)
ok  	github.com/Chronicle20/atlas-tray/icons	1.087s
ok  	github.com/Chronicle20/atlas-tray/launcher	15.784s
ok  	github.com/Chronicle20/atlas-tray/config	1.180s
ok  	github.com/Chronicle20/atlas-tray/validation	1.018s

$ GOOS=windows go vet ./icons/ ./launcher/ ./config/ ./validation/
VETOK

$ GOOS=windows go test -tags=dev -c -o /dev/null ./icons/
WINOK

$ gofmt -l .
(no output)
```

## Files changed

- `icons/extractor.go` — close-error handling, `createCacheFile` seam, doc comments
- `icons/extractor_test.go` — three new tests plus `cachePathFor` and `closeFailingFile` helpers
- `icons/scale.go` — doc comment only
- `docs/tasks/task-001-exe-icon-extraction/audit-fixes.md` — this report

## Not verifiable on this host

- Anything win32: `extractIconImage`, `iconToImage`, `premultiply` and the
  AND-mask path are Windows-only. They compile for `GOOS=windows` and vet
  clean; no win32 behaviour is claimed to work.
- The repo root and `tray` packages do not build here (pre-existing
  `pkg-config`/GTK gap). Untouched by this change.
- `npm run build` cannot complete without `wails3` (no `frontend/bindings/`).
  No frontend file was touched.
- The real-world trigger for Finding 1 (a close-time write failure from a full
  disk or quota) is simulated through the new seam, not reproduced on a real
  filesystem.

## Concerns

- Finding 1's fix adds a second seam field to `IconExtractor`. It is the only
  way to reach the close-failure branch, and it follows the package's existing
  `extract`-seam precedent, but it is production surface added for testability
  and worth a reviewer's eye.
- No new module dependencies; `io` is stdlib. Config schema untouched; icon
  size remains exactly 32x32; no win32 identifier, `syscall`, or `unsafe`
  appears in a Linux-compiled file.
