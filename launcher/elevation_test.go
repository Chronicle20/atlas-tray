package launcher

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"testing"
)

// TestElevationErrorsAreClassifiedByCode proves classification reads the
// numeric errno, not the message text. Windows localizes error strings, so a
// substring match on them is unreliable — that is the whole point of FR-1.
func TestElevationErrorsAreClassifiedByCode(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		required  bool
		cancelled bool
	}{
		{
			name:     "bare errno 740",
			err:      syscall.Errno(740),
			required: true,
		},
		{
			name:     "PathError wrapping 740, as cmd.Start returns it",
			err:      &os.PathError{Op: "fork/exec", Path: `C:\game.exe`, Err: syscall.Errno(740)},
			required: true,
		},
		{
			name:     "fmt.Errorf wrapping a PathError wrapping 740",
			err:      fmt.Errorf("starting process: %w", &os.PathError{Err: syscall.Errno(740)}),
			required: true,
		},
		{
			name:      "bare errno 1223",
			err:       syscall.Errno(1223),
			cancelled: true,
		},
		{
			name:      "PathError wrapping 1223",
			err:       &os.PathError{Err: syscall.Errno(1223)},
			cancelled: true,
		},
		{
			name: "an error whose text mentions access is not an elevation error",
			err:  errors.New("access is denied"),
		},
		{
			name: "ERROR_ACCESS_DENIED (5) is not an elevation error",
			err:  syscall.Errno(5),
		},
		{
			name: "nil is not an elevation error",
			err:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isElevationRequired(tt.err); got != tt.required {
				t.Errorf("isElevationRequired(%v) = %v, want %v", tt.err, got, tt.required)
			}
			if got := isElevationCancelled(tt.err); got != tt.cancelled {
				t.Errorf("isElevationCancelled(%v) = %v, want %v", tt.err, got, tt.cancelled)
			}
		})
	}
}

// TestCategorizeStartupErrorPrefersElevationCodeOverSubstring is the
// discriminating test for the ordering hazard in categorizeStartupError: its
// existing first branch matches "permission" or "access", and a localized 740
// message plausibly contains either. Without the numeric check placed FIRST,
// this error is reported as Permission Denied and the fallback never fires.
func TestCategorizeStartupErrorPrefersElevationCodeOverSubstring(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	// A 740 whose text would otherwise trip the "access" substring branch.
	err := fmt.Errorf("fork/exec C:\\game.exe: access to the requested resource requires elevation: %w", syscall.Errno(740))

	launchErr := manager.categorizeStartupError(err, `C:\game.exe`)
	if launchErr.Type != LaunchErrorElevationRequired {
		t.Fatalf("categorizeStartupError type = %v (%s), want LaunchErrorElevationRequired",
			launchErr.Type, launchErr.Type.String())
	}
	if !launchErr.Retryable {
		t.Error("an elevation-required error must be retryable")
	}
}

func TestCategorizeStartupErrorClassifiesCancellation(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	launchErr := manager.categorizeStartupError(syscall.Errno(1223), `C:\game.exe`)
	if launchErr.Type != LaunchErrorElevationCancelled {
		t.Fatalf("categorizeStartupError type = %v (%s), want LaunchErrorElevationCancelled",
			launchErr.Type, launchErr.Type.String())
	}
}

// TestCategorizeStartupErrorPreservesExistingClassification pins the branches
// that existed before elevation was added, so the new first branch cannot
// silently change them.
func TestCategorizeStartupErrorPreservesExistingClassification(t *testing.T) {
	manager := NewInstallationManager(nil)
	defer manager.Shutdown()

	tests := []struct {
		name string
		err  error
		want LaunchErrorType
	}{
		{"permission", errors.New("permission denied"), LaunchErrorPermissionDenied},
		{"not found", errors.New("no such file or directory"), LaunchErrorExecutableNotFound},
		{"directory", errors.New("directory does not exist"), LaunchErrorDirectoryNotFound},
		{"unclassified", errors.New("something else went wrong"), LaunchErrorProcessStartFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := manager.categorizeStartupError(tt.err, "game.exe").Type; got != tt.want {
				t.Errorf("categorizeStartupError type = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestElevationErrorTypeOrdinalsAreAppended proves the new members went on the
// end. LaunchErrorType is serialized as an integer in LaunchError.Type, so
// inserting a member would silently relabel every previously recorded error.
func TestElevationErrorTypeOrdinalsAreAppended(t *testing.T) {
	if LaunchErrorDirectoryNotFound != 7 {
		t.Errorf("LaunchErrorDirectoryNotFound = %d, want 7 (an existing ordinal moved)", LaunchErrorDirectoryNotFound)
	}
	if LaunchErrorElevationRequired != 8 {
		t.Errorf("LaunchErrorElevationRequired = %d, want 8", LaunchErrorElevationRequired)
	}
	if LaunchErrorElevationCancelled != 9 {
		t.Errorf("LaunchErrorElevationCancelled = %d, want 9", LaunchErrorElevationCancelled)
	}
	if got := LaunchErrorElevationRequired.String(); got != "Elevation Required" {
		t.Errorf("LaunchErrorElevationRequired.String() = %q, want %q", got, "Elevation Required")
	}
	if got := LaunchErrorElevationCancelled.String(); got != "Elevation Cancelled" {
		t.Errorf("LaunchErrorElevationCancelled.String() = %q, want %q", got, "Elevation Cancelled")
	}
}
