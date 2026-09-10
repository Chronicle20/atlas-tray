//go:build windows

package main

import "golang.org/x/sys/windows/registry"

// osPrefersDarkTheme reports whether Windows is set to a dark app theme, by
// reading:
//
//	HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize
//	  AppsUseLightTheme  (REG_DWORD)  0 = dark, 1 = light
//
// The second return is false when the preference could not be determined - the
// key is absent on some Windows 10 installs that have never opened the
// personalisation page - in which case callers must treat it as light (FR-13,
// NFR-1). A missing key is not an error condition here.
//
// This uses golang.org/x/sys/windows/registry rather than a hand-rolled
// syscall.NewLazyDLL on advapi32 (as console_windows.go does for AllocConsole)
// because RegGetValueW has a typed wrapper worth using, and this repo's history
// of win32 breakage makes the typed path the correct trade.
func osPrefersDarkTheme() (dark bool, known bool) {
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return false, false
	}
	defer key.Close()

	value, _, err := key.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false, false
	}

	return value == 0, true
}
