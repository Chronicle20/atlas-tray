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
