//go:build windows

package icons

import (
	"fmt"
	"image"
	"os"
	"runtime"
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
//
// Any failure returns an error and no image. A file that is not a PE binary, or
// a PE binary with no icon resource, is a failure: this function never
// substitutes a synthetic image for one it could not read.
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
	// The path buffer is only reachable through a uintptr for the duration of
	// the call; keep it alive until the callee has finished reading it.
	runtime.KeepAlive(pathPtr)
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

	colorStride := int(colorBmp.bmWidthBytes)
	bytesPerPixel := int(colorBmp.bmBitsPixel) / 8
	if bytesPerPixel < 3 {
		return nil, fmt.Errorf("unsupported icon colour depth: %d bpp", colorBmp.bmBitsPixel)
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		// GetBitmapBits returns bottom-up rows; bmWidthBytes is the real
		// stride, including GDI's row padding. Computing it from the width
		// instead is the classic way to get a sheared image.
		srcRow := (height - 1 - y) * colorStride
		for x := 0; x < width; x++ {
			si := srcRow + x*bytesPerPixel
			if si < 0 || si+bytesPerPixel > len(colorBits) {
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
			// The source is BGRA in memory.
			img.Pix[di+0] = colorBits[si+2] // R
			img.Pix[di+1] = colorBits[si+1] // G
			img.Pix[di+2] = colorBits[si+0] // B
			img.Pix[di+3] = alpha
			if useMask && alpha == 0 {
				// A masked source is opaque where the mask says opaque, so the
				// straight colour is already correct as premultiplied for the
				// only two alpha values an AND mask yields. Where it says
				// transparent, zero the colour so the buffer stays canonically
				// premultiplied: otherwise ScaleToFit would blend the
				// masked-out region's colour into the icon's edges.
				img.Pix[di+0] = 0
				img.Pix[di+1] = 0
				img.Pix[di+2] = 0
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
			// tray app's lifetime. Deferred after DeleteDC so it runs first.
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
