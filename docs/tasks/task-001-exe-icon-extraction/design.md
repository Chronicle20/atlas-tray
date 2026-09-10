# Executable Icon Extraction and Icon Rendering — Design

Task: `task-001-exe-icon-extraction`
Status: Draft
Created: 2026-09-10
Input: `docs/tasks/task-001-exe-icon-extraction/prd.md` (approved),
`docs/tasks/task-001-exe-icon-extraction/reference-win32-extractor.md`

---

## 1. Shape of the change

Four layers, one direction of dependency:

```
InstallationItem.tsx  ── GetInstallationIconDataURL(region, index) ──▶ app.go
                                                                        │
                                              launcher.InstallationManager
                                                (region/index validation)
                                                                        │
                                          icons.IconExtractor.GetIconDataURL
                                          ┌─────────────┴─────────────┐
                                   custom PNG on disk        cached / extracted
                                                                      │
                                              extractIconImage(path) (platform)
                                       ┌──────────────┴──────────────┐
                          extractor_windows.go              extractor_other.go
                            (win32, real)                    (error, no image)
```

The important structural decision is that **the platform seam is one
function returning `image.Image`**, not a whole platform-specific extraction
pipeline. Everything above the seam — precedence between custom and extracted,
scaling to 32x32, cache keying, PNG encoding, data-URL framing — is
platform-neutral Go that Linux compiles and tests. The `_windows.go` file owns
exactly one job: turn a path into an `image.Image` using win32, releasing every
handle it opens.

```go
// icons/extractor_windows.go  //go:build windows
func extractIconImage(executablePath string) (image.Image, error)

// icons/extractor_other.go    //go:build !windows
func extractIconImage(executablePath string) (image.Image, error) {
    return nil, fmt.Errorf("icon extraction from executables is only supported on Windows: %s", executablePath)
}
```

This is deliberately a package-level function, not a method on `IconExtractor`.
The reference implementation on `feature/initial-wails-setup` hung its win32
helpers off `*Extractor`, which forced the receiver type into the platform file
and made the non-Windows stub carry state it never uses. A free function keeps
the Windows file dependency-free apart from `syscall`/`unsafe`/`image`.

### Rejected alternatives for the seam

**A. Interface + injected implementation.** Define `iconSource interface {
Extract(string) (image.Image, error) }` and pick the implementation at
construction. More ceremony than the problem needs — there is exactly one
implementation per platform and the choice is compile-time, which is precisely
what build tags express. Rejected.

**B. Whole-pipeline platform split** (`extractFromExecutable` itself lives in
each `_windows.go`/`_other.go`). This is what the reference code did
(`extractFromExecutableWindows` owned stat, cache dir, extraction, and PNG
encoding). It duplicates the cache and scaling logic across two files, and the
non-Windows copy — the only copy CI's lint job and the WSL dev loop compile — is
the one that never runs in production. That asymmetry is exactly how this repo
got a placeholder that reported success. Rejected.

**C. A pure-Go PE resource parser** (no win32 at all; parse `.rsrc`, find
`RT_GROUP_ICON`/`RT_ICON`, decode ICO). Genuinely appealing because it is
testable on WSL with a checked-in fixture executable. Rejected for v1: it is
several hundred lines of format code, it must reimplement the ICO
BMP-with-AND-mask decode that win32 already does correctly, and it would not
match what Windows itself would show for edge cases. PRD §9.1 already fixed
`ExtractIconExW` as the v1 decision. Worth revisiting only if `ExtractIconExW`
proves wrong for real MapleStory clients.

### Test seam

Above the platform seam, the cache, precedence, and data-URL logic need to be
testable on WSL, where `extractIconImage` always errors. Rather than tagging
those tests `windows`, the extractor holds an overridable function value:

```go
type IconExtractor struct {
    cacheDir       string
    customIconsDir string
    extract        func(string) (image.Image, error) // defaults to extractIconImage
}
```

`NewIconExtractor` sets `extract: extractIconImage`. Tests set it to a stub
returning a known image, or a counter-wrapped stub to assert "a cache hit
performed zero extractions" (PRD §7). This is one field, set in one place, and
it is the only way FR-10/FR-11/FR-13 get discriminating tests off Windows.

An `extract` field that is nil must be treated as a programming error, not
silently defaulted at call time — a zero-value `IconExtractor{}` constructed by
a future caller bypassing `NewIconExtractor` should panic loudly in tests rather
than fall back. Callers construct via `NewIconExtractor`; there is exactly one
call site (`launcher/manager.go`).

## 2. The win32 path

Ported from the reference, with four corrections. The reference is 209 lines
that were never build-verified on Windows CI; treat it as a sketch, not as code
to vendor.

### 2.1 Handle discipline (FR-2)

Every acquisition gets a paired release on all paths, including the error paths
the reference omits:

| Acquired by | Released by | Reference bug |
|---|---|---|
| `ExtractIconExW` → `HICON` | `DestroyIcon` | released only via caller `defer`; if `iconToImage` panics on a partial `ICONINFO` it still runs, so this one is fine |
| `GetIconInfo` → `hbmColor`, `hbmMask` | `DeleteObject` ×2 | `defer deleteObject.Call(iconInfo.hbmColor)` runs even when `hbmColor` is 0 (monochrome icons); must guard non-zero |
| `GetDC(0)` | `ReleaseDC(0, hdc)` | present |
| `CreateCompatibleDC` | `DeleteDC` | present |
| `SelectObject(memDC, hbm)` | `SelectObject(memDC, prevObj)` | **missing** — the reference never restores the DC's previous bitmap, so `DeleteDC` runs with the icon's bitmap still selected and the `DeleteObject` on it silently fails. This is the leak that accumulates over a tray app's lifetime. |

The `HICON` is destroyed by the function that extracted it, in the same
function, via `defer` — it is never returned across a function boundary as a
raw `uintptr`. `extractIconImage` is the only exported-to-package entry point
and it returns an `image.Image` that owns no OS resources.

### 2.2 ICONINFO layout

The reference declares `fIcon bool`. `BOOL` is a 4-byte `int32`; Go's `bool` is
1 byte, and the struct is passed to `GetIconInfo` by pointer for the kernel to
fill. On amd64 the following `uint32 xHotspot` happens to land at offset 4 after
padding, so this works by accident today. It is still wrong and must be
`fIcon int32`. Same class of bug as the historical tray churn: an API shape that
compiles and mostly works.

### 2.3 Alpha (FR-4) — the real risk

This is the single most likely defect, and the reference does not handle it.

`GetIconInfo` returns two bitmaps: `hbmColor` (the pixels) and `hbmMask` (the
1-bpp AND mask). Two cases:

- **32-bpp icons** (everything modern): `hbmColor` carries a real alpha channel
  in the high byte. Copy BGRA → RGBA directly. The reference handles this.
- **24-bpp / palettized icons** (older clients — plausible for a v83
  MapleStory build): `hbmColor`'s fourth byte is **zero for every pixel**.
  Taking it as alpha yields a fully transparent icon; taking it as 255
  unconditionally yields the black box the PRD warns about, because the masked-
  out region is typically black in the color bitmap.

The design: read `bitmap.bmBitsPixel` from `GetObjectW`. If it is 32, scan the
alpha bytes; if **all** are zero, fall back to the mask path. If it is not 32,
use the mask path unconditionally.

Mask path: `GetObjectW` the `hbmMask` too, `GetBitmapBits` it, and treat it as a
1-bpp bottom-up bitmap with rows padded to a 2-byte boundary (GDI's
`bmWidthBytes` gives the stride directly — use it rather than computing it).
A set mask bit means transparent (AND mask semantics), so
`alpha = 0xFF - 0xFF*bit`.

Both paths flip vertically: GDI bitmaps from `GetBitmapBits` are bottom-up.
The reference does this for the color bitmap; the mask needs the identical flip
and the same `bmWidthBytes` stride handling.

A note on why this can't be verified on WSL: nothing in this subsection is
exercised by any Linux test. It is the primary item on the manual Windows
checklist (PRD §8), and the check must use a real MapleStory client, not
`notepad.exe` — the whole point is the older-format case.

### 2.4 Which icon (FR-3)

`ExtractIconExW(path, 0, &large, &small, 1)` — request both in one call rather
than the reference's large-only call, so the small icon is available without a
second call if the executable has no large icon. Prefer `large`; if it is 0 use
`small`; if both are 0, return an error naming the path (never a substitute
image). Destroy whichever handles came back non-zero, including the one not
used.

Icon index 0 is the "primary" icon, which is what Explorer shows for the
default association — correct for our purpose.

## 3. Scaling to 32x32 (FR-4)

`ExtractIconExW`'s large icon is `SM_CXICON`, which is 32x32 at 100% DPI but
48x48 or larger under scaling, so scaling is not a rare path.

**Decision: hand-rolled bilinear scaling on premultiplied alpha, in
`icons/scale.go` (no build tag), roughly 50 lines. No new dependency.**

The obvious alternative is `golang.org/x/image/draw` with `CatmullRom`, which
is better code than anything written here. Rejected because it adds a direct
dependency for one call on a 48→32 downscale where the quality difference is
invisible at 32 pixels, and because this repo now has Renovate wired up
(task-002) — every direct dependency is ongoing maintenance. `image/draw` in
the stdlib offers only `draw.Draw` (no resampling) so it is not an option.

Two details that are easy to get wrong and must be explicit:

- **Premultiply before interpolating.** Interpolating straight (non-premultiplied)
  RGBA blends the color of fully transparent pixels into their neighbors, which
  produces a dark halo around icons whose transparent pixels are black — the
  same visual symptom as the mask bug, from a different cause. Convert to
  premultiplied, interpolate, un-premultiply. `image.RGBA` in Go is already
  premultiplied by convention, so if `extractIconImage` returns correctly
  premultiplied pixels this is a no-op — which makes it a documented contract on
  `extractIconImage`, not an assumption.
- **Aspect ratio and padding.** Icons are square in practice, but FR-4 requires
  non-square sources be letterboxed with transparent padding into a 32x32 RGBA
  rather than stretched. Scale by `min(32/w, 32/h)`, center the result.

Same function handles the custom-PNG path: a user's 512x512 PNG is scaled by the
identical code, which is also why this lives above the platform seam.

## 4. Precedence and error propagation (FR-9)

`GetIcon`'s current shape is the repo's characteristic defect verbatim:

```go
if icon, err := e.loadCustomIcon(customIconPath); err == nil {
    return ...  // success
}
// err discarded; silently falls through to extraction
```

New shape — no `if err == nil` fallthrough anywhere in the package:

```go
if customIconPath != "" {
    icon, err := e.loadCustomIcon(customIconPath)
    if err != nil {
        return nil, fmt.Errorf("failed to load custom icon %q: %w", customIconPath, err)
    }
    return &ExtractorResult{...}, nil
}
return e.extractFromExecutable(executablePath)
```

A configured custom icon is a user decision. If it cannot be loaded, that is the
error the user needs, and it names the path. Falling back to the executable's
icon would make a broken custom-icon config indistinguishable from a working
one — which is the state the app is in today.

`extractFromExecutable` becomes:

1. `os.Stat` the executable; missing/unreadable → error naming the path.
2. Cache lookup (§5); hit → decode and return.
3. `e.extract(path)` → platform seam. Error → wrap with `%w` and return.
   No image is substituted. `createPlaceholderIcon` is deleted (FR-7).
4. Scale to 32x32.
5. Write to cache; **failure is logged, not returned** (FR-13) — the icon is
   already in hand and rendering must not depend on a writable cache dir.
6. Return.

Deletions (FR-7, FR-8): `createPlaceholderIcon`, `ExtractIconFromPE`,
`readPEResources`, `PE_SIGNATURE`, `ICONDIR`, `ICONDIRENTRY`, `parseICO`,
`FindBestIcon`, `abs`, and the now-unused `encoding/binary`, `unsafe`, and
`image/color` imports from `extractor.go`. PRD §9.2's open question resolves to
**delete**: the `ExtractIconExW` path returns an `HICON`, which goes through GDI,
never through ICO bytes, so nothing calls `parseICO` or `FindBestIcon`. `bytes`
is still needed (`ValidateCustomIcon`, and the data-URL buffer).

`GetIconPath` is deleted along with `launcher.GetInstallationIconPath` and
`app.GetInstallationIconPath` — a filesystem path is useless to the webview and
leaving it bound invites a future caller to pick the broken one. `launcher.
GetInstallationIcon` (returns `*ExtractorResult`, not bound to the frontend) is
retained; it is the in-process path the tray would use.

## 5. Cache (FR-10, FR-11)

**Key:** `sha256(absolute executable path)`, hex, **truncated to 16 characters**.
The full 64-char digest is fine but pointlessly long; 64 bits of digest over a
key space of tens of local paths has no realistic collision, and the PRD's stated
motivation for the change was filename length. `filepath.Abs` + `filepath.Clean`
first, so `C:\Games\ms.exe` and `C:\Games\..\Games\ms.exe` share an entry;
case-fold on Windows only would be an extra wrinkle for no benefit — skip it, a
duplicate cache entry costs 2 KB.

**Invalidation:** encode `mtime` and `size` into the filename rather than a
sidecar JSON:

```
icon_<digest16>_<mtimeUnixNano>_<size>.png
```

Chosen over a sidecar because it is a single atomic artifact — there is no window
where the PNG and its metadata disagree, and no second file to leave orphaned.
Lookup is `os.Stat` the executable, build the expected filename, `os.Stat` it: a
mismatch in either field yields a different filename, i.e. a miss, with no
comparison logic to get wrong.

The cost is stale files: a patched client leaves the old entry behind. Handled
on write — after a successful cache write, glob `icon_<digest16>_*.png` and
remove any entry that is not the one just written. That bounds a given
executable to one cache file. PRD §9.4 (nothing prunes on installation delete)
stays deferred; entries are ~2 KB and `RefreshInstallationIcons` (unchanged,
FR-12) clears everything.

**Filesystem safety:** the filename is entirely digest + two integers, so no
component of a config-supplied path reaches the filesystem. `..`, reserved
device names, and colons are all structurally impossible in the cache filename.

**Custom icons are not cached.** They are already a decoded-on-demand PNG read
from disk; adding a second cache layer for a file read would only create a
staleness bug (see §7).

## 6. Binding surface

```go
// icons
func (e *IconExtractor) GetIconDataURL(executablePath, customIconPath string) (string, error)

// launcher
func (im *InstallationManager) GetInstallationIconDataURL(region string, installationIndex int) (string, error)

// app.go (bound)
func (a *App) GetInstallationIconDataURL(region string, installationIndex int) (string, error)
```

`GetIconDataURL` calls `GetIcon`, PNG-encodes to a `bytes.Buffer`, and returns
`"data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())`.
The `launcher` method reuses `GetInstallationIconPath`'s existing region/index
validation verbatim (it is correct; only the tail changes) under the same
`configLock.RLock()`. `app.go` adds only the nil-manager guard.

Data URL over an asset-server handler: a 32x32 PNG is 1–3 KB, so ~100 KB total
at the expected scale, and the asset-server wiring is where this repo's
historical breakage lives (PRD §5). Not revisiting.

Bindings are regenerated (`wails3 generate bindings`) in the same change.
`frontend/bindings/` is gitignored, so the verification is that `npm run build`
type-checks against the regenerated output — not a diff.

Config schema is untouched: `config.Installation` keeps its four fields, no
version bump, no migration.

## 7. Frontend

A small hook, `frontend/src/hooks/useInstallationIcon.ts`, keeps the fetch
lifecycle out of `InstallationItem`:

```ts
function useInstallationIcon(
  region: string,
  index: number,
  path: string,
  iconPath: string,
  refreshToken: number,
): string | null
```

Returns the data URL, or `null` while loading or on any error. It swallows the
error deliberately (FR-16) — one toast per row on a fresh profile is unusable,
and a missing icon is not user-actionable. The error is `console.warn`'d so it
is visible in devtools. Each row owns its own effect, so one failing entry
cannot block another (FR-17). A cancellation flag in the effect cleanup prevents
a late response from a previous key writing over a newer one.

`InstallationItem` renders `dataURL ? <img src={dataURL}> : <ImageOff/>` — a
Lucide glyph replaces the "MS" text (FR-16). The existing `onError` state stays
as a second line of defence. The 32x32 container is unchanged, so the null state
occupies the same box and there is no layout shift and no spinner (FR-15).

**`refreshToken` is load-bearing (FR-18), and this is the non-obvious part.**
The natural effect key is `[region, index, path, iconPath]`, and that is wrong:
`UploadCustomIcon` names the file `${formData.name}_icon.png`, so re-uploading a
new PNG for an entry whose name is unchanged writes a *different file at the
same path*. `iconPath` is byte-identical before and after, the effect does not
refire, and the row keeps showing the old icon until restart — precisely the
FR-18 failure. `App.tsx` therefore increments an `iconRefreshToken` in
`loadConfig()` (which already runs after every add/edit/delete) and threads it
through `RegionSection` to `InstallationItem`. It is one number in one place, and
it fixes the extracted-icon case too: an edit that repoints an entry at a patched
executable refetches without waiting on cache invalidation.

The alternative — having `UploadCustomIcon` return a content-hashed filename — is
a better long-term shape but changes the upload path, which the PRD puts out of
scope (§2).

## 8. Testing

**Runs on WSL** (`go test -tags=dev -race ./icons/ ./launcher/ -count=1`):

- `extractFromExecutable` errors on a nonexistent path, and the error names the
  path.
- On `!windows`, `extractIconImage` returns an error and a nil image. Guard with
  `runtime.GOOS`, not a build tag, so the assertion is visible in the
  Linux-compiled file.
- A configured-but-unreadable custom icon returns an error naming the custom
  path and **does not** call `extract` — asserted with a counting stub, which is
  the discriminating form. Asserting only "returns an error" would pass against
  the current silent-fallthrough code if extraction also failed.
- Cache hit performs zero `extract` calls; a changed mtime or size performs
  exactly one and leaves exactly one file matching `icon_<digest>_*.png`.
- A cache directory made read-only still returns an icon (FR-13).
- `GetIconDataURL` output starts with `data:image/png;base64,` and the decoded
  payload is a PNG that `image.Decode`s to exactly 32x32.
- Scaling: a 48x48 stub input yields 32x32; a 64x32 input yields 32x32 with the
  padding rows fully transparent.

Every one of these uses the injected `extract` stub, which is the entire reason
§1 has that field.

**Windows-tagged** (`//go:build windows`, runs in CI on `windows-latest`):
extraction from a real executable on the runner returns a non-nil image and no
error. Deliberately weak — it proves the syscall marshalling and struct layouts
are right, which is what CI can prove. It does not prove the icon is correct.

**Manual Windows check, mandatory before done** (PRD §8) — the real client icon
renders; transparency has no black box (§2.3, using an older client, not
notepad); a deleted executable shows the glyph with no toast storm; a custom PNG
overrides; icons survive restart from cache. This is the acceptance gate, not
the CI job.

**Frontend:** `npm run build` (i.e. `tsc`) is the only verification available;
a type error is a test failure.

## 9. Risks

| Risk | Mitigation |
|---|---|
| Black-box transparency on 24-bpp icons | §2.3 mask path; on the manual checklist with an explicit "not notepad.exe" instruction |
| Struct layout wrong for `ICONINFO`/`BITMAP` under `GetObjectW` | `fIcon` corrected to `int32`; the Windows-tagged CI test catches a wholesale layout error, though not a subtle one |
| `ExtractIconExW` returns a different icon than Explorer for a real client | PRD §9.1 accepted this for v1; if it materialises, `SHGetFileInfoW` is a drop-in replacement *behind the same seam* — which is the payoff for §1's shape |
| GDI handle leak survives review | `SelectObject` restore is called out in §2.1 as the specific reference bug; a leak is invisible in tests and needs review attention |
| Frontend refetch misses the same-name re-upload | §7's `refreshToken`; the manual check "upload a custom icon from Edit and see the row change without restart" exercises exactly this |

## 10. Out of scope

Per PRD §2, unchanged here: icon sizes other than 32x32; `.dll`/`.lnk`/non-PE
targets; packed executables; multi-frame icons; the custom-icon upload,
validation, and storage path (except the rendering fix); a
prefer-extracted-over-custom setting; cache eviction on installation delete.

`README.md`'s icon-extraction claims — corrected to "not implemented" in
`bee1b87` — are reinstated as part of this task.
