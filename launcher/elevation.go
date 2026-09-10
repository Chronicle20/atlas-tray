package launcher

import (
	"errors"
	"syscall"
)

// Win32 error numbers this application classifies by code rather than by
// message text. Windows localizes error strings, so substring matching on them
// is unreliable; these numbers are stable.
//
// This file is deliberately cross-platform rather than Windows-tagged. Linux
// syscalls never produce errno 740 or 1223, so nothing real is misclassified
// here, and keeping the classification portable is what lets the fallback
// orchestration be tested on WSL at all.
const (
	// errElevationRequired is ERROR_ELEVATION_REQUIRED. CreateProcess refuses
	// with this code when the target executable's manifest requests
	// requestedExecutionLevel="requireAdministrator" and the caller is not
	// elevated. CreateProcess has no way to raise the UAC prompt itself, which
	// is why a second launch path exists.
	errElevationRequired = syscall.Errno(740)

	// errElevationCancelled is ERROR_CANCELLED, returned by ShellExecuteEx when
	// the user declines the UAC consent dialog. This is a deliberate user
	// choice, not a failure.
	errElevationCancelled = syscall.Errno(1223)
)

// errorHasCode reports whether err, or any error it wraps, is the given Win32
// error number. cmd.Start returns *os.PathError wrapping a syscall.Errno and
// ShellExecuteEx failures surface as a bare syscall.Errno; errors.As covers
// both, plus *os.SyscallError, without special-casing any of them.
func errorHasCode(err error, code syscall.Errno) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && errno == code
}

// isElevationRequired reports whether err is ERROR_ELEVATION_REQUIRED, meaning
// the target executable demands administrator rights that this process does not
// have. This is the sole trigger for the elevated launch fallback.
func isElevationRequired(err error) bool {
	return errorHasCode(err, errElevationRequired)
}

// isElevationCancelled reports whether err is ERROR_CANCELLED, meaning the user
// declined the UAC consent dialog.
func isElevationCancelled(err error) bool {
	return errorHasCode(err, errElevationCancelled)
}

// IsElevationCancelled reports whether err represents a declined UAC prompt.
// Exported for app.go, which must treat a declined restart as a no-op rather
// than an error.
func IsElevationCancelled(err error) bool { return isElevationCancelled(err) }
