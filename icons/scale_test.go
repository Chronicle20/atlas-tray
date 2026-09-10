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

// TestScaleToFit_PremultipliedBlendAtPartialCoverageBoundary is the
// discriminating test for premultiplied-alpha *interpolation weighting*,
// which TestScaleToFit_NoDarkHaloFromTransparentPixels cannot exercise: that
// test uses an exact 2x downscale with the alpha seam at an even source
// coordinate, so every destination pixel samples a window that is either
// wholly opaque or wholly transparent (bilinear weight 0 or 1) and never
// straddles the boundary. A bug that unpremultiplies each source sample,
// interpolates the straight RGB and alpha components separately, and then
// re-premultiplies using the interpolated alpha would still pass that test
// (0^2 == 0 and 1^2 == 1) but produces R < A at any destination pixel whose
// sample window genuinely straddles the boundary at a fractional weight
// (R ends up scaled by w^2 instead of w, while A is scaled by w).
//
// A 33-source to 32-target scale (ratio 32/33) is non-integer, so at least
// one destination column's sample window straddles the opaque/transparent
// seam at a fractional coverage weight rather than landing exactly on a
// source pixel boundary.
func TestScaleToFit_PremultipliedBlendAtPartialCoverageBoundary(t *testing.T) {
	const srcSize = 33
	const seam = 16 // x < seam is opaque white; x >= seam is transparent black
	src := image.NewRGBA(image.Rect(0, 0, srcSize, srcSize))
	for y := 0; y < srcSize; y++ {
		for x := 0; x < srcSize; x++ {
			if x < seam {
				src.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				src.SetRGBA(x, y, color.RGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}

	dst := ScaleToFit(src, 32)

	straddled := false
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			p := dst.RGBAAt(x, y)
			if p.A > 0 && p.A < 255 {
				straddled = true
			}
			if p.R != p.A {
				t.Fatalf("pixel (%d,%d) = %+v: R != A at a partial-coverage sample, so interpolation is not blending premultiplied components", x, y, p)
			}
		}
	}
	if !straddled {
		t.Fatalf("no destination pixel sampled a partial-coverage window (all alphas were 0 or 255); fixture does not exercise fractional blend weights")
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
