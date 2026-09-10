package icons

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// IconSize represents the dimensions of an icon
type IconSize struct {
	Width  int
	Height int
}

// Standard icon sizes
var (
	IconSize16x16   = IconSize{Width: 16, Height: 16}
	IconSize32x32   = IconSize{Width: 32, Height: 32}
	IconSize48x48   = IconSize{Width: 48, Height: 48}
	IconSize64x64   = IconSize{Width: 64, Height: 64}
	IconSize128x128 = IconSize{Width: 128, Height: 128}
)

// ExtractorResult represents the result of icon extraction
type ExtractorResult struct {
	Icon         image.Image // The extracted icon image
	Size         IconSize    // The size of the icon
	OriginalPath string      // Path to the original executable
	CustomIcon   string      // Path to custom icon if used instead
}

// IconExtractor handles icon extraction from Windows executables
type IconExtractor struct {
	cacheDir       string // Directory to cache extracted icons
	customIconsDir string // Directory to store custom uploaded icons

	// extract is the platform seam: on Windows it reads the icon out of the
	// PE via win32, elsewhere it returns an error. It is a field rather than a
	// direct call so that the platform-neutral logic above it — precedence,
	// scaling, caching — is testable on a machine that has no win32.
	extract func(string) (image.Image, error)

	// createCacheFile is the cache-write seam, defaulting to os.Create. It is a
	// field so that a test can reach the close-failure branch of
	// saveIconToCache: a write that only fails when the file is closed (a full
	// disk, a quota, a writeback error surfaced at close) cannot be provoked
	// portably from a temp directory, and that branch decides whether the
	// previously cached entry is pruned.
	createCacheFile func(string) (io.WriteCloser, error)
}

// NewIconExtractor creates a new icon extractor with the specified cache directory
func NewIconExtractor(cacheDir string) *IconExtractor {
	customIconsDir := filepath.Join(filepath.Dir(cacheDir), "custom-icons")
	return &IconExtractor{
		cacheDir:        cacheDir,
		customIconsDir:  customIconsDir,
		extract:         extractIconImage,
		createCacheFile: createCacheFileOnDisk,
	}
}

// createCacheFileOnDisk is the production implementation of the cache-write
// seam.
func createCacheFileOnDisk(path string) (io.WriteCloser, error) {
	return os.Create(path)
}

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
		if err := checkIconBounds(icon); err != nil {
			return nil, fmt.Errorf("custom icon %q is unusable: %w", customIconPath, err)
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

// errDegenerateIcon marks an image that carries no pixels — a nil image, or one
// whose bounds are empty on either axis.
var errDegenerateIcon = errors.New("icon has no pixels")

// checkIconBounds rejects an image that ScaleToFit cannot meaningfully scale.
//
// ScaleToFit answers a degenerate source with a fully transparent target and no
// error, because it is a geometry helper with no view on policy. The policy
// lives here: the extractor is what PNG-encodes the result into the on-disk
// cache and hands it to the frontend, so an empty icon must be refused before
// it can be written anywhere. A transparent 32x32 PNG in the cache is
// indistinguishable from a working extraction and would be served for the life
// of the executable's mtime.
func checkIconBounds(img image.Image) error {
	if img == nil {
		return fmt.Errorf("%w: no image was produced", errDegenerateIcon)
	}
	if b := img.Bounds(); b.Dx() <= 0 || b.Dy() <= 0 {
		return fmt.Errorf("%w: bounds are %dx%d", errDegenerateIcon, b.Dx(), b.Dy())
	}
	return nil
}

// loadCustomIcon loads a custom icon from a file path
func (e *IconExtractor) loadCustomIcon(iconPath string) (image.Image, error) {
	file, err := os.Open(iconPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open custom icon: %w", err)
	}
	defer file.Close()

	// Try to decode as PNG first
	if filepath.Ext(iconPath) == ".png" {
		img, err := png.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("failed to decode PNG icon: %w", err)
		}
		return img, nil
	}

	// Try generic image decode for other formats
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	return img, nil
}

// SaveCustomIcon saves an uploaded PNG icon to the custom icons directory
// Returns the path where the icon was saved
func (e *IconExtractor) SaveCustomIcon(iconData []byte, filename string) (string, error) {
	// Ensure custom icons directory exists
	if err := os.MkdirAll(e.customIconsDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create custom icons directory: %w", err)
	}

	// Ensure filename has .png extension
	if !strings.HasSuffix(strings.ToLower(filename), ".png") {
		filename += ".png"
	}

	// Create the full path
	iconPath := filepath.Join(e.customIconsDir, filename)

	// Create the file
	file, err := os.Create(iconPath)
	if err != nil {
		return "", fmt.Errorf("failed to create custom icon file: %w", err)
	}
	defer file.Close()

	// Write the icon data
	if _, err := file.Write(iconData); err != nil {
		return "", fmt.Errorf("failed to write custom icon data: %w", err)
	}

	return iconPath, nil
}

// ValidateCustomIcon checks if the provided data is a valid PNG image
func (e *IconExtractor) ValidateCustomIcon(iconData []byte) error {
	// Try to decode the image data
	reader := bytes.NewReader(iconData)
	_, _, err := image.Decode(reader)
	if err != nil {
		return fmt.Errorf("invalid image data: %w", err)
	}

	// Check if it's specifically a PNG by looking at the header
	if len(iconData) < 8 || !bytes.Equal(iconData[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return fmt.Errorf("image must be in PNG format")
	}

	return nil
}

// DeleteCustomIcon removes a custom icon from storage
func (e *IconExtractor) DeleteCustomIcon(iconPath string) error {
	// Only allow deletion of files within the custom icons directory
	if !strings.HasPrefix(iconPath, e.customIconsDir) {
		return fmt.Errorf("can only delete icons from custom icons directory")
	}

	if _, err := os.Stat(iconPath); os.IsNotExist(err) {
		return nil // File doesn't exist, nothing to delete
	}

	return os.Remove(iconPath)
}

// GetCustomIconsDir returns the directory where custom icons are stored
func (e *IconExtractor) GetCustomIconsDir() string {
	return e.customIconsDir
}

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

// saveIconToCache writes the icon to cachePath. It reports every way the write
// can fail, including one that only surfaces at Close: a deferred Close discards
// its error, so a flush that hit a full disk or a quota would be reported as a
// successful write and the caller would then prune the other entries for this
// executable in favour of a truncated file.
//
// The truncated file itself is deliberately left where it is. It cannot be
// mistaken for a working icon — a PNG cut short of its IEND chunk fails to
// decode, so the cache-read path treats it as a miss and re-extracts — and
// removing it would need a second write to the same failing directory.
func (e *IconExtractor) saveIconToCache(icon image.Image, cachePath string) error {
	create := e.createCacheFile
	if create == nil {
		// A zero-value IconExtractor is not a supported construction, but a
		// nil dereference here would panic out of a tray callback and take the
		// process with it. Degrade to the production seam instead.
		create = createCacheFileOnDisk
	}

	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		return fmt.Errorf("failed to create cache directory: %w", err)
	}

	file, err := create(cachePath)
	if err != nil {
		return fmt.Errorf("failed to create cache file: %w", err)
	}

	if err := png.Encode(file, icon); err != nil {
		// The encode error is the diagnosis; a close error on an already
		// failed write adds nothing, but the handle must still be released.
		if closeErr := file.Close(); closeErr != nil {
			log.Printf("icons: failed to close cache file %q after a failed write: %v", cachePath, closeErr)
		}
		return fmt.Errorf("failed to encode icon as PNG: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close cache file: %w", err)
	}

	return nil
}

// pruneStaleCacheEntries removes entries for absPath other than keepPath. It is
// reached only after saveIconToCache has reported a complete write, so a failed
// write cannot discard an entry that is still good in favour of a partial one.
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

// extractFromExecutable reads the icon embedded in an executable and scales it
// to 32x32. It returns an error, and no image, when the executable is missing
// or unreadable, when it carries no icon, or when the platform has no
// extraction implementation. No substitute image is ever produced.
//
// Results are cached on disk, keyed by the executable's path digest, mtime,
// and size, so a repeated request for the same unmodified executable skips
// extraction entirely. A cache write failure is logged and otherwise ignored:
// rendering must not depend on a writable cache directory.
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
		// ExtractorResult.Size claims 32x32; verify rather than assume. An
		// entry written by an older build, or by anything else that shares the
		// cache directory, would otherwise be reported at a size it is not.
		// A mismatch is handled exactly like a corrupt entry: logged, then a
		// real extraction overwrites it.
		b := cached.Bounds()
		if b.Dx() == IconSize32x32.Width && b.Dy() == IconSize32x32.Height {
			return &ExtractorResult{
				Icon:         cached,
				Size:         IconSize32x32,
				OriginalPath: executablePath,
				CustomIcon:   "",
			}, nil
		}
		log.Printf("icons: ignoring cache entry %q: it is %dx%d, want %dx%d",
			cachePath, b.Dx(), b.Dy(), IconSize32x32.Width, IconSize32x32.Height)
	} else if !os.IsNotExist(err) {
		// A corrupt or unreadable cache entry is a miss, not a failure — but it
		// is not silent either. This is a deliberate, sanctioned exception to
		// the "no err == nil followed by silent fallthrough" rule: the miss
		// path below still runs, but only because this log line surfaces the
		// swallowed error first. Do not delete the log without noticing that.
		log.Printf("icons: ignoring unreadable cache entry %q: %v", cachePath, err)
	}

	icon, err := e.extract(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract icon from %q: %w", executablePath, err)
	}
	if err := checkIconBounds(icon); err != nil {
		return nil, fmt.Errorf("icon extracted from %q is unusable: %w", executablePath, err)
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

// ClearCache removes all cached icons
func (e *IconExtractor) ClearCache() error {
	if _, err := os.Stat(e.cacheDir); os.IsNotExist(err) {
		return nil // Cache directory doesn't exist, nothing to clear
	}

	return os.RemoveAll(e.cacheDir)
}
