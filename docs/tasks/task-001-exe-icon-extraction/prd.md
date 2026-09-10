# Executable Icon Extraction and Icon Rendering — Product Requirements Document

Version: v1
Status: Draft
Created: 2026-09-10
---

## 1. Overview

Issue #1 §2.2 requires each installation row to show "the executable's **icon** on the
left (custom icon if configured, otherwise extracted from executable)" at 32x32.
Neither half of that works today.

Extraction is not implemented. `icons/extractor.go:199` (`extractFromExecutable`)
returns `createPlaceholderIcon()` — a procedurally generated RGB gradient — for
every input, including paths that do not exist, and it returns `nil` error while
doing so. `ExtractIconFromPE` (`icons/extractor.go:398`) is a hardcoded
`fmt.Errorf("PE icon extraction requires Windows-specific implementation")` and is
called by nothing. There is no `_windows.go` file in the package at all, so the
one piece of Windows-specific behaviour the spec explicitly names has no Windows
implementation.

Rendering is also broken, independently. `InstallationItem.tsx:101` sets
`<img src={installation.icon}>` — the raw Windows filesystem path out of
`config.json`. A WebView2 document cannot load an absolute local path from an
`app://` origin, so the `onError` handler fires and every row falls back to the
"MS" text glyph. The consequence worth noting: **custom PNG icons, which users can
already upload and which are already persisted correctly, have never displayed
either.** The frontend never calls `GetInstallationIconPath` (grep across
`frontend/src` finds no reference), so the Go side's icon path plumbing is dead
code from the UI's point of view.

This task delivers both halves, because either one alone is unobservable: real
win32 extraction, and a delivery mechanism that gets bytes into the webview.

## 2. Goals

Primary goals:

- Extract the real icon from a target `.exe` on Windows and render it at 32x32.
- Make already-working custom PNG icons actually appear in the UI.
- Remove the placeholder-that-reports-success, so a missing icon is visibly and
  honestly a missing icon rather than a gradient square.
- Keep all win32 calls behind `//go:build windows` with a non-Windows stub that
  fails rather than fakes.

Non-goals:

- Icon sizes other than 32x32. The spec fixes the display size; the extractor may
  read a larger source icon and downscale, but no UI affordance selects a size.
- Extracting icons from `.dll`, `.lnk`, or non-PE targets.
- Extracting from packed/obfuscated executables where the icon is not in the PE
  resource directory. Best-effort; falls back to the no-icon path.
- Animated or multi-frame icons; the first/best matching frame is used.
- Any change to how custom icons are uploaded, validated, or stored. That path
  works and is out of scope except for the rendering fix.
- A settings toggle for "prefer extracted over custom". Custom always wins, per
  spec §2.2.

## 3. User Stories

- As a user with several MapleStory installs, I want each row to show that
  client's own icon so I can tell versions apart at a glance without reading text.
- As a user who uploaded a custom PNG for an entry, I want to see that PNG on the
  row, because right now uploading appears to do nothing.
- As a user whose executable was moved or deleted, I want a neutral placeholder
  glyph and no crash, and I want the row's error state to be consistent with the
  launch-failure handling that already exists.
- As a developer on WSL, I want `go build`/`go test` to work without win32, and I
  want the non-Windows path to fail loudly rather than hand me a fake icon that
  masks a broken Windows build.

## 4. Functional Requirements

### 4.1 Extraction (Windows)

- FR-1. A new `icons/extractor_windows.go` (`//go:build windows`) implements
  extraction via `shell32!ExtractIconExW` → `user32!GetIconInfo` →
  `gdi32!GetObjectW`/`GetBitmapBits` → `image.RGBA`, ported from
  `internal/icon/extractor_windows.go` on the abandoned `feature/initial-wails-setup`
  branch (209 lines; retrieve before that branch is deleted).
- FR-2. Every `HICON` obtained is released with `DestroyIcon`, and every
  `HBITMAP`/`HDC` with `DeleteObject`/`ReleaseDC`/`DeleteDC`, on all return paths
  including error paths. Extraction is called once per entry per cache miss, but a
  leak here accumulates for the process lifetime of a long-running tray app.
- FR-3. The large icon is preferred; if only a small icon is present it is used
  and scaled. If `ExtractIconExW` reports zero icons, extraction returns an error
  (see FR-6), not a substitute image.
- FR-4. The result is scaled to exactly 32x32 preserving aspect ratio, with
  transparent padding if the source is non-square. The icon's alpha channel must
  survive: the AND-mask path must not produce a black box where the icon is
  transparent. This is the single most likely visual defect and needs a real
  Windows eyeball check.
- FR-5. A new `icons/extractor_other.go` (`//go:build !windows`) provides the
  identical unexported signature and returns
  `fmt.Errorf("icon extraction from executables is only supported on Windows")`.
  It must not return an image.

### 4.2 Failure behaviour

- FR-6. `extractFromExecutable` returns an error, and no image, when: the path does
  not exist; the path is not a readable PE file; the executable contains no icon
  resource; or the platform is not Windows. The current unconditional-success
  behaviour is deleted.
- FR-7. `createPlaceholderIcon` (`icons/extractor.go:226`) is deleted along with its
  only call site. No Go code substitutes a synthetic image for a real icon.
- FR-8. `ExtractIconFromPE` and `readPEResources` (`icons/extractor.go:398,411`) are
  deleted. They are unreferenced stubs whose presence implies a capability that does
  not exist. `parseICO` and `FindBestIcon` are retained only if the Windows
  implementation actually calls them; otherwise they are deleted too. Do not leave
  behind an unused `unsafe` or `encoding/binary` import.
- FR-9. `GetIcon` currently swallows the custom-icon load error and silently falls
  through to extraction (`icons/extractor.go:58-70`, `if icon, err := ...; err == nil`).
  A custom icon that is configured but unreadable must surface as an error naming
  the custom icon path, not silently degrade to the executable's icon — the user
  configured a specific icon and needs to know it failed to load.

### 4.3 Caching

- FR-10. Cache keys are a SHA-256 hex digest of the absolute executable path.
  `getCachedIconPath` currently builds the filename as
  `fmt.Sprintf("icon_%x.png", []byte(executablePath))` — a full hex expansion of the
  path, roughly 2.2x its length, which for a realistic
  `C:\Games\MapleStory\NA\v83\MapleStory.exe` produces a ~90-character filename and
  scales linearly toward Windows path limits.
- FR-11. The cache entry is invalidated when the executable's modification time or
  size changes, so a client patch that changes the icon is picked up. Store the
  `mtime`+`size` alongside the cached PNG (sidecar JSON or an
  `icon_<digest>_<mtime>_<size>.png` filename) and treat a mismatch as a miss.
- FR-12. `RefreshInstallationIcons` continues to clear the whole cache.
- FR-13. A cache write failure is not fatal to rendering: the icon is still
  returned to the caller, and the failure is logged.

### 4.4 Rendering

- FR-14. `InstallationItem.tsx` stops using `installation.icon` as an `<img src>`.
  It fetches a data URL through the new bound method (§5) on mount and whenever the
  entry's `path` or `icon` changes.
- FR-15. While the fetch is in flight the existing 32x32 container renders its
  current neutral state (no layout shift, no spinner — these resolve in
  milliseconds from cache).
- FR-16. If the bound method returns an error, the row renders a generic Lucide
  glyph in place of the "MS" text, and does **not** raise a toast. A missing icon
  is not an error the user needs to action, and one toast per row on a fresh
  profile would be unusable. The existing `onError` fallback path is preserved as a
  second line of defence.
- FR-17. Icon fetches are per-row and independent; one failing entry must not
  prevent other rows' icons from rendering.
- FR-18. After a successful custom-icon upload in Add/Edit, the affected row's icon
  refetches without requiring an app restart.

## 5. Binding Surface

One new bound method on `App`:

```go
// GetInstallationIconDataURL returns the installation's 32x32 icon as an
// RFC 2397 data URL suitable for an <img src> inside the webview.
// Precedence: configured custom icon, then the icon embedded in the executable.
func (a *App) GetInstallationIconDataURL(region string, installationIndex int) (string, error)
```

- Success: `"data:image/png;base64,iVBORw0KGgo..."`.
- Errors, all as plain `error` (the frontend distinguishes only success/failure):
  - installation manager not initialised
  - region not found
  - installation index out of range
  - executable not found / not readable
  - executable contains no icon
  - configured custom icon could not be loaded (names the path, per FR-9)
  - extraction unsupported on this platform (non-Windows dev builds)

`GetInstallationIconPath` (`app.go:364`) is **removed**. It returns a filesystem
path that no caller can use from the webview, and leaving both methods bound
invites a future caller to pick the broken one. `RefreshInstallationIcons`,
`UploadCustomIcon`, `DeleteCustomIcon`, `ValidateCustomIcon`,
`GetCustomIconsDirectory` are unchanged.

Bindings must be regenerated (`wails3 generate bindings`) as part of this change,
not as a follow-up. `frontend/bindings/` is gitignored and generated in CI, so the
regeneration is verified by the frontend build, not by a diff.

Sizing note: a 32x32 PNG base64-encodes to roughly 1–3 KB. For the expected scale
(tens of entries) the total is well under 100 KB, which is why the data-URL
approach was chosen over an asset-server handler — it avoids touching Wails'
asset-server wiring, which is where this repo's historical breakage lives.

## 6. Configuration Schema

**No change.** `config.Installation` keeps exactly its four fields
(`name`, `path`, `icon`, `args`, `config/models.go:15-20`); `icon` remains the
optional absolute path to a user-supplied PNG. No new settings fields, no config
version bump, no migration. Existing `config.json` and `settings.json` files are
read and written identically before and after this task.

The extracted-icon cache is derived state, not configuration. It lives under the
existing cache directory and may be deleted at any time without data loss.

## 7. Component Impact

| Component | Change |
|---|---|
| `icons/extractor_windows.go` | **New.** win32 extraction (FR-1..FR-4). |
| `icons/extractor_other.go` | **New.** Non-Windows stub that errors (FR-5). |
| `icons/extractor.go` | Delete `createPlaceholderIcon`, `ExtractIconFromPE`, `readPEResources`, and the PE constants they used. `extractFromExecutable` becomes a thin dispatch to the platform file. Fix `GetIcon`'s swallowed custom-icon error (FR-9). Rework `getCachedIconPath` to SHA-256 + mtime/size (FR-10, FR-11). Add a `DataURL` helper or export enough for `app.go` to build one. |
| `icons/extractor_test.go` | Existing tests assert the placeholder's success behaviour and must be rewritten. Add cases: nonexistent path errors; unreadable custom icon errors and names the path; cache hit avoids re-extraction; mtime change invalidates; data URL has the right prefix and decodes to a 32x32 PNG. Windows-only extraction tests are `//go:build windows`. |
| `launcher/manager.go` | `GetInstallationIconPath` (`:557`) becomes `GetInstallationIconDataURL`, same validation, returns a data URL. `RefreshInstallationIcons` (`:685`) unchanged. |
| `app.go` | Replace the bound `GetInstallationIconPath` (`:364`) with `GetInstallationIconDataURL`. |
| `frontend/src/components/InstallationItem.tsx` | Fetch and render the data URL (FR-14..FR-17); replace the "MS" text fallback with a Lucide glyph. |
| `frontend/src/components/RegionSection.tsx` | Only if refetch coordination after upload (FR-18) needs to be lifted here. |
| `frontend/src/App.tsx` | Only if the post-upload refresh signal has to originate at the config-reload level. |
| `README.md` | Reinstate the icon-extraction feature claims that were corrected to "not implemented" in `bee1b87`, once this lands. |

## 8. Non-Functional Requirements

- **Platform discipline.** No `syscall`, `unsafe`, or win32 identifier may appear
  in a file Linux compiles. `go build -tags=dev ./icons/` and
  `go test -tags=dev -race ./icons/ -count=1` must pass on WSL, where the stub is
  the active implementation.
- **Windows versions.** `ExtractIconExW` is available on every supported target
  (Windows 10 1903+, per README). No version gating required.
- **Manual Windows verification is mandatory before this is called done.** Per
  project rules, anything touching icon extraction needs a real Windows check.
  Specifically: a row shows the real client icon; transparency renders without a
  black box (FR-4); a deleted executable shows the fallback glyph with no toast
  storm; a custom PNG overrides the extracted icon; icons survive an app restart
  from cache.
- **Performance.** A cold cache extracts once per entry; a warm cache does zero
  win32 calls and one file read. Window paint must not block on extraction — the
  frontend fetches per row after mount (FR-14/FR-15). Budget: a 20-entry cold start
  adds under 500 ms of total extraction work off the paint path.
- **Filesystem safety.** Cache writes go only under the app's own cache directory.
  A digest-based filename means an adversarial config path cannot escape it via
  `..` or a reserved device name.
- **Error surfacing.** Icon failures are silent-but-logged in the UI (FR-16), in
  deliberate contrast to launch failures, which do toast. Rationale: a launch is a
  user-initiated action with an expected outcome; icon loading is incidental.
- **No swallowed errors.** This package is where the project's characteristic
  defect already lives once (a swallowed error surviving as a plausible value that
  something later writes to disk — FR-7 and FR-9 are both instances). Every error
  path added here is wrapped with `%w` and either returned or logged, never
  dropped.

## 9. Open Questions

1. **`ExtractIconExW` vs. `SHGetFileInfoW`/`IExtractIconW`.** The ported code uses
   `ExtractIconExW`, which reads the PE resource directly. `SHGetFileInfoW` would
   return the icon *Explorer* displays, which for some installers/launchers differs
   (overlays, shortcut targets). The ported path is the decision for v1; if a real
   MapleStory client turns out to show a different icon in Explorer than in the
   launcher, revisit.
2. **Retaining `parseICO`/`FindBestIcon`.** Whether the win32 path uses them
   depends on whether the ported code returns an `HICON` (needs GDI conversion) or
   raw ICO bytes (needs `parseICO`). Resolve while reading the branch source; FR-8
   requires that whichever is unused gets deleted.
3. **Custom icon formats.** `ValidateCustomIcon` currently accepts PNG only, per
   spec §2.2 ("optional PNG upload"). Not changing it here, but ICO would be the
   natural thing for a user to have on hand.
4. **Cache eviction.** Nothing prunes the cache when an installation is deleted.
   Entries are tiny (~2 KB) so this is deferred, but `DeleteInstallation` is the
   obvious hook if it matters later.

## 10. Acceptance Criteria

- [ ] `icons/extractor_windows.go` exists, is `//go:build windows`, and extracts a
      real icon via `ExtractIconExW`; all GDI/icon handles are released on every path.
- [ ] `icons/extractor_other.go` exists, is `//go:build !windows`, has the identical
      signature, and returns an error without an image.
- [ ] `createPlaceholderIcon`, `ExtractIconFromPE`, and `readPEResources` are gone
      from the repository, with no unused imports or dead constants left behind.
- [ ] `extractFromExecutable` returns an error for: nonexistent path, non-PE file,
      PE with no icon resource, and non-Windows platform.
- [ ] A configured-but-unreadable custom icon returns an error naming the custom
      icon path, rather than falling through to executable extraction.
- [ ] Cache filenames are SHA-256-digest based, and a change to the executable's
      mtime or size produces a cache miss and a re-extraction.
- [ ] `GetInstallationIconDataURL(region, index)` is bound, returns a
      `data:image/png;base64,` URL that decodes to a 32x32 PNG, and returns a
      distinct error for each case listed in §5.
- [ ] The bound `GetInstallationIconPath` no longer exists, on `App` or on
      `InstallationManager`.
- [ ] `InstallationItem.tsx` renders the data URL; no component passes a filesystem
      path to an `<img src>` anywhere in `frontend/src`.
- [ ] A row whose icon cannot be produced shows a generic glyph and raises no toast.
- [ ] An entry with a custom PNG displays that PNG, overriding the executable's icon.
- [ ] Uploading a custom icon from the Edit dialog updates that row's icon without
      an app restart.
- [ ] `go test -tags=dev -race ./icons/ -count=1` and `-race ./launcher/ -count=1`
      pass on WSL; `npm run build` (i.e. `tsc`) passes with no type errors.
- [ ] Bindings regenerated; the frontend builds against them in CI.
- [ ] Manual Windows check completed and recorded, covering every item in the
      §8 "Manual Windows verification" list — including transparency.
- [ ] `README.md` icon claims updated to match the now-true behaviour.
