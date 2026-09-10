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
// Input contract: src must carry premultiplied alpha. Interpolation runs on
// premultiplied components — color.Color.RGBA() returns them premultiplied and
// image.RGBA stores them premultiplied, so a conforming source needs no
// conversion at either end. Feeding straight (non-premultiplied) components
// through would blend the colour of fully transparent pixels into their
// neighbours, producing a dark halo around icons whose transparent pixels are
// black — the same visual symptom as a broken AND mask, from a different cause.
//
// The win32 extraction path satisfies the contract before it calls here: a
// 32-bpp icon colour bitmap holds straight alpha, so extractIconImage
// premultiplies every component as it converts (see premultiply in
// extractor_windows.go), and its AND-mask path produces only alpha 0 or 255,
// for which that conversion is exactly zero or the identity.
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
