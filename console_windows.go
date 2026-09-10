//go:build windows

package main

import (
	"fmt"
	"log"
	"os"
	"syscall"
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procAllocConsole = kernel32.NewProc("AllocConsole")
	procFreeConsole  = kernel32.NewProc("FreeConsole")
)

// enableDebugConsole attaches a console to the process and points os.Stdout,
// os.Stderr and the standard logger at it.
//
// A production build is linked with -H windowsgui (build/windows/Taskfile.yml),
// which means the process starts with no console at all - there is nothing to
// show or hide, so this has to create one. That is also why every startup
// failure so far has been invisible: nowhere for the message to go, on top of
// the log.SetOutput(io.Discard) in build_production.go, which the caller undoes
// when this succeeds.
//
// A dev build already owns a console. AllocConsole fails in that case and this
// returns an error, which the caller treats as "leave the existing one alone".
func enableDebugConsole() error {
	if r, _, err := procAllocConsole.Call(); r == 0 {
		return fmt.Errorf("AllocConsole: %w", err)
	}

	stdout, err := openConsoleFile("CONOUT$")
	if err != nil {
		// Roll the console back rather than leaving an empty window on screen
		// that nothing can ever write to.
		_, _, _ = procFreeConsole.Call()
		return err
	}

	os.Stdout = stdout
	os.Stderr = stdout
	log.SetOutput(stdout)

	return nil
}

// openConsoleFile opens one of the console pseudo-files (CONOUT$ / CONIN$).
// The handles the process inherited are useless here - they predate the console
// this call just created - so the device has to be opened by name.
func openConsoleFile(name string) (*os.File, error) {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, fmt.Errorf("encoding %s: %w", name, err)
	}

	handle, err := syscall.CreateFile(
		namePtr,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		0,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", name, err)
	}

	return os.NewFile(uintptr(handle), name), nil
}
