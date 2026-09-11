//go:build windows

package icons

import (
	"os"
	"path/filepath"
	"strings"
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

// TestExtractIconImage_NonPEFileErrors covers a file that exists and is named
// like an executable but contains no PE resources at all. It must fail rather
// than hand back a blank or garbage bitmap — a nil error here would let the
// cache persist that garbage to disk as a PNG.
func TestExtractIconImage_NonPEFileErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "NotReallyAnExecutable.exe")
	if err := os.WriteFile(path, []byte("this is plain text, not a PE binary"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	img, err := extractIconImage(path)

	if err == nil {
		t.Fatal("extractIconImage succeeded for a file that is not a PE binary")
	}
	if img != nil {
		t.Errorf("img = %v, want nil", img)
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error %q should name the offending path %q", err, path)
	}
}

// TestExtractIconImage_SystemExecutablesAreErrorOrRealIcon walks a handful of
// stock Windows executables, some of which are console tools that may carry no
// icon resource. Whichever way each one goes, the outcome must be
// distinguishable: an error with no image, or an image with at least one
// non-transparent pixel. "Succeeded with a blank bitmap" is the failure this
// package previously shipped, and it is the one thing this test forbids.
func TestExtractIconImage_SystemExecutablesAreErrorOrRealIcon(t *testing.T) {
	system32 := filepath.Join(os.Getenv("SystemRoot"), "System32")
	for _, name := range []string{"notepad.exe", "cmd.exe", "where.exe", "ping.exe", "tasklist.exe"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(system32, name)
			if _, statErr := os.Stat(path); statErr != nil {
				t.Skipf("%s not available: %v", name, statErr)
			}

			img, err := extractIconImage(path)

			if err != nil {
				if img != nil {
					t.Errorf("extractIconImage returned both an image and error %v", err)
				}
				t.Logf("no icon extracted (acceptable for an icon-less executable): %v", err)
				return
			}
			if img == nil {
				t.Fatal("extractIconImage returned a nil image with a nil error")
			}

			b := img.Bounds()
			if b.Dx() <= 0 || b.Dy() <= 0 {
				t.Fatalf("extracted image is %dx%d", b.Dx(), b.Dy())
			}
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
						return
					}
				}
			}
			t.Error("extraction reported success but every pixel is fully transparent")
		})
	}
}

// bgraBitmap builds a bitmapInfo and buffer for a 32-bpp BGRA bitmap from rows
// given top-down, with `pad` extra stride bytes per row so the tests also
// exercise the bmWidthBytes-vs-width distinction. `rows[0]` is written to the
// buffer's first scanline, which is exactly the convention under test.
func bgraBitmap(width, height, pad int, rows [][4]byte) (bitmapInfo, []byte) {
	stride := width*4 + pad
	bmp := bitmapInfo{
		bmWidth:      int32(width),
		bmHeight:     int32(height),
		bmWidthBytes: int32(stride),
		bmPlanes:     1,
		bmBitsPixel:  32,
	}
	bits := make([]byte, stride*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			px := rows[y]
			copy(bits[y*stride+x*4:], px[:])
		}
	}
	return bmp, bits
}

// TestDecodeIconBitmaps_RowsAreTopDown is the regression lock on this file's
// row orientation. The two rows are deliberately different colours, so reading
// the buffer bottom-up - which is what shipped, and what rendered every
// installation icon upside down - swaps them and fails the test. A test using
// a vertically symmetric image would pass under either indexing and prove
// nothing.
func TestDecodeIconBitmaps_RowsAreTopDown(t *testing.T) {
	// BGRA, opaque. Top row red, bottom row blue.
	red := [4]byte{0x00, 0x00, 0xFF, 0xFF}
	blue := [4]byte{0xFF, 0x00, 0x00, 0xFF}
	bmp, bits := bgraBitmap(2, 2, 4, [][4]byte{red, blue})

	img, err := decodeIconBitmaps(bmp, bits, bitmapInfo{}, nil, false)
	if err != nil {
		t.Fatalf("decodeIconBitmaps: %v", err)
	}

	for x := 0; x < 2; x++ {
		if got := img.RGBAAt(x, 0); got.R != 0xFF || got.B != 0x00 {
			t.Errorf("top row at x=%d is %v; want red - rows are being read bottom-up", x, got)
		}
		if got := img.RGBAAt(x, 1); got.B != 0xFF || got.R != 0x00 {
			t.Errorf("bottom row at x=%d is %v; want blue - rows are being read bottom-up", x, got)
		}
	}
}

// TestDecodeIconBitmaps_MaskIsTopDown pins the AND mask to the same
// orientation as the colour bitmap. A mask read in the opposite direction
// would knock out the wrong half of the icon - a subtler failure than a
// mirrored image, since the colours stay put.
func TestDecodeIconBitmaps_MaskIsTopDown(t *testing.T) {
	// A 24-bpp colour bitmap forces the AND-mask path (see useMask in
	// iconToImage); every pixel is the same colour so only alpha can vary.
	colorBmp := bitmapInfo{bmWidth: 2, bmHeight: 2, bmWidthBytes: 8, bmPlanes: 1, bmBitsPixel: 24}
	colorBits := make([]byte, 16)
	for i := range colorBits {
		colorBits[i] = 0x80
	}

	// 1-bpp mask, DWORD-aligned stride. A set bit means transparent, so the
	// top row is transparent and the bottom row opaque.
	maskBmp := bitmapInfo{bmWidth: 2, bmHeight: 2, bmWidthBytes: 4, bmPlanes: 1, bmBitsPixel: 1}
	maskBits := make([]byte, 8)
	maskBits[0] = 0xC0 // row 0: both pixels' high bits set

	img, err := decodeIconBitmaps(colorBmp, colorBits, maskBmp, maskBits, true)
	if err != nil {
		t.Fatalf("decodeIconBitmaps: %v", err)
	}

	for x := 0; x < 2; x++ {
		if got := img.RGBAAt(x, 0).A; got != 0x00 {
			t.Errorf("top row alpha at x=%d is %d; want 0 - the mask is being read bottom-up", x, got)
		}
		if got := img.RGBAAt(x, 1).A; got != 0xFF {
			t.Errorf("bottom row alpha at x=%d is %d; want 255 - the mask is being read bottom-up", x, got)
		}
	}
}
