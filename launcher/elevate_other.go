//go:build !windows

package launcher

import (
	"errors"

	"github.com/Chronicle20/atlas-tray/config"
)

// ErrElevationUnsupported reports that this platform has no elevated launch
// path. atlas-tray ships for Windows only; these stubs exist so the launcher
// package builds and its tests run on the Linux/WSL machines it is developed on.
var ErrElevationUnsupported = errors.New("elevated launch is not supported on this platform")

// elevatedLaunch is unavailable off Windows. Elevation here would mean sudo or
// pkexec, which is explicitly out of scope.
func elevatedLaunch(installation config.Installation, workingDir string) (processWaiter, error) {
	return nil, ErrElevationUnsupported
}

// isProcessElevated always reports false off Windows: there is no UAC token to
// inspect, and reporting true would hide the "Restart as administrator" control
// that only makes sense on Windows anyway.
func isProcessElevated() bool { return false }

// runasSelf is unavailable off Windows.
func runasSelf(exePath string) error { return ErrElevationUnsupported }
