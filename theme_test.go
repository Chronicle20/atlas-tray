package main

import (
	"runtime"
	"testing"

	"github.com/Chronicle20/atlas-tray/config"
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

// TestResolveThemeForStartup is the Go mirror of the frontend's applyResolved,
// and the one piece of the native-background feature testable on Linux: the
// stub in theme_other.go reports known == false, which pins FR-13's "if the OS
// preference cannot be determined, use light".
func TestResolveThemeForStartup(t *testing.T) {
	if got := resolveThemeForStartup(config.ThemeLight); got != config.ThemeLight {
		t.Errorf("resolveThemeForStartup(light) = %q, want %q", got, config.ThemeLight)
	}
	if got := resolveThemeForStartup(config.ThemeDark); got != config.ThemeDark {
		t.Errorf("resolveThemeForStartup(dark) = %q, want %q", got, config.ThemeDark)
	}

	// Garbage never reaches here (Load coerces it), but the function must not
	// resolve an unknown string to dark.
	if got := resolveThemeForStartup("blue"); got != config.ThemeLight {
		t.Errorf("resolveThemeForStartup(blue) = %q, want %q", got, config.ThemeLight)
	}

	if runtime.GOOS != "windows" {
		// FR-13: unknown OS preference resolves to light, because a white flash
		// is a cosmetic defect and a failed detection must not block startup.
		if got := resolveThemeForStartup(config.ThemeSystem); got != config.ThemeLight {
			t.Errorf("resolveThemeForStartup(system) with an unknown OS preference = %q, want %q", got, config.ThemeLight)
		}
	}
}
