# Reference: win32 icon extraction from `feature/initial-wails-setup`

Verbatim copy of `internal/icon/extractor_windows.go` at commit `5e95959` on the
abandoned `feature/initial-wails-setup` branch, preserved here so that branch can
be deleted. It is the source for FR-1. Do not vendor it as-is: the package name,
receiver type (`*Extractor` vs `*IconExtractor`), and 32x32 scaling contract all
differ from `icons/`, and it was never build-verified on Windows CI.

```go
//go:build windows
// +build windows

package icon

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	shell32            = syscall.NewLazyDLL("shell32.dll")
	user32             = syscall.NewLazyDLL("user32.dll")
	gdi32              = syscall.NewLazyDLL("gdi32.dll")
	extractIconExW     = shell32.NewProc("ExtractIconExW")
	destroyIcon        = user32.NewProc("DestroyIcon")
	getIconInfo        = user32.NewProc("GetIconInfo")
	getDC              = user32.NewProc("GetDC")
	releaseDC          = user32.NewProc("ReleaseDC")
	createCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	deleteDC           = gdi32.NewProc("DeleteDC")
	selectObject       = gdi32.NewProc("SelectObject")
	getBitmapBits      = gdi32.NewProc("GetBitmapBits")
	getObjectW         = gdi32.NewProc("GetObjectW")
	deleteObject       = gdi32.NewProc("DeleteObject")
)

type ICONINFO struct {
	fIcon    bool
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type BITMAP struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     int16
	bmBitsPixel  int16
	bmBits       uintptr
}

// extractIconFromExe extracts the first large icon from an executable using Windows API
func (e *Extractor) extractIconFromExe(executablePath string) (uintptr, error) {
	// Convert path to UTF-16
	pathPtr, err := syscall.UTF16PtrFromString(executablePath)
	if err != nil {
		return 0, err
	}

	var largeIcon uintptr

	// Extract the first large icon (32x32)
	ret, _, _ := extractIconExW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0, // Icon index
		uintptr(unsafe.Pointer(&largeIcon)),
		0, // No small icon
		1, // Extract 1 icon
	)

	if ret == 0 || largeIcon == 0 {
		return 0, fmt.Errorf("no icons found in executable")
	}

	return largeIcon, nil
}

// destroyIcon releases Windows icon resources
func (e *Extractor) destroyIcon(hIcon uintptr) {
	if hIcon != 0 {
		destroyIcon.Call(hIcon)
	}
}

// iconToImage converts a Windows icon handle to a Go image
func (e *Extractor) iconToImage(hIcon uintptr) (image.Image, error) {
	// Get icon info
	var iconInfo ICONINFO
	ret, _, _ := getIconInfo.Call(hIcon, uintptr(unsafe.Pointer(&iconInfo)))
	if ret == 0 {
		return nil, fmt.Errorf("failed to get icon info")
	}
	defer deleteObject.Call(iconInfo.hbmColor)
	defer deleteObject.Call(iconInfo.hbmMask)

	// Get bitmap info for the color bitmap
	var bitmap BITMAP
	ret, _, _ = getObjectW.Call(iconInfo.hbmColor, unsafe.Sizeof(bitmap), uintptr(unsafe.Pointer(&bitmap)))
	if ret == 0 {
		return nil, fmt.Errorf("failed to get bitmap info")
	}

	width := int(bitmap.bmWidth)
	height := int(bitmap.bmHeight)

	// Create device contexts
	screenDC, _, _ := getDC.Call(0)
	defer releaseDC.Call(0, screenDC)

	memDC, _, _ := createCompatibleDC.Call(screenDC)
	defer deleteDC.Call(memDC)

	// Select the color bitmap into the memory DC
	selectObject.Call(memDC, iconInfo.hbmColor)

	// Calculate buffer size (32 bits per pixel)
	bufferSize := width * height * 4
	buffer := make([]byte, bufferSize)

	// Get bitmap bits
	ret, _, _ = getBitmapBits.Call(iconInfo.hbmColor, uintptr(bufferSize), uintptr(unsafe.Pointer(&buffer[0])))
	if ret == 0 {
		return nil, fmt.Errorf("failed to get bitmap bits")
	}

	// Create RGBA image
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	// Convert BGRA to RGBA and flip vertically (Windows bitmaps are bottom-up)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			srcIdx := ((height-1-y)*width + x) * 4
			dstIdx := (y*width + x) * 4

			// Convert BGRA to RGBA
			img.Pix[dstIdx+0] = buffer[srcIdx+2] // R
			img.Pix[dstIdx+1] = buffer[srcIdx+1] // G
			img.Pix[dstIdx+2] = buffer[srcIdx+0] // B
			img.Pix[dstIdx+3] = buffer[srcIdx+3] // A
		}
	}

	return img, nil
}

// saveImageAsPNG saves an image as a PNG file
func (e *Extractor) saveImageAsPNG(img image.Image, outputPath string) error {
	file, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer file.Close()

	return png.Encode(file, img)
}

// createCacheDir creates a cache directory for extracted icons
func (e *Extractor) createCacheDir() (string, error) {
	// Use system temp directory
	cacheDir := filepath.Join(os.TempDir(), "atlas-tray-icons")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return "", err
	}
	return cacheDir, nil
}

// ExtractFromExecutable extracts an icon from a Windows executable
// Returns the path to the extracted icon file, or an error
func (e *Extractor) extractFromExecutableWindows(executablePath string) (string, error) {
	// Verify the executable exists
	if _, err := os.Stat(executablePath); os.IsNotExist(err) {
		return "", fmt.Errorf("executable not found: %s", executablePath)
	}

	// Create cache directory for extracted icons
	cacheDir, err := e.createCacheDir()
	if err != nil {
		return "", fmt.Errorf("failed to create cache directory: %v", err)
	}

	// Generate output path for the extracted icon
	executableName := filepath.Base(executablePath)
	outputPath := filepath.Join(cacheDir, fmt.Sprintf("%s.png", executableName))

	// Check if icon already exists in cache
	if _, err := os.Stat(outputPath); err == nil {
		return outputPath, nil
	}

	// Extract the icon using Windows API
	icon, err := e.extractIconFromExe(executablePath)
	if err != nil {
		return "", fmt.Errorf("failed to extract icon: %v", err)
	}
	defer e.destroyIcon(icon)

	// Convert icon to image and save as PNG
	img, err := e.iconToImage(icon)
	if err != nil {
		return "", fmt.Errorf("failed to convert icon to image: %v", err)
	}

	// Save the image as PNG
	err = e.saveImageAsPNG(img, outputPath)
	if err != nil {
		return "", fmt.Errorf("failed to save icon as PNG: %v", err)
	}

	return outputPath, nil
}
```
