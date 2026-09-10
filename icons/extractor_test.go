package icons

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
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

func TestGetCustomIconsDir(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache")
	extractor := NewIconExtractor(cacheDir)

	want := filepath.Join(filepath.Dir(cacheDir), "custom-icons")
	if got := extractor.GetCustomIconsDir(); got != want {
		t.Errorf("GetCustomIconsDir() = %s, want %s", got, want)
	}
}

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

func TestCheckIconBounds(t *testing.T) {
	tests := []struct {
		name    string
		img     image.Image
		wantErr bool
	}{
		{name: "nil image", img: nil, wantErr: true},
		{name: "zero by zero", img: image.NewRGBA(image.Rect(0, 0, 0, 0)), wantErr: true},
		{name: "zero width", img: image.NewRGBA(image.Rect(0, 0, 0, 32)), wantErr: true},
		{name: "zero height", img: image.NewRGBA(image.Rect(0, 0, 32, 0)), wantErr: true},
		{name: "single pixel", img: image.NewRGBA(image.Rect(0, 0, 1, 1))},
		{name: "offset origin", img: image.NewRGBA(image.Rect(7, 9, 15, 21))},
		{name: "square", img: image.NewRGBA(image.Rect(0, 0, 48, 48))},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := checkIconBounds(tc.img)
			if tc.wantErr && err == nil {
				t.Fatalf("checkIconBounds(%v) = nil, want an error", tc.img)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("checkIconBounds(%v) = %v, want nil", tc.img, err)
			}
			if tc.wantErr && !errors.Is(err, errDegenerateIcon) {
				t.Errorf("error %v does not wrap errDegenerateIcon", err)
			}
		})
	}
}

// TestGetIcon_DegenerateExtractedIconErrorsAndIsNotCached is the reachability
// test for the guard between the platform seam and ScaleToFit. Without it,
// ScaleToFit answers an empty source with a fully transparent 32x32 image and
// no error, which extractFromExecutable would PNG-encode into the cache — a
// blank icon that then looks like a successful extraction for the life of the
// executable's mtime.
func TestGetIcon_DegenerateExtractedIconErrorsAndIsNotCached(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	extractor := NewIconExtractor(cacheDir)
	extract, _ := countingExtract(image.NewRGBA(image.Rect(0, 0, 0, 0)), nil)
	extractor.extract = extract

	result, err := extractor.GetIcon(exePath, "")
	if err == nil {
		t.Fatal("GetIcon succeeded for an empty extracted icon; a blank image must not pass as a working extraction")
	}
	if result != nil {
		t.Errorf("result = %+v, want nil", result)
	}
	if !strings.Contains(err.Error(), exePath) {
		t.Errorf("error %q does not name the executable path %q", err, exePath)
	}

	entries, globErr := filepath.Glob(filepath.Join(cacheDir, "*"))
	if globErr != nil {
		t.Fatalf("Glob: %v", globErr)
	}
	if len(entries) != 0 {
		t.Errorf("cache contains %v, want nothing written for a degenerate icon", entries)
	}
}

// TestExtractFromExecutable_WrongSizedCacheEntryIsAMiss covers the cache-hit
// bounds check: ExtractorResult.Size claims 32x32, so an entry that is not
// 32x32 must be discarded and re-extracted rather than returned under a size it
// does not have.
func TestExtractFromExecutable_WrongSizedCacheEntryIsAMiss(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	info, err := os.Stat(exePath)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	absPath, err := filepath.Abs(filepath.Clean(exePath))
	if err != nil {
		t.Fatalf("Abs: %v", err)
	}
	cachePath := filepath.Join(cacheDir, cacheFileName(absPath, info))
	writePNG(t, cachePath, solidRGBA(16, 16, color.RGBA{R: 1, G: 2, B: 3, A: 255}))

	extractor := NewIconExtractor(cacheDir)
	extract, calls := countingExtract(solidRGBA(48, 48, color.RGBA{R: 200, G: 100, B: 50, A: 255}), nil)
	extractor.extract = extract

	result, err := extractor.GetIcon(exePath, "")
	if err != nil {
		t.Fatalf("GetIcon: %v", err)
	}
	if *calls != 1 {
		t.Errorf("extract called %d times, want 1 (a wrong-sized cache entry must be treated as a miss)", *calls)
	}
	if b := result.Icon.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("icon is %dx%d, want 32x32", b.Dx(), b.Dy())
	}
}

// cachePathFor mirrors the cache-name derivation for an executable that exists
// on disk, so a test can plant an entry exactly where the lookup will look.
func cachePathFor(t *testing.T, cacheDir, exePath string) (absPath, cachePath string) {
	t.Helper()
	info, err := os.Stat(exePath)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	absPath, err = filepath.Abs(filepath.Clean(exePath))
	if err != nil {
		t.Fatalf("Abs: %v", err)
	}
	return absPath, filepath.Join(cacheDir, cacheFileName(absPath, info))
}

// closeFailingFile writes through to a real file but reports a failure at
// Close, which is how a full disk, a quota, or a writeback error reaches a
// process that never checked Close's error.
type closeFailingFile struct {
	*os.File
	closed *bool
}

func (f closeFailingFile) Close() error {
	*f.closed = true
	_ = f.File.Close()
	return errors.New("simulated close failure: no space left on device")
}

// TestExtractFromExecutable_CacheCloseFailureKeepsPreviousEntry covers the
// close-failure branch of the cache write. Close is where a buffered flush
// failure is reported, so discarding its error reports a truncated write as a
// successful one — and the caller then prunes the executable's other cache
// entries in favour of that truncated file.
func TestExtractFromExecutable_CacheCloseFailureKeepsPreviousEntry(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	absPath, cachePath := cachePathFor(t, cacheDir, exePath)

	// A cache entry from an earlier mtime/size of the same executable. It is
	// what the prune step deletes, so it is how a test observes whether the
	// failed write was treated as a success.
	previousPath := filepath.Join(cacheDir, fmt.Sprintf("icon_%s_1_1.png", cacheKey(absPath)))
	writePNG(t, previousPath, solidRGBA(32, 32, color.RGBA{R: 10, G: 20, B: 30, A: 255}))

	extractor := NewIconExtractor(cacheDir)
	extract, calls := countingExtract(solidRGBA(48, 48, color.RGBA{R: 200, G: 100, B: 50, A: 255}), nil)
	extractor.extract = extract
	closed := false
	extractor.createCacheFile = func(path string) (io.WriteCloser, error) {
		f, err := os.Create(path)
		if err != nil {
			return nil, err
		}
		return closeFailingFile{File: f, closed: &closed}, nil
	}

	result, err := extractor.GetIcon(exePath, "")
	if err != nil {
		t.Fatalf("GetIcon: %v (a cache write failure must not fail the extraction)", err)
	}
	if *calls != 1 {
		t.Errorf("extract called %d times, want 1", *calls)
	}
	if b := result.Icon.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("icon is %dx%d, want 32x32", b.Dx(), b.Dy())
	}
	if !closed {
		t.Error("cache file was never closed")
	}
	if _, statErr := os.Stat(previousPath); statErr != nil {
		t.Errorf("previous cache entry %q was pruned after a failed write: %v", previousPath, statErr)
	}
	if _, statErr := os.Stat(cachePath); statErr != nil {
		t.Errorf("Stat on the attempted cache entry: %v", statErr)
	}
}

// TestExtractFromExecutable_CorruptCacheEntryIsAMiss covers the cache-read
// error branch: an entry that exists but cannot be decoded — truncated by an
// interrupted write, or clobbered by something else sharing the directory — is
// a miss that re-extracts, never a substitute image handed back as an icon.
func TestExtractFromExecutable_CorruptCacheEntryIsAMiss(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	exePath := filepath.Join(dir, "MapleStory.exe")
	writeExecutable(t, exePath, "MZ")

	_, cachePath := cachePathFor(t, cacheDir, exePath)

	// A PNG cut short of its IEND chunk: a plausible file with a valid header
	// that png.Decode refuses.
	var valid bytes.Buffer
	if err := png.Encode(&valid, solidRGBA(32, 32, color.RGBA{R: 9, G: 9, B: 9, A: 255})); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	truncated := valid.Bytes()[:valid.Len()/2]
	if err := os.WriteFile(cachePath, truncated, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	extractor := NewIconExtractor(cacheDir)
	extract, calls := countingExtract(solidRGBA(48, 48, color.RGBA{R: 200, G: 100, B: 50, A: 255}), nil)
	extractor.extract = extract

	result, err := extractor.GetIcon(exePath, "")
	if err != nil {
		t.Fatalf("GetIcon: %v", err)
	}
	if *calls != 1 {
		t.Errorf("extract called %d times, want 1 (a corrupt cache entry must be treated as a miss)", *calls)
	}
	if b := result.Icon.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("icon is %dx%d, want 32x32", b.Dx(), b.Dy())
	}

	// The corrupt entry must have been replaced, not left to force a fresh
	// extraction on every subsequent call.
	rewritten, err := extractor.loadCachedIcon(cachePath)
	if err != nil {
		t.Fatalf("cache entry is still undecodable after re-extraction: %v", err)
	}
	if b := rewritten.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("rewritten cache entry is %dx%d, want 32x32", b.Dx(), b.Dy())
	}
}

// TestSaveIconToCache_NilSeamFallsBackToDisk covers the guard on the
// cache-write seam. A zero-value IconExtractor is not a supported
// construction, but this path runs under a tray callback, where a nil
// dereference would kill the process with no visible error.
func TestSaveIconToCache_NilSeamFallsBackToDisk(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache")
	extractor := &IconExtractor{cacheDir: cacheDir}
	cachePath := filepath.Join(cacheDir, "icon_deadbeef_1_1.png")

	if err := extractor.saveIconToCache(solidRGBA(32, 32, color.RGBA{R: 1, A: 255}), cachePath); err != nil {
		t.Fatalf("saveIconToCache with a nil seam: %v", err)
	}
	if _, err := extractor.loadCachedIcon(cachePath); err != nil {
		t.Fatalf("cache entry did not decode: %v", err)
	}
}
