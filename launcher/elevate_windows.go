//go:build windows

package launcher

import (
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/Chronicle20/atlas-tray/config"
	"golang.org/x/sys/windows"
)

// ErrElevationUnsupported mirrors the non-Windows declaration so callers can
// compare against it on either platform. It is never returned here.
var ErrElevationUnsupported = fmt.Errorf("elevated launch is not supported on this platform")

// SHELLEXECUTEINFOW and ShellExecuteExW are declared here rather than taken
// from golang.org/x/sys/windows: that package exposes only ShellExecuteW, which
// returns no process handle, so there is nothing to wait on. Field order and
// types below follow the Win32 header exactly; Go inserts the same alignment
// padding the C compiler does for the two pointer-sized fields that follow
// 32-bit ones (hwnd after fMask, hInstApp after nShow).
type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           windows.Handle
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       windows.Handle
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      windows.Handle
	dwHotKey       uint32
	hIconOrMonitor windows.Handle
	hProcess       windows.Handle
}

const (
	// seeMaskNoCloseProcess makes ShellExecuteEx return a usable hProcess
	// rather than closing it immediately. Without it there is no way to detect
	// the elevated process exiting.
	seeMaskNoCloseProcess = 0x00000040
	// seeMaskFlagDDEWait lets any DDE conversation finish before returning.
	seeMaskFlagDDEWait = 0x00000100
	// SEE_MASK_NO_CONSOLE is deliberately NOT set (FR-6).
)

var (
	modshell32         = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteEx = modshell32.NewProc("ShellExecuteExW")
)

// shellExecuteRunas launches exePath elevated, raising the UAC consent dialog,
// and returns a process handle for it.
//
// The call is thread-affine: it needs an STA-initialized, OS-locked thread, so
// it runs on a dedicated goroutine and the result comes back over a buffered
// channel. The handle itself is process-wide and usable from any goroutine
// afterwards. This blocks for as long as the UAC dialog is on screen, which is
// why LaunchInstallation must hold no lock when it calls here.
func shellExecuteRunas(exePath, params, workingDir string) (windows.Handle, error) {
	type result struct {
		handle windows.Handle
		err    error
	}
	// Buffered so the goroutine never blocks on a caller that has gone away.
	resultCh := make(chan result, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		// S_FALSE (1) means COM was already initialized on this thread, which
		// is a success that still requires a matching CoUninitialize.
		if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
			if errno, ok := err.(syscall.Errno); !ok || errno != 1 {
				resultCh <- result{err: fmt.Errorf("initializing COM for elevated launch: %w", err)}
				return
			}
		}
		defer windows.CoUninitialize()

		verb, err := windows.UTF16PtrFromString("runas")
		if err != nil {
			resultCh <- result{err: fmt.Errorf("encoding verb: %w", err)}
			return
		}
		file, err := windows.UTF16PtrFromString(exePath)
		if err != nil {
			resultCh <- result{err: fmt.Errorf("encoding executable path: %w", err)}
			return
		}
		var parameters *uint16
		if params != "" {
			parameters, err = windows.UTF16PtrFromString(params)
			if err != nil {
				resultCh <- result{err: fmt.Errorf("encoding arguments: %w", err)}
				return
			}
		}
		var directory *uint16
		if workingDir != "" {
			directory, err = windows.UTF16PtrFromString(workingDir)
			if err != nil {
				resultCh <- result{err: fmt.Errorf("encoding working directory: %w", err)}
				return
			}
		}

		info := shellExecuteInfoW{
			fMask:        seeMaskNoCloseProcess | seeMaskFlagDDEWait,
			lpVerb:       verb,
			lpFile:       file,
			lpParameters: parameters,
			lpDirectory:  directory,
			nShow:        windows.SW_SHOWNORMAL,
		}
		info.cbSize = uint32(unsafe.Sizeof(info))

		ret, _, callErr := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
		if ret == 0 {
			// callErr is always non-nil from LazyProc.Call; the errno it wraps
			// is what matters. ERROR_CANCELLED (1223) travels up from here and
			// is what tells the caller the user declined the prompt.
			resultCh <- result{err: callErr}
			return
		}
		if info.hProcess == 0 {
			resultCh <- result{err: fmt.Errorf("ShellExecuteEx returned no process handle for %s", exePath)}
			return
		}

		resultCh <- result{handle: info.hProcess}
	}()

	res := <-resultCh
	return res.handle, res.err
}

// elevatedWaiter observes an elevated process's termination through its handle.
type elevatedWaiter struct {
	handle windows.Handle
	// cancelEvent is a manual-reset event signaled on manager shutdown. Waiting
	// on {handle, cancelEvent} rather than handle alone is what stops the wait
	// goroutine and the handle from being stranded for the lifetime of the game.
	cancelEvent windows.Handle
	pid         int
	closeOnce   sync.Once
	cancelOnce  sync.Once
}

// Wait blocks until the elevated process exits or the manager cancels.
func (w *elevatedWaiter) Wait() error {
	defer w.closeHandles()

	event, err := windows.WaitForMultipleObjects(
		[]windows.Handle{w.handle, w.cancelEvent}, false, windows.INFINITE)
	if err != nil {
		return fmt.Errorf("waiting for elevated process: %w", err)
	}
	if event == windows.WAIT_OBJECT_0+1 {
		// The manager shut down. The game is still running; we simply stopped
		// watching it.
		return errWaitAbandoned
	}

	var code uint32
	if err := windows.GetExitCodeProcess(w.handle, &code); err != nil {
		return fmt.Errorf("reading elevated process exit code: %w", err)
	}
	if code != 0 {
		return exitCodeError{code: int(code)}
	}
	return nil
}

// PID returns the elevated process's ID, or 0 if GetProcessId failed at launch.
func (w *elevatedWaiter) PID() int { return w.pid }

// Cancel signals the wait to give up. Idempotent, and safe to call concurrently
// with Wait. It does not terminate the elevated process.
func (w *elevatedWaiter) Cancel() {
	w.cancelOnce.Do(func() {
		if err := windows.SetEvent(w.cancelEvent); err != nil {
			log.Printf("Failed to signal cancel event for elevated process %d: %v", w.pid, err)
		}
	})
}

// closeHandles closes both handles exactly once (FR-20).
func (w *elevatedWaiter) closeHandles() {
	w.closeOnce.Do(func() {
		if err := windows.CloseHandle(w.handle); err != nil {
			log.Printf("Failed to close elevated process handle for pid %d: %v", w.pid, err)
		}
		if err := windows.CloseHandle(w.cancelEvent); err != nil {
			log.Printf("Failed to close cancel event for pid %d: %v", w.pid, err)
		}
	})
}

// elevatedCommandLine validates installation.Args with the same parser the
// unelevated path uses, then re-quotes each argument with syscall.EscapeArg —
// the very function the Go runtime uses to build a CreateProcess command line.
// ShellExecuteEx hands lpParameters to the target through the same
// CommandLineToArgvW conventions, so the elevated child observes the identical
// argv the unelevated child would have.
//
// Passing installation.Args through raw would skip parseArguments, letting the
// elevated path silently accept an argument string the unelevated path rejects.
func elevatedCommandLine(args string) (string, error) {
	if args == "" {
		return "", nil
	}
	parsed, err := parseArguments(args)
	if err != nil {
		return "", fmt.Errorf("%s: Failed to parse arguments '%s': %w", LaunchErrorInvalidArguments.String(), args, err)
	}
	quoted := make([]string, len(parsed))
	for i, arg := range parsed {
		quoted[i] = syscall.EscapeArg(arg)
	}
	return strings.Join(quoted, " "), nil
}

// elevatedLaunch starts installation through the shell's runas verb, raising a
// UAC consent dialog, and returns a waiter for its termination.
func elevatedLaunch(installation config.Installation, workingDir string) (processWaiter, error) {
	params, err := elevatedCommandLine(installation.Args)
	if err != nil {
		return nil, err
	}

	handle, err := shellExecuteRunas(installation.Path, params, workingDir)
	if err != nil {
		return nil, err
	}

	// A manual-reset, initially-unsignaled event. Manual reset matters: an
	// auto-reset event would be consumed by whichever wait saw it first.
	cancelEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		if closeErr := windows.CloseHandle(handle); closeErr != nil {
			log.Printf("Failed to close elevated process handle after cancel-event failure: %v", closeErr)
		}
		return nil, fmt.Errorf("creating cancel event for elevated process: %w", err)
	}

	// A zero PID is tolerated rather than treated as a launch failure: the
	// handle, not the PID, is what exit detection needs.
	pid, err := windows.GetProcessId(handle)
	if err != nil {
		log.Printf("Could not resolve PID for elevated process %s: %v", installation.Path, err)
	}

	return &elevatedWaiter{
		handle:      handle,
		cancelEvent: cancelEvent,
		pid:         int(pid),
	}, nil
}

// isProcessElevated reports whether this process is running with an elevated
// token. A process's elevation cannot change during its lifetime.
func isProcessElevated() bool {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		log.Printf("Could not open the current process token to check elevation: %v", err)
		return false
	}
	defer token.Close()

	return token.IsElevated()
}

// runasSelf relaunches exePath elevated. The returned handle is dropped
// deliberately: this application does not track its own successor.
func runasSelf(exePath string) error {
	handle, err := shellExecuteRunas(exePath, "", "")
	if err != nil {
		return err
	}
	if err := windows.CloseHandle(handle); err != nil {
		log.Printf("Failed to close handle for the elevated relaunch: %v", err)
	}
	return nil
}
