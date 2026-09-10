package launcher

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"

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

// TestQuickExitIsReportedAsEarlyTermination verifies that a process which dies
// during startup is classified from Cmd.Wait's result, not from a liveness
// probe on a timer. The classification must not depend on the 2 second sleep
// the early-detection goroutine used to run.
func TestQuickExitIsReportedAsEarlyTermination(t *testing.T) {
	falseCmd, err := exec.LookPath("false")
	if err != nil {
		t.Skip("false command not available, skipping early termination test")
	}

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{Name: "BrokenGame", Path: falseCmd},
	}

	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	start := time.Now()
	_, err = manager.LaunchInstallation("NA", 0)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Expected an error launching an executable that exits immediately, got nil")
	}
	if elapsed > time.Second {
		t.Errorf("Launch took %v; the failure verdict must not wait on the 2s early-detection timer", elapsed)
	}

	failed := manager.GetFailedProcesses()
	if len(failed) != 1 {
		t.Fatalf("Expected 1 failed process, got %d", len(failed))
	}

	for id, process := range failed {
		if process.Error == nil {
			t.Fatalf("Failed process %s has no error information", id)
		}
		if process.Error.Type != LaunchErrorEarlyTermination {
			t.Errorf("Expected %s for a process that died during startup, got %s",
				LaunchErrorEarlyTermination.String(), process.Error.Type.String())
		}
		if process.EndTime == nil {
			t.Errorf("Failed process %s has no end time", id)
		}
	}
}

// TestElevationSetIsRaceFree drives concurrent launches through the elevation
// fallback so -race sees the elevationRequired map from many goroutines at once.
func TestElevationSetIsRaceFree(t *testing.T) {
	sleepCmd, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep command not available, skipping race test")
	}

	testConfig := make(config.Config)
	testConfig["NA"] = []config.Installation{
		{Name: "Elevated1", Path: sleepCmd, Args: "1"},
		{Name: "Elevated2", Path: sleepCmd, Args: "1"},
	}

	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	manager.startUnelevated = func(cmd *exec.Cmd) error {
		return &os.PathError{Op: "fork/exec", Path: cmd.Path, Err: syscall.Errno(740)}
	}
	manager.elevatedLaunch = func(config.Installation, string) (processWaiter, error) {
		return &noopWaiter{done: make(chan struct{})}, nil
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, _ = manager.LaunchInstallation("NA", index%2)
		}(i)
	}
	wg.Wait()

	if !manager.needsElevation("NA_Elevated1") || !manager.needsElevation("NA_Elevated2") {
		t.Error("concurrent elevated launches did not record both installations")
	}
}

// noopWaiter stands in for an elevated process that stays alive until cancelled.
type noopWaiter struct {
	done chan struct{}
	once sync.Once
}

func (w *noopWaiter) Wait() error { <-w.done; return errWaitAbandoned }
func (w *noopWaiter) PID() int    { return 0 }
func (w *noopWaiter) Cancel()     { w.once.Do(func() { close(w.done) }) }
