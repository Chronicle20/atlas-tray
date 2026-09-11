# Minimize to Tray Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the window's minimize button hide the app to the system tray instead of sending it to the taskbar, gated on a new default-true `minimizeToTray` setting.

**Architecture:** The `SC_MINIMIZE` system command is consumed at the Win32 message level through Wails' supported `Options.Windows.WndProcInterceptor` hook, so no minimize animation ever runs. Because that hook's signature, `WindowsOptions`, and `WebviewWindow.NativeWindow()` are all platform-neutral Go types, the entire interception lives in one untagged file that compiles and unit-tests on the WSL dev host. The default-true configuration trap is solved with a custom `Settings.UnmarshalJSON` that seeds the default before decoding, so every `MigrationManager` decode path inherits it without a version bump.

**Tech Stack:** Go 1.24, Wails v3 `v3.0.0-beta.20`, `encoding/json`, Go stdlib `testing`.

**Spec:** `docs/tasks/task-005-minimize-to-tray/design.md` (PRD: `docs/tasks/task-005-minimize-to-tray/prd.md`)

## Global Constraints

- **Wails version:** `github.com/wailsapp/wails/v3 v3.0.0-beta.20`. Every API used here was verified against the module cache at that exact version. Do not substitute a remembered API shape.
- **Tests must run with the dev tag:** `go test -tags=dev ./... -count=1`. The default (production) tags expect embedded frontend assets that do not exist on a dev host.
- **Both build-tag variants must compile:** `go build ./...` **and** `go build -tags=production ./...`. `createAppWithBuildOptions` has one definition per tag; changing its signature in only one is a build break that the default command will not catch.
- **No win32 call may leak into a file Linux compiles.** This task introduces no build-tag pair (see design §8.1) precisely because it makes no win32 call — it only declares two ABI integer constants locally. If you find yourself importing `wails/v3/pkg/w32`, stop: every file in that package is `//go:build windows`.
- **No panics on the UI thread.** The interceptor runs inside the window procedure. A panic there kills a windowless tray app with no visible error. Recover, log, and fall through to normal minimize.
- **`CurrentSettingsVersion` stays at `1`.** No migration step, no version bump.
- **Field type stays `bool`.** Not `*bool`. See design §5 "Rejected".
- **`handleWindowMinimise` is unexported** (design §8.2), so **no** `wails3 generate bindings` run and **no** frontend change is part of this task.
- **Characteristic defect class to design against:** a swallowed error or missing key surviving as a plausible zero value that something later writes to disk. This is exactly the `minimizeToTray` default-true trap.
- **Docs use repo-relative paths.** No absolute home paths under `docs/`.

---

### Task 1: The `minimizeToTray` setting and its default-true decode

The whole risk of this task is concentrated here: an existing `settings.json` written before this field existed has no `minimizeToTray` key, and a plain `bool` decodes that absence to `false` — the opposite of the requirement — and then writes `false` back to disk at the next save of any kind.

**Files:**
- Modify: `config/models.go` (add `encoding/json` import; add field to `Settings`; add `MinimizeToTray: true` to `DefaultSettings()`; add `Settings.UnmarshalJSON`)
- Test: `config/settings_test.go` (append), `config/models_test.go` (append)

**Interfaces:**
- Consumes: nothing from earlier tasks.
- Produces:
  - `config.Settings.MinimizeToTray bool` with JSON tag `minimizeToTray`
  - `func (s *config.Settings) UnmarshalJSON(data []byte) error`
  - `config.DefaultSettings().MinimizeToTray == true`

- [ ] **Step 1: Write the failing tests**

Append to `config/models_test.go`:

```go
// TestDefaultSettingsMinimizeToTray covers FR-14 for the no-file case:
// MigrateSettings returns DefaultSettings() when settings.json is absent
// (config/migration.go:76-79), so this is the only guard for a fresh install.
func TestDefaultSettingsMinimizeToTray(t *testing.T) {
	if got := DefaultSettings().MinimizeToTray; got != true {
		t.Errorf("DefaultSettings().MinimizeToTray = %v, want true", got)
	}
}
```

Append to `config/settings_test.go`:

```go
// TestSettingsManager_LoadDefaultsMinimizeToTrayWhenAbsent covers FR-14 for an
// existing versioned file written before the field existed. This is the half
// that fails against a naive plain-bool implementation.
func TestSettingsManager_LoadDefaultsMinimizeToTrayWhenAbsent(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_mtt_absent")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsDir := filepath.Join(tempDir, "MapleLauncher")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("Failed to create settings dir: %v", err)
	}

	// A versioned settings file with no "minimizeToTray" key at all.
	body := `{"version":1,"data":{"configPath":"` +
		filepath.ToSlash(filepath.Join(settingsDir, "config.json")) +
		`","window":{"x":123,"y":234,"width":810,"height":620,"visible":true},` +
		`"minimizeToTrayOnClose":false,"debugConsole":true,"theme":"dark"}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error for a file with no minimizeToTray key: %v", err)
	}

	if got := sm.GetSettings().MinimizeToTray; got != true {
		t.Errorf("MinimizeToTray = %v for a file with no key, want true", got)
	}

	// FR-15: seeding the default must not disturb any other field.
	s := sm.GetSettings()
	if s.MinimizeToTrayOnClose != false {
		t.Errorf("MinimizeToTrayOnClose = %v, want false (preserved from file)", s.MinimizeToTrayOnClose)
	}
	if s.DebugConsole != true {
		t.Errorf("DebugConsole = %v, want true (preserved from file)", s.DebugConsole)
	}
	if s.Theme != ThemeDark {
		t.Errorf("Theme = %q, want %q (preserved from file)", s.Theme, ThemeDark)
	}
	if s.Window.X != 123 || s.Window.Y != 234 || s.Window.Width != 810 || s.Window.Height != 620 {
		t.Errorf("Window = %+v, want x=123 y=234 w=810 h=620 (preserved from file)", s.Window)
	}
	if s.Window.Visible != true {
		t.Errorf("Window.Visible = %v, want true (preserved from file)", s.Window.Visible)
	}
}

// TestSettingsManager_ExplicitFalseMinimizeToTraySurvivesRoundTrip is the other
// half of the pair. It fails against a "force true on every load"
// implementation, which the test above would happily accept. Neither half is
// redundant.
func TestSettingsManager_ExplicitFalseMinimizeToTraySurvivesRoundTrip(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_mtt_false")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsDir := filepath.Join(tempDir, "MapleLauncher")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("Failed to create settings dir: %v", err)
	}

	body := `{"version":1,"data":{"configPath":"` +
		filepath.ToSlash(filepath.Join(settingsDir, "config.json")) +
		`","window":{"x":100,"y":100,"width":800,"height":600,"visible":false},` +
		`"minimizeToTrayOnClose":true,"debugConsole":false,"theme":"light",` +
		`"minimizeToTray":false}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if got := sm.GetSettings().MinimizeToTray; got != false {
		t.Errorf("MinimizeToTray = %v after loading an explicit false, want false", got)
	}

	// Save and reload: an explicit false must not be resurrected as true. The
	// field has no omitempty, so Save writes the key and the reload sees it.
	if err := sm.Save(); err != nil {
		t.Fatalf("Save() returned error: %v", err)
	}

	reloaded := NewSettingsManager()
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load() after Save() returned error: %v", err)
	}
	if got := reloaded.GetSettings().MinimizeToTray; got != false {
		t.Errorf("MinimizeToTray = %v after save/reload round trip, want false", got)
	}

	// Prove the key actually reached disk, rather than the reload merely
	// happening to agree. Without this, a Save that drops the key entirely
	// would still pass the assertion above only by accident of the default.
	raw, err := os.ReadFile(filepath.Join(settingsDir, "settings.json"))
	if err != nil {
		t.Fatalf("Failed to read settings file back: %v", err)
	}
	if !strings.Contains(string(raw), `"minimizeToTray": false`) {
		t.Errorf("settings.json does not contain an explicit false minimizeToTray key:\n%s", raw)
	}
}

// TestSettingsManager_LegacyFlatFileDefaultsMinimizeToTray covers FR-15 for the
// legacy flat form, which MigrateSettings decodes through a separate
// json.Unmarshal call (config/migration.go:109-113). Both decode paths go
// through Settings.UnmarshalJSON, and this test is what proves the second one
// was not forgotten.
func TestSettingsManager_LegacyFlatFileDefaultsMinimizeToTray(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_mtt_legacy")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	settingsDir := filepath.Join(tempDir, "MapleLauncher")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("Failed to create settings dir: %v", err)
	}

	// Legacy flat form: no "version"/"data" wrapper, no minimizeToTray key.
	configPath := filepath.ToSlash(filepath.Join(settingsDir, "config.json"))
	body := `{"configPath":"` + configPath +
		`","window":{"x":11,"y":22,"width":640,"height":480,"visible":true},` +
		`"minimizeToTrayOnClose":false,"debugConsole":true,"theme":"dark"}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write legacy settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error for a legacy flat file: %v", err)
	}

	s := sm.GetSettings()
	if s.MinimizeToTray != true {
		t.Errorf("MinimizeToTray = %v after legacy migration, want true", s.MinimizeToTray)
	}
	if s.ConfigPath != configPath {
		t.Errorf("ConfigPath = %q, want %q", s.ConfigPath, configPath)
	}
	if s.MinimizeToTrayOnClose != false {
		t.Errorf("MinimizeToTrayOnClose = %v, want false", s.MinimizeToTrayOnClose)
	}
	if s.DebugConsole != true {
		t.Errorf("DebugConsole = %v, want true", s.DebugConsole)
	}
	if s.Theme != ThemeDark {
		t.Errorf("Theme = %q, want %q", s.Theme, ThemeDark)
	}
	if s.Window.X != 11 || s.Window.Y != 22 || s.Window.Width != 640 || s.Window.Height != 480 || !s.Window.Visible {
		t.Errorf("Window = %+v, want x=11 y=22 w=640 h=480 visible=true", s.Window)
	}
}
```

`config/settings_test.go` already imports `os`, `path/filepath`, and `testing`. Add `strings` to its import block:

```go
import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test -tags=dev ./config/ -run 'MinimizeToTray|LegacyFlatFile' -count=1 -v`

Expected: FAIL — compile error `s.MinimizeToTray undefined (type Settings has no field or method MinimizeToTray)`.

- [ ] **Step 3: Add the field, the default, and the presence-aware decode**

In `config/models.go`, add `encoding/json` to the import block:

```go
import (
	"encoding/json"
	"fmt"
	"strings"
)
```

Add the field to `Settings`, immediately after `MinimizeToTrayOnClose`:

```go
	// MinimizeToTray hides the window to the tray when the minimise button is
	// pressed, instead of sending it to the taskbar. Distinct from
	// MinimizeToTrayOnClose, which governs the close button; all four
	// combinations are valid. Defaults to true - see UnmarshalJSON.
	MinimizeToTray bool `json:"minimizeToTray"`
```

Add `MinimizeToTray: true` to `DefaultSettings()`, next to `MinimizeToTrayOnClose: true`:

```go
		MinimizeToTrayOnClose: true,
		MinimizeToTray:        true,
		DebugConsole:          false,
		Theme:                 ThemeLight,
```

Add the decode hook to `config/models.go`, immediately after `DefaultSettings()`:

```go
// UnmarshalJSON decodes settings with defaults pre-seeded, so a key that is
// absent from settings.json keeps its default instead of collapsing to Go's
// zero value.
//
// This exists for MinimizeToTray specifically (FR-14): it defaults to true, and
// without this hook an existing settings.json written before the field was
// introduced would load as false and then be saved back as false - a plausible
// zero value surviving a missing-key path and reaching disk, which is this
// codebase's characteristic defect.
//
// Both of MigrationManager's decode paths - the versioned wrapper's Data field
// and the legacy flat decode (migration.go:88, :110) - go through this method,
// so neither needs its own default handling and a future third path cannot
// forget it.
//
// Deliberately scoped: the seed contains only MinimizeToTray. Seeding the whole
// of DefaultSettings() would silently change the missing-key behaviour of
// MinimizeToTrayOnClose, Theme, and the window geometry.
//
// Any future field whose default is not its zero value MUST be seeded here.
func (s *Settings) UnmarshalJSON(data []byte) error {
	// A distinct type breaks the recursion; it has identical fields and tags.
	type settingsWire Settings

	wire := settingsWire{MinimizeToTray: true}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}

	*s = Settings(wire)
	return nil
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test -tags=dev ./config/ -run 'MinimizeToTray|LegacyFlatFile' -count=1 -v`

Expected: PASS, all four tests.

- [ ] **Step 5: Run the whole config package, including the existing suite**

Run: `go test -tags=dev -race ./config/ -count=1`

Expected: PASS. `Settings.UnmarshalJSON` now intercepts every settings decode in the package, so a regression here would show up in `TestSettingsManager_LoadsVersionedFile` and the theme coercion tests. If any of those fail, the decode hook is wrong — do not adjust the older tests to fit.

- [ ] **Step 6: Commit**

```bash
git add config/models.go config/models_test.go config/settings_test.go
git commit -m "feat(config): add minimizeToTray with a presence-aware default of true

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>"
```

---

### Task 2: `SettingsManager` accessors

**Files:**
- Modify: `config/settings.go` (add `GetMinimizeToTray` / `SetMinimizeToTray` next to the `MinimizeToTrayOnClose` pair at `config/settings.go:161-186`)
- Test: `config/settings_test.go` (append)

**Interfaces:**
- Consumes: `config.Settings.MinimizeToTray` (Task 1).
- Produces:
  - `func (sm *config.SettingsManager) GetMinimizeToTray() bool`
  - `func (sm *config.SettingsManager) SetMinimizeToTray(minimize bool) error`

- [ ] **Step 1: Write the failing test**

Append to `config/settings_test.go`:

```go
// TestSettingsManager_MinimizeToTrayAccessors round-trips the setter through
// disk. Asserting only the in-memory getter would pass even if saveLocked were
// never called, which is the failure that would strand the setting for the next
// launch.
func TestSettingsManager_MinimizeToTrayAccessors(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_mtt_accessors")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if got := sm.GetMinimizeToTray(); got != true {
		t.Errorf("GetMinimizeToTray() = %v on a fresh install, want true", got)
	}

	if err := sm.SetMinimizeToTray(false); err != nil {
		t.Fatalf("SetMinimizeToTray(false) returned error: %v", err)
	}
	if got := sm.GetMinimizeToTray(); got != false {
		t.Errorf("GetMinimizeToTray() = %v after SetMinimizeToTray(false), want false", got)
	}

	reloaded := NewSettingsManager()
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load() in a second manager returned error: %v", err)
	}
	if got := reloaded.GetMinimizeToTray(); got != false {
		t.Errorf("GetMinimizeToTray() = %v after reload, want false - the setter did not persist", got)
	}

	if err := sm.SetMinimizeToTray(true); err != nil {
		t.Fatalf("SetMinimizeToTray(true) returned error: %v", err)
	}
	if got := sm.GetMinimizeToTray(); got != true {
		t.Errorf("GetMinimizeToTray() = %v after SetMinimizeToTray(true), want true", got)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test -tags=dev ./config/ -run TestSettingsManager_MinimizeToTrayAccessors -count=1 -v`

Expected: FAIL — compile error `sm.GetMinimizeToTray undefined`.

- [ ] **Step 3: Add the accessors**

In `config/settings.go`, immediately after `GetMinimizeToTrayOnClose`:

```go
// GetMinimizeToTray reports whether the minimise button should hide the window
// to the tray. Read from the Win32 message loop's UI thread inside the minimise
// interceptor while SetMinimizeToTray may be writing, so the RLock is
// load-bearing rather than ceremonial.
func (sm *SettingsManager) GetMinimizeToTray() bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return sm.settings.MinimizeToTray
}
```

And immediately after `SetMinimizeToTrayOnClose`:

```go
// SetMinimizeToTray updates the minimise-to-tray setting and saves.
func (sm *SettingsManager) SetMinimizeToTray(minimize bool) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings.MinimizeToTray = minimize
	return sm.saveLocked()
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test -tags=dev -race ./config/ -count=1`

Expected: PASS, whole package.

- [ ] **Step 5: Commit**

```bash
git add config/settings.go config/settings_test.go
git commit -m "feat(config): add GetMinimizeToTray/SetMinimizeToTray accessors

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>"
```

---

### Task 3: `App.handleWindowMinimise` policy

**Files:**
- Modify: `app.go` (add `handleWindowMinimise` immediately after `HandleWindowClose`, which ends at `app.go:318`)
- Test: `app_test.go` (append; also replace the `t.Skip` at `app_test.go:29-34`)

**Interfaces:**
- Consumes: `config.SettingsManager.GetMinimizeToTray()` / `SetMinimizeToTray()` (Task 2), the existing `App.HideMainWindow()` (`app.go:276-280`).
- Produces: `func (a *App) handleWindowMinimise() bool` — reports "I handled it" (`true` = the caller must swallow the minimize). Note this is the **opposite polarity** from `HandleWindowClose`, which reports "allow the close".

- [ ] **Step 1: Write the failing tests**

Append to `app_test.go`:

```go
// withTempAppData points APPDATA at a fresh temp dir for the duration of a
// test, so SettingsManager.Load/Save touch a throwaway settings.json rather
// than the developer's real one. Returns a loaded App.
//
// This is what unblocks the settings-dependent cases that app_test.go
// previously had to skip.
func withTempAppData(t *testing.T) *App {
	t.Helper()

	tempDir := t.TempDir()
	originalAppData := os.Getenv("APPDATA")
	t.Cleanup(func() { os.Setenv("APPDATA", originalAppData) })
	os.Setenv("APPDATA", tempDir)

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
```

Replace the skipped subtest at `app_test.go:29-34` — it can now be written properly:

```go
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
```

`app_test.go` already imports `os`, `testing`, `config`, `tray`, and
`application`. The helpers above use all of them except `config`; if the
existing uses of `config` all disappear, remove the import rather than leaving a
blank identifier. Run `gofmt -l .` before committing — CI lints on
`ubuntu-latest` and a misaligned struct literal fails it.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test -tags=dev . -run 'HandleWindowMinimise|MinimizeAndCloseSettingsAreIndependent|TestHandleWindowClose' -count=1 -v`

Expected: FAIL — compile error `app.handleWindowMinimise undefined`.

- [ ] **Step 3: Implement `handleWindowMinimise`**

In `app.go`, immediately after `HandleWindowClose` (which ends at `app.go:318`):

```go
// handleWindowMinimise reports whether a minimise request was turned into a
// hide-to-tray. true means the caller must swallow the minimise; false means
// let Windows minimise normally.
//
// Note the return value means the opposite of HandleWindowClose's, which
// reports "allow the close". This one reports "I handled it". They are not
// interchangeable.
//
// It cannot fail, so it returns a plain bool - the Win32 interceptor that calls
// it has no error path to swallow.
//
// Unexported for the same reason as setQuitFunc: its only caller is
// minimizeGate in package main, and nothing in the frontend calls it. Exporting
// it would add a method to the generated JS surface that no caller uses, and
// oblige every future signature change to go through `wails3 generate
// bindings`.
func (a *App) handleWindowMinimise() bool {
	if a.settingsManager == nil {
		log.Println("No settings manager available, allowing normal minimise")
		return false
	}

	if !a.settingsManager.GetMinimizeToTray() {
		log.Println("Minimise to tray disabled, allowing normal minimise")
		return false
	}

	a.HideMainWindow()
	log.Println("Window hidden to tray instead of minimising")
	return true
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test -tags=dev -race . -count=1`

Expected: PASS, whole root package. `TestHandleWindowClose/MinimizeToTrayDisabled` must now report PASS rather than SKIP — confirm that in the `-v` output if in doubt.

- [ ] **Step 5: Commit**

```bash
git add app.go app_test.go
git commit -m "feat(app): add handleWindowMinimise and unskip the close-disabled test

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>"
```

---

### Task 4: The `SC_MINIMIZE` interceptor

**Files:**
- Create: `minimize.go` (no build tag — see Global Constraints)
- Test: `minimize_test.go` (create)

**Interfaces:**
- Consumes: `App.handleWindowMinimise()` (Task 3).
- Produces:
  - `func isMinimizeSysCommand(msg uint32, wParam uintptr) bool`
  - `type minimizeGate struct { app *App; window *application.WebviewWindow; trayAvailable bool }`
  - `func (g *minimizeGate) intercept(hwnd uintptr, msg uint32, wParam, lParam uintptr) (uintptr, bool)` — assignable to `application.WindowsOptions.WndProcInterceptor`, whose type is `func(hwnd uintptr, msg uint32, wParam, lParam uintptr) (returnCode uintptr, shouldReturn bool)` (verified at `pkg/application/application_options.go:276`).

- [ ] **Step 1: Write the failing tests**

Create `minimize_test.go`:

```go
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
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test -tags=dev . -run 'IsMinimizeSysCommand|MinimizeGatePassThrough' -count=1 -v`

Expected: FAIL — compile error `undefined: wmSysCommand`, `undefined: minimizeGate`.

- [ ] **Step 3: Write `minimize.go`**

```go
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
	return msg == wmSysCommand && wParam&scMask == scMinimize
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
```

Note on the `uintptr(native)` conversion: `NativeWindow()` returns `unsafe.Pointer`, and converting it to `uintptr` for an equality comparison against an HWND Windows handed us is the one place `unsafe` is involved. There is no pointer arithmetic and no round trip back to a pointer. If `go vet` objects, do **not** silence it — report it; it would mean the conversion needs a different shape.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test -tags=dev . -run 'IsMinimizeSysCommand|MinimizeGatePassThrough' -count=1 -v`

Expected: PASS.

- [ ] **Step 5: Run the full root package plus vet**

Run: `go test -tags=dev -race . -count=1 && go vet -tags=dev ./...`

Expected: PASS, no vet diagnostics.

- [ ] **Step 6: Commit**

```bash
git add minimize.go minimize_test.go
git commit -m "feat: intercept SC_MINIMIZE and route it to hide-to-tray

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>"
```

---

### Task 5: Wire the gate into the application options

Nothing from Tasks 1-4 runs in production until the gate reaches `application.Options`. `createAppWithBuildOptions` is defined twice — once per build tag — and both copies carry an identical `Windows: application.WindowsOptions{...}` block with an identical comment. Rather than add a second field to a second copy, extract the block into one untagged helper.

**Files:**
- Create: `app_options.go` (no build tag)
- Modify: `build_dev.go` (signature + `Windows:` block), `build_production.go` (signature + `Windows:` block), `main.go` (construct the gate, pass it, fill it in after the tray)

**Interfaces:**
- Consumes: `minimizeGate` and `(*minimizeGate).intercept` (Task 4).
- Produces:
  - `func windowsAppOptions(gate *minimizeGate) application.WindowsOptions`
  - `func createAppWithBuildOptions(appService *App, gate *minimizeGate) *application.App` — **both** the `!production` and the `production` definition must take the new parameter.

- [ ] **Step 1: Create the shared options helper**

Create `app_options.go`:

```go
package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// windowsAppOptions builds the Windows half of application.Options. It is
// shared by both createAppWithBuildOptions definitions (build_dev.go and
// build_production.go) so the two cannot drift - they previously carried an
// identical copy of this block.
//
// A nil gate leaves WndProcInterceptor nil, which Wails checks before calling
// (application_windows.go:239).
func windowsAppOptions(gate *minimizeGate) application.WindowsOptions {
	opts := application.WindowsOptions{
		// This is the Windows counterpart of the Mac
		// ApplicationShouldTerminateAfterLastWindowClosed option, and it is the
		// one that matters for our only target platform. Without it,
		// unregisterWindow (application_windows.go:341) posts a quit message as
		// soon as the last window closes, so closing the launcher window would
		// exit the process instead of leaving it running in the tray.
		DisableQuitOnLastWindowClosed: true,
	}

	if gate != nil {
		// Called for every message in the application, on the UI thread. See
		// minimize.go for why this is an interceptor rather than a subclass or
		// a WindowMinimise listener.
		opts.WndProcInterceptor = gate.intercept
	}

	return opts
}
```

- [ ] **Step 2: Update `build_dev.go`**

Change the signature and replace the inline `Windows:` block (delete the comment that moved into `app_options.go`):

```go
// createAppWithBuildOptions creates the application with development-specific settings
func createAppWithBuildOptions(appService *App, gate *minimizeGate) *application.App {
	app := application.New(application.Options{
		Name:        "MapleStory Launcher",
		Description: "A desktop application for managing multiple MapleStory installations through a unified tray interface",
		Services: []application.Service{
			application.NewService(appService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		Windows: windowsAppOptions(gate),
		// Development-specific options enable more debugging
		// (Keep default logger and other debugging features enabled)
	})

	return app
}
```

- [ ] **Step 3: Update `build_production.go`**

Identical treatment; the `Logger:` line stays:

```go
// createAppWithBuildOptions creates the application with production-specific settings
func createAppWithBuildOptions(appService *App, gate *minimizeGate) *application.App {
	app := application.New(application.Options{
		Name:        "MapleStory Launcher",
		Description: "A desktop application for managing multiple MapleStory installations through a unified tray interface",
		Services: []application.Service{
			application.NewService(appService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		Windows: windowsAppOptions(gate),
		// Production-specific optimizations
		Logger: productionLogger(appService),
	})

	return app
}
```

- [ ] **Step 4: Wire the gate in `main.go`**

Replace the `app := createAppWithBuildOptions(appService)` line (`main.go:55`) with:

```go
	// The gate is constructed before the application because the interceptor
	// closure has to be in Options at application.New time. Its window and
	// trayAvailable fields are filled in below, once both exist - see the
	// ordering note on minimizeGate.
	gate := &minimizeGate{app: appService}

	app := createAppWithBuildOptions(appService, gate)
```

Then, immediately after the existing `mainWindow.RegisterHook(events.Common.WindowClosing, ...)` block (so a reader finds the close/minimise pair together), add:

```go
	// Turn the minimise button into "hide to tray", the counterpart of the
	// close hook above.
	//
	// Unlike close, this cannot be a Wails event: events.Windows.WindowMinimise
	// is emitted from the SIZE_MINIMIZED arm (webview_window_windows.go:1827),
	// i.e. after Windows has already animated the window into the taskbar.
	// Consuming SC_MINIMIZE in the WndProcInterceptor is what makes it
	// flash-free. The mechanics live in minimize.go.
	//
	// Both fields are written here, before app.Run(), on the goroutine that
	// calls it - which is the ordering minimizeGate documents as required.
	//
	// With no tray the interception is disabled entirely: hiding a window with
	// no icon to restore it from would make the app unreachable (FR-6).
	gate.window = mainWindow
	gate.trayAvailable = trayErr == nil
```

- [ ] **Step 5: Verify both build-tag variants compile and everything still passes**

Run:

```bash
go build ./... && go build -tags=production ./... && go vet -tags=dev ./... && go test -tags=dev -race . ./config/ -count=1
```

Expected: all green. If `go build -tags=production ./...` fails with "not enough arguments in call to createAppWithBuildOptions", the production copy was missed — that is the exact break the default `go build` does not catch.

Note: `go build -tags=production ./...` requires the embedded frontend assets to exist. If it fails on a missing `frontend/dist`, run `cd frontend && npm ci && npm run build` once, then retry — and report if it still fails.

- [ ] **Step 6: Commit**

```bash
git add app_options.go build_dev.go build_production.go main.go
git commit -m "feat: install the minimise interceptor and share the Windows options block

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>"
```

---

### Task 6: Document the setting and record the Windows verification checklist

The setting has no UI by design, so `README.md` is the only place a user can discover it. The manual checklist is recorded in the task folder because none of the automated tests prove the window actually vanishes.

**Files:**
- Modify: `README.md` (the settings JSON sample around `README.md:120-131` and the Configuration Fields list around `README.md:160-163`)
- Create: `docs/tasks/task-005-minimize-to-tray/windows-verification.md`

**Interfaces:**
- Consumes: the `minimizeToTray` key (Task 1).
- Produces: no code.

- [ ] **Step 1: Update the README settings sample**

Change the JSON block to include the new key:

```json
{
  "configPath": "C:\\Users\\Username\\AppData\\Roaming\\MapleLauncher\\config.json",
  "window": {
    "x": 100,
    "y": 100,
    "width": 800,
    "height": 600
  },
  "minimizeToTrayOnClose": true,
  "minimizeToTray": true
}
```

- [ ] **Step 2: Update the Configuration Fields list**

Under `#### Settings`, after the `minimizeToTrayOnClose` bullet:

```markdown
- `minimizeToTray`: Whether pressing the minimize button hides the window to the
  tray instead of the taskbar. Defaults to `true`; independent of
  `minimizeToTrayOnClose`, so either can be turned off on its own. Editable only
  by hand — there is no settings UI for it.
```

- [ ] **Step 3: Write the manual Windows verification checklist**

Create `docs/tasks/task-005-minimize-to-tray/windows-verification.md`:

```markdown
# task-005 — Manual Windows Verification

CI green means "compiles and unit tests pass on windows-latest". None of the
automated tests in this task prove the window actually vanishes, that no taskbar
button appears, or that the interceptor does not destabilise the message loop.
Run this on a real Windows 10 1809+ / Windows 11 desktop before calling the task
done.

Build: `task build`, then launch the produced binary (not `wails3 dev`, so the
production build tags and the `-H windowsgui` link are the ones under test).

## Default behaviour (`minimizeToTray` absent or `true`)

- [ ] Pressing minimize hides the app with **no** visible taskbar flash and no
      minimize animation.
- [ ] While hidden, there is no taskbar button; the tray icon is present.
- [ ] Clicking the tray icon restores the window at its prior size and position,
      focused and immediately interactive (typing and clicking work without a
      drag or a second click).
- [ ] Repeated minimize/restore cycles (10+) do not panic, leak a window, or
      leave a stuck taskbar button.
- [ ] `settings.json` shows `"visible": false` while hidden and `true` after
      restore.

## Opt-out (`"minimizeToTray": false`, edited by hand, app restarted)

- [ ] Minimize goes to the taskbar exactly as it did before this change.
- [ ] Restoring from the taskbar produces a usable window.
- [ ] Close still minimizes to tray, confirming the two settings are
      independent.

## Tray unavailable

- [ ] With the tray failing to initialise, minimize goes to the taskbar and the
      app stays reachable.

## Non-regression on other window commands

- [ ] Maximize, restore, close, move, and resize are all unaffected.
- [ ] <kbd>Win</kbd>+<kbd>D</kbd> minimizes to the taskbar (expected: out of
      scope per FR-5) and restoring from there produces a usable window that can
      then be minimized to the tray normally.
- [ ] Quitting while tray-minimized and relaunching starts hidden to tray, per
      `window.visible` = `false`.
- [ ] No panic on startup or on exit.

## Result

Record pass/fail and the Windows build tested here:
```

- [ ] **Step 4: Final full verification**

Run:

```bash
go build ./... && go build -tags=production ./... && go vet -tags=dev ./... && go test -tags=dev ./... -count=1
```

Expected: all green. Capture the actual output; do not report completion from memory.

- [ ] **Step 5: Commit**

```bash
git add README.md docs/tasks/task-005-minimize-to-tray/windows-verification.md
git commit -m "docs: document minimizeToTray and the Windows verification checklist

Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>"
```

---

## Definition of Done

Automated (WSL):

- [ ] `go build ./...` passes.
- [ ] `go build -tags=production ./...` passes.
- [ ] `go vet -tags=dev ./...` is clean.
- [ ] `go test -tags=dev ./... -count=1` passes.
- [ ] `go test -tags=dev -race . ./config/ -count=1` passes.
- [ ] `TestHandleWindowClose/MinimizeToTrayDisabled` reports PASS, not SKIP.

Not run in this task, deliberately:

- `wails3 generate bindings` — no bound method changed (`handleWindowMinimise`
  is unexported, design §8.2).
- `npm run build` — no frontend file changed.

Manual (required, Windows only): every item in
`docs/tasks/task-005-minimize-to-tray/windows-verification.md`.

Then run the code review step (`superpowers:requesting-code-review`, which will
dispatch `plan-adherence-reviewer` and `backend-guidelines-reviewer`; the
frontend reviewer is not applicable) before opening a PR.
