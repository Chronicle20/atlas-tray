package launcher

import (
	"os/exec"
	"sync"
	"testing"

	"github.com/Chronicle20/atlas-tray/config"
)

// TestLaunchStatusAccessIsRaceFree exercises the launch path concurrently with
// the status readers so -race reports the unsynchronised Process.Status access
// in LaunchInstallation and the ProcessState reads in the monitor goroutine.
func TestLaunchStatusAccessIsRaceFree(t *testing.T) {
	// A process that exits immediately makes the monitor goroutine race the
	// launch path for Status and ProcessState.
	trueCmd, err := exec.LookPath("true")
	if err != nil {
		t.Skip("true command not available, skipping race test")
	}

	sleepCmd, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep command not available, skipping race test")
	}

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{Name: "ShortLived", Path: trueCmd},
		{Name: "LongRunning", Path: sleepCmd, Args: "3"},
	}

	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	var wg sync.WaitGroup

	// Readers run for as long as the launches do, so they overlap the status
	// write that LaunchInstallation performs 100ms after starting a process.
	launchesDone := make(chan struct{})

	var readers sync.WaitGroup
	for i := 0; i < 8; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-launchesDone:
					return
				default:
				}
				manager.GetRunningProcesses()
				manager.GetAllProcesses()
				manager.GetFailedProcesses()
			}
		}()
	}

	for i := 0; i < 4; i++ {
		for index := 0; index < 2; index++ {
			wg.Add(1)
			go func(index int) {
				defer wg.Done()
				// A launch failure is fine here; the race, not the result, is
				// what is under test.
				_, _ = manager.LaunchInstallation("NA", index)
			}(index)
		}
	}

	wg.Wait()
	close(launchesDone)
	readers.Wait()
}
