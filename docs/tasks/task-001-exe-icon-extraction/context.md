# task-001-exe-icon-extraction — Implementation Context

Companion to `plan.md`. Everything an implementer needs that the plan's task
bodies do not repeat.

## What is actually broken today

Two independent failures that are each unobservable without fixing the other:

1. **Extraction is not implemented.** `icons/extractor.go:199`
   (`extractFromExecutable`) returns `createPlaceholderIcon()` — a procedurally
   generated RGB gradient — for *every* input including nonexistent paths, and
   returns a `nil` error while doing it. `ExtractIconFromPE` (`:398`) is a
   hardcoded `fmt.Errorf(...)` called by nothing. There is no `_windows.go` file
   in the package at all.
2. **Rendering is broken.** `frontend/src/components/InstallationItem.tsx:101`
   sets `<img src={installation.icon}>` — a raw Windows filesystem path. A
   WebView2 document cannot load an absolute local path from an `app://` origin,
   so `onError` fires on every row and the "MS" text glyph shows. **Custom PNG
   icons, which upload and persist correctly today, have therefore never
   displayed either.** `GetInstallationIconPath` exists on `App` and
   `InstallationManager` but `grep -rn GetInstallationIconPath frontend/src`
   finds nothing — the Go side's icon plumbing is dead code from the UI's view.

## Key files, before the change

| Path | What matters |
|---|---|
| `icons/extractor.go` (415 lines) | `GetIcon:58` has the swallowed-error fallthrough. `GetIconPath:77` returns a useless path. `extractFromExecutable:199` is the lie. `createPlaceholderIcon:226`. `getCachedIconPath:249` builds `icon_%x.png` from the whole path. `:280-415` is dead PE/ICO code. |
| `icons/extractor_test.go` (307 lines) | Asserts the placeholder's success behaviour; three tests call `createPlaceholderIcon`; `TestAbsFunction`, `TestFindBestIcon`, `TestGetIconPath` cover deleted functions. Rewritten wholesale in Task 2. |
| `launcher/manager.go` | `NewInstallationManager(config config.Config)` at `:157`; cache dir is `os.TempDir()/atlas-tray/icon-cache` (`:162`). `GetInstallationIconPath:559` (deleted), `GetInstallationIcon:584` (kept), `RefreshInstallationIcons:685` (kept), `GetIconExtractor:691` (kept). `Shutdown()` at `:388`, no args, no return. |
| `app.go` | `GetInstallationIconPath:364` (deleted). `RefreshInstallationIcons:373`, `UploadCustomIcon:384`, `DeleteCustomIcon`, `ValidateCustomIcon`, `GetCustomIconsDirectory` all unchanged. |
| `frontend/src/App.tsx` | `loadConfig` at `:112` (runs on mount `:109` and after every add/edit/delete/reorder — `:209,227,238,255,266`). `<RegionSection>` at `:325`. |
| `frontend/src/components/RegionSection.tsx` | `RegionSectionProps` at `:21`; `<InstallationItem>` at `:134`. |
| `docs/tasks/task-001-exe-icon-extraction/reference-win32-extractor.md` | Verbatim win32 code from the abandoned `feature/initial-wails-setup` branch at `5e95959`. A sketch, not code to vendor — see "Reference defects" below. |

## Decisions already made (do not relitigate)

- **`ExtractIconExW`, not `SHGetFileInfoW`.** Reads the PE resource directly.
  `SHGetFileInfoW` returns what *Explorer* shows, which differs for some
  launchers (overlays, shortcut targets). If a real client turns out to differ,
  `SHGetFileInfoW` is a drop-in replacement *behind the same seam* — that is the
  payoff for the seam's shape. (PRD §9.1, design §9.)
- **Data URL, not an asset-server handler.** A 32x32 PNG is 1–3 KB; tens of
  entries is under 100 KB. The asset-server wiring is where this repo's
  historical breakage lives. (PRD §5.)
- **Hand-rolled bilinear scaling, no `golang.org/x/image/draw`.** One call on a
  48→32 downscale where the quality difference is invisible at 32 pixels, and
  Renovate (task-002) makes every direct dependency ongoing maintenance.
  `image/draw` in the stdlib has no resampler, so it is not an option. (Design §3.)
- **The seam is one free function returning `image.Image`**, not an interface and
  not a whole-pipeline platform split. An interface is ceremony for a
  compile-time, one-per-platform choice. A whole-pipeline split duplicates cache
  and scaling logic, and the non-Windows copy — the only one WSL and the lint job
  compile — would be the one that never runs in production. That asymmetry is
  exactly how the current placeholder came to report success. (Design §1.)
- **A pure-Go PE resource parser is rejected for v1.** Testable on WSL with a
  fixture, but several hundred lines of format code that must reimplement the ICO
  BMP-with-AND-mask decode win32 already does correctly. (Design §1, alternative C.)
- **`parseICO` and `FindBestIcon` are deleted.** PRD §9.2 left this open; the
  design resolved it: `ExtractIconExW` returns an `HICON` that goes through GDI,
  never through ICO bytes, so nothing calls them.
- **Custom icons are not cached.** Already a decoded-on-demand file read; a
  second cache layer would only add a staleness bug. (Design §5.)
- **Cache eviction on installation delete stays deferred.** Entries are ~2 KB and
  `RefreshInstallationIcons` clears everything. (PRD §9.4.)
- **Custom icon formats stay PNG-only.** `ValidateCustomIcon` is unchanged; the
  whole upload/validation/storage path is out of scope except for rendering.
  (PRD §2, §9.3.)

## Reference defects — the win32 code needs four corrections

The reference at `reference-win32-extractor.md` was never build-verified on
Windows CI. Task 5 corrects:

1. **Missing `SelectObject` restore.** The reference selects the icon's bitmap
   into the memory DC and never restores the previous object, so `DeleteDC` runs
   with the bitmap still selected and the subsequent `DeleteObject` silently
   fails. This is the leak that accumulates over a tray app's process lifetime.
2. **`fIcon` declared `bool`.** win32 `BOOL` is a 4-byte `int32`; Go's `bool` is
   1 byte, and the struct is filled by the kernel through a pointer. On amd64 the
   following `uint32` lands at offset 4 after padding, so it works by accident.
   Same class of bug as the historical tray churn: an API shape that compiles and
   mostly works.
3. **`defer deleteObject.Call(iconInfo.hbmColor)` without a non-zero guard.**
   `hbmColor` is 0 for monochrome icons.
4. **No AND-mask path at all.** See below.

## The highest-risk defect: alpha (FR-4)

`GetIconInfo` returns `hbmColor` (pixels) and `hbmMask` (1-bpp AND mask).

- **32-bpp icons** (everything modern): `hbmColor`'s high byte is real alpha.
  Copy BGRA → RGBA. The reference handles this case.
- **24-bpp / palettised icons** (plausible for a v83 MapleStory build):
  `hbmColor`'s fourth byte is **zero for every pixel**. Taking it as alpha yields
  a fully transparent icon; forcing it to 255 yields **the black box the PRD
  warns about**, because the masked-out region is typically black in the colour
  bitmap.

The rule: read `bmBitsPixel` from `GetObjectW`. If it is 32 *and* not every alpha
byte is zero, use the alpha channel. Otherwise use the mask. Mask rows are
bottom-up and padded — use `bmWidthBytes` as the stride rather than computing it
from the width. A set mask bit means **transparent** (AND semantics), so
`alpha = 0xFF - 0xFF*bit`. Both paths flip vertically.

**Nothing in this paragraph is exercised by any Linux test.** It is the primary
item on the manual Windows checklist, and the check must use a *real, older*
MapleStory client — **not `notepad.exe`**, which is 32-bpp and only exercises the
easy path.

## The non-obvious frontend trap: `refreshToken`

The natural effect key for the icon fetch is `[region, index, path, iconPath]`,
and it is wrong. `UploadCustomIcon` names the saved file `${formData.name}_icon.png`,
so re-uploading a *different* PNG for an entry whose name is unchanged writes a
different file **at the same path**. `iconPath` is byte-identical before and
after, the effect never refires, and the row keeps showing the old icon until
restart — exactly the FR-18 failure.

The fix is one number in one place: `App.tsx` increments `iconRefreshToken` in
`loadConfig()` (which already runs after every add/edit/delete) and threads it
through `RegionSection` to `InstallationItem`. It also fixes the extracted-icon
case, where an edit repoints an entry at a patched executable.

The rejected alternative — having `UploadCustomIcon` return a content-hashed
filename — is a better long-term shape but changes the upload path, which the PRD
puts out of scope.

## Testing strategy

The `extract` function field on `IconExtractor` exists solely so the
platform-neutral half is testable on WSL, where `extractIconImage` always errors.
Tests set it to a **counting** stub. This matters: asserting only "returns an
error" is not discriminating for the precedence rules, because the current
silent-fallthrough code *also* returns an error when extraction fails. Counting
calls is what distinguishes "did not fall through" from "fell through and failed
anyway".

- **WSL** (`go test -tags=dev -race ./icons/ ./launcher/ -count=1`): precedence,
  error honesty, cache hit/miss/prune, unwritable-cache tolerance, data-URL
  shape, scaling geometry and premultiply correctness.
- **Windows CI** (`//go:build windows`, `windows-latest`): deliberately weak —
  proves syscall marshalling and struct layouts, not that the icon is correct.
- **Manual Windows check**: the actual acceptance gate. Seven items in Task 7
  step 3, recorded in `windows-verification.md`.
- **Frontend**: `npm run build` (runs `tsc` first) is the only verification that
  exists. A type error is a test failure.

`t.TempDir()` everywhere — the existing test file used shared paths under
`os.TempDir()`, which makes cache-count assertions order-dependent.

## Environment traps

- **`-tags=dev` is mandatory.** `assets.go`/`assets_dev.go` and
  `build_dev.go`/`build_production.go` are build-tag pairs; the default
  (production) tags expect embedded frontend assets that only exist after a
  frontend build.
- **CI runs tests per-package, sequentially** (`.github/workflows/pr-build.yml:69-74`),
  and runs `go vet` for `linux`, `windows`, and `darwin` tags (`:154-158`). A
  `syscall`/`unsafe` leak into a Linux-compiled file fails the lint job, not the
  build job.
- **`frontend/bindings/` is gitignored** and regenerated in CI. `wails3 generate
  bindings` must be run after Task 4, but nothing about it is committed — the
  verification is that `npm run build` type-checks against the regenerated
  output, not a diff. If `wails3` is not on PATH, that is a blocker to report,
  not something to work around by hand-editing generated files.
- **Wails v3 is pre-1.0.** Verify any API against the vendored module source
  rather than memory. This task adds no new Wails API surface — only a bound
  method with `(string, error)` returns, which the existing bound methods already
  demonstrate.

## Task dependency order

Strictly sequential: 1 → 2 → 3 → 4 → 5 → 6 → 7.

Task 5 (win32) is the only one that could in principle move — it depends on the
seam signature from Task 2 and the premultiplied-input contract from Task 1, and
nothing depends on it except the manual check. It is placed after Task 4 so that
`go vet -tags windows ./...` is clean again as early as possible; Task 2 step 8
explicitly expects that check to fail in the interim.

Task 2 deletes `GetIconPath` and both `GetInstallationIconPath` methods in one
commit precisely so the tree keeps compiling; splitting them would leave a broken
build between commits.
