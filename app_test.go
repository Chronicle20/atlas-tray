package main

import (
	"os"
	"testing"

	"github.com/Chronicle20/atlas-tray/config"
	"github.com/Chronicle20/atlas-tray/tray"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestHandleWindowClose(t *testing.T) {
	// Test with minimize to tray enabled (default)
	t.Run("MinimizeToTrayEnabled", func(t *testing.T) {
		app := NewApp()

		// The default setting should be minimize to tray = true
		if app.settingsManager.GetMinimizeToTrayOnClose() != true {
			t.Error("Expected default MinimizeToTrayOnClose to be true")
		}

		// When minimize to tray is enabled, HandleWindowClose should return false (don't close)
		shouldClose := app.HandleWindowClose()
		if shouldClose {
			t.Error("Expected HandleWindowClose to return false when minimize to tray is enabled")
		}
	})

	// Test with minimize to tray disabled
	t.Run("MinimizeToTrayDisabled", func(t *testing.T) {
		app := withTempAppData(t)
		attachRecordingTray(t, app)

		if err := app.settingsManager.SetMinimizeToTrayOnClose(false); err != nil {
			t.Fatalf("SetMinimizeToTrayOnClose(false) returned error: %v", err)
		}

		// With minimize-to-tray-on-close off, the close is allowed through.
		if shouldClose := app.HandleWindowClose(); !shouldClose {
			t.Error("Expected HandleWindowClose to return true when minimize to tray on close is disabled")
		}
	})

	// Test with nil settings manager
	t.Run("NilSettingsManager", func(t *testing.T) {
		app := &App{
			settingsManager: nil, // Simulate case where settings manager isn't initialized
		}

		// When settings manager is nil, should allow normal close
		shouldClose := app.HandleWindowClose()
		if !shouldClose {
			t.Error("Expected HandleWindowClose to return true when settings manager is nil")
		}
	})
}

func TestWindowVisibilityToggling(t *testing.T) {
	t.Run("WithTrayManager", func(t *testing.T) {
		app := NewApp()

		// Create mock app and window for tray manager
		wailsApp := &application.App{}
		window := &application.WebviewWindow{}

		// Set up tray manager
		trayManager := tray.NewTrayManager(wailsApp, window)
		app.SetTrayManager(trayManager)

		// Test IsMainWindowVisible with tray manager
		visible := app.IsMainWindowVisible()
		_ = visible // Use variable to avoid unused variable error

		// Note: Can't test actual toggle/show/hide with mock window as it causes panic
		// These methods work correctly in actual runtime as verified by integration tests
		// Just test that the methods exist and are callable (type checking)
		_ = app.ToggleMainWindow    // Method exists
		_ = app.ShowMainWindow      // Method exists
		_ = app.HideMainWindow      // Method exists
		_ = app.IsMainWindowVisible // Method exists
	})

	t.Run("WithoutTrayManager", func(t *testing.T) {
		app := NewApp()
		// Don't set tray manager (nil)

		// Test IsMainWindowVisible without tray manager
		visible := app.IsMainWindowVisible()
		if visible {
			t.Error("Expected IsMainWindowVisible to return false when tray manager is nil")
		}

		// Test that other methods don't panic when tray manager is nil
		app.ToggleMainWindow()
		app.ShowMainWindow()
		app.HideMainWindow()
	})
}

func TestApp_SetThemeDelegates(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "app_set_theme")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	app := NewApp()
	if err := app.settingsManager.Load(); err != nil {
		t.Fatalf("settings load failed: %v", err)
	}

	if err := app.SetTheme(config.ThemeDark); err != nil {
		t.Fatalf("SetTheme(dark) returned error: %v", err)
	}

	// Read it back through the bound getter the frontend actually uses, so this
	// covers the GetSettings surface as well as the manager field.
	if got := app.GetSettings().Theme; got != config.ThemeDark {
		t.Errorf("GetSettings().Theme = %q, want %q", got, config.ThemeDark)
	}
}

func TestApp_SetThemePropagatesError(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "app_set_theme_err")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	app := NewApp()
	if err := app.settingsManager.Load(); err != nil {
		t.Fatalf("settings load failed: %v", err)
	}

	if err := app.SetTheme(config.ThemeDark); err != nil {
		t.Fatalf("SetTheme(dark) returned error: %v", err)
	}

	if err := app.SetTheme("blue"); err == nil {
		t.Fatal("SetTheme(\"blue\") returned nil, want the manager's validation error")
	}

	// The invalid call must not have mutated the previously stored theme.
	if got := app.GetSettings().Theme; got != config.ThemeDark {
		t.Errorf("GetSettings().Theme = %q after rejected SetTheme, want unchanged %q", got, config.ThemeDark)
	}
}

// TestApp_SetThemeNilManager pins the existing nil-manager convention shared by
// UpdateWindowState, SetMinimizeToTrayOnClose and SetConfigPath. It is a success
// report with no write, which is only reachable from a test that nils the
// manager deliberately - documented here so a reader does not mistake it for a
// silent-failure bug.
func TestApp_SetThemeNilManager(t *testing.T) {
	app := &App{}

	if err := app.SetTheme(config.ThemeSystem); err != nil {
		t.Errorf("SetTheme with a nil settingsManager returned %v, want nil per existing convention", err)
	}
}

// withTempAppData points APPDATA at a fresh temp dir for the duration of a
// test, so SettingsManager.Load/Save touch a throwaway settings.json rather
// than the developer's real one. Returns a loaded App.
//
// This is what unblocks the settings-dependent cases that app_test.go
// previously had to skip.
func withTempAppData(t *testing.T) *App {
	t.Helper()

	tempDir := t.TempDir()
	t.Setenv("APPDATA", tempDir)

	app := NewApp()
	if err := app.settingsManager.Load(); err != nil {
		t.Fatalf("Failed to load settings into temp APPDATA: %v", err)
	}
	return app
}

// attachRecordingTray gives the App a real TrayManager over a zero
// WebviewWindow and records every visibility callback. A zero window's Hide()
// is safe: it sets options.Hidden and skips InvokeSync because impl is nil
// (wails webview_window.go:528-534), the same shape TestWindowVisibilityToggling
// already relies on.
//
// Recording the callback is what makes the "returns true" assertion
// discriminating - without it, a handleWindowMinimise that returns true and
// forgets to hide still passes.
func attachRecordingTray(t *testing.T, app *App) *[]bool {
	t.Helper()

	var seen []bool
	trayManager := tray.NewTrayManager(&application.App{}, &application.WebviewWindow{})
	trayManager.SetWindowVisibilityCallback(func(visible bool) {
		seen = append(seen, visible)
	})
	app.SetTrayManager(trayManager)
	return &seen
}

func TestHandleWindowMinimise(t *testing.T) {
	t.Run("NilSettingsManager", func(t *testing.T) {
		app := &App{settingsManager: nil}

		if handled := app.handleWindowMinimise(); handled {
			t.Error("handleWindowMinimise() = true with a nil settings manager, want false")
		}
	})

	t.Run("NilTrayManager", func(t *testing.T) {
		app := withTempAppData(t)
		// Don't attach a tray manager: HideMainWindow would be a silent no-op,
		// so handleWindowMinimise must not report "handled" for it.

		if !app.settingsManager.GetMinimizeToTray() {
			t.Fatal("expected minimizeToTray to default to true")
		}

		if handled := app.handleWindowMinimise(); handled {
			t.Error("handleWindowMinimise() = true with a nil tray manager, want false")
		}
	})

	t.Run("MinimizeToTrayDisabled", func(t *testing.T) {
		app := withTempAppData(t)
		seen := attachRecordingTray(t, app)

		if err := app.settingsManager.SetMinimizeToTray(false); err != nil {
			t.Fatalf("SetMinimizeToTray(false) returned error: %v", err)
		}

		if handled := app.handleWindowMinimise(); handled {
			t.Error("handleWindowMinimise() = true with minimizeToTray false, want false")
		}
		if len(*seen) != 0 {
			t.Errorf("visibility callback fired %v with minimizeToTray false, want no hide", *seen)
		}
	})

	t.Run("MinimizeToTrayEnabled", func(t *testing.T) {
		app := withTempAppData(t)
		seen := attachRecordingTray(t, app)

		if !app.settingsManager.GetMinimizeToTray() {
			t.Fatal("expected minimizeToTray to default to true")
		}

		if handled := app.handleWindowMinimise(); !handled {
			t.Error("handleWindowMinimise() = false with minimizeToTray true, want true")
		}
		if len(*seen) != 1 || (*seen)[0] != false {
			t.Errorf("visibility callback saw %v, want exactly one false - the window was not hidden", *seen)
		}
	})
}

// TestMinimizeAndCloseSettingsAreIndependent covers the PRD's four-combination
// requirement. The two settings are separate booleans over separate code
// paths; this is the test that fails if either handler reads the other's key.
func TestMinimizeAndCloseSettingsAreIndependent(t *testing.T) {
	cases := []struct {
		name           string
		minimizeToTray bool
		toTrayOnClose  bool
		wantMinHandled bool
		wantAllowClose bool
	}{
		{"BothEnabled", true, true, true, false},
		{"MinimizeOnly", true, false, true, true},
		{"CloseOnly", false, true, false, false},
		{"BothDisabled", false, false, false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := withTempAppData(t)
			attachRecordingTray(t, app)

			if err := app.settingsManager.SetMinimizeToTray(tc.minimizeToTray); err != nil {
				t.Fatalf("SetMinimizeToTray returned error: %v", err)
			}
			if err := app.settingsManager.SetMinimizeToTrayOnClose(tc.toTrayOnClose); err != nil {
				t.Fatalf("SetMinimizeToTrayOnClose returned error: %v", err)
			}

			if got := app.handleWindowMinimise(); got != tc.wantMinHandled {
				t.Errorf("handleWindowMinimise() = %v, want %v", got, tc.wantMinHandled)
			}
			if got := app.HandleWindowClose(); got != tc.wantAllowClose {
				t.Errorf("HandleWindowClose() = %v, want %v", got, tc.wantAllowClose)
			}
		})
	}
}
