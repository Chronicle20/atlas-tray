package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// TestIsMinimizeSysCommand is the predicate that decides whether any of the
// rest of the gate runs, for every message the process receives. The bit
// twiddling is the part that cannot be eyeballed, and it is the part this
// repo's win32 mistakes have historically hidden in.
func TestIsMinimizeSysCommand(t *testing.T) {
	cases := []struct {
		name   string
		msg    uint32
		wParam uintptr
		want   bool
	}{
		{"MinimizeExact", wmSysCommand, 0xF020, true},
		// The low four bits of wParam are reserved for the system's internal
		// use, so a real SC_MINIMIZE frequently arrives with them set.
		{"MinimizeWithReservedLowBits", wmSysCommand, 0xF024, true},
		{"MinimizeWithAllLowBits", wmSysCommand, 0xF02F, true},
		// A real SC_MINIMIZE with a bit set above the low word must still be
		// recognized: scMask must be applied to the low word, not the raw
		// uintptr, or this case would wrongly fail to match.
		{"MinimizeWithHighBitAboveLowWord", wmSysCommand, 0x0001F020, true},
		{"Restore", wmSysCommand, 0xF120, false},
		{"Maximize", wmSysCommand, 0xF030, false},
		{"Close", wmSysCommand, 0xF060, false},
		{"Move", wmSysCommand, 0xF010, false},
		{"Size", wmSysCommand, 0xF000, false},
		{"KeyMenu", wmSysCommand, 0xF100, false},
		// WM_SIZE (0x0005) carrying a value that happens to look like
		// SC_MINIMIZE must not be mistaken for one.
		{"WrongMessageRightWParam", 0x0005, 0xF020, false},
		{"UnrelatedMessage", 0x000F, 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isMinimizeSysCommand(tc.msg, tc.wParam); got != tc.want {
				t.Errorf("isMinimizeSysCommand(%#x, %#x) = %v, want %v", tc.msg, tc.wParam, got, tc.want)
			}
		})
	}
}

// TestMinimizeGatePassThrough covers every route by which the gate declines to
// consume a message. All of them return (0, false), which is what leaves the
// message entirely alone.
//
// None of these cases exercises intercept's recover(): every reachable
// nil/zero-value combination is caught by an explicit guard in hideToTray
// before any dereference that could panic, including NativeWindow() on a zero
// *application.WebviewWindow (it short-circuits on w.impl == nil and returns
// nil - verified against wails/v3@v3.0.0-beta.20 webview_window.go:1660-1665).
// The recover wrapper in intercept therefore has no test-reachable trigger
// today; it is defence-in-depth against a future change to NativeWindow(),
// TrayManager.HideMainWindow(), or handleWindowMinimise() introducing an
// unguarded dereference, not a path this suite can currently force.
func TestMinimizeGatePassThrough(t *testing.T) {
	const someHWND = uintptr(0x1234)

	t.Run("NonMinimizeMessageNeverConsultsSettings", func(t *testing.T) {
		// A nil app would panic if the gate looked past the message test, so a
		// clean pass-through here proves the cheap check really does come first.
		gate := &minimizeGate{trayAvailable: true}

		code, consumed := gate.intercept(someHWND, wmSysCommand, 0xF030, 0)
		if consumed || code != 0 {
			t.Errorf("intercept(SC_MAXIMIZE) = (%d, %v), want (0, false)", code, consumed)
		}
	})

	t.Run("TrayUnavailable", func(t *testing.T) {
		// FR-6: hiding with no tray icon to restore from would make the app
		// unreachable.
		app := withTempAppData(t)
		attachRecordingTray(t, app)
		gate := &minimizeGate{app: app, window: &application.WebviewWindow{}, trayAvailable: false}

		code, consumed := gate.intercept(someHWND, wmSysCommand, 0xF020, 0)
		if consumed || code != 0 {
			t.Errorf("intercept(SC_MINIMIZE) with no tray = (%d, %v), want (0, false)", code, consumed)
		}
	})

	t.Run("NilWindow", func(t *testing.T) {
		app := withTempAppData(t)
		attachRecordingTray(t, app)
		gate := &minimizeGate{app: app, window: nil, trayAvailable: true}

		code, consumed := gate.intercept(someHWND, wmSysCommand, 0xF020, 0)
		if consumed || code != 0 {
			t.Errorf("intercept(SC_MINIMIZE) with a nil window = (%d, %v), want (0, false)", code, consumed)
		}
	})

	t.Run("NilApp", func(t *testing.T) {
		gate := &minimizeGate{app: nil, window: &application.WebviewWindow{}, trayAvailable: true}

		code, consumed := gate.intercept(someHWND, wmSysCommand, 0xF020, 0)
		if consumed || code != 0 {
			t.Errorf("intercept(SC_MINIMIZE) with a nil app = (%d, %v), want (0, false)", code, consumed)
		}
	})

	t.Run("UnresolvableNativeWindow", func(t *testing.T) {
		// A zero WebviewWindow has a nil impl, so NativeWindow() returns nil
		// (wails webview_window.go:1660-1665). We cannot prove the message is
		// ours, so Windows must be allowed to minimise normally.
		app := withTempAppData(t)
		seen := attachRecordingTray(t, app)
		gate := &minimizeGate{app: app, window: &application.WebviewWindow{}, trayAvailable: true}

		code, consumed := gate.intercept(someHWND, wmSysCommand, 0xF020, 0)
		if consumed || code != 0 {
			t.Errorf("intercept(SC_MINIMIZE) for an unresolvable HWND = (%d, %v), want (0, false)", code, consumed)
		}
		if len(*seen) != 0 {
			t.Errorf("visibility callback fired %v for an unresolvable HWND, want no hide", *seen)
		}
	})
}
