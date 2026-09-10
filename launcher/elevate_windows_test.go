//go:build windows

package launcher

import (
	"errors"
	"os/exec"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestElevatedCommandLineRoundTrips proves an argument string survives
// parseArguments -> EscapeArg -> CommandLineToArgvW unchanged, so the elevated
// child sees the same argv the unelevated child would (FR-8). A path argument
// containing spaces is the case that breaks naive joining.
func TestElevatedCommandLineRoundTrips(t *testing.T) {
	tests := []struct {
		name string
		args string
		want []string
	}{
		{"empty", "", nil},
		{"simple", "-a -b", []string{"-a", "-b"}},
		{"quoted path with spaces", `"C:\Program Files\My Game\data" -windowed`, []string{`C:\Program Files\My Game\data`, "-windowed"}},
		{"embedded quote", `-title "Hello World"`, []string{"-title", "Hello World"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line, err := elevatedCommandLine(tt.args)
			if err != nil {
				t.Fatalf("elevatedCommandLine(%q) error = %v", tt.args, err)
			}
			if tt.want == nil {
				if line != "" {
					t.Fatalf("elevatedCommandLine(%q) = %q, want empty", tt.args, line)
				}
				return
			}

			// DecomposeCommandLine treats the first token as the program name,
			// which follows different quoting rules from the rest. Prepend a
			// placeholder and drop it, so only the parameter portion is checked.
			got, err := windows.DecomposeCommandLine("prog " + line)
			if err != nil {
				t.Fatalf("DecomposeCommandLine(%q) error = %v", line, err)
			}
			got = got[1:]

			if len(got) != len(tt.want) {
				t.Fatalf("round trip of %q gave %#v, want %#v", tt.args, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("argv[%d] = %q, want %q (full: %#v)", i, got[i], tt.want[i], got)
				}
			}
		})
	}
}

// TestIsProcessElevatedQueriesRealToken does not assert a value — the test host
// may or may not be elevated. It asserts the call completes without panicking
// or leaking, which is what a hand-rolled token query can get wrong.
func TestIsProcessElevatedQueriesRealToken(t *testing.T) {
	first := isProcessElevated()
	second := isProcessElevated()

	if first != second {
		t.Errorf("isProcessElevated is not stable: %v then %v", first, second)
	}
	t.Logf("test host elevated: %v", first)
}

// TestShellExecuteInfoSizeMatchesArchitecture guards the hand-rolled struct
// against a field-order or padding mistake. ShellExecuteEx rejects a
// SHELLEXECUTEINFOW whose cbSize does not match what it expects, and a silently
// wrong layout is exactly the class of 32/64-bit breakage this repo has paid
// for before.
func TestShellExecuteInfoSizeMatchesArchitecture(t *testing.T) {
	var info shellExecuteInfoW
	got := int(unsafe.Sizeof(info))

	// 112 bytes on amd64/arm64, 60 on 386. atlas-tray ships 64-bit.
	want := 112
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = 60
	}
	if got != want {
		t.Errorf("sizeof(SHELLEXECUTEINFOW) = %d, want %d", got, want)
	}
}

// newTestWaiter builds an elevatedWaiter around cmd's already-started process,
// duplicating a fresh handle rather than reusing cmd's internal one so the
// waiter's own CloseHandle calls do not fight exec.Cmd for ownership.
func newTestWaiter(t *testing.T, cmd *exec.Cmd) *elevatedWaiter {
	t.Helper()

	pid := cmd.Process.Pid
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatalf("OpenProcess(%d) error = %v", pid, err)
	}

	cancelEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(handle)
		t.Fatalf("CreateEvent error = %v", err)
	}

	return &elevatedWaiter{
		process:     handle,
		cancelEvent: cancelEvent,
		pid:         pid,
	}
}

// TestElevatedWaiterWaitReportsExitCode proves Wait surfaces a non-zero exit
// through the same exitCoder contract categorizeRuntimeError relies on
// (manager.go), without requiring elevation: any process handle works.
func TestElevatedWaiterWaitReportsExitCode(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "exit", "3")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	w := newTestWaiter(t, cmd)

	err := w.Wait()

	// Let exec.Cmd reap its own view of the process so the test leaves nothing
	// running or leaked; the exit status here is not what is under test.
	_ = cmd.Wait()

	if err == nil {
		t.Fatalf("Wait() error = nil, want a non-zero exit code error")
	}
	var coder exitCoder
	if !errors.As(err, &coder) {
		t.Fatalf("Wait() error = %v (%T), want one satisfying exitCoder", err, err)
	}
	if coder.ExitCode() != 3 {
		t.Errorf("ExitCode() = %d, want 3", coder.ExitCode())
	}
}

// TestElevatedWaiterCancelAbandonsWaitWithoutKillingProcess proves Cancel stops
// an in-flight Wait via errWaitAbandoned while leaving the process running —
// the contract processWaiter.Cancel documents (manager.go) and the one F1/F2
// exist to make race-free.
func TestElevatedWaiterCancelAbandonsWaitWithoutKillingProcess(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "timeout", "/t", "30", "/nobreak")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	// Always terminate the long-lived child, regardless of test outcome.
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	w := newTestWaiter(t, cmd)

	// An independent handle to check liveness after Cancel. w's own handle is
	// closed by Wait/Cancel by the time this runs, so it cannot be reused for
	// the assertion below.
	livenessHandle, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION, false, uint32(cmd.Process.Pid))
	if err != nil {
		t.Fatalf("OpenProcess(%d) for liveness check error = %v", cmd.Process.Pid, err)
	}
	defer windows.CloseHandle(livenessHandle)

	waitErrCh := make(chan error, 1)
	go func() {
		waitErrCh <- w.Wait()
	}()

	// Give Wait a moment to actually enter WaitForMultipleObjects before
	// cancelling, so this exercises the "waiting" branch of Cancel rather than
	// racing to the "no Wait in flight" branch.
	time.Sleep(50 * time.Millisecond)
	w.Cancel()

	select {
	case err := <-waitErrCh:
		if !errors.Is(err, errWaitAbandoned) {
			t.Fatalf("Wait() error = %v, want errWaitAbandoned", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Wait() did not return after Cancel()")
	}

	var exitCode uint32
	if err := windows.GetExitCodeProcess(livenessHandle, &exitCode); err != nil {
		t.Fatalf("GetExitCodeProcess error = %v", err)
	}
	const stillActive = 259
	if exitCode != stillActive {
		t.Fatalf("child process exit code = %d, want STILL_ACTIVE (%d); Cancel must not affect the process", exitCode, stillActive)
	}
}
