//go:build !windows

package launcher

import "os/exec"

// configureDetachedProcess is a no-op on non-Windows platforms. The
// Windows-specific SysProcAttr detachment has no cross-platform equivalent
// used by this application.
func configureDetachedProcess(cmd *exec.Cmd) {}
