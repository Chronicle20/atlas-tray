package launcher

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Chronicle20/atlas-tray/config"
)

// processAlive reports whether pid names a process that has not terminated.
// A reaped or zombie process counts as dead.
func processAlive(t *testing.T, pid int) bool {
	t.Helper()

	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}

	// The state field follows the comm field, which is parenthesised and may
	// itself contain spaces.
	closing := strings.LastIndex(string(data), ")")
	if closing < 0 || closing+2 >= len(data) {
		t.Fatalf("Unexpected /proc/%d/stat contents: %q", pid, string(data))
	}

	return data[closing+2] != 'Z'
}

// TestShutdownLeavesLaunchedProcessesRunning covers requirement 2.5: a launched
// game is independent of the launcher, so quitting the launcher must not close
// it.
func TestShutdownLeavesLaunchedProcessesRunning(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process liveness check reads /proc, skipping on " + runtime.GOOS)
	}

	sleepCmd, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep command not available, skipping shutdown independence test")
	}

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{Name: "LongRunningGame", Path: sleepCmd, Args: "60"},
	}

	manager := NewInstallationManager(testConfig)

	launchResult, err := manager.LaunchInstallation("NA", 0)
	if err != nil {
		t.Fatalf("Failed to launch installation: %v", err)
	}
	processID := launchResult.ProcessID

	processes := manager.GetAllProcesses()
	process, exists := processes[processID]
	if !exists {
		t.Fatalf("Launched process %s is not tracked", processID)
	}

	pid := process.Cmd.Process.Pid

	// Never leave the child behind, whatever the assertions do.
	// os.Process.Kill rather than syscall.Kill: this file has to compile on
	// Windows, the only target platform, even though the liveness check above
	// skips there.
	t.Cleanup(func() {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	})

	if !processAlive(t, pid) {
		t.Fatalf("Process %d died before shutdown", pid)
	}

	manager.Shutdown()

	// Give any context cancellation a chance to land before asserting.
	time.Sleep(200 * time.Millisecond)

	if !processAlive(t, pid) {
		t.Errorf("Process %d was killed by Shutdown; launched games must outlive the launcher", pid)
	}
}
