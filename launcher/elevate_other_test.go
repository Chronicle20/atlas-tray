//go:build !windows

package launcher

import (
	"errors"
	"testing"

	"github.com/Chronicle20/atlas-tray/config"
)

// TestElevatedLaunchUnsupportedOnNonWindows covers FR-10. The stub exists so
// the launcher package compiles and tests on WSL, which is where this project
// is developed even though it ships only for Windows.
func TestElevatedLaunchUnsupportedOnNonWindows(t *testing.T) {
	waiter, err := elevatedLaunch(config.Installation{Name: "Game", Path: "/bin/true"}, "/bin")

	if waiter != nil {
		t.Error("elevatedLaunch returned a waiter on a non-Windows build")
	}
	if !errors.Is(err, ErrElevationUnsupported) {
		t.Errorf("elevatedLaunch error = %v, want ErrElevationUnsupported", err)
	}
}

func TestRunasSelfUnsupportedOnNonWindows(t *testing.T) {
	if err := runasSelf("/proc/self/exe"); !errors.Is(err, ErrElevationUnsupported) {
		t.Errorf("runasSelf error = %v, want ErrElevationUnsupported", err)
	}
}

func TestIsProcessElevatedFalseOnNonWindows(t *testing.T) {
	if isProcessElevated() {
		t.Error("isProcessElevated = true on a non-Windows build, want false")
	}
}
