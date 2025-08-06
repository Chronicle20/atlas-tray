//go:build !windows
// +build !windows

package icon

import (
	"fmt"
)

// extractFromExecutableWindows is not available on non-Windows platforms
func (e *Extractor) extractFromExecutableWindows(executablePath string) (string, error) {
	return "", fmt.Errorf("icon extraction only supported on Windows")
}
