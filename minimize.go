package main

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// WM_SYSCOMMAND / SC_MINIMIZE, declared locally rather than imported from
// Wails' pkg/w32, because every file in that package is //go:build windows and
// this file must compile on the Linux dev host. These two values are ABI
// constants, not calls - there is nothing platform-specific to link against,
// which is why this file needs no build tag and no non-Windows twin.
const (
	wmSysCommand = 0x0112 // WM_SYSCOMMAND
	scMinimize   = 0xF020 // SC_MINIMIZE
	// The low four bits of wParam are reserved for the system's internal use,
	// so a system command must be compared after masking. SC_RESTORE (0xF120)
	// and SC_MAXIMIZE (0xF030) differ above the mask, so this cannot alias them.
	scMask = 0xFFF0
)

// isMinimizeSysCommand reports whether a raw window message is a request to
// minimise. Kept as a free function so the bit twiddling is unit-testable off
// Windows, which is where this repo's win32 mistakes have historically hidden.
func isMinimizeSysCommand(msg uint32, wParam uintptr) bool {
	return msg == wmSysCommand && wParam&0xFFFF&scMask == scMinimize
}

// minimizeGate turns the minimise button into a hide-to-tray.
//
// Wiring order is load-bearing: the interceptor closure is handed to
// application.New before the window exists and before the tray is initialised,
// so window and trayAvailable are filled in afterwards. Both writes happen on
// the goroutine that later calls app.Run, and app.Run is what starts pumping
// messages on that same (OS-locked) thread - so the writes are ordered before
// any read. Do not set these from another goroutine.
type minimizeGate struct {
	app           *App
	window        *application.WebviewWindow
	trayAvailable bool
}

// intercept implements application.WindowsOptions.WndProcInterceptor
// (application_options.go:276). Wails calls it at the top of the class window
// procedure for every message, before any of its own handling
// (application_windows.go:238-245); returning shouldReturn=true makes the
// message loop return our code, so neither Wails' WM_SYSCOMMAND arm nor
// DefWindowProc ever sees the message and no minimise animation runs.
//
// This runs for every message the application receives, on the UI thread, so
// the cheap message test comes first and nothing here allocates on the common
// path. Returning shouldReturn=false leaves the message entirely alone.
func (g *minimizeGate) intercept(hwnd uintptr, msg uint32, wParam, lParam uintptr) (uintptr, bool) {
	if !isMinimizeSysCommand(msg, wParam) {
		return 0, false
	}

	// A panic on the UI thread kills a windowless tray app with no visible
	// error. Same reasoning as recoverTrayCallback in tray/tray.go; the
	// difference is the outcome - a recovered panic here must let the minimise
	// proceed normally rather than swallow it.
	handled := false
	func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("Recovered from panic in minimize interceptor: %v", r)
				handled = false
			}
		}()
		handled = g.hideToTray(hwnd)
	}()

	if handled {
		return 0, true
	}
	return 0, false
}

// hideToTray reports whether this SC_MINIMIZE was consumed.
func (g *minimizeGate) hideToTray(hwnd uintptr) bool {
	// FR-6: hiding with no tray icon to restore from would make the app
	// unreachable. Same reasoning as the WindowClosing hook in main.go.
	if !g.trayAvailable || g.app == nil || g.window == nil {
		return false
	}

	// NativeWindow returns nil before the window has an impl and after it is
	// destroyed (wails webview_window.go:1660-1665). Either way we cannot prove
	// this message is ours, so let Windows minimise normally. Never guess that
	// an unidentified HWND is ours.
	native := g.window.NativeWindow()
	if native == nil || uintptr(native) != hwnd {
		return false
	}

	return g.app.handleWindowMinimise()
}
