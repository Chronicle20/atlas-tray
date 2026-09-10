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

	// rpcEChangedMode is RPC_E_CHANGED_MODE: CoInitializeEx failed because this
	// thread is already COM-initialized in a different apartment model.
	rpcEChangedMode = 0x80010106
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
		// info is declared up here so the panic recovery below can close a
		// process handle ShellExecuteEx had already handed us.
		var info shellExecuteInfoW

		// Nothing above this goroutine can recover a panic raised inside it:
		// it is started from a bound method that is in turn reachable from a
		// tray menu callback, and recoverTrayCallback only guards the calling
		// goroutine. An uncaught panic in here — from the COM calls, the
		// unsafe.Pointer marshalling of shellExecuteInfoW, or the raw
		// LazyProc.Call — would kill the whole process with no visible error.
		// Recover, log, close any handle we had already opened, and hand the
		// caller a real error, because the caller is blocked on resultCh and
		// would otherwise wait forever. The send is non-blocking: resultCh is
		// buffered and every non-panicking path returns immediately after its
		// own send, so at most one value is ever queued.
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			log.Printf("Recovered from panic during elevated launch of %s: %v", exePath, r)
			if info.hProcess != 0 {
				if closeErr := windows.CloseHandle(info.hProcess); closeErr != nil {
					log.Printf("Failed to close elevated process handle after panic: %v", closeErr)
				}
			}
			select {
			case resultCh <- result{err: fmt.Errorf("elevated launch of %s failed unexpectedly: %v", exePath, r)}:
			default:
			}
		}()

		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		// S_FALSE (1) means COM was already initialized on this thread, which
		// is a success that still requires a matching CoUninitialize.
		//
		// RPC_E_CHANGED_MODE (0x80010106) means the thread is already
		// COM-initialized in a different apartment model (e.g. MTA, which
		// Wails may have set up elsewhere on a reused runtime thread).
		// ShellExecuteExW works fine called from an MTA thread, so this is
		// also a success — but the apartment on this thread belongs to
		// whoever initialized it first, so we must NOT call the matching
		// CoUninitialize; doing so would tear down someone else's apartment.
		uninitializeCOM := true
		if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
			errno, ok := err.(syscall.Errno)
			switch {
			case ok && errno == 1:
				// S_FALSE: fall through, still owns a reference to uninitialize.
			case ok && errno == rpcEChangedMode:
				uninitializeCOM = false
			default:
				resultCh <- result{err: fmt.Errorf("initializing COM for elevated launch: %w", err)}
				return
			}
		}
		if uninitializeCOM {
			defer windows.CoUninitialize()
		}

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

		info = shellExecuteInfoW{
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
//
// process and cancelEvent are guarded by mu together with waiting/closed/
// cancelled so that SetEvent (in Cancel) and CloseHandle (in Wait and Cancel)
// can never race each other: both only ever touch the handles while holding
// mu. This guarantee requires that Wait is called at most once (waiting is a
// bool, not a counter; a second concurrent Wait would corrupt the state).
// Under that precondition, a Cancel landing after the handles are closed is
// structurally impossible rather than merely unlikely. mu is never held across
// the blocking WaitForMultipleObjects call, so Cancel can always make progress.
type elevatedWaiter struct {
	mu          sync.Mutex
	process     windows.Handle
	cancelEvent windows.Handle
	pid         int
	waiting     bool // a Wait call is currently blocked on the handles
	closed      bool // the handles have been closed and must not be touched again
	cancelled   bool // Cancel ran before any Wait
}

// Wait blocks until the elevated process exits or the manager cancels.
// Must be called at most once.
func (w *elevatedWaiter) Wait() error {
	w.mu.Lock()
	if w.closed || w.cancelled {
		if !w.closed {
			w.closeLocked()
		}
		w.mu.Unlock()
		return errWaitAbandoned
	}
	w.waiting = true
	process, cancelEvent := w.process, w.cancelEvent
	w.mu.Unlock()

	event, err := windows.WaitForMultipleObjects(
		[]windows.Handle{process, cancelEvent}, false, windows.INFINITE)

	w.mu.Lock()
	w.waiting = false
	if err != nil {
		w.closeLocked()
		w.mu.Unlock()
		return fmt.Errorf("waiting for elevated process: %w", err)
	}
	if event == windows.WAIT_OBJECT_0+1 {
		// The manager shut down. The game is still running; we simply stopped
		// watching it.
		w.closeLocked()
		w.mu.Unlock()
		return errWaitAbandoned
	}

	var code uint32
	codeErr := windows.GetExitCodeProcess(w.process, &code)
	w.closeLocked()
	w.mu.Unlock()

	if codeErr != nil {
		return fmt.Errorf("reading elevated process exit code: %w", codeErr)
	}
	if code != 0 {
		return exitCodeError{code: int(code)}
	}
	return nil
}

// PID returns the elevated process's ID, or 0 if GetProcessId failed at launch.
func (w *elevatedWaiter) PID() int { return w.pid }

// Cancel signals the wait to give up, or releases the handles directly if no
// Wait is in flight. Idempotent, and safe to call concurrently with Wait. It
// does not terminate the elevated process.
func (w *elevatedWaiter) Cancel() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return
	}
	if w.waiting {
		// Safe: closing only ever happens under this same lock, so the handle
		// cannot have been closed between us observing w.waiting and calling
		// SetEvent.
		if err := windows.SetEvent(w.cancelEvent); err != nil {
			log.Printf("Failed to signal cancel event for elevated process %d: %v", w.pid, err)
		}
		return
	}

	w.cancelled = true
	w.closeLocked()
}

// closeLocked closes both handles exactly once (FR-20). Callers must hold mu.
func (w *elevatedWaiter) closeLocked() {
	if w.closed {
		return
	}
	w.closed = true
	if err := windows.CloseHandle(w.process); err != nil {
		log.Printf("Failed to close elevated process handle for pid %d: %v", w.pid, err)
	}
	if err := windows.CloseHandle(w.cancelEvent); err != nil {
		log.Printf("Failed to close cancel event for pid %d: %v", w.pid, err)
	}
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
		process:     handle,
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
