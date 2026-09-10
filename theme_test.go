package main

import (
	"runtime"
	"testing"
)

// TestOSPrefersDarkThemeStub pins the contract of the non-Windows stub, which is
// what lets resolveThemeForStartup be tested on Linux at all. On Windows the
// same call reads the registry and either answer is legitimate, so the
// assertion is scoped to the platform whose behaviour is fixed.
func TestOSPrefersDarkThemeStub(t *testing.T) {
	dark, known := osPrefersDarkTheme()

	if runtime.GOOS == "windows" {
		// Nothing to assert: the value depends on the machine's personalisation
		// setting. The point is only that the call does not panic.
		return
	}

	if known {
		t.Error("osPrefersDarkTheme() reported known = true off Windows; the stub must report unknown")
	}
	if dark {
		t.Error("osPrefersDarkTheme() reported dark = true off Windows; the stub must report light")
	}
}
