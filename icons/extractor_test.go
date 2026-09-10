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
