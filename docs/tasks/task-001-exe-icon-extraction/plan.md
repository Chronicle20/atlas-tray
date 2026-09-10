# Executable Icon Extraction and Icon Rendering — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Extract the real icon from a MapleStory executable on Windows, and get
those bytes (plus already-working custom PNGs) rendered in the installation rows.

**Architecture:** One platform seam — `extractIconImage(path) (image.Image, error)`
— split by build tag; everything above it (custom/extracted precedence, 32x32
scaling, cache keying, PNG encoding, data-URL framing) is platform-neutral Go that
Linux compiles and tests. `IconExtractor` holds an overridable `extract` function
field so the platform-neutral half gets discriminating tests off Windows. The
frontend fetches a `data:image/png;base64,...` URL per row through a new bound
method, because a WebView2 document cannot load an absolute filesystem path.

**Tech Stack:** Go 1.24, `syscall`/`unsafe` + win32 (`shell32!ExtractIconExW`,
`user32!GetIconInfo`, `gdi32!GetObjectW`/`GetBitmapBits`), Wails v3 bindings,
React + TypeScript, Tailwind, lucide-react.

**Spec:** `docs/tasks/task-001-exe-icon-extraction/design.md`
(PRD: `docs/tasks/task-001-exe-icon-extraction/prd.md`;
win32 reference: `docs/tasks/task-001-exe-icon-extraction/reference-win32-extractor.md`)

## Global Constraints

- **No win32 identifier, `syscall`, or `unsafe` may appear in a file Linux compiles.**
  Windows code lives only in `icons/extractor_windows.go` (`//go:build windows`),
  with `icons/extractor_other.go` (`//go:build !windows`) as its stub.
- **Tests run with the dev tag**: `go test -tags=dev -race ./icons/ -count=1` and
  `go test -tags=dev -race ./launcher/ -count=1`. Both must pass on WSL.
- **`go vet -tags windows ./...` must pass** (CI runs it, `.github/workflows/pr-build.yml:156`).
- **No new Go module dependencies.** Scaling is hand-rolled; `golang.org/x/image`
  is explicitly rejected (design §3).
- **Icon display size is exactly 32x32.** No other size is produced or selected.
- **No swallowed errors.** Every error is wrapped with `%w` and either returned or
  `log.Printf`'d. The pattern `if x, err := f(); err == nil { ... }` followed by a
  silent fallthrough must not exist anywhere in `icons/`.
- **No substitute images.** When an icon cannot be produced, return an error. No
  placeholder, gradient, or synthetic image is ever returned from Go.
- **Config schema is untouched.** `config.Installation` keeps its four fields
  (`name`, `path`, `icon`, `args`). No version bump, no migration.
- **Frontend verification is `npm run build`** (which runs `tsc`); a type error is
  a test failure.
- **Manual Windows verification is mandatory before this task is done** (Task 7).
  Green CI does not mean the icon renders.

---

## File Structure

| File | Responsibility |
|---|---|
| `icons/scale.go` | **New.** `ScaleToFit(src, size)` — aspect-preserving bilinear scale on premultiplied alpha into a square RGBA with transparent padding. No build tag. |
| `icons/scale_test.go` | **New.** Scaling geometry, padding transparency, premultiply correctness. |
| `icons/extractor.go` | Precedence, error propagation, cache keying, data-URL framing. Loses all dead PE/ICO code. |
| `icons/extractor_windows.go` | **New.** `//go:build windows`. The only file that touches win32. Turns a path into an `image.Image`, releasing every handle. |
| `icons/extractor_other.go` | **New.** `//go:build !windows`. Identical signature, returns an error and no image. |
| `icons/extractor_test.go` | Rewritten. Precedence, error honesty, caching — all through the injected `extract` stub. |
| `icons/extractor_windows_test.go` | **New.** `//go:build windows`. Proves syscall marshalling and struct layout on the CI runner. |
| `launcher/manager.go` | `GetInstallationIconPath` → `GetInstallationIconDataURL`, same validation. |
| `launcher/icon_test.go` | **New.** Region/index validation for the new method. |
| `app.go` | Bound-method swap. |
| `frontend/src/hooks/useInstallationIcon.ts` | **New.** Per-row fetch lifecycle, cancellation, silent-but-logged failure. |
| `frontend/src/components/InstallationItem.tsx` | Renders the data URL; Lucide glyph fallback. |
| `frontend/src/components/RegionSection.tsx` | Threads `iconRefreshToken`. |
| `frontend/src/App.tsx` | Owns `iconRefreshToken`, bumps it in `loadConfig`. |
| `README.md` | Icon claims reinstated. |
| `docs/tasks/task-001-exe-icon-extraction/windows-verification.md` | **New.** Recorded manual Windows check. |

---

### Task 1: Aspect-preserving scaler

Pure, platform-neutral, no dependencies on anything else in the package. Doing it
first means every later task can scale without a stub.

**Files:**
- Create: `icons/scale.go`
- Test: `icons/scale_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `func ScaleToFit(src image.Image, size int) *image.RGBA` — returns a
  `size`×`size` premultiplied-alpha RGBA image containing `src` scaled by
  `min(size/w, size/h)` and centered, with fully transparent padding on the short
  axis. Tasks 2 and 3 call it as `ScaleToFit(img, 32)`.

- [ ] **Step 1: Write the failing tests**

Create `icons/scale_test.go`:

```go
package icons

import (
	"image"
	"image/color"
	"testing"
)

// solidRGBA builds a w×h opaque image filled with c.
func solidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestScaleToFit_SquareDownscaleFillsTarget(t *testing.T) {
	src := solidRGBA(48, 48, color.RGBA{R: 10, G: 20, B: 30, A: 255})

	dst := ScaleToFit(src, 32)

	if got := dst.Bounds(); got.Dx() != 32 || got.Dy() != 32 {
		t.Fatalf("bounds = %dx%d, want 32x32", got.Dx(), got.Dy())
	}
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			if a := dst.RGBAAt(x, y).A; a != 255 {
				t.Fatalf("alpha at (%d,%d) = %d, want 255 (square source must fill the target)", x, y, a)
			}
		}
	}
	// Interpolating a solid colour must reproduce it exactly.
	if got := dst.RGBAAt(16, 16); got != (color.RGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Errorf("centre pixel = %+v, want {10 20 30 255}", got)
	}
}

func TestScaleToFit_WideSourceIsLetterboxed(t *testing.T) {
	// 64x32 scales by 32/64 = 0.5 to 32x16, centred with 8 transparent rows
	// above and below.
	src := solidRGBA(64, 32, color.RGBA{R: 255, G: 255, B: 255, A: 255})

	dst := ScaleToFit(src, 32)

	if got := dst.Bounds(); got.Dx() != 32 || got.Dy() != 32 {
		t.Fatalf("bounds = %dx%d, want 32x32", got.Dx(), got.Dy())
	}
	for _, y := range []int{0, 7, 24, 31} {
		for x := 0; x < 32; x++ {
			if a := dst.RGBAAt(x, y).A; a != 0 {
				t.Fatalf("padding row %d col %d alpha = %d, want 0", y, x, a)
			}
		}
	}
	for _, y := range []int{8, 15, 23} {
		if a := dst.RGBAAt(16, y).A; a != 255 {
			t.Errorf("content row %d alpha = %d, want 255", y, a)
		}
	}
}

func TestScaleToFit_TallSourceIsPillarboxed(t *testing.T) {
	src := solidRGBA(16, 32, color.RGBA{R: 255, G: 255, B: 255, A: 255})

	dst := ScaleToFit(src, 32)

	for _, x := range []int{0, 7, 24, 31} {
		if a := dst.RGBAAt(x, 16).A; a != 0 {
			t.Errorf("padding col %d alpha = %d, want 0", x, a)
		}
	}
	if a := dst.RGBAAt(16, 16).A; a != 255 {
		t.Errorf("content col 16 alpha = %d, want 255", a)
	}
}

func TestScaleToFit_Upscales(t *testing.T) {
	src := solidRGBA(16, 16, color.RGBA{R: 0, G: 128, B: 0, A: 255})

	dst := ScaleToFit(src, 32)

	if got := dst.Bounds(); got.Dx() != 32 || got.Dy() != 32 {
		t.Fatalf("bounds = %dx%d, want 32x32", got.Dx(), got.Dy())
	}
	if got := dst.RGBAAt(16, 16).G; got != 128 {
		t.Errorf("centre green = %d, want 128", got)
	}
}

// TestScaleToFit_NoDarkHaloFromTransparentPixels is the discriminating test for
// premultiplied interpolation. The source is opaque white on the left half and
// transparent *black* on the right half. Interpolating straight (non-premultiplied)
// components blends black into the partially transparent edge pixels, so R drops
// while A stays high and R < A. Interpolating premultiplied components keeps
// R == A for white at every coverage level.
func TestScaleToFit_NoDarkHaloFromTransparentPixels(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				src.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				src.SetRGBA(x, y, color.RGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}

	dst := ScaleToFit(src, 32)

	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			p := dst.RGBAAt(x, y)
			if p.R != p.A {
				t.Fatalf("pixel (%d,%d) = %+v: R != A, so interpolation blended the transparent black pixels into the colour channels", x, y, p)
			}
		}
	}
}

func TestScaleToFit_ZeroSizedSourceReturnsEmptyTarget(t *testing.T) {
	dst := ScaleToFit(image.NewRGBA(image.Rect(0, 0, 0, 0)), 32)

	if got := dst.Bounds(); got.Dx() != 32 || got.Dy() != 32 {
		t.Fatalf("bounds = %dx%d, want 32x32", got.Dx(), got.Dy())
	}
	if a := dst.RGBAAt(16, 16).A; a != 0 {
		t.Errorf("alpha = %d, want 0 for an empty source", a)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test -tags=dev ./icons/ -run TestScaleToFit -count=1`
Expected: FAIL — `undefined: ScaleToFit`.

- [ ] **Step 3: Write the implementation**

Create `icons/scale.go`:

```go
package icons

import (
	"image"
	"math"
)

// ScaleToFit returns a size×size RGBA image containing src scaled by
// min(size/w, size/h) and centred, with fully transparent padding on the short
// axis. A square source therefore fills the target exactly; a non-square source
// is letterboxed rather than stretched.
//
// Interpolation runs on premultiplied alpha. color.Color.RGBA() returns
// alpha-premultiplied components and image.RGBA stores premultiplied
// components, so no conversion is needed at either end. Interpolating straight
// (non-premultiplied) components would blend the colour of fully transparent
// pixels into their neighbours, producing a dark halo around icons whose
// transparent pixels are black — the same visual symptom as a broken AND mask,
// from a different cause.
func ScaleToFit(src image.Image, size int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))

	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || size <= 0 {
		return dst
	}

	scale := math.Min(float64(size)/float64(sw), float64(size)/float64(sh))
	dw := max(1, int(float64(sw)*scale+0.5))
	dh := max(1, int(float64(sh)*scale+0.5))
	offX := (size - dw) / 2
	offY := (size - dh) / 2

	for y := 0; y < dh; y++ {
		// Centre-of-pixel mapping: without the ±0.5 the sampled window drifts
		// half a destination pixel toward the origin.
		sy := (float64(y)+0.5)*float64(sh)/float64(dh) - 0.5
		for x := 0; x < dw; x++ {
			sx := (float64(x)+0.5)*float64(sw)/float64(dw) - 0.5
			r, g, bl, a := sampleBilinear(src, sx, sy)
			i := dst.PixOffset(offX+x, offY+y)
			dst.Pix[i+0] = r
			dst.Pix[i+1] = g
			dst.Pix[i+2] = bl
			dst.Pix[i+3] = a
		}
	}

	return dst
}

// sampleBilinear samples src at fractional coordinates relative to
// src.Bounds().Min, clamping to the edges. The returned components are
// premultiplied 8-bit values.
func sampleBilinear(src image.Image, x, y float64) (uint8, uint8, uint8, uint8) {
	b := src.Bounds()
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	var fr, fg, fb, fa float64
	for dy := 0; dy < 2; dy++ {
		wy := fy
		if dy == 0 {
			wy = 1 - fy
		}
		for dx := 0; dx < 2; dx++ {
			wx := fx
			if dx == 0 {
				wx = 1 - fx
			}
			w := wx * wy
			if w == 0 {
				continue
			}
			px := clampInt(x0+dx, 0, b.Dx()-1)
			py := clampInt(y0+dy, 0, b.Dy()-1)
			r, g, bl, a := src.At(b.Min.X+px, b.Min.Y+py).RGBA()
			fr += w * float64(r>>8)
			fg += w * float64(g>>8)
			fb += w * float64(bl>>8)
			fa += w * float64(a>>8)
		}
	}

	return round8(fr), round8(fg), round8(fb), round8(fa)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round8(v float64) uint8 {
	n := int(v + 0.5)
	if n < 0 {
		return 0
	}
	if n > 255 {
		return 255
	}
	return uint8(n)
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test -tags=dev -race ./icons/ -run TestScaleToFit -count=1 -v`
Expected: PASS, all six tests.

- [ ] **Step 5: Vet for both platforms**

Run: `go vet -tags linux ./icons/ && go vet -tags windows ./icons/`
Expected: no output.

- [ ] **Step 6: Commit**

```bash
git add icons/scale.go icons/scale_test.go
git commit -m "feat(icons): add aspect-preserving premultiplied-alpha scaler"
```

---

### Task 2: Platform seam, dead code removal, honest errors

The core of the change. After this task the `icons` package no longer lies: a
missing icon is an error, a broken custom icon is an error naming the path, and
the only thing standing between a path and a real icon is an unimplemented
Windows file. Nothing renders yet — that is Tasks 4-6.

`launcher.GetInstallationIconPath` and `app.GetInstallationIconPath` are deleted
in this same commit because they are the only callers of the `GetIconPath` this
task removes; leaving them would break the build. Neither is referenced from
`frontend/src` (verified: `grep -rn GetInstallationIconPath frontend/src` is
empty), so nothing downstream breaks.

**Files:**
- Modify: `icons/extractor.go`
- Create: `icons/extractor_other.go`
- Modify (rewrite): `icons/extractor_test.go`
- Modify: `launcher/manager.go:557-580` (delete `GetInstallationIconPath`)
- Modify: `app.go:363-370` (delete `GetInstallationIconPath`)

**Interfaces:**
- Consumes: `ScaleToFit(src image.Image, size int) *image.RGBA` (Task 1).
- Produces:
  - `func extractIconImage(executablePath string) (image.Image, error)` — the
    platform seam. Task 5 implements the Windows side against this exact signature.
  - `IconExtractor.extract func(string) (image.Image, error)` — unexported field,
    set by `NewIconExtractor` to `extractIconImage`, overridden by tests.
  - `func (e *IconExtractor) GetIcon(executablePath, customIconPath string) (*ExtractorResult, error)`
    — unchanged signature, corrected semantics. Task 4 wraps it.
  - `func (e *IconExtractor) extractFromExecutable(executablePath string) (*ExtractorResult, error)`
    — Task 3 adds caching inside it.

- [ ] **Step 1: Write the non-Windows stub**

Create `icons/extractor_other.go`:

```go
//go:build !windows

package icons

import (
	"fmt"
	"image"
)

// extractIconImage is the non-Windows half of the platform seam. It returns an
// error and no image, deliberately: handing back a synthetic image here is how
// this package previously reported success for every input, including paths
// that did not exist.
func extractIconImage(executablePath string) (image.Image, error) {
	return nil, fmt.Errorf("icon extraction from executables is only supported on Windows: %s", executablePath)
}
```

- [ ] **Step 2: Write the failing tests**

Replace the entire contents of `icons/extractor_test.go` with the following. The
old file's `TestAbsFunction`, `TestFindBestIcon`, and `TestGetIconPath` cover
functions this task deletes, and three other tests call `createPlaceholderIcon`,
which is also deleted — so the file is rewritten rather than edited.

```go
package icons

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// countingExtract returns an extract stub that records how many times it was
// called. A bare "returns an error" assertion is not discriminating for the
// precedence rules — the old silent-fallthrough code also returned an error
// when extraction failed. Counting calls is what distinguishes "did not fall
// through" from "fell through and failed anyway".
func countingExtract(img image.Image, err error) (func(string) (image.Image, error), *int) {
	calls := 0
	return func(string) (image.Image, error) {
		calls++
		return img, err
	}, &calls
}

// writePNG encodes img to path, creating parent directories.
func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
}

// writeExecutable creates a stand-in file for an executable. Nothing above the
// platform seam parses it; only its existence, mtime, and size matter.
func writeExecutable(t *testing.T, path string, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o755); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestNewIconExtractor(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "icon-cache")

	extractor := NewIconExtractor(cacheDir)

	if extractor == nil {
		t.Fatal("NewIconExtractor returned nil")
	}
	if extractor.cacheDir != cacheDir {
		t.Errorf("cacheDir = %s, want %s", extractor.cacheDir, cacheDir)
	}
	if extractor.extract == nil {
		t.Error("extract is nil; NewIconExtractor must wire the platform seam")
	}
}

func TestGetIcon_CustomIconWins(t *testing.T) {
	dir := t.TempDir()
	customPath := filepath.Join(dir, "custom.png")
	writePNG(t, customPath, solidRGBA(64, 64, color.RGBA{R: 1, G: 2, B: 3, A: 255}))
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	extractor := NewIconExtractor(filepath.Join(dir, "cache"))
	extract, calls := countingExtract(solidRGBA(32, 32, color.RGBA{A: 255}), nil)
	extractor.extract = extract

	result, err := extractor.GetIcon(exePath, customPath)
	if err != nil {
		t.Fatalf("GetIcon: %v", err)
	}
	if *calls != 0 {
		t.Errorf("extract called %d times; a configured custom icon must not touch the executable", *calls)
	}
	if result.CustomIcon != customPath {
		t.Errorf("CustomIcon = %q, want %q", result.CustomIcon, customPath)
	}
	if b := result.Icon.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("icon is %dx%d, want 32x32", b.Dx(), b.Dy())
	}
	if result.Size != IconSize32x32 {
		t.Errorf("Size = %v, want %v", result.Size, IconSize32x32)
	}
}

func TestGetIcon_UnreadableCustomIconErrorsAndDoesNotExtract(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")
	missingCustom := filepath.Join(dir, "nope.png")

	extractor := NewIconExtractor(filepath.Join(dir, "cache"))
	extract, calls := countingExtract(solidRGBA(32, 32, color.RGBA{A: 255}), nil)
	extractor.extract = extract

	_, err := extractor.GetIcon(exePath, missingCustom)
	if err == nil {
		t.Fatal("GetIcon succeeded; a configured-but-unreadable custom icon must be an error")
	}
	if !strings.Contains(err.Error(), missingCustom) {
		t.Errorf("error %q does not name the custom icon path %q", err, missingCustom)
	}
	if *calls != 0 {
		t.Errorf("extract called %d times; a broken custom icon must not silently fall back to the executable's icon", *calls)
	}
}

func TestGetIcon_NonexistentExecutableErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "gone", "MapleStory.exe")

	extractor := NewIconExtractor(filepath.Join(dir, "cache"))
	extract, calls := countingExtract(solidRGBA(32, 32, color.RGBA{A: 255}), nil)
	extractor.extract = extract

	result, err := extractor.GetIcon(missing, "")
	if err == nil {
		t.Fatal("GetIcon succeeded for a nonexistent executable; it must return an error and no image")
	}
	if result != nil {
		t.Errorf("result = %+v, want nil", result)
	}
	if !strings.Contains(err.Error(), missing) {
		t.Errorf("error %q does not name the executable path %q", err, missing)
	}
	if *calls != 0 {
		t.Errorf("extract called %d times; a missing file must be rejected before the platform seam", *calls)
	}
}

func TestGetIcon_ExtractionErrorPropagates(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	extractor := NewIconExtractor(filepath.Join(dir, "cache"))
	extract, _ := countingExtract(nil, fmt.Errorf("no icons found"))
	extractor.extract = extract

	result, err := extractor.GetIcon(exePath, "")
	if err == nil {
		t.Fatal("GetIcon succeeded; an extraction failure must not be substituted with an image")
	}
	if result != nil {
		t.Errorf("result = %+v, want nil", result)
	}
	if !strings.Contains(err.Error(), "no icons found") {
		t.Errorf("error %q does not wrap the underlying failure", err)
	}
}

func TestGetIcon_ScalesExtractedIconTo32(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	extractor := NewIconExtractor(filepath.Join(dir, "cache"))
	extract, calls := countingExtract(solidRGBA(48, 48, color.RGBA{R: 9, G: 9, B: 9, A: 255}), nil)
	extractor.extract = extract

	result, err := extractor.GetIcon(exePath, "")
	if err != nil {
		t.Fatalf("GetIcon: %v", err)
	}
	if *calls != 1 {
		t.Errorf("extract called %d times, want 1", *calls)
	}
	if b := result.Icon.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("icon is %dx%d, want 32x32", b.Dx(), b.Dy())
	}
	if result.CustomIcon != "" {
		t.Errorf("CustomIcon = %q, want empty for an extracted icon", result.CustomIcon)
	}
	if result.OriginalPath != exePath {
		t.Errorf("OriginalPath = %q, want %q", result.OriginalPath, exePath)
	}
}

// TestExtractIconImage_ErrorsOffWindows guards with runtime.GOOS rather than a
// build tag so the assertion is visible in the file Linux compiles.
func TestExtractIconImage_ErrorsOffWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Windows implementation is expected to succeed")
	}

	img, err := extractIconImage("/some/path.exe")

	if err == nil {
		t.Fatal("extractIconImage succeeded off Windows; the stub must fail rather than fake")
	}
	if img != nil {
		t.Errorf("img = %v, want nil", img)
	}
	if !strings.Contains(err.Error(), "Windows") {
		t.Errorf("error %q should say extraction is Windows-only", err)
	}
}

// TestGetIcon_NilExtractPanics documents that a zero-value IconExtractor is a
// programming error, not a case to silently default at call time.
func TestGetIcon_NilExtractPanics(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	defer func() {
		if recover() == nil {
			t.Error("GetIcon did not panic with a nil extract field")
		}
	}()

	extractor := &IconExtractor{cacheDir: filepath.Join(dir, "cache")}
	_, _ = extractor.GetIcon(exePath, "")
}

func TestClearCache(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache")
	extractor := NewIconExtractor(cacheDir)

	dummy := filepath.Join(cacheDir, "dummy.png")
	writeExecutable(t, dummy, "dummy")

	if err := extractor.ClearCache(); err != nil {
		t.Fatalf("ClearCache: %v", err)
	}
	if _, err := os.Stat(dummy); !os.IsNotExist(err) {
		t.Error("cached file survived ClearCache")
	}

	// Clearing an already-absent cache is not an error.
	if err := extractor.ClearCache(); err != nil {
		t.Errorf("ClearCache on a missing directory: %v", err)
	}
}

func TestIconSizes(t *testing.T) {
	cases := []struct {
		name string
		size IconSize
		want int
	}{
		{"16", IconSize16x16, 16},
		{"32", IconSize32x32, 32},
		{"48", IconSize48x48, 48},
		{"64", IconSize64x64, 64},
		{"128", IconSize128x128, 128},
	}
	for _, tc := range cases {
		if tc.size.Width != tc.want || tc.size.Height != tc.want {
			t.Errorf("IconSize%s = %dx%d, want %dx%d", tc.name, tc.size.Width, tc.size.Height, tc.want, tc.want)
		}
	}
}

func TestSaveCustomIcon(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache")
	extractor := NewIconExtractor(cacheDir)

	var buf bytes.Buffer
	if err := png.Encode(&buf, solidRGBA(32, 32, color.RGBA{A: 255})); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}

	iconPath, err := extractor.SaveCustomIcon(buf.Bytes(), "test_icon")
	if err != nil {
		t.Fatalf("SaveCustomIcon: %v", err)
	}
	if _, err := os.Stat(iconPath); err != nil {
		t.Errorf("saved icon is missing: %v", err)
	}
	if !strings.HasSuffix(iconPath, ".png") {
		t.Errorf("iconPath = %q, want a .png suffix", iconPath)
	}

	iconPath2, err := extractor.SaveCustomIcon(buf.Bytes(), "test_icon2.png")
	if err != nil {
		t.Fatalf("SaveCustomIcon with extension: %v", err)
	}
	if strings.HasSuffix(iconPath2, ".png.png") {
		t.Errorf("iconPath2 = %q, extension was doubled", iconPath2)
	}
}

func TestValidateCustomIcon(t *testing.T) {
	extractor := NewIconExtractor(filepath.Join(t.TempDir(), "cache"))

	var buf bytes.Buffer
	if err := png.Encode(&buf, solidRGBA(32, 32, color.RGBA{A: 255})); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	if err := extractor.ValidateCustomIcon(buf.Bytes()); err != nil {
		t.Errorf("valid PNG rejected: %v", err)
	}
	if err := extractor.ValidateCustomIcon([]byte("not an image")); err == nil {
		t.Error("invalid data accepted")
	}
	if err := extractor.ValidateCustomIcon(nil); err == nil {
		t.Error("empty data accepted")
	}
}

func TestDeleteCustomIcon(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache")
	extractor := NewIconExtractor(cacheDir)

	var buf bytes.Buffer
	if err := png.Encode(&buf, solidRGBA(32, 32, color.RGBA{A: 255})); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	iconPath, err := extractor.SaveCustomIcon(buf.Bytes(), "test_delete")
	if err != nil {
		t.Fatalf("SaveCustomIcon: %v", err)
	}

	if err := extractor.DeleteCustomIcon(iconPath); err != nil {
		t.Fatalf("DeleteCustomIcon: %v", err)
	}
	if _, err := os.Stat(iconPath); !os.IsNotExist(err) {
		t.Error("custom icon survived deletion")
	}
	if err := extractor.DeleteCustomIcon(iconPath); err != nil {
		t.Errorf("deleting an absent icon should be a no-op, got: %v", err)
	}
	if err := extractor.DeleteCustomIcon(filepath.Join(t.TempDir(), "outside.png")); err == nil {
		t.Error("deletion outside the custom icons directory was allowed")
	}
}

func TestGetCustomIconsDir(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache")
	extractor := NewIconExtractor(cacheDir)

	want := filepath.Join(filepath.Dir(cacheDir), "custom-icons")
	if got := extractor.GetCustomIconsDir(); got != want {
		t.Errorf("GetCustomIconsDir() = %s, want %s", got, want)
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `go test -tags=dev ./icons/ -count=1`
Expected: FAIL to compile — `extractor.extract undefined`, `undefined: extractIconImage`
(the `!windows` file exists but `IconExtractor` has no `extract` field yet).

- [ ] **Step 4: Rework `icons/extractor.go`**

Replace the import block with exactly:

```go
import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)
```

(`encoding/binary`, `image/color`, and `unsafe` go away with the deleted code.)

Add the `extract` field to the struct and wire it in the constructor:

```go
// IconExtractor handles icon extraction from Windows executables
type IconExtractor struct {
	cacheDir       string // Directory to cache extracted icons
	customIconsDir string // Directory to store custom uploaded icons

	// extract is the platform seam: on Windows it reads the icon out of the
	// PE via win32, elsewhere it returns an error. It is a field rather than a
	// direct call so that the platform-neutral logic above it — precedence,
	// scaling, caching — is testable on a machine that has no win32.
	extract func(string) (image.Image, error)
}

// NewIconExtractor creates a new icon extractor with the specified cache directory
func NewIconExtractor(cacheDir string) *IconExtractor {
	customIconsDir := filepath.Join(filepath.Dir(cacheDir), "custom-icons")
	return &IconExtractor{
		cacheDir:       cacheDir,
		customIconsDir: customIconsDir,
		extract:        extractIconImage,
	}
}
```

Replace `GetIcon` in full:

```go
// GetIcon returns the 32x32 icon for an installation.
//
// Precedence is fixed: a configured custom icon always wins. If it is
// configured but cannot be loaded, that is an error naming the path — falling
// back to the executable's icon would make a broken custom-icon config
// indistinguishable from a working one.
func (e *IconExtractor) GetIcon(executablePath, customIconPath string) (*ExtractorResult, error) {
	if customIconPath != "" {
		icon, err := e.loadCustomIcon(customIconPath)
		if err != nil {
			return nil, fmt.Errorf("failed to load custom icon %q: %w", customIconPath, err)
		}
		return &ExtractorResult{
			Icon:         ScaleToFit(icon, IconSize32x32.Width),
			Size:         IconSize32x32,
			OriginalPath: executablePath,
			CustomIcon:   customIconPath,
		}, nil
	}

	return e.extractFromExecutable(executablePath)
}
```

Delete `GetIconPath` (currently `icons/extractor.go:75-104`) entirely.

Replace `extractFromExecutable` in full:

```go
// extractFromExecutable reads the icon embedded in an executable and scales it
// to 32x32. It returns an error, and no image, when the executable is missing
// or unreadable, when it carries no icon, or when the platform has no
// extraction implementation. No substitute image is ever produced.
func (e *IconExtractor) extractFromExecutable(executablePath string) (*ExtractorResult, error) {
	if e.extract == nil {
		panic("icons: IconExtractor.extract is nil; construct with NewIconExtractor")
	}

	if _, err := os.Stat(executablePath); err != nil {
		return nil, fmt.Errorf("cannot read executable %q: %w", executablePath, err)
	}

	icon, err := e.extract(executablePath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract icon from %q: %w", executablePath, err)
	}

	return &ExtractorResult{
		Icon:         ScaleToFit(icon, IconSize32x32.Width),
		Size:         IconSize32x32,
		OriginalPath: executablePath,
		CustomIcon:   "",
	}, nil
}
```

Delete outright, with no replacement:

- `createPlaceholderIcon` (currently `icons/extractor.go:226-247`)
- `getCachedIconPath` (currently `:249-255`) — Task 3 introduces a replacement
  with different identity rules; leaving the old one would invite a caller.
- `saveIconToCache` (currently `:257-278`) — same; Task 3 reintroduces it.
- `const PE_SIGNATURE`, `type ICONDIR`, `type ICONDIRENTRY`
- `parseICO`, `FindBestIcon`, `abs`
- `ExtractIconFromPE`, `readPEResources`
- The "Windows PE-specific structures and functions" comment banner that
  introduced them.

Keep unchanged: `IconSize` and the `IconSizeNxN` vars, `ExtractorResult`,
`loadCustomIcon`, `SaveCustomIcon`, `ValidateCustomIcon`, `DeleteCustomIcon`,
`GetCustomIconsDir`, `ClearCache`.

- [ ] **Step 5: Delete the dead path-returning callers**

In `launcher/manager.go`, delete the whole `GetInstallationIconPath` method
(currently `:557-580`, including its two-line doc comment). Leave
`GetInstallationIcon`, `RefreshInstallationIcons`, and `GetIconExtractor` alone.

In `app.go`, delete the whole `GetInstallationIconPath` method (currently
`:363-370`, including its doc comment). Leave `RefreshInstallationIcons`,
`UploadCustomIcon`, `DeleteCustomIcon`, `ValidateCustomIcon`, and
`GetCustomIconsDirectory` alone.

- [ ] **Step 6: Run the tests to verify they pass**

Run: `go build ./... && go test -tags=dev -race ./icons/ -count=1 -v`
Expected: PASS. Then `go test -tags=dev -race ./launcher/ -count=1` — PASS
(no launcher test referenced the deleted method).

- [ ] **Step 7: Confirm the dead code is actually gone**

Run:

```bash
grep -rn "createPlaceholderIcon\|ExtractIconFromPE\|readPEResources\|parseICO\|FindBestIcon\|PE_SIGNATURE\|ICONDIRENTRY\|GetIconPath\|GetInstallationIconPath" --include='*.go' --include='*.tsx' --include='*.ts' . | grep -v '/bindings/'
```

Expected: no output.

- [ ] **Step 8: Vet for both platforms**

Run: `go vet -tags linux ./... && go vet -tags windows ./...`
Expected: no output. (The `windows` vet compiles `extractor_windows.go`, which
does not exist yet — the `!windows` stub is excluded and `extractIconImage` is
undefined. If this fails with `undefined: extractIconImage`, that is expected at
this point; record it and move on. It is fixed in Task 5, and Task 5's step 6
re-runs this check.)

- [ ] **Step 9: Commit**

```bash
git add icons/extractor.go icons/extractor_other.go icons/extractor_test.go launcher/manager.go app.go
git commit -m "refactor(icons): add platform seam and remove the placeholder that reported success"
```

---

### Task 3: Digest-keyed cache with mtime/size invalidation

**Files:**
- Modify: `icons/extractor.go`
- Modify: `icons/extractor_test.go` (append)

**Interfaces:**
- Consumes: `extractFromExecutable`, `ScaleToFit`, the `extract` field (Task 2).
- Produces:
  - `func cacheFileName(absPath string, info os.FileInfo) string` — returns
    `icon_<16 hex chars>_<mtimeUnixNano>_<size>.png`.
  - `func cacheGlob(absPath string) string` — returns `icon_<16 hex chars>_*.png`.
  - No signature change to `extractFromExecutable`; caching happens inside it.

- [ ] **Step 1: Write the failing tests**

Append to `icons/extractor_test.go`:

```go
func TestCacheFileNameShape(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")
	info, err := os.Stat(exePath)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	name := cacheFileName(exePath, info)

	// Digest + two integers only: no component of a config-supplied path
	// reaches the filesystem, so "..", colons, and reserved device names are
	// structurally impossible in a cache filename.
	re := regexp.MustCompile(`^icon_[0-9a-f]{16}_-?\d+_\d+\.png$`)
	if !re.MatchString(name) {
		t.Errorf("cacheFileName = %q, want the form icon_<16 hex>_<mtime>_<size>.png", name)
	}
	if strings.Contains(name, filepath.Base(exePath)) {
		t.Errorf("cacheFileName = %q leaks the executable name", name)
	}
}

func TestCacheFileNameIsStableAndPathSpecific(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.exe")
	b := filepath.Join(dir, "b.exe")
	writeExecutable(t, a, "MZ")
	writeExecutable(t, b, "MZ")
	infoA, _ := os.Stat(a)
	infoB, _ := os.Stat(b)

	if cacheFileName(a, infoA) != cacheFileName(a, infoA) {
		t.Error("cacheFileName is not stable for the same input")
	}
	if cacheFileName(a, infoA) == cacheFileName(b, infoB) {
		t.Error("two different paths produced the same cache filename")
	}
}

func TestExtractFromExecutable_CacheHitSkipsExtraction(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	extractor := NewIconExtractor(filepath.Join(dir, "cache"))
	extract, calls := countingExtract(solidRGBA(48, 48, color.RGBA{R: 200, G: 100, B: 50, A: 255}), nil)
	extractor.extract = extract

	first, err := extractor.GetIcon(exePath, "")
	if err != nil {
		t.Fatalf("first GetIcon: %v", err)
	}
	second, err := extractor.GetIcon(exePath, "")
	if err != nil {
		t.Fatalf("second GetIcon: %v", err)
	}

	if *calls != 1 {
		t.Errorf("extract called %d times across two GetIcon calls, want 1 (the second must be a cache hit)", *calls)
	}
	if b := second.Icon.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("cached icon is %dx%d, want 32x32", b.Dx(), b.Dy())
	}
	// The cached round-trip must reproduce the pixels, not just the geometry.
	// Compare through color.Color.RGBA() rather than a concrete type
	// assertion: the fresh path yields *image.RGBA, while png.Decode yields
	// *image.NRGBA for an 8-bit RGBA PNG.
	fr, fg, fb, fa := first.Icon.At(16, 16).RGBA()
	sr, sg, sb, sa := second.Icon.At(16, 16).RGBA()
	if fr != sr || fg != sg || fb != sb || fa != sa {
		t.Errorf("cached centre pixel = (%d,%d,%d,%d), want (%d,%d,%d,%d)", sr, sg, sb, sa, fr, fg, fb, fa)
	}
}

func TestExtractFromExecutable_MtimeChangeInvalidatesCache(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	extractor := NewIconExtractor(cacheDir)
	extract, calls := countingExtract(solidRGBA(48, 48, color.RGBA{A: 255}), nil)
	extractor.extract = extract

	if _, err := extractor.GetIcon(exePath, ""); err != nil {
		t.Fatalf("first GetIcon: %v", err)
	}

	// Simulate a client patch that leaves the file the same size.
	newTime := time.Now().Add(2 * time.Hour)
	if err := os.Chtimes(exePath, newTime, newTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	if _, err := extractor.GetIcon(exePath, ""); err != nil {
		t.Fatalf("second GetIcon: %v", err)
	}

	if *calls != 2 {
		t.Errorf("extract called %d times, want 2 (a changed mtime must be a cache miss)", *calls)
	}

	matches, err := filepath.Glob(filepath.Join(cacheDir, cacheGlob(exePath)))
	if err != nil {
		t.Fatalf("Glob: %v", err)
	}
	if len(matches) != 1 {
		t.Errorf("%d cache files for one executable, want 1 (the stale entry must be pruned): %v", len(matches), matches)
	}
}

func TestExtractFromExecutable_SizeChangeInvalidatesCache(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	extractor := NewIconExtractor(filepath.Join(dir, "cache"))
	extract, calls := countingExtract(solidRGBA(48, 48, color.RGBA{A: 255}), nil)
	extractor.extract = extract

	if _, err := extractor.GetIcon(exePath, ""); err != nil {
		t.Fatalf("first GetIcon: %v", err)
	}

	info, err := os.Stat(exePath)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	writeExecutable(t, exePath, "MZ-and-then-some-more-bytes")
	// Pin the mtime back so size is the only thing that changed.
	if err := os.Chtimes(exePath, info.ModTime(), info.ModTime()); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	if _, err := extractor.GetIcon(exePath, ""); err != nil {
		t.Fatalf("second GetIcon: %v", err)
	}

	if *calls != 2 {
		t.Errorf("extract called %d times, want 2 (a changed size must be a cache miss)", *calls)
	}
}

// TestExtractFromExecutable_UnwritableCacheStillReturnsIcon covers FR-13:
// rendering must not depend on a writable cache directory.
func TestExtractFromExecutable_UnwritableCacheStillReturnsIcon(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory mode bits do not deny writes on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}

	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	if err := os.MkdirAll(cacheDir, 0o555); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(cacheDir, 0o755) })

	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	extractor := NewIconExtractor(cacheDir)
	extract, _ := countingExtract(solidRGBA(48, 48, color.RGBA{A: 255}), nil)
	extractor.extract = extract

	result, err := extractor.GetIcon(exePath, "")
	if err != nil {
		t.Fatalf("GetIcon failed on an unwritable cache dir; a cache write failure must not be fatal: %v", err)
	}
	if b := result.Icon.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("icon is %dx%d, want 32x32", b.Dx(), b.Dy())
	}
}
```

Add `"regexp"` and `"time"` to `icons/extractor_test.go`'s import block.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test -tags=dev ./icons/ -run 'TestCache|TestExtractFromExecutable' -count=1`
Expected: FAIL to compile — `undefined: cacheFileName`, `undefined: cacheGlob`.

- [ ] **Step 3: Implement the cache**

Add to `icons/extractor.go` (imports gain `crypto/sha256`, `log`):

```go
// cacheKey is the first 8 bytes of the SHA-256 of the executable's cleaned
// absolute path, hex-encoded — 16 characters. Over a key space of tens of
// local paths there is no realistic collision, and it keeps cache filenames
// short: the previous scheme hex-expanded the whole path, roughly 2.2x its
// length, which scaled toward the Windows path limit.
func cacheKey(absPath string) string {
	sum := sha256.Sum256([]byte(absPath))
	return fmt.Sprintf("%x", sum[:8])
}

// cacheFileName encodes the cache entry's full identity — path digest, mtime,
// and size — into the filename itself. Lookup is therefore "stat the
// executable, build the name, stat the name": a patched client yields a
// different name, i.e. a miss, with no comparison logic to get wrong and no
// window in which a PNG and its sidecar metadata disagree.
func cacheFileName(absPath string, info os.FileInfo) string {
	return fmt.Sprintf("icon_%s_%d_%d.png", cacheKey(absPath), info.ModTime().UnixNano(), info.Size())
}

// cacheGlob matches every cache entry for an executable, current or stale.
func cacheGlob(absPath string) string {
	return fmt.Sprintf("icon_%s_*.png", cacheKey(absPath))
}

// loadCachedIcon reads a cached PNG. A miss or a corrupt file is reported as an
// error and treated by the caller as a miss.
func (e *IconExtractor) loadCachedIcon(cachePath string) (image.Image, error) {
	file, err := os.Open(cachePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return png.Decode(file)
}

// saveIconToCache writes the icon and then removes every other entry for the
// same executable, bounding a given executable to one cache file.
func (e *IconExtractor) saveIconToCache(icon image.Image, cachePath string) error {
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		return fmt.Errorf("failed to create cache directory: %w", err)
	}

	file, err := os.Create(cachePath)
	if err != nil {
		return fmt.Errorf("failed to create cache file: %w", err)
	}
	defer file.Close()

	if err := png.Encode(file, icon); err != nil {
		return fmt.Errorf("failed to encode icon as PNG: %w", err)
	}

	return nil
}

// pruneStaleCacheEntries removes entries for absPath other than keepPath.
func (e *IconExtractor) pruneStaleCacheEntries(absPath, keepPath string) {
	matches, err := filepath.Glob(filepath.Join(e.cacheDir, cacheGlob(absPath)))
	if err != nil {
		log.Printf("icons: failed to scan cache for stale entries of %q: %v", absPath, err)
		return
	}
	for _, match := range matches {
		if match == keepPath {
			continue
		}
		if err := os.Remove(match); err != nil {
			log.Printf("icons: failed to remove stale cache entry %q: %v", match, err)
		}
	}
}
```

Replace the body of `extractFromExecutable` with the cached flow:

```go
func (e *IconExtractor) extractFromExecutable(executablePath string) (*ExtractorResult, error) {
	if e.extract == nil {
		panic("icons: IconExtractor.extract is nil; construct with NewIconExtractor")
	}

	info, err := os.Stat(executablePath)
	if err != nil {
		return nil, fmt.Errorf("cannot read executable %q: %w", executablePath, err)
	}

	// Clean + Abs first so C:\Games\ms.exe and C:\Games\..\Games\ms.exe share
	// an entry. Case folding on Windows is skipped deliberately: a duplicate
	// entry costs about 2 KB.
	absPath, err := filepath.Abs(filepath.Clean(executablePath))
	if err != nil {
		return nil, fmt.Errorf("cannot resolve executable path %q: %w", executablePath, err)
	}
	cachePath := filepath.Join(e.cacheDir, cacheFileName(absPath, info))

	if cached, err := e.loadCachedIcon(cachePath); err == nil {
		return &ExtractorResult{
			Icon:         cached,
			Size:         IconSize32x32,
			OriginalPath: executablePath,
			CustomIcon:   "",
		}, nil
	} else if !os.IsNotExist(err) {
		// A corrupt or unreadable cache entry is a miss, not a failure — but it
		// is not silent either.
		log.Printf("icons: ignoring unreadable cache entry %q: %v", cachePath, err)
	}

	icon, err := e.extract(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract icon from %q: %w", executablePath, err)
	}

	scaled := ScaleToFit(icon, IconSize32x32.Width)

	// The icon is already in hand; rendering must not depend on a writable
	// cache directory (FR-13).
	if err := e.saveIconToCache(scaled, cachePath); err != nil {
		log.Printf("icons: failed to cache icon for %q: %v", executablePath, err)
	} else {
		e.pruneStaleCacheEntries(absPath, cachePath)
	}

	return &ExtractorResult{
		Icon:         scaled,
		Size:         IconSize32x32,
		OriginalPath: executablePath,
		CustomIcon:   "",
	}, nil
}
```

Note the seam now receives `absPath`, not the raw path, so Windows extraction
and cache identity agree on one spelling of the file.

Custom icons are deliberately not cached: they are already a decoded-on-demand
PNG read from disk, and a second cache layer over a file read would only create
a staleness bug.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test -tags=dev -race ./icons/ -count=1 -v`
Expected: PASS, including the six new cache tests.

Note: `TestGetIcon_NonexistentExecutableErrors` and
`TestGetIcon_ScalesExtractedIconTo32` from Task 2 must still pass — the
extraction count assertions there depend on the cache being empty, which
`t.TempDir()` guarantees.

- [ ] **Step 5: Commit**

```bash
git add icons/extractor.go icons/extractor_test.go
git commit -m "feat(icons): key the icon cache by path digest, mtime, and size"
```

---

### Task 4: Data URL through to the bound method

**Files:**
- Modify: `icons/extractor.go`
- Modify: `icons/extractor_test.go` (append)
- Modify: `launcher/manager.go` (add method where `GetInstallationIconPath` was)
- Create: `launcher/icon_test.go`
- Modify: `app.go`
- Regenerate: `frontend/bindings/github.com/Chronicle20/atlas-tray/` (gitignored)

**Interfaces:**
- Consumes: `GetIcon` (Task 2), the cache (Task 3).
- Produces:
  - `func (e *IconExtractor) GetIconDataURL(executablePath, customIconPath string) (string, error)`
  - `func (im *InstallationManager) GetInstallationIconDataURL(region string, installationIndex int) (string, error)`
  - `func (a *App) GetInstallationIconDataURL(region string, installationIndex int) (string, error)`
    — the bound method Task 6's frontend hook calls as
    `GetInstallationIconDataURL(region, index): Promise<string>`.

- [ ] **Step 1: Write the failing tests**

Append to `icons/extractor_test.go`:

```go
func TestGetIconDataURL_DecodesTo32x32PNG(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	extractor := NewIconExtractor(filepath.Join(dir, "cache"))
	extract, _ := countingExtract(solidRGBA(48, 48, color.RGBA{R: 7, G: 8, B: 9, A: 255}), nil)
	extractor.extract = extract

	dataURL, err := extractor.GetIconDataURL(exePath, "")
	if err != nil {
		t.Fatalf("GetIconDataURL: %v", err)
	}

	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		t.Fatalf("data URL = %.40q..., want the %q prefix", dataURL, prefix)
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, prefix))
	if err != nil {
		t.Fatalf("payload is not valid base64: %v", err)
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("payload is not a decodable image: %v", err)
	}
	if format != "png" {
		t.Errorf("format = %q, want png", format)
	}
	if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("decoded image is %dx%d, want 32x32", b.Dx(), b.Dy())
	}
}

func TestGetIconDataURL_PropagatesErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "gone.exe")

	extractor := NewIconExtractor(filepath.Join(dir, "cache"))
	extract, _ := countingExtract(solidRGBA(32, 32, color.RGBA{A: 255}), nil)
	extractor.extract = extract

	dataURL, err := extractor.GetIconDataURL(missing, "")
	if err == nil {
		t.Fatal("GetIconDataURL succeeded for a nonexistent executable")
	}
	if dataURL != "" {
		t.Errorf("dataURL = %q, want empty on error", dataURL)
	}
}
```

Add `"encoding/base64"` and `_ "image/png"` is unnecessary (`image/png` is
already imported for `png.Encode`, which registers the decoder) to the test
import block — add only `"encoding/base64"`.

Create `launcher/icon_test.go`:

```go
package launcher

import (
	"strings"
	"testing"

	"github.com/Chronicle20/atlas-tray/config"
)

// The extraction itself cannot succeed off Windows, so these tests pin the
// validation half of the method: the region and index checks must reject bad
// input before anything touches the icon extractor.
func TestGetInstallationIconDataURL_Validation(t *testing.T) {
	testConfig := config.Config{
		"NA": []config.Installation{
			{Name: "v83", Path: "/nonexistent/MapleStory.exe"},
		},
	}
	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	tests := []struct {
		name        string
		region      string
		index       int
		wantErrPart string
	}{
		{"unknown region", "EU", 0, "region 'EU' not found"},
		{"negative index", "NA", -1, "out of range"},
		{"index past end", "NA", 1, "out of range"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dataURL, err := manager.GetInstallationIconDataURL(tc.region, tc.index)
			if err == nil {
				t.Fatalf("GetInstallationIconDataURL(%q, %d) succeeded, want an error", tc.region, tc.index)
			}
			if !strings.Contains(err.Error(), tc.wantErrPart) {
				t.Errorf("error = %q, want it to contain %q", err, tc.wantErrPart)
			}
			if dataURL != "" {
				t.Errorf("dataURL = %q, want empty on error", dataURL)
			}
		})
	}
}

func TestGetInstallationIconDataURL_MissingExecutableNamesTheInstallation(t *testing.T) {
	testConfig := config.Config{
		"NA": []config.Installation{
			{Name: "v83", Path: "/nonexistent/MapleStory.exe"},
		},
	}
	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	_, err := manager.GetInstallationIconDataURL("NA", 0)
	if err == nil {
		t.Fatal("GetInstallationIconDataURL succeeded for a missing executable")
	}
	if !strings.Contains(err.Error(), "v83") {
		t.Errorf("error = %q, want it to name the installation", err)
	}
}
```

`Shutdown()` takes no arguments and returns nothing
(`launcher/manager.go:388`); `defer manager.Shutdown()` is the teardown the
existing tests use.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test -tags=dev ./icons/ ./launcher/ -count=1`
Expected: FAIL to compile — `undefined: GetIconDataURL`,
`manager.GetInstallationIconDataURL undefined`.

- [ ] **Step 3: Add `GetIconDataURL`**

Add to `icons/extractor.go`, immediately after `GetIcon` (imports gain
`encoding/base64`):

```go
// GetIconDataURL returns the installation's 32x32 icon as an RFC 2397 data URL
// suitable for an <img src> inside the webview. A WebView2 document served from
// an app:// origin cannot load an absolute filesystem path, which is why the
// bytes travel inline. At 1-3 KB per 32x32 PNG and tens of installations, the
// total stays well under 100 KB.
func (e *IconExtractor) GetIconDataURL(executablePath, customIconPath string) (string, error) {
	result, err := e.GetIcon(executablePath, customIconPath)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, result.Icon); err != nil {
		return "", fmt.Errorf("failed to encode icon as PNG: %w", err)
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
```

- [ ] **Step 4: Add the launcher method**

Add to `launcher/manager.go`, in the position the deleted
`GetInstallationIconPath` occupied (just before `GetInstallationIcon`):

```go
// GetInstallationIconDataURL returns the installation's icon as a
// data:image/png;base64 URL. Precedence is the extractor's: a configured custom
// icon wins, otherwise the icon embedded in the executable.
func (im *InstallationManager) GetInstallationIconDataURL(region string, installationIndex int) (string, error) {
	im.configLock.RLock()
	defer im.configLock.RUnlock()

	installations, exists := im.config[region]
	if !exists {
		return "", fmt.Errorf("region '%s' not found", region)
	}

	if installationIndex < 0 || installationIndex >= len(installations) {
		return "", fmt.Errorf("installation index %d out of range for region '%s'", installationIndex, region)
	}

	installation := installations[installationIndex]

	dataURL, err := im.iconExtractor.GetIconDataURL(installation.Path, installation.Icon)
	if err != nil {
		return "", fmt.Errorf("failed to get icon for installation '%s': %w", installation.Name, err)
	}

	return dataURL, nil
}
```

- [ ] **Step 5: Add the bound method**

Add to `app.go`, in the position the deleted `GetInstallationIconPath` occupied
(just before `RefreshInstallationIcons`):

```go
// GetInstallationIconDataURL returns the installation's 32x32 icon as an
// RFC 2397 data URL for use as an <img src> in the frontend.
func (a *App) GetInstallationIconDataURL(region string, installationIndex int) (string, error) {
	if a.installationManager == nil {
		return "", fmt.Errorf("installation manager not initialized")
	}

	return a.installationManager.GetInstallationIconDataURL(region, installationIndex)
}
```

- [ ] **Step 6: Run the tests to verify they pass**

Run: `go build ./... && go test -tags=dev -race ./icons/ -count=1 && go test -tags=dev -race ./launcher/ -count=1`
Expected: PASS.

- [ ] **Step 7: Regenerate bindings**

Run: `wails3 generate bindings`
Expected: `frontend/bindings/github.com/Chronicle20/atlas-tray/app/index.ts` (or
the equivalent generated file) exports `GetInstallationIconDataURL` and no longer
exports `GetInstallationIconPath`.

Verify:

```bash
grep -rn "GetInstallationIconDataURL" frontend/bindings/ | head
grep -rn "GetInstallationIconPath" frontend/bindings/ | head
```

Expected: the first prints matches, the second prints nothing.

`frontend/bindings/` is gitignored and regenerated in CI, so this is not
committed — the real verification is Task 6's `npm run build`. If `wails3` is
not on PATH, report that as a blocker rather than hand-editing the generated
files.

- [ ] **Step 8: Commit**

```bash
git add icons/extractor.go icons/extractor_test.go launcher/manager.go launcher/icon_test.go app.go
git commit -m "feat: expose installation icons as data URLs through a bound method"
```

---

### Task 5: The win32 implementation

The only file in the repo that touches win32. It cannot be tested meaningfully
on WSL — the assertions that matter are the CI test on `windows-latest` (proves
the syscall marshalling and struct layouts) and the manual check in Task 7
(proves the icon is *correct*).

Do not vendor the reference in
`docs/tasks/task-001-exe-icon-extraction/reference-win32-extractor.md` as-is. It
has three defects that are corrected below and one structural difference (it
hung its helpers off a receiver): the missing `SelectObject` restore, `fIcon`
declared as `bool` instead of `int32`, and no AND-mask path at all.

**Files:**
- Create: `icons/extractor_windows.go`
- Create: `icons/extractor_windows_test.go`

**Interfaces:**
- Consumes: nothing from other tasks. Must match the signature Task 2 defined:
  `func extractIconImage(executablePath string) (image.Image, error)`.
- Produces: the Windows half of the seam. Returns a **premultiplied-alpha**
  `*image.RGBA` — `ScaleToFit` (Task 1) interpolates premultiplied components and
  documents this as a contract on its input.

- [ ] **Step 1: Write the Windows-tagged test**

Create `icons/extractor_windows_test.go`:

```go
//go:build windows

package icons

import (
	"os"
	"path/filepath"
	"testing"
)

// TestExtractIconImage_RealExecutable is deliberately weak. It proves the
// syscall marshalling and the ICONINFO/BITMAP struct layouts are right, which
// is what a CI runner can prove. It does not prove the icon is the correct one,
// nor that transparency survived — those are on the manual checklist.
func TestExtractIconImage_RealExecutable(t *testing.T) {
	exePath := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	if _, err := os.Stat(exePath); err != nil {
		t.Skipf("explorer.exe not available: %v", err)
	}

	img, err := extractIconImage(exePath)
	if err != nil {
		t.Fatalf("extractIconImage(%q): %v", exePath, err)
	}
	if img == nil {
		t.Fatal("extractIconImage returned a nil image with no error")
	}

	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		t.Fatalf("extracted image is %dx%d", b.Dx(), b.Dy())
	}

	// A wholesale layout error typically yields an all-zero buffer.
	opaque := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
				opaque++
			}
		}
	}
	if opaque == 0 {
		t.Error("every pixel is fully transparent; the bitmap bits or the mask were not read correctly")
	}
}

func TestExtractIconImage_NonexistentFileErrors(t *testing.T) {
	img, err := extractIconImage(filepath.Join(t.TempDir(), "nope.exe"))

	if err == nil {
		t.Fatal("extractIconImage succeeded for a nonexistent file")
	}
	if img != nil {
		t.Errorf("img = %v, want nil", img)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

On WSL this file is not compiled, so run the compile check instead:

Run: `GOOS=windows go vet -tags windows ./icons/`
Expected: FAIL — `undefined: extractIconImage`.

- [ ] **Step 3: Write the Windows implementation**

Create `icons/extractor_windows.go`:

```go
//go:build windows

package icons

import (
	"fmt"
	"image"
	"os"
	"syscall"
	"unsafe"
)

var (
	shell32 = syscall.NewLazyDLL("shell32.dll")
	user32  = syscall.NewLazyDLL("user32.dll")
	gdi32   = syscall.NewLazyDLL("gdi32.dll")

	procExtractIconExW     = shell32.NewProc("ExtractIconExW")
	procDestroyIcon        = user32.NewProc("DestroyIcon")
	procGetIconInfo        = user32.NewProc("GetIconInfo")
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procGetBitmapBits      = gdi32.NewProc("GetBitmapBits")
	procGetObjectW         = gdi32.NewProc("GetObjectW")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
)

// iconInfo mirrors win32 ICONINFO.
//
// fIcon is int32, not bool: win32 BOOL is a 4-byte int32 and the struct is
// filled by the kernel through a pointer. Declaring it bool happens to work on
// amd64 because the following uint32 lands at offset 4 after padding — the same
// class of "compiles and mostly works" API mismatch that cost this repo six
// commits on the tray.
type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

// bitmapInfo mirrors win32 BITMAP.
type bitmapInfo struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     int16
	bmBitsPixel  int16
	bmBits       uintptr
}

// extractIconImage reads the primary icon out of an executable's PE resources
// and returns it as a premultiplied-alpha *image.RGBA. Every icon, bitmap, and
// device context it acquires is released before it returns, on every path — a
// leak here accumulates for the process lifetime of a long-running tray app.
func extractIconImage(executablePath string) (image.Image, error) {
	if _, err := os.Stat(executablePath); err != nil {
		return nil, fmt.Errorf("cannot read executable %q: %w", executablePath, err)
	}

	pathPtr, err := syscall.UTF16PtrFromString(executablePath)
	if err != nil {
		return nil, fmt.Errorf("invalid executable path %q: %w", executablePath, err)
	}

	// Request both sizes in one call so the small icon is available without a
	// second call when the executable has no large icon. Index 0 is the
	// primary icon — what Explorer shows for the default association.
	var largeIcon, smallIcon uintptr
	ret, _, _ := procExtractIconExW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		uintptr(unsafe.Pointer(&largeIcon)),
		uintptr(unsafe.Pointer(&smallIcon)),
		1,
	)
	if largeIcon != 0 {
		defer procDestroyIcon.Call(largeIcon)
	}
	if smallIcon != 0 {
		defer procDestroyIcon.Call(smallIcon)
	}
	if ret == 0 && largeIcon == 0 && smallIcon == 0 {
		return nil, fmt.Errorf("executable contains no icon: %s", executablePath)
	}

	// Prefer the large icon; ScaleToFit brings whichever we get to 32x32.
	hIcon := largeIcon
	if hIcon == 0 {
		hIcon = smallIcon
	}
	if hIcon == 0 {
		return nil, fmt.Errorf("executable contains no icon: %s", executablePath)
	}

	img, err := iconToImage(hIcon)
	if err != nil {
		return nil, fmt.Errorf("failed to convert icon from %q: %w", executablePath, err)
	}

	return img, nil
}

// iconToImage converts an HICON into a premultiplied-alpha RGBA image. The
// handle stays owned by the caller; nothing acquired here escapes.
func iconToImage(hIcon uintptr) (*image.RGBA, error) {
	var info iconInfo
	if ret, _, _ := procGetIconInfo.Call(hIcon, uintptr(unsafe.Pointer(&info))); ret == 0 {
		return nil, fmt.Errorf("GetIconInfo failed")
	}
	// hbmColor is 0 for monochrome icons; DeleteObject(0) is a silent no-op but
	// the guard keeps the intent explicit.
	if info.hbmColor != 0 {
		defer procDeleteObject.Call(info.hbmColor)
	}
	if info.hbmMask != 0 {
		defer procDeleteObject.Call(info.hbmMask)
	}
	if info.hbmColor == 0 {
		return nil, fmt.Errorf("icon has no colour bitmap")
	}

	colorBmp, colorBits, err := readBitmap(info.hbmColor)
	if err != nil {
		return nil, fmt.Errorf("colour bitmap: %w", err)
	}

	width := int(colorBmp.bmWidth)
	height := int(colorBmp.bmHeight)
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("icon bitmap is %dx%d", width, height)
	}

	// Decide where alpha comes from. A 32-bpp icon carries real alpha in the
	// high byte. A 24-bpp or palettised icon (plausible for an older
	// MapleStory build) has a zero fourth byte for every pixel: taking that as
	// alpha yields a fully transparent icon, and forcing 255 yields the black
	// box the masked-out region actually contains. Both are wrong; the AND mask
	// is the answer.
	useMask := colorBmp.bmBitsPixel != 32 || allAlphaZero(colorBits, colorBmp)

	var maskBmp bitmapInfo
	var maskBits []byte
	if useMask {
		if info.hbmMask == 0 {
			return nil, fmt.Errorf("icon needs its AND mask but has none")
		}
		maskBmp, maskBits, err = readBitmap(info.hbmMask)
		if err != nil {
			return nil, fmt.Errorf("mask bitmap: %w", err)
		}
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	colorStride := int(colorBmp.bmWidthBytes)
	bytesPerPixel := int(colorBmp.bmBitsPixel) / 8
	if bytesPerPixel < 3 {
		return nil, fmt.Errorf("unsupported icon colour depth: %d bpp", colorBmp.bmBitsPixel)
	}

	for y := 0; y < height; y++ {
		// GetBitmapBits returns bottom-up rows; bmWidthBytes is the real
		// stride, including GDI's row padding. Computing it from the width
		// instead is the classic way to get a sheared image.
		srcRow := (height - 1 - y) * colorStride
		for x := 0; x < width; x++ {
			si := srcRow + x*bytesPerPixel
			if si+bytesPerPixel > len(colorBits) {
				return nil, fmt.Errorf("colour bitmap is shorter than its declared geometry")
			}

			alpha := byte(0xFF)
			if useMask {
				a, err := maskAlphaAt(maskBits, maskBmp, x, y, height)
				if err != nil {
					return nil, err
				}
				alpha = a
			} else {
				alpha = colorBits[si+3]
			}

			di := img.PixOffset(x, y)
			if useMask {
				// A 24-bpp source is opaque where the mask says opaque, so
				// straight colour is already correct as premultiplied when
				// alpha is 0 or 255 — the only two values an AND mask yields.
				img.Pix[di+0] = colorBits[si+2] // R (source is BGRA)
				img.Pix[di+1] = colorBits[si+1] // G
				img.Pix[di+2] = colorBits[si+0] // B
				img.Pix[di+3] = alpha
				if alpha == 0 {
					// Keep the buffer canonically premultiplied: a transparent
					// pixel has zero colour. Otherwise ScaleToFit would blend
					// the masked-out region's colour into the icon's edges.
					img.Pix[di+0] = 0
					img.Pix[di+1] = 0
					img.Pix[di+2] = 0
				}
			} else {
				img.Pix[di+0] = colorBits[si+2]
				img.Pix[di+1] = colorBits[si+1]
				img.Pix[di+2] = colorBits[si+0]
				img.Pix[di+3] = alpha
			}
		}
	}

	return img, nil
}

// readBitmap returns a bitmap's metadata and its raw bits.
func readBitmap(hbm uintptr) (bitmapInfo, []byte, error) {
	var bmp bitmapInfo
	ret, _, _ := procGetObjectW.Call(hbm, unsafe.Sizeof(bmp), uintptr(unsafe.Pointer(&bmp)))
	if ret == 0 {
		return bmp, nil, fmt.Errorf("GetObjectW failed")
	}

	size := int(bmp.bmWidthBytes) * int(bmp.bmHeight)
	if size <= 0 {
		return bmp, nil, fmt.Errorf("bitmap has no bits (%dx%d, stride %d)", bmp.bmWidth, bmp.bmHeight, bmp.bmWidthBytes)
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC != 0 {
		defer procReleaseDC.Call(0, screenDC)
	}
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC != 0 {
		defer procDeleteDC.Call(memDC)
		prevObj, _, _ := procSelectObject.Call(memDC, hbm)
		if prevObj != 0 {
			// Restoring the DC's previous bitmap is what the reference
			// implementation omitted. Without it, DeleteDC runs with the
			// icon's bitmap still selected and the caller's DeleteObject on
			// that bitmap silently fails — the leak that accumulates over a
			// tray app's lifetime.
			defer procSelectObject.Call(memDC, prevObj)
		}
	}

	bits := make([]byte, size)
	ret, _, _ = procGetBitmapBits.Call(hbm, uintptr(size), uintptr(unsafe.Pointer(&bits[0])))
	if ret == 0 {
		return bmp, nil, fmt.Errorf("GetBitmapBits failed")
	}

	return bmp, bits, nil
}

// allAlphaZero reports whether every fourth byte of a 32-bpp bitmap is zero,
// which means the icon has no real alpha channel despite its depth.
func allAlphaZero(bits []byte, bmp bitmapInfo) bool {
	stride := int(bmp.bmWidthBytes)
	for y := 0; y < int(bmp.bmHeight); y++ {
		row := y * stride
		for x := 0; x < int(bmp.bmWidth); x++ {
			i := row + x*4 + 3
			if i < len(bits) && bits[i] != 0 {
				return false
			}
		}
	}
	return true
}

// maskAlphaAt reads the AND mask bit for a top-down (x, y) and converts it to
// alpha. The mask is a 1-bpp bottom-up bitmap; a set bit means transparent.
func maskAlphaAt(bits []byte, bmp bitmapInfo, x, y, height int) (byte, error) {
	stride := int(bmp.bmWidthBytes)
	// The mask bitmap for an icon is 2*height tall (AND mask then XOR mask) for
	// classic icons, but GetIconInfo hands back a mask whose height matches the
	// icon when a colour bitmap is present. Index from the bottom of the first
	// `height` rows either way.
	row := (height - 1 - y) * stride
	i := row + x/8
	if row < 0 || i >= len(bits) {
		return 0, fmt.Errorf("mask bitmap is shorter than its declared geometry")
	}
	bit := (bits[i] >> uint(7-x%8)) & 1
	return 0xFF - 0xFF*bit, nil
}
```

- [ ] **Step 4: Verify it compiles for Windows**

Run: `GOOS=windows go build -tags=dev ./...`
Expected: success, no output.

Run: `go vet -tags windows ./...`
Expected: no output. In particular, no "possible misuse of unsafe.Pointer".

- [ ] **Step 5: Verify the non-Windows build is still clean**

Run: `go build -tags=dev ./... && go test -tags=dev -race ./icons/ -count=1`
Expected: PASS. `extractor_windows.go` must not be compiled here; if a
`syscall`/`unsafe` error surfaces on Linux, the build tag is wrong.

- [ ] **Step 6: Confirm no win32 leaked into a Linux-compiled file**

Run:

```bash
grep -rln "syscall\|unsafe\." --include='*.go' . | grep -v '_windows' | grep -v '/bindings/'
```

Expected: no `icons/` file in the output.

- [ ] **Step 7: Commit**

```bash
git add icons/extractor_windows.go icons/extractor_windows_test.go
git commit -m "feat(icons): extract executable icons via ExtractIconExW on Windows"
```

---

### Task 6: Render the icon in the UI

**Files:**
- Create: `frontend/src/hooks/useInstallationIcon.ts`
- Modify: `frontend/src/components/InstallationItem.tsx`
- Modify: `frontend/src/components/RegionSection.tsx`
- Modify: `frontend/src/App.tsx`

**Interfaces:**
- Consumes: the generated binding
  `GetInstallationIconDataURL(region: string, installationIndex: number): Promise<string>`
  from `../../bindings/github.com/Chronicle20/atlas-tray/app` (Task 4).
- Produces:
  - `useInstallationIcon(region, index, path, iconPath, refreshToken): string | null`
  - `InstallationItemProps.iconRefreshToken?: number`
  - `RegionSectionProps.iconRefreshToken?: number`

- [ ] **Step 1: Write the hook**

Create `frontend/src/hooks/useInstallationIcon.ts`:

```ts
import { useEffect, useState } from 'react';
import { GetInstallationIconDataURL } from '../../bindings/github.com/Chronicle20/atlas-tray/app';

/**
 * Fetches an installation's icon as a data URL.
 *
 * Returns null while loading and on any failure. The failure is swallowed
 * deliberately: a missing icon is not something the user can action, and one
 * toast per row on a fresh profile would be unusable. It is console.warn'd so
 * it stays visible in devtools.
 *
 * Each row owns its own effect, so one failing entry cannot block another.
 *
 * refreshToken is load-bearing. The natural effect key would be
 * [region, index, path, iconPath], and that is wrong: UploadCustomIcon names
 * the file `${name}_icon.png`, so re-uploading a new PNG for an entry whose
 * name is unchanged writes a different file at the same path. iconPath is
 * byte-identical before and after, the effect never refires, and the row keeps
 * showing the old icon until restart. App.tsx bumps the token in loadConfig(),
 * which runs after every add, edit, and delete.
 */
export function useInstallationIcon(
  region: string,
  index: number,
  path: string,
  iconPath: string,
  refreshToken: number,
): string | null {
  const [dataURL, setDataURL] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;

    setDataURL(null);

    GetInstallationIconDataURL(region, index)
      .then((url) => {
        if (!cancelled) {
          setDataURL(url || null);
        }
      })
      .catch((err) => {
        if (!cancelled) {
          setDataURL(null);
          console.warn(`Failed to load icon for ${region}[${index}]:`, err);
        }
      });

    return () => {
      // Without this, a slow response for a previous key can land after a
      // newer one and overwrite it.
      cancelled = true;
    };
  }, [region, index, path, iconPath, refreshToken]);

  return dataURL;
}
```

- [ ] **Step 2: Render the data URL in `InstallationItem.tsx`**

Change the imports:

```ts
import { Play, Edit3, Trash2, Settings, GripVertical, ImageOff } from 'lucide-react';
import { useInstallationIcon } from '@/hooks/useInstallationIcon';
```

(`@/` resolves to `frontend/src/` — the file already uses it for
`@/components/ui/button`.)

Add the prop to the interface:

```ts
interface InstallationItemProps {
  installation: Installation;
  region: string;
  index: number;
  sortableId?: string;
  isDraggable?: boolean;
  onLaunch: (region: string, installationIndex: number) => void;
  onEdit?: (region: string, installationIndex: number) => void;
  onDelete?: (region: string, installationIndex: number) => void;
  isLaunching?: boolean;
  /** Bumped by App.tsx after any config reload; forces the icon to refetch. */
  iconRefreshToken?: number;
}
```

Add it to the destructured parameters with a default:

```ts
export function InstallationItem({
  installation,
  region,
  index,
  sortableId,
  isDraggable = false,
  onLaunch,
  onEdit,
  onDelete,
  isLaunching = false,
  iconRefreshToken = 0
}: InstallationItemProps) {
  const [imageError, setImageError] = useState(false);

  const iconDataURL = useInstallationIcon(
    region,
    index,
    installation.path,
    installation.icon ?? '',
    iconRefreshToken,
  );
```

Replace the icon block. The old version passed `installation.icon` — a raw
Windows filesystem path — to `<img src>`, which a WebView2 document cannot load
from an `app://` origin, so `onError` fired on every row including the ones with
a working custom PNG:

```tsx
        {/* Installation icon - 32x32 as per specification */}
        <div className="w-8 h-8 bg-primary/10 rounded flex items-center justify-center flex-shrink-0">
          {iconDataURL && !imageError ? (
            <img
              src={iconDataURL}
              alt={`${installation.name} icon`}
              className="w-8 h-8 rounded object-contain"
              onError={handleImageError}
            />
          ) : (
            <ImageOff className="w-4 h-4 text-muted-foreground" />
          )}
        </div>
```

Two changes beyond the source: `object-cover` becomes `object-contain` (the
image is already letterboxed to 32x32 by `ScaleToFit`; `cover` would crop the
padding back off), and the "MS" text glyph becomes a Lucide `ImageOff`. The
`imageError`/`onError` path stays as a second line of defence.

Reset `imageError` when the icon changes, so a row that failed once can recover
after an edit. Add below the hook call:

```ts
  useEffect(() => {
    setImageError(false);
  }, [iconDataURL]);
```

and extend the React import to `import { useState, useEffect } from 'react';`.

- [ ] **Step 3: Thread the token through `RegionSection.tsx`**

Add to `RegionSectionProps`:

```ts
  iconRefreshToken?: number;
```

Add to the destructured parameters (with the other optional props):

```ts
  iconRefreshToken = 0,
```

Add to the `<InstallationItem ... />` element at `frontend/src/components/RegionSection.tsx:134`:

```tsx
                      iconRefreshToken={iconRefreshToken}
```

If the file renders `InstallationItem` in more than one place (a non-draggable
branch), pass the prop at every call site — `grep -n InstallationItem frontend/src/components/RegionSection.tsx`.

- [ ] **Step 4: Own the token in `App.tsx`**

Add the state alongside the others (near `frontend/src/App.tsx:15-17`):

```ts
  // Bumped on every config reload so each row refetches its icon. Necessary
  // because UploadCustomIcon writes `${name}_icon.png`: re-uploading for an
  // unchanged name produces an identical icon path, so nothing in the
  // installation object changes even though the file on disk did.
  const [iconRefreshToken, setIconRefreshToken] = useState(0);
```

Bump it in `loadConfig` (`frontend/src/App.tsx:112`), inside the `try` right
after `setConfig`:

```ts
      const loadedConfig = await GetConfig();
      setConfig(loadedConfig || {});
      setIconRefreshToken((token) => token + 1);
```

Pass it to `RegionSection` (`frontend/src/App.tsx:325`):

```tsx
                  iconRefreshToken={iconRefreshToken}
```

- [ ] **Step 5: Verify no component passes a filesystem path to an img src**

Run:

```bash
grep -rn "installation.icon" frontend/src/
```

Expected: no `<img src={installation.icon}>`. Occurrences inside the Add/Edit
dialogs' upload state are fine; an `<img src>` bound to it is not.

- [ ] **Step 6: Type-check and build**

Run: `cd frontend && npm run build`
Expected: `tsc` passes with no errors, Vite build succeeds. A type error here is
a test failure. If the build reports `GetInstallationIconDataURL` is not
exported, the bindings from Task 4 step 7 were not regenerated.

- [ ] **Step 7: Commit**

```bash
git add frontend/src/hooks/useInstallationIcon.ts frontend/src/components/InstallationItem.tsx frontend/src/components/RegionSection.tsx frontend/src/App.tsx
git commit -m "feat(frontend): render installation icons from data URLs"
```

---

### Task 7: Manual Windows verification and documentation

Green CI means "compiles and unit tests pass". It does not mean the icon
renders. This task is the acceptance gate, and it cannot be completed on WSL.

**Files:**
- Create: `docs/tasks/task-001-exe-icon-extraction/windows-verification.md`
- Modify: `README.md:196-201, 215-218, 11`

**Interfaces:**
- Consumes: everything. Nothing consumes this.

- [ ] **Step 1: Run the full verification suite on WSL**

Run each and capture the actual output:

```bash
go build -tags=dev ./...
go test -tags=dev -race ./icons/ -count=1
go test -tags=dev -race ./launcher/ -count=1
go test -tags=dev -race ./config/ -count=1
go test -tags=dev -race ./validation/ -count=1
go vet -tags linux ./...
go vet -tags windows ./...
gofmt -l .
cd frontend && npm run build
```

Expected: all pass; `gofmt -l .` prints nothing.

- [ ] **Step 2: Update `README.md`**

At `README.md:198-200`, replace:

```markdown
- **Icons**: Custom PNG icons per entry. Extraction of icons from the target
  executable is not implemented yet (`icons/extractor.go` returns a placeholder);
  see the icon-extraction task under `docs/tasks/`.
```

with:

```markdown
- **Icons**: Each entry shows a 32x32 icon — the custom PNG if one is
  configured, otherwise the icon extracted from the target executable via
  `ExtractIconExW`. Extraction is Windows-only; on other platforms the
  extractor returns an error and the row shows a neutral glyph. Extracted
  icons are cached and re-extracted when the executable's mtime or size
  changes.
```

At `README.md:217`, replace:

```markdown
│   └── extractor.go         # Custom icon storage; exe extraction is a placeholder
```

with:

```markdown
│   ├── extractor.go         # Precedence, cache, data-URL framing (platform-neutral)
│   ├── extractor_windows.go # win32 icon extraction (ExtractIconExW)
│   ├── extractor_other.go   # Non-Windows stub; errors rather than fakes
│   └── scale.go             # Aspect-preserving scale to 32x32
```

At `README.md:11`, replace:

```markdown
- **Custom Icons**: Upload a custom PNG icon per installation
```

with:

```markdown
- **Icons**: The executable's own icon on each row, or a custom PNG you upload
```

- [ ] **Step 3: Perform the manual Windows check**

Build and run on a real Windows machine (`task build`, then launch the produced
binary). Work through every item; a failure here blocks the task regardless of
CI.

1. **Real icon renders.** A row pointing at a real MapleStory client shows that
   client's icon, not a glyph and not a generic one.
2. **Transparency has no black box.** Use an *older* client (the 24-bpp /
   palettised case, design §2.3) — **not `notepad.exe`**, which is 32-bpp and
   exercises the easy path. The transparent corners of the icon must show the
   row background, not black.
3. **Missing executable.** Rename or delete a configured executable, restart,
   and confirm the row shows the `ImageOff` glyph and that **no toast appears**
   — not one, and not one per row.
4. **Custom PNG overrides.** Upload a custom PNG for an entry that has a working
   extracted icon; the row must switch to the custom PNG.
5. **Same-name re-upload refreshes without restart.** Upload a *different* PNG
   for the same entry without changing the entry's name. The row must change
   immediately. This is the case `refreshToken` exists for.
6. **Cache survives a restart.** Close and reopen the app; icons appear without
   a visible extraction delay.
7. **No handle leak.** Open Task Manager → Details → add the **GDI objects** and
   **User objects** columns for the app. Note both counts, click Refresh in the
   UI twenty times, and note them again. The counts must return to roughly the
   starting value, not climb monotonically.

- [ ] **Step 4: Record the results**

Create `docs/tasks/task-001-exe-icon-extraction/windows-verification.md` with the
Windows build/version, the client(s) tested, and a PASS/FAIL line per numbered
item above, each with what was actually observed. For any FAIL, record the
symptom and file it as an open finding rather than marking the task done.

- [ ] **Step 5: Commit**

```bash
git add README.md docs/tasks/task-001-exe-icon-extraction/windows-verification.md
git commit -m "docs(task-001): reinstate icon claims and record the Windows check"
```

---

## Acceptance Criteria Traceability

Every checkbox in PRD §10, mapped to the task that satisfies it:

| PRD acceptance criterion | Task |
|---|---|
| `extractor_windows.go` exists, `//go:build windows`, uses `ExtractIconExW`, releases all handles | 5 |
| `extractor_other.go` exists, `//go:build !windows`, errors without an image | 2 |
| `createPlaceholderIcon` / `ExtractIconFromPE` / `readPEResources` gone, no unused imports or dead constants | 2 (verified by step 7's grep) |
| `extractFromExecutable` errors for nonexistent, non-PE, icon-less, and non-Windows | 2 (nonexistent, non-Windows), 5 (non-PE, icon-less) |
| Unreadable custom icon errors and names the path | 2 |
| SHA-256 cache filenames; mtime/size change is a miss | 3 |
| `GetInstallationIconDataURL` bound, returns a decodable 32x32 PNG data URL, distinct error per case | 4 |
| `GetInstallationIconPath` gone from `App` and `InstallationManager` | 2 |
| `InstallationItem.tsx` renders the data URL; no filesystem path in any `<img src>` | 6 (verified by step 5's grep) |
| Failed icon shows a glyph and raises no toast | 6 (hook swallows), 7 (manual item 3) |
| Custom PNG overrides the extracted icon | 2 (precedence), 7 (manual item 4) |
| Custom icon upload updates the row without a restart | 6 (`refreshToken`), 7 (manual item 5) |
| `-race` tests pass on WSL; `npm run build` type-checks | 7 step 1 |
| Bindings regenerated; frontend builds against them | 4 step 7, 6 step 6 |
| Manual Windows check completed and recorded | 7 |
| README icon claims updated | 7 |
