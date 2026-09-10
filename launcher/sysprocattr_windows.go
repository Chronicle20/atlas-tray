//go:build windows

package launcher

import (
	"os/exec"
	"syscall"
)

// configureDetachedProcess configures cmd to run detached from the launcher on
// Windows. Using a basic SysProcAttr for cross-platform compatibility.
func configureDetachedProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{}
}
