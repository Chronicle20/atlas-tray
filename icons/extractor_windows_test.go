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
