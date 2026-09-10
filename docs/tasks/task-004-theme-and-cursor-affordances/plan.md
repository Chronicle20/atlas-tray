# Theme Selection and Cursor Affordances Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let the user pick Light/Dark/System from the header, persist it in `settings.json`, apply it before first paint and on the native window background, and give every clickable element a cursor that says it is clickable.

**Architecture:** The theme preference is one string in `settings.json` (source of truth), mirrored into `localStorage` purely so it can be read synchronously before React's first paint. A new `hooks/use-theme.ts` owns resolution, the `matchMedia` subscription (registered only under `"system"`), the mirror write, and the post-mount reconciliation against `GetSettings()`. Applying a theme means toggling the `dark` class on `document.documentElement` — the `.dark` palette and `@custom-variant dark` rule already exist in `index.css`. Go reads the Windows registry behind a `//go:build windows` file (with a non-Windows stub) to resolve `"system"` for the native `BackgroundColour`. Cursor affordances are a mechanical pass over one `cva` base string, two hand-written Radix class lists, and two bare `<button>` tags.

**Tech Stack:** Go 1.24, Wails v3 alpha.24, `golang.org/x/sys/windows/registry`, React 18 + TypeScript, Tailwind v4, shadcn/ui, `@radix-ui/react-dropdown-menu`, `lucide-react`.

**Spec:** `docs/tasks/task-004-theme-and-cursor-affordances/design.md` (PRD: `docs/tasks/task-004-theme-and-cursor-affordances/prd.md`)

## Global Constraints

- The theme preference is exactly one of `"light"`, `"dark"`, `"system"`. Default is `"light"` (FR-1, FR-2).
- `CurrentSettingsVersion` stays at **1**. No migration step. Coercion in `Load()` carries CS-2/CS-3 instead.
- The accepted-value list exists in **exactly one place**: `config/models.go`. `config/settings.go`, `app.go`, and `validation/validation.go` all reference it. `config` must never import `validation` (cycle).
- `localStorage` key is exactly `atlas-tray-theme`. It holds only the theme string, is never a source of truth, and nothing else is ever stored there (NFR-6).
- Applying a theme means toggling the `dark` class on `document.documentElement`. No inline styles, no second stylesheet, no re-styling context (FR-6).
- Windows-only code lives behind `//go:build windows` with a `//go:build !windows` stub alongside. `go build ./...` must succeed on Linux.
- Dark native background is `application.NewRGB(10, 10, 11)` — `hsl(240 10% 3.9%)` from `--background` in `frontend/src/index.css:76`. Light stays `application.NewRGB(255, 255, 255)`.
- Only one new npm dependency is permitted: `@radix-ui/react-dropdown-menu` (NFR-5).
- The `matchMedia` listener is registered only while the preference is `"system"` and torn down otherwise (OQ-3).
- Go tests run as `go test -tags=dev ./... -count=1`. The `-tags=dev` flag is mandatory — the default production tags expect embedded frontend assets that do not exist until a frontend build.
- Frontend verification is `npm run build` (which runs `tsc`) only. There is no frontend test runner. A type error is a test failure (NFR-7).
- The drag handle in `InstallationItem.tsx:85` keeps `cursor-grab active:cursor-grabbing` and must **not** become `cursor-pointer` (FR-27).
- Recorded constraint: **a disabled `asChild` Button must not be introduced** without revisiting Task 9's removal of `disabled:pointer-events-none`.
- Accepted limitation (FR-14): a runtime theme change does not repaint the native window background. Do not work around this with an unverified Wails v3 API.

---

### Task 1: Theme constants and normalization in `config`

**Files:**
- Modify: `config/models.go` (add constants + helpers after the `CurrentSettingsVersion` const block; add `Theme` field to `Settings` at line 47-58; add default in `DefaultSettings()` at line 61-74)
- Test: `config/models_test.go` (append)

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `config.ThemeLight = "light"`, `config.ThemeDark = "dark"`, `config.ThemeSystem = "system"` (untyped string constants)
  - `func config.IsValidTheme(theme string) bool`
  - `func config.NormalizeTheme(theme string) string`
  - `config.Settings.Theme string` with JSON tag `theme`
  - `config.DefaultSettings().Theme == config.ThemeLight`

- [ ] **Step 1: Write the failing tests**

Append to `config/models_test.go`:

```go
func TestIsValidTheme(t *testing.T) {
	tests := []struct {
		theme string
		want  bool
	}{
		{"light", true},
		{"dark", true},
		{"system", true},
		{"", false},
		{"blue", false},
		{"LIGHT", false}, // case-sensitive: the file stores lowercase only
		{" light", false},
	}

	for _, tt := range tests {
		if got := IsValidTheme(tt.theme); got != tt.want {
			t.Errorf("IsValidTheme(%q) = %v, want %v", tt.theme, got, tt.want)
		}
	}
}

func TestNormalizeTheme(t *testing.T) {
	tests := []struct {
		name  string
		theme string
		want  string
	}{
		{"empty means a build predating the field (CS-2)", "", ThemeLight},
		{"light passes through", "light", ThemeLight},
		{"dark passes through", "dark", ThemeDark},
		{"system passes through", "system", ThemeSystem},
		{"hand-edited garbage coerces to light (CS-3)", "blue", ThemeLight},
		{"wrong case is not a valid value", "LIGHT", ThemeLight},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeTheme(tt.theme); got != tt.want {
				t.Errorf("NormalizeTheme(%q) = %q, want %q", tt.theme, got, tt.want)
			}
		})
	}
}

func TestDefaultSettingsTheme(t *testing.T) {
	// FR-2/CS-1: a fresh install must look exactly like the current build.
	if got := DefaultSettings().Theme; got != ThemeLight {
		t.Errorf("DefaultSettings().Theme = %q, want %q", got, ThemeLight)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test -tags=dev ./config/ -run 'TestIsValidTheme|TestNormalizeTheme|TestDefaultSettingsTheme' -count=1 -v`

Expected: FAIL to compile — `undefined: IsValidTheme`, `undefined: NormalizeTheme`, `undefined: ThemeLight`, and `DefaultSettings().Theme` undefined on the struct.

- [ ] **Step 3: Add the constants and helpers**

In `config/models.go`, immediately after the existing version const block (lines 8-12):

```go
// The three accepted theme preferences. This is the single accepted-value list
// (CS-4): config/settings.go's load coercion, app.go's SetTheme validation, and
// validation/validation.go's validateTheme all reference these. It lives here
// rather than in validation because validation already imports config, and the
// reverse would be an import cycle.
const (
	ThemeLight  = "light"
	ThemeDark   = "dark"
	ThemeSystem = "system"
)

// IsValidTheme reports whether theme is one of the three accepted preferences.
// Comparison is exact: settings.json stores lowercase, so "LIGHT" is invalid.
func IsValidTheme(theme string) bool {
	switch theme {
	case ThemeLight, ThemeDark, ThemeSystem:
		return true
	default:
		return false
	}
}

// NormalizeTheme returns theme when it is valid and ThemeLight otherwise.
// Empty means "written by a build predating this field" (CS-2); anything else
// non-empty means a hand-edited file (CS-3). Both resolve to light rather than
// failing, because the load path must not refuse to start.
//
// Note the asymmetry with IsValidTheme, which is intentional: NormalizeTheme
// never rejects, IsValidTheme does, because SetTheme has to tell its caller
// they were wrong.
func NormalizeTheme(theme string) string {
	if IsValidTheme(theme) {
		return theme
	}
	return ThemeLight
}
```

- [ ] **Step 4: Add the `Theme` field to `Settings`**

In `config/models.go`, append the field to the `Settings` struct after `DebugConsole`:

```go
	DebugConsole bool `json:"debugConsole"`

	// Theme is the user's theme preference: "light", "dark", or "system".
	// Coerced through NormalizeTheme on load, so anything read from here is
	// always one of those three.
	Theme string `json:"theme"`
}
```

And in `DefaultSettings()`, after `DebugConsole: false,`:

```go
		MinimizeToTrayOnClose: true,
		DebugConsole:          false,
		Theme:                 ThemeLight,
	}
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test -tags=dev ./config/ -run 'TestIsValidTheme|TestNormalizeTheme|TestDefaultSettingsTheme' -count=1 -v`

Expected: PASS, three tests.

- [ ] **Step 6: Run the whole config package for regressions**

Run: `go test -tags=dev ./config/ -count=1`

Expected: PASS. If `config/settings_format_test.go` asserts an exact JSON body, it will now see a `"theme"` key — update that expectation to include `"theme": "light"` rather than deleting the assertion.

- [ ] **Step 7: Commit**

```bash
git add config/models.go config/models_test.go
git commit -m "feat(config): add theme preference field and accepted-value list"
```

---

### Task 2: Load coercion and `GetTheme`/`SetTheme` on `SettingsManager`

**Files:**
- Modify: `config/settings.go` (coercion in `Load()` at lines 56-66; new methods beside `GetDebugConsole`/`SetMinimizeToTrayOnClose` at lines 165-180)
- Test: `config/settings_test.go` (append)

**Interfaces:**
- Consumes: `config.ThemeLight`, `config.IsValidTheme`, `config.NormalizeTheme` (Task 1).
- Produces:
  - `func (sm *SettingsManager) GetTheme() string`
  - `func (sm *SettingsManager) SetTheme(theme string) error`

- [ ] **Step 1: Write the failing tests**

Append to `config/settings_test.go`:

```go
// TestSettingsManager_LoadCoercesEmptyTheme covers CS-2: a settings.json
// written by a build predating the theme field.
func TestSettingsManager_LoadCoercesEmptyTheme(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_theme_empty")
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

	// A versioned settings file with no "theme" key at all.
	body := `{"version":1,"data":{"configPath":"` +
		filepath.ToSlash(filepath.Join(settingsDir, "config.json")) +
		`","window":{"x":100,"y":100,"width":800,"height":600,"visible":false},` +
		`"minimizeToTrayOnClose":true,"debugConsole":false}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() returned error for a file with no theme key: %v", err)
	}

	if got := sm.GetTheme(); got != ThemeLight {
		t.Errorf("GetTheme() = %q, want %q", got, ThemeLight)
	}
}

// TestSettingsManager_LoadCoercesInvalidTheme covers CS-3. The no-error half of
// this assertion is the discriminating one: a test that only checks the value
// still passes if Load starts failing outright, because GetTheme would return
// the default "light" from NewSettingsManager either way.
func TestSettingsManager_LoadCoercesInvalidTheme(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_theme_invalid")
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
		`"minimizeToTrayOnClose":true,"debugConsole":false,"theme":"blue"}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatalf("Failed to write settings file: %v", err)
	}

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() must not fail on a hand-edited theme value, got: %v", err)
	}

	if got := sm.GetTheme(); got != ThemeLight {
		t.Errorf("GetTheme() = %q, want %q", got, ThemeLight)
	}
}

func TestSettingsManager_SetThemeRoundTrips(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_theme_roundtrip")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if err := sm.SetTheme(ThemeSystem); err != nil {
		t.Fatalf("SetTheme(system) failed: %v", err)
	}

	// A fresh manager reading the same file must see the persisted value, which
	// is what proves SetTheme wrote rather than only mutating memory.
	reloaded := NewSettingsManager()
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if got := reloaded.GetTheme(); got != ThemeSystem {
		t.Errorf("after reload GetTheme() = %q, want %q", got, ThemeSystem)
	}
}

func TestSettingsManager_SetThemeRejectsInvalid(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "maplauncher_theme_reject")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Load() failed: %v", err)
	}
	if err := sm.SetTheme(ThemeDark); err != nil {
		t.Fatalf("SetTheme(dark) failed: %v", err)
	}

	if err := sm.SetTheme("blue"); err == nil {
		t.Fatal("SetTheme(\"blue\") returned nil, want an error")
	}

	// The rejected write must leave the previous value intact - the second half
	// of the assertion, without which a SetTheme that errors *after* mutating
	// would pass.
	if got := sm.GetTheme(); got != ThemeDark {
		t.Errorf("after a rejected SetTheme, GetTheme() = %q, want %q", got, ThemeDark)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test -tags=dev ./config/ -run 'TestSettingsManager_LoadCoerces|TestSettingsManager_SetTheme' -count=1 -v`

Expected: FAIL to compile — `sm.GetTheme undefined`, `sm.SetTheme undefined`.

- [ ] **Step 3: Add the load coercion**

In `config/settings.go`, inside `Load()`, immediately after the `ConfigPath` default block and **before** the `if !settingsFileExists` branch, still under the held write lock:

```go
	// Carry CS-2/CS-3 on every load, because CurrentSettingsVersion stays at 1
	// and there is no migration step to do it once. This does not itself write:
	// an existing file with no theme key is normalized in memory and only gains
	// "theme":"light" on disk at the next settings write of any kind, which is
	// how ConfigPath already behaves.
	sm.settings.Theme = NormalizeTheme(sm.settings.Theme)

	// Persist defaults for a first run so the file exists from the outset
	if !settingsFileExists {
		return sm.saveLocked()
	}
```

- [ ] **Step 4: Add `GetTheme` and `SetTheme`**

In `config/settings.go`, after `SetMinimizeToTrayOnClose` (line ~180):

```go
// GetTheme returns the current theme preference. Load coerces the stored value,
// so this is always "light", "dark", or "system".
func (sm *SettingsManager) GetTheme() string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return sm.settings.Theme
}

// SetTheme validates and persists the theme preference. Validating here rather
// than only in app.go means the invariant holds for every caller, including
// tests and any future non-Wails entry point.
func (sm *SettingsManager) SetTheme(theme string) error {
	// Reject before taking the write lock so a bad value cannot leave a
	// half-applied state behind.
	if !IsValidTheme(theme) {
		return fmt.Errorf("invalid theme %q: must be light, dark, or system", theme)
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.settings.Theme = theme
	return sm.saveLocked()
}
```

`fmt` is already imported in `config/settings.go`.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test -tags=dev ./config/ -run 'TestSettingsManager_LoadCoerces|TestSettingsManager_SetTheme' -count=1 -v`

Expected: PASS, four tests.

- [ ] **Step 6: Run the whole config package**

Run: `go test -tags=dev ./config/ -count=1`

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add config/settings.go config/settings_test.go
git commit -m "feat(config): coerce theme on load and add GetTheme/SetTheme"
```

---

### Task 3: `validateTheme` in `SettingsValidator`

**Files:**
- Modify: `validation/validation.go` (`ValidateSettings` at lines 439-450; new `validateTheme` after `validateConfigPath`)
- Test: `validation/validation_test.go` (append)

**Interfaces:**
- Consumes: `config.IsValidTheme` (Task 1), `config.Settings.Theme` (Task 1).
- Produces: `ValidationResult` errors with `Field: "theme"` and `Code: "INVALID_THEME"`.

- [ ] **Step 1: Write the failing tests**

Append to `validation/validation_test.go`:

```go
func TestSettingsValidator_ValidateTheme(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "validation_theme")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	sv := NewSettingsValidator()

	base := config.Settings{
		ConfigPath: filepath.Join(tempDir, "config.json"),
		Window: config.WindowState{
			X: 100, Y: 100, Width: 800, Height: 600,
		},
	}

	hasThemeError := func(result *ValidationResult) bool {
		for _, e := range result.Errors {
			if e.Field == "theme" && e.Code == "INVALID_THEME" {
				return true
			}
		}
		return false
	}

	for _, good := range []string{config.ThemeLight, config.ThemeDark, config.ThemeSystem} {
		settings := base
		settings.Theme = good
		if hasThemeError(sv.ValidateSettings(settings)) {
			t.Errorf("ValidateSettings reported INVALID_THEME for the accepted value %q", good)
		}
	}

	for _, bad := range []string{"", "blue", "LIGHT"} {
		settings := base
		settings.Theme = bad
		if !hasThemeError(sv.ValidateSettings(settings)) {
			t.Errorf("ValidateSettings did not report INVALID_THEME for %q", bad)
		}
	}
}
```

If `validation_test.go` does not already import `os`, `path/filepath`, or the `config` package, add whichever are missing to its import block.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test -tags=dev ./validation/ -run TestSettingsValidator_ValidateTheme -count=1 -v`

Expected: FAIL — "did not report INVALID_THEME" for each of the three bad values (the good values already pass, since nothing reports a theme error yet).

- [ ] **Step 3: Add `validateTheme` and wire it in**

In `validation/validation.go`, add the call inside `ValidateSettings`:

```go
	// Validate window settings
	sv.validateWindowSettings(settings.Window, result)

	// Validate theme preference
	sv.validateTheme(settings.Theme, result)

	return result
}
```

And the method itself, after `validateConfigPath`:

```go
// validateTheme validates the theme preference against the single accepted-value
// list in the config package. Unlike SettingsManager.Load's coercion, this
// rejects: a validator's job is to tell the caller the value is wrong, not to
// quietly repair it.
func (sv *SettingsValidator) validateTheme(theme string, result *ValidationResult) {
	if !config.IsValidTheme(theme) {
		result.AddError("theme", theme, "Theme must be one of: light, dark, system", "INVALID_THEME")
	}
}
```

`config` is already imported in `validation/validation.go`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test -tags=dev ./validation/ -run TestSettingsValidator_ValidateTheme -count=1 -v`

Expected: PASS.

- [ ] **Step 5: Run the whole validation package**

Run: `go test -tags=dev ./validation/ -count=1`

Expected: PASS. Existing `ValidateSettings` tests that build a `config.Settings` without a `Theme` will now see one extra `INVALID_THEME` error. Fix each by setting `Theme: config.ThemeLight` on the fixture — **not** by loosening the assertion to ignore error counts.

- [ ] **Step 6: Commit**

```bash
git add validation/validation.go validation/validation_test.go
git commit -m "feat(validation): reject invalid theme in ValidateSettings"
```

---

### Task 4: OS theme detection behind a build tag

**Files:**
- Create: `theme_windows.go`
- Create: `theme_other.go`
- Modify: `go.mod` (promote `golang.org/x/sys` from indirect to direct)
- Test: `theme_test.go` (new, untagged — exercises the stub on Linux)

**Interfaces:**
- Consumes: nothing.
- Produces: `func osPrefersDarkTheme() (dark bool, known bool)` in package `main`, defined on both platforms. `known == false` means the preference could not be determined and the caller must treat it as light.

- [ ] **Step 1: Write the failing test**

Create `theme_test.go`:

```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test -tags=dev . -run TestOSPrefersDarkThemeStub -count=1 -v`

Expected: FAIL to compile — `undefined: osPrefersDarkTheme`.

- [ ] **Step 3: Write the non-Windows stub**

Create `theme_other.go`:

```go
//go:build !windows

package main

// osPrefersDarkTheme is a stub outside Windows. It reports "unknown" rather
// than "light" so that resolveThemeForStartup exercises its FR-13 fallback path
// on the Linux dev host, which is the only place that path can be tested.
func osPrefersDarkTheme() (dark bool, known bool) {
	return false, false
}
```

- [ ] **Step 4: Write the Windows implementation**

Create `theme_windows.go`:

```go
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
```

- [ ] **Step 5: Promote `golang.org/x/sys` to a direct dependency**

Run: `go mod tidy`

Expected: `golang.org/x/sys v0.31.0` moves out of the `// indirect` block into a direct `require`. Nothing is downloaded — the version is already in `go.sum`.

If `go mod tidy` cannot reach the network and fails, run `GOFLAGS=-mod=mod go mod tidy` and, if that also fails, hand-edit `go.mod` to add a direct `require golang.org/x/sys v0.31.0` block and remove the `// indirect` marker from the existing line. Do not change the version.

- [ ] **Step 6: Verify both platforms compile**

Run:
```bash
go build ./...
GOOS=windows go build ./...
go vet -tags=dev ./...
```

Expected: all three succeed. `GOOS=windows go build ./...` is the only check in this plan that compiles `theme_windows.go` at all — without it, a typo in the registry call surfaces for the first time in CI.

- [ ] **Step 7: Run the test to verify it passes**

Run: `go test -tags=dev . -run TestOSPrefersDarkThemeStub -count=1 -v`

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add theme_windows.go theme_other.go theme_test.go go.mod go.sum
git commit -m "feat: detect OS dark theme on Windows behind a build tag"
```

---

### Task 5: `SetTheme` bound method on `App`

**Files:**
- Modify: `app.go` (add after `SetMinimizeToTrayOnClose`, line ~213)
- Test: `app_test.go` (append)

**Interfaces:**
- Consumes: `SettingsManager.SetTheme` (Task 2), `config.ThemeDark`/`ThemeSystem` (Task 1).
- Produces: `func (a *App) SetTheme(theme string) error` — the bound method the frontend calls. Generated TypeScript: `SetTheme(theme: string): Promise<void>` (a Go `error`-only return becomes a rejecting promise).

- [ ] **Step 1: Write the failing tests**

Append to `app_test.go`:

```go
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

	if err := app.SetTheme("blue"); err == nil {
		t.Fatal("SetTheme(\"blue\") returned nil, want the manager's validation error")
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
```

If `app_test.go` does not already import `os` or the `config` package, add them.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test -tags=dev . -run 'TestApp_SetTheme' -count=1 -v`

Expected: FAIL to compile — `app.SetTheme undefined`.

- [ ] **Step 3: Add the bound method**

In `app.go`, after `SetMinimizeToTrayOnClose`:

```go
// SetTheme persists the user's theme preference. Accepts "light", "dark", or
// "system"; any other value is rejected by the settings manager.
//
// Returns nil when settingsManager is nil, matching UpdateWindowState,
// SetMinimizeToTrayOnClose and SetConfigPath. NewApp always constructs one, so
// that branch is unreachable outside a test.
func (a *App) SetTheme(theme string) error {
	if a.settingsManager == nil {
		return nil
	}

	log.Printf("Setting theme: %s", theme)
	return a.settingsManager.SetTheme(theme)
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test -tags=dev . -run 'TestApp_SetTheme' -count=1 -v`

Expected: PASS, three tests.

- [ ] **Step 5: Run the root package with the race detector**

Run: `go test -tags=dev -race . -count=1`

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add app.go app_test.go
git commit -m "feat(app): add SetTheme bound method"
```

---

### Task 6: Native window background from the persisted theme

**Files:**
- Modify: `main.go` (add `resolveThemeForStartup`; replace the hardcoded `BackgroundColour` at line 72)
- Test: `theme_test.go` (append)

**Interfaces:**
- Consumes: `osPrefersDarkTheme` (Task 4), `SettingsManager.GetTheme` (Task 2), `config.ThemeDark`/`ThemeSystem` (Task 1).
- Produces: `func resolveThemeForStartup(preference string) string` — returns `config.ThemeDark` or `config.ThemeLight` only (never `"system"`).

- [ ] **Step 1: Write the failing test**

Append to `theme_test.go`:

```go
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
```

Add `"github.com/Chronicle20/atlas-tray/config"` to `theme_test.go`'s imports (`runtime` and `testing` are already there from Task 4).

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test -tags=dev . -run TestResolveThemeForStartup -count=1 -v`

Expected: FAIL to compile — `undefined: resolveThemeForStartup`.

- [ ] **Step 3: Add `resolveThemeForStartup` to `main.go`**

Add after the `main` function's closing brace (or anywhere at file scope in `main.go`):

```go
// resolveThemeForStartup collapses a stored preference into the theme that is
// actually about to be rendered. It is the Go mirror of the frontend's
// applyResolved, and exists as a named function rather than an inline
// expression because it is the only part of the native-background work that can
// be tested on the Linux dev host.
//
// "system" consults the OS; when that cannot be determined the answer is light,
// per FR-13.
func resolveThemeForStartup(preference string) string {
	switch preference {
	case config.ThemeDark:
		return config.ThemeDark
	case config.ThemeSystem:
		if dark, known := osPrefersDarkTheme(); known && dark {
			return config.ThemeDark
		}
		return config.ThemeLight
	default:
		return config.ThemeLight
	}
}
```

Add `"github.com/Chronicle20/atlas-tray/config"` to `main.go`'s imports.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test -tags=dev . -run TestResolveThemeForStartup -count=1 -v`

Expected: PASS.

- [ ] **Step 5: Use it for `BackgroundColour`**

In `main.go`, replace the `BackgroundColour: application.NewRGB(255, 255, 255),` line inside `app.Window.NewWithOptions`. Immediately before the `mainWindow := app.Window.NewWithOptions(...)` call, add:

```go
	// Match the native window background to the persisted theme so a Dark user
	// does not get a white flash before WebView2 paints (FR-12, NFR-2).
	// Settings are already loaded above, so this is a field read.
	//
	// 10, 10, 11 is hsl(240 10% 3.9%) - the --background token in
	// frontend/src/index.css:76 - converted: L=3.9% -> 0.039*255 ~= 9.95, with
	// the 10% saturation at hue 240 nudging blue one step up. Re-derive this if
	// that token ever changes.
	//
	// FR-14: this is not repainted on a runtime theme change. The native colour
	// is only visible during startup and briefly at the window edges during a
	// resize, and it corrects itself on the next launch. Accepted limitation.
	backgroundColour := application.NewRGB(255, 255, 255)
	if resolveThemeForStartup(appService.settingsManager.GetTheme()) == config.ThemeDark {
		backgroundColour = application.NewRGB(10, 10, 11)
	}
```

and change the option to:

```go
		BackgroundColour: backgroundColour,
```

- [ ] **Step 6: Verify both platforms build and the root tests pass**

Run:
```bash
go build ./...
GOOS=windows go build ./...
go test -tags=dev . -count=1
```

Expected: all pass.

- [ ] **Step 7: Commit**

```bash
git add main.go theme_test.go
git commit -m "feat: pick native window background from the persisted theme"
```

---

### Task 7: Full Go verification and binding regeneration

**Files:**
- Modify: none (verification task). May touch `frontend/bindings/**` (gitignored, so nothing to commit from it).

**Interfaces:**
- Consumes: everything from Tasks 1-6.
- Produces: a green Go suite, and a generated `frontend/bindings/github.com/Chronicle20/atlas-tray/` tree carrying `SetTheme` and a `theme` field on the `Settings` model — the precondition for Tasks 10-13 typechecking.

- [ ] **Step 1: Run the full Go suite**

Run: `go test -tags=dev ./... -count=1`

Expected: PASS for `.`, `./config`, `./validation`, and every other package. Paste the real output into the task report; do not summarize it.

- [ ] **Step 2: Run per-package with the race detector**

Run:
```bash
go test -tags=dev -race . -count=1
go test -tags=dev -race ./config/ -count=1
go test -tags=dev -race ./validation/ -count=1
```

Expected: PASS. Per-package is deliberate — CI runs them this way.

- [ ] **Step 3: Lint and format**

Run:
```bash
gofumpt -l .
golangci-lint run
```

Expected: `gofumpt -l .` prints nothing. Fix anything it lists with `gofumpt -w <file>`. Address `golangci-lint` findings in the files this task touched; pre-existing findings elsewhere are out of scope.

- [ ] **Step 4: Install the `wails3` CLI if it is absent**

`frontend/bindings/` is gitignored and is not present in a fresh worktree, so the frontend cannot typecheck until bindings are generated.

Run: `which wails3 || go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-alpha.24`

Then: `wails3 --help`

The version must match the `github.com/wailsapp/wails/v3` line in `go.mod` (`v3.0.0-alpha.24`) — a different CLI version generates bindings against a different runtime shape.

- [ ] **Step 5: Regenerate bindings**

Run: `wails3 generate bindings`

Then confirm the two things Tasks 10-13 depend on:

```bash
grep -n "SetTheme" frontend/bindings/github.com/Chronicle20/atlas-tray/app/index.ts
grep -n "theme" frontend/bindings/github.com/Chronicle20/atlas-tray/config/models.ts
```

Expected: `SetTheme` exported from the app bindings; `theme` present on the `Settings` class/interface. A stale binding tree is a silent runtime failure, not a build error, which is why this is grepped rather than assumed.

- [ ] **Step 6: If `wails3` cannot be installed or run, stop and report**

If Step 4 or 5 fails (no network for `go install`, or the CLI errors on this host), do not hand-write files under `frontend/bindings/` — they are generated and gitignored, and a hand-written stub would diverge silently.

Instead: record in the task report that binding generation is blocked, name the exact failure output, and note that Tasks 10-13 must be verified by `npx tsc --noEmit` against the real generated tree on a host where `wails3` runs, plus the manual Windows pass. Then continue with Tasks 8-13, treating `npm run build` as blocked rather than passing. Do not report a frontend verification that did not run.

- [ ] **Step 7: Commit if anything changed**

```bash
git status --short
```

`frontend/bindings/` is gitignored, so expect no changes to commit from this task. If `gofumpt -w` reformatted a file:

```bash
git add -A
git commit -m "chore: gofmt after theme changes"
```

---

### Task 8: Install `@radix-ui/react-dropdown-menu` and the dropdown-menu component

**Files:**
- Modify: `frontend/package.json`, `frontend/package-lock.json`
- Create: `frontend/src/components/ui/dropdown-menu.tsx`

**Interfaces:**
- Consumes: nothing.
- Produces: `DropdownMenu`, `DropdownMenuTrigger`, `DropdownMenuContent`, `DropdownMenuItem` from `@/components/ui/dropdown-menu`. `DropdownMenuItem` accepts Radix's props including `onSelect?: (event: Event) => void`.

- [ ] **Step 1: Install dependencies**

Run:
```bash
cd frontend && npm install
cd frontend && npm install @radix-ui/react-dropdown-menu@^2.1.15
```

`npm install` first because `frontend/node_modules` does not exist in a fresh worktree. This is the only new dependency permitted by NFR-5.

- [ ] **Step 2: Create the component**

Create `frontend/src/components/ui/dropdown-menu.tsx`. Only the four exports this app uses are carried — the Sub/Radio/Checkbox/Shortcut exports of the upstream shadcn file go unused, and the file that exists is the file that has to be maintained. Conventions follow `ui/dialog.tsx`: `React.forwardRef`, `cn(...)` merging, `displayName` from the primitive.

```tsx
import * as React from "react"
import * as DropdownMenuPrimitive from "@radix-ui/react-dropdown-menu"

import { cn } from "@/lib/utils"

const DropdownMenu = DropdownMenuPrimitive.Root

const DropdownMenuTrigger = DropdownMenuPrimitive.Trigger

const DropdownMenuContent = React.forwardRef<
  React.ElementRef<typeof DropdownMenuPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof DropdownMenuPrimitive.Content>
>(({ className, sideOffset = 4, ...props }, ref) => (
  <DropdownMenuPrimitive.Portal>
    <DropdownMenuPrimitive.Content
      ref={ref}
      sideOffset={sideOffset}
      className={cn(
        "z-50 min-w-[8rem] overflow-hidden rounded-md border bg-popover p-1 text-popover-foreground shadow-md data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2",
        className
      )}
      {...props}
    />
  </DropdownMenuPrimitive.Portal>
))
DropdownMenuContent.displayName = DropdownMenuPrimitive.Content.displayName

const DropdownMenuItem = React.forwardRef<
  React.ElementRef<typeof DropdownMenuPrimitive.Item>,
  React.ComponentPropsWithoutRef<typeof DropdownMenuPrimitive.Item>
>(({ className, ...props }, ref) => (
  <DropdownMenuPrimitive.Item
    ref={ref}
    className={cn(
      "relative flex cursor-pointer select-none items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none transition-colors focus:bg-accent focus:text-accent-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-50",
      className
    )}
    {...props}
  />
))
DropdownMenuItem.displayName = DropdownMenuPrimitive.Item.displayName

export {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
}
```

- [ ] **Step 3: Confirm the popover tokens exist**

Run: `grep -n "popover" frontend/src/index.css`

Expected: `--popover` and `--popover-foreground` appear in both the `:root` and `.dark` blocks. If either is missing from `.dark`, the menu will render with a light background in dark mode — report that as a finding rather than inventing a token value.

- [ ] **Step 4: Typecheck**

Run: `cd frontend && npx tsc --noEmit`

Expected: no errors from `dropdown-menu.tsx`. Errors from `App.tsx` about missing `SetTheme`/`theme` mean Task 7 Step 5 did not run; errors about a missing `../bindings/...` module mean the same.

- [ ] **Step 5: Commit**

```bash
git add frontend/package.json frontend/package-lock.json frontend/src/components/ui/dropdown-menu.tsx
git commit -m "feat(frontend): add dropdown-menu component"
```

---

### Task 9: Cursor affordances pass

**Files:**
- Modify: `frontend/src/components/ui/button.tsx:8` (the `cva` base string)
- Modify: `frontend/src/components/ui/dialog.tsx:44` (`DialogPrimitive.Close`)
- Modify: `frontend/src/components/ui/toast.tsx:82` (`ToastClose`)
- Modify: `frontend/src/components/RegionSection.tsx:91,110` (two bare `<button>` tags)

**Interfaces:**
- Consumes: nothing.
- Produces: no new exports. `buttonVariants`' base string no longer contains `disabled:pointer-events-none`.

This is the recorded FR-24 audit, complete for `frontend/src` with `bindings/` excluded:

| Site | Element | Today | Action |
|---|---|---|---|
| `InstallationItem.tsx:85` | drag handle `<div>` | `cursor-grab active:cursor-grabbing` | **Leave** (FR-27) |
| `InstallationItem.tsx:93` | launch row `<div onClick>` | `cursor-pointer` | Already correct; verify it survives |
| `InstallationItem.tsx:132,147,159` | Edit / Delete / Launch | `Button` | Inherits |
| `RegionSection.tsx:91` | expand toggle | bare `<button>` | **Add `cursor-pointer`** |
| `RegionSection.tsx:110` | rename | bare `<button>` | **Add `cursor-pointer`** |
| `App.tsx:290,300,345` | Refresh / Add ×2 | `Button` | Inherits |
| `AddEntryDialog.tsx:314,356,365,392,398` | browse / remove icon / select file / cancel / submit | `Button` | Inherits |
| `EditEntryDialog.tsx:372,414,428,437,464,470` | same set | `Button` | Inherits |
| `DeleteEntryDialog.tsx:116,123` | cancel / confirm | `Button` | Inherits |
| `RenameRegionDialog.tsx:188,194` | cancel / confirm | `Button` | Inherits |
| `ui/dialog.tsx:44` | `DialogPrimitive.Close` | no cursor | **Add `cursor-pointer`** |
| `ui/toast.tsx:82` | `ToastClose` | no cursor | **Add `cursor-pointer`** |

`ui/input.tsx:13` and `ui/label.tsx:7` already carry `disabled:cursor-not-allowed` / `peer-disabled:cursor-not-allowed`; the Button change brings Button into line with a convention the repo already had.

- [ ] **Step 1: Fix the Button base string**

In `frontend/src/components/ui/button.tsx`, replace the first argument to `cva`:

```tsx
const buttonVariants = cva(
  // cursor-pointer because Chromium does not supply one for <button>.
  //
  // disabled:pointer-events-none is deliberately absent: it and
  // disabled:cursor-not-allowed are mutually exclusive, since an element with
  // no pointer events cannot show a cursor at all. React's disabled attribute
  // already blocks the click on a native <button>, so nothing is lost - but a
  // Button rendered with asChild over a non-<button> child gets no such
  // protection. Do not introduce a disabled asChild Button without revisiting
  // this.
  //
  // Two knowingly accepted consequences: hover styles and title tooltips now
  // apply to disabled buttons. At opacity-50 the hover shift is barely
  // perceptible, and the only titled disable-able button is InstallationItem's
  // Launch, where "Launch" appearing next to "Launching..." is harmless.
  "inline-flex items-center justify-center whitespace-nowrap rounded-md text-sm font-medium transition-colors cursor-pointer focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50",
  {
```

Leave the `variants` / `defaultVariants` object below it untouched.

- [ ] **Step 2: Verify no `asChild` Button is disabled**

Run:
```bash
grep -rn "asChild" frontend/src --include=*.tsx
```

Expected: any `asChild` hits are on Dialog/Radix components, not on `Button` with a `disabled` prop. `ThemeToggle` (Task 11) uses `asChild` on its trigger but is never disabled. If this grep finds a disabled `asChild` Button, stop and report it — Step 1's reasoning does not hold for it.

- [ ] **Step 3: Fix the dialog close button**

In `frontend/src/components/ui/dialog.tsx`, in the `DialogPrimitive.Close` className, add `cursor-pointer` after `rounded-sm`:

```tsx
      <DialogPrimitive.Close className="absolute right-4 top-4 rounded-sm cursor-pointer opacity-70 ring-offset-background transition-opacity hover:opacity-100 focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2 disabled:pointer-events-none data-[state=open]:bg-accent data-[state=open]:text-muted-foreground">
```

The `disabled:pointer-events-none` here is left alone: this close button is never rendered disabled, so there is no conflict to resolve.

- [ ] **Step 4: Fix the toast close button**

In `frontend/src/components/ui/toast.tsx`, in `ToastClose`'s `cn(...)`, add `cursor-pointer` after `rounded-md`:

```tsx
      "absolute right-2 top-2 rounded-md cursor-pointer p-1 text-foreground/50 opacity-0 transition-opacity hover:text-foreground focus:opacity-100 focus:outline-none focus:ring-2 group-hover:opacity-100 group-[.destructive]:text-red-300 group-[.destructive]:hover:text-red-50 group-[.destructive]:focus:ring-red-400 group-[.destructive]:focus:ring-offset-red-600",
```

- [ ] **Step 5: Fix the two bare buttons in `RegionSection.tsx`**

The expand toggle (line ~91):

```tsx
        <button
          onClick={toggleExpanded}
          className="flex items-center gap-3 text-left cursor-pointer hover:bg-accent/50 transition-colors rounded-lg p-2 -ml-2"
          aria-expanded={isExpanded}
          aria-label={`Toggle ${region} region`}
        >
```

The rename button (line ~110):

```tsx
          <button
            onClick={handleOpenRenameDialog}
            className="p-1 cursor-pointer hover:bg-accent rounded transition-colors opacity-0 group-hover:opacity-100"
            title="Rename region"
          >
```

- [ ] **Step 6: Confirm the FR-29 inverse — no non-interactive element gained a pointer**

Run:
```bash
grep -rn "cursor-pointer" frontend/src --include=*.tsx --include=*.ts
```

Expected hits, and nothing else: `ui/button.tsx` (base), `ui/dialog.tsx`, `ui/toast.tsx`, `ui/dropdown-menu.tsx` (item, from Task 8), `RegionSection.tsx` ×2, `InstallationItem.tsx:93` (pre-existing). Every one of those has a click handler or is an interactive primitive. `InstallationItem.tsx:85` must still show `cursor-grab`, not `cursor-pointer`.

- [ ] **Step 7: Typecheck**

Run: `cd frontend && npx tsc --noEmit`

Expected: no new errors. These are className string edits, so a type error here means a broken edit.

- [ ] **Step 8: Commit**

```bash
git add frontend/src/components/ui/button.tsx frontend/src/components/ui/dialog.tsx frontend/src/components/ui/toast.tsx frontend/src/components/RegionSection.tsx
git commit -m "fix(frontend): show pointer cursor on every clickable element"
```

---

### Task 10: Pre-render theme application in `main.tsx`

**Files:**
- Modify: `frontend/src/main.tsx`

**Interfaces:**
- Consumes: nothing.
- Produces: the `dark` class already correct on `document.documentElement` by the time React mounts. Establishes the `atlas-tray-theme` localStorage key that Task 11's hook reads and writes.

- [ ] **Step 1: Replace `main.tsx`**

```tsx
import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import './index.css'

// Applied before React mounts so a user who chose Dark never sees a light
// frame (FR-9, NFR-2). settings.json is the real source of truth; this
// localStorage mirror exists only because reading it is synchronous and a Wails
// bound method is not. useTheme reconciles the two after mount (FR-10).
//
// This lives here rather than as an inline <script> in index.html so that tsc -
// the project's only frontend verification - can see it.
try {
  const stored = localStorage.getItem('atlas-tray-theme')
  const preference = stored === 'dark' || stored === 'system' ? stored : 'light'
  const dark =
    preference === 'dark' ||
    (preference === 'system' &&
      window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.classList.toggle('dark', dark)
} catch {
  // A localStorage failure is a cosmetic defect - one mis-coloured frame, which
  // FR-10's reconciliation corrects milliseconds later - and never a reason not
  // to render (FR-11). This swallow is deliberate and narrow: nothing here
  // writes, and the value it produces is superseded by the authoritative read.
}

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
)
```

- [ ] **Step 2: Verify the `dark` variant is wired to the class, not the media query**

Run: `grep -n "custom-variant dark" frontend/src/index.css`

Expected: `@custom-variant dark (&:where(.dark, .dark *));`. This is the whole reason toggling a class works; if it is absent, stop and report — nothing in this task or Task 11 will have any visual effect.

- [ ] **Step 3: Typecheck**

Run: `cd frontend && npx tsc --noEmit`

Expected: no errors. Note that `preference` is narrowed to `'dark' | 'system' | 'light'` by the ternary, so no annotation is needed.

- [ ] **Step 4: Commit**

```bash
git add frontend/src/main.tsx
git commit -m "feat(frontend): apply the cached theme before first paint"
```

---

### Task 11: `useTheme` hook

**Files:**
- Create: `frontend/src/hooks/use-theme.ts`

**Interfaces:**
- Consumes: `SetTheme`, `GetSettings` from `../bindings/github.com/Chronicle20/atlas-tray/app` (Tasks 5, 7).
- Produces:
  ```ts
  export type ThemePreference = "light" | "dark" | "system"
  export type ResolvedTheme = "light" | "dark"
  export const THEME_STORAGE_KEY = "atlas-tray-theme"
  export function useTheme(): {
    preference: ThemePreference
    resolved: ResolvedTheme
    setPreference: (preference: ThemePreference) => Promise<void>
  }
  ```
  `setPreference` rethrows on a failed `SetTheme` so the caller can toast. It does **not** revert the visual theme.

- [ ] **Step 1: Create the hook**

```ts
import { useCallback, useEffect, useState } from 'react'

import { GetSettings, SetTheme } from '../../bindings/github.com/Chronicle20/atlas-tray/app'

export type ThemePreference = 'light' | 'dark' | 'system'
export type ResolvedTheme = 'light' | 'dark'

/**
 * The localStorage key holding a mirror of the persisted preference. It is a
 * paint-time cache and never a source of truth (NFR-6): settings.json wins on
 * every disagreement. main.tsx reads it before React mounts; nothing else in
 * the app writes to localStorage at all.
 */
export const THEME_STORAGE_KEY = 'atlas-tray-theme'

const DARK_QUERY = '(prefers-color-scheme: dark)'

function isThemePreference(value: unknown): value is ThemePreference {
  return value === 'light' || value === 'dark' || value === 'system'
}

/** Reads the mirror, coercing anything unrecognized to light (FR-11). */
function readMirror(): ThemePreference {
  try {
    const stored = localStorage.getItem(THEME_STORAGE_KEY)
    return isThemePreference(stored) ? stored : 'light'
  } catch {
    return 'light'
  }
}

function writeMirror(preference: ThemePreference): void {
  try {
    localStorage.setItem(THEME_STORAGE_KEY, preference)
  } catch {
    // The mirror is a cache. Losing it costs one mis-coloured frame on the next
    // launch, which the post-mount reconciliation then corrects.
  }
}

function osPrefersDark(): boolean {
  return window.matchMedia(DARK_QUERY).matches
}

/** Collapses a preference into what is actually rendered (FR-4). */
function resolve(preference: ThemePreference): ResolvedTheme {
  if (preference === 'system') {
    return osPrefersDark() ? 'dark' : 'light'
  }
  return preference
}

/**
 * Applies a resolved theme by toggling the `dark` class on the document root.
 * That class is the only mechanism (FR-6) - index.css's
 * `@custom-variant dark (&:where(.dark, .dark *))` points Tailwind's `dark:`
 * variant at it.
 */
function applyResolved(resolved: ResolvedTheme): void {
  document.documentElement.classList.toggle('dark', resolved === 'dark')
}

/**
 * Owns theme resolution, the OS-scheme subscription, the localStorage mirror,
 * and the post-mount reconciliation against settings.json.
 *
 * This is a hook rather than a context because there is exactly one consumer
 * (ThemeToggle) and the thing that actually restyles the app is a CSS class on
 * <html>, not context propagation. Promote it if a second consumer appears.
 */
export function useTheme() {
  // Seeded from the mirror so the first render agrees with what main.tsx
  // already painted; GetSettings overrides it below.
  const [preference, setPreferenceState] = useState<ThemePreference>(readMirror)
  const [resolved, setResolved] = useState<ResolvedTheme>(() => resolve(readMirror()))

  // FR-10: settings.json is authoritative. A user who hand-edits it while the
  // app is closed, or who clears the WebView2 data directory, produces exactly
  // the divergence this repairs - the file wins, the class is corrected, and
  // the mirror is rewritten.
  useEffect(() => {
    let cancelled = false

    const reconcile = async () => {
      try {
        const settings = await GetSettings()
        if (cancelled) {
          return
        }

        const stored = settings?.theme
        const authoritative: ThemePreference = isThemePreference(stored) ? stored : 'light'

        setPreferenceState(authoritative)
        const next = resolve(authoritative)
        setResolved(next)
        applyResolved(next)
        writeMirror(authoritative)
      } catch (error) {
        // Nothing to correct to. The mirror-seeded value stands, which is the
        // right answer in every case except a hand-edited file.
        console.error('Failed to read the persisted theme:', error)
      }
    }

    void reconcile()

    return () => {
      cancelled = true
    }
  }, [])

  // FR-5 / OQ-3: subscribed only while the preference is "system". Under Light
  // or Dark the OS scheme is irrelevant to every consumer, so a permanently
  // mounted listener would be a subscription whose every firing is discarded.
  // The dependency-array teardown gives "removed when it is not" for free.
  useEffect(() => {
    if (preference !== 'system') {
      return
    }

    const query = window.matchMedia(DARK_QUERY)
    const onChange = (event: MediaQueryListEvent) => {
      const next: ResolvedTheme = event.matches ? 'dark' : 'light'
      setResolved(next)
      applyResolved(next)
    }

    // addEventListener, not the deprecated addListener - WebView2 is current
    // Chromium.
    query.addEventListener('change', onChange)
    return () => query.removeEventListener('change', onChange)
  }, [preference])

  const setPreference = useCallback(async (next: ThemePreference) => {
    // Apply and mirror synchronously, before the awaited round-trip, so the
    // repaint never waits on disk (NFR-3).
    const nextResolved = resolve(next)
    setPreferenceState(next)
    setResolved(nextResolved)
    applyResolved(nextResolved)
    writeMirror(next)

    // Rethrow so the caller can toast. The visual theme is deliberately not
    // reverted (FR-20): the session honours the choice, and the toast says it
    // will not survive a restart.
    await SetTheme(next)
  }, [])

  return { preference, resolved, setPreference }
}
```

- [ ] **Step 2: Check the generated `Settings` model's field name and the import path**

Run:
```bash
grep -rn "theme" frontend/bindings/github.com/Chronicle20/atlas-tray/config/models.ts
sed -n '1,20p' frontend/src/hooks/use-toast.ts
```

The generated field is `theme` (from the `json:"theme"` tag). If `GetSettings()` returns a wrapper type or the field is optional (`theme?: string`), the `isThemePreference(stored)` guard already handles `undefined` — no change needed. Confirm the relative import depth: `App.tsx` uses `../bindings/...` from `src/`, so `src/hooks/` needs `../../bindings/...`.

- [ ] **Step 3: Typecheck**

Run: `cd frontend && npx tsc --noEmit`

Expected: no errors. If `GetSettings()` is typed as returning `Settings | null`, the `settings?.theme` optional chain covers it.

- [ ] **Step 4: Commit**

```bash
git add frontend/src/hooks/use-theme.ts
git commit -m "feat(frontend): add useTheme hook"
```

---

### Task 12: `ThemeToggle` component

**Files:**
- Create: `frontend/src/components/ThemeToggle.tsx`

**Interfaces:**
- Consumes: `useTheme`, `ThemePreference` (Task 11); `DropdownMenu`, `DropdownMenuTrigger`, `DropdownMenuContent`, `DropdownMenuItem` (Task 8); `Button` (Task 9); `useToast`.
- Produces: `export function ThemeToggle(): JSX.Element` — takes no props; it calls `useTheme()` itself.

- [ ] **Step 1: Create the component**

```tsx
import { Check, Monitor, Moon, Sun } from 'lucide-react'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useToast } from '@/hooks/use-toast'
import { useTheme, type ThemePreference } from '@/hooks/use-theme'

const OPTIONS: { value: ThemePreference; label: string; icon: typeof Sun }[] = [
  { value: 'light', label: 'Light', icon: Sun },
  { value: 'dark', label: 'Dark', icon: Moon },
  { value: 'system', label: 'System', icon: Monitor },
]

/**
 * Header control for the theme preference. All three options are visible at
 * once rather than cycling through states, so a user who changed their mind can
 * pick Light directly.
 */
export function ThemeToggle() {
  const { preference, resolved, setPreference } = useTheme()
  const { toast } = useToast()

  // FR-17: the trigger reflects the *resolved* theme, not the preference - a
  // System user in dark mode sees a moon.
  const TriggerIcon = resolved === 'dark' ? Moon : Sun

  const handleSelect = async (next: ThemePreference) => {
    try {
      await setPreference(next)
    } catch (error) {
      // FR-20: the theme is already applied and is deliberately not reverted.
      toast({
        variant: 'destructive',
        title: 'Could not save theme preference',
        description: `The ${next} theme is applied for this session but will not survive a restart. ${
          error instanceof Error ? error.message : String(error)
        }`,
      })
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        {/* aria-label because the trigger has no text (FR-21). No custom
            onKeyDown: Radix supplies Enter/Space/arrows/Escape, and the
            requirement is that we do not break it. */}
        <Button variant="ghost" size="icon" aria-label="Change theme">
          <TriggerIcon className="w-4 h-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {OPTIONS.map(({ value, label, icon: Icon }) => (
          <DropdownMenuItem key={value} onSelect={() => void handleSelect(value)}>
            <Icon className="w-4 h-4" />
            <span className="flex-1">{label}</span>
            {/* FR-16: a plain Check rather than DropdownMenuRadioGroup, which
                would pull in two more exported components to express one
                boolean per row. */}
            {preference === value && <Check className="w-4 h-4" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
```

- [ ] **Step 2: Typecheck**

Run: `cd frontend && npx tsc --noEmit`

Expected: no errors. If `typeof Sun` is rejected as an icon type, replace it with `React.ComponentType<{ className?: string }>` and add `import type * as React from 'react'`.

- [ ] **Step 3: Commit**

```bash
git add frontend/src/components/ThemeToggle.tsx
git commit -m "feat(frontend): add ThemeToggle header control"
```

---

### Task 13: Wire `ThemeToggle` into the header and run the full frontend build

**Files:**
- Modify: `frontend/src/App.tsx` (import; render in the header `div` at line ~288, before the Refresh button)

**Interfaces:**
- Consumes: `ThemeToggle` (Task 12).
- Produces: nothing new.

Note: `App.tsx` does **not** call `useTheme()` itself. `ThemeToggle` is the only consumer and calls the hook internally, so no props are threaded and no effect code lands in `App.tsx`.

- [ ] **Step 1: Add the import**

In `frontend/src/App.tsx`, after the `DeleteEntryDialog` import:

```tsx
import { DeleteEntryDialog } from './components/DeleteEntryDialog';
import { ThemeToggle } from './components/ThemeToggle';
```

- [ ] **Step 2: Render it in the header**

In the header's action `div` (`<div className="flex items-center gap-2">`), add `ThemeToggle` as the first child, before the Refresh `Button`:

```tsx
        <div className="flex items-center gap-2">
          <ThemeToggle />
          <Button 
            onClick={loadConfig} 
            variant="outline"
            size="sm"
            disabled={loading}
            className="flex items-center gap-2"
          >
```

- [ ] **Step 3: Run the full frontend build**

Run: `cd frontend && npm run build`

Expected: `tsc` reports no errors and `vite build` succeeds. This is the only frontend verification the project has (NFR-7); a type error here is a test failure. Paste the real output into the task report.

If bindings could not be generated (Task 7 Step 6), this step is **blocked, not passing**. Say so explicitly and name the blocking failure.

- [ ] **Step 4: Re-run the full Go suite**

Run:
```bash
go build ./...
GOOS=windows go build ./...
go test -tags=dev ./... -count=1
```

Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/App.tsx
git commit -m "feat(frontend): render the theme control in the header"
```

---

### Task 14: Manual Windows verification and the dark-mode visual check

**Files:**
- Create: `docs/tasks/task-004-theme-and-cursor-affordances/manual-verification.md`

**Interfaces:**
- Consumes: the built application.
- Produces: the recorded FR-30/FR-31 result and the manual-pass evidence the acceptance criteria require.

This task cannot be completed on the WSL/Linux dev host. Everything below runs on Windows. Green CI means "compiles and unit tests pass" — it does not mean the tray icon renders, the theme applies, or a cursor changes.

- [ ] **Step 1: Build on Windows**

Run (on Windows, in the worktree): `task build`

Expected: a built binary. If `task` is unavailable, `wails3 build` per the repo's `Taskfile.yml`.

- [ ] **Step 2: Walk the theme behaviour checklist**

For each, record PASS/FAIL with what was actually seen:

- Fresh install (no `settings.json`): opens light, visually identical to the current build.
- Existing `settings.json` with no `theme` key: opens light; after any settings write the file contains `"theme": "light"`.
- Header shows an icon button opening a three-item menu with a check on the active preference.
- Selecting Dark switches the UI immediately, no reload.
- Restart after selecting Dark: opens directly dark, **no visible light flash and no white native window background** (this is what FR-12 and NFR-2 exist for).
- Selecting System renders dark when Windows is dark and light when Windows is light.
- With System selected and the app open, flipping the Windows setting switches the app live, no restart.
- Hand-edit `settings.json` to `"theme": "blue"`: the app loads successfully and renders light rather than failing to start.
- Keyboard: the trigger is focusable, opens with Enter and Space, navigates with arrows, dismisses with Escape (FR-21).

- [ ] **Step 3: Walk the cursor checklist**

- Any `Button` shows a pointer cursor.
- A disabled button (Refresh while loading, or Launch while launching) shows a not-allowed cursor.
- An installation row shows a pointer cursor.
- A region header, the rename button, the dialog close button, and the toast close button each show a pointer cursor.
- The drag handle still shows grab / grabbing, **not** pointer (FR-27).

- [ ] **Step 4: Record the dark-mode visual check (FR-30)**

Look at each spot in dark mode and record the observation against the prediction. Per FR-31 a token is changed **only** against a named observed defect; blanket palette tuning is out of scope, and "checked, no defect" is a required output, not a skip.

| Spot | Prediction | Observed |
|---|---|---|
| `.exe` icon container, `InstallationItem.tsx:98` `bg-primary/10` | `--primary` inverts to near-white, so the 10% wash becomes a light-grey plate; extracted icons are usually light-on-transparent and should read fine. Watch for white-on-white. | |
| Toast `destructive` variant | `toast.tsx` hardcodes `red-300`/`red-50`/`red-400` on the close button instead of tokens. Fixed colours, will not invert; likely acceptable against the token-driven destructive background. | |
| Drag handle and hover states | `text-muted-foreground` → `hover:text-foreground`, both tokens; expected fine. | |
| Focus rings, `--ring` | Inverts `240 10% 3.9%` → `240 4.9% 83.9%`; expected fine. | |
| Dropdown menu surface | `--popover` / `--popover-foreground` should invert with the palette. | |

- [ ] **Step 5: Write the results file**

Create `docs/tasks/task-004-theme-and-cursor-affordances/manual-verification.md` containing the three checklists above with each line marked PASS or FAIL, the filled-in FR-30 table, and — for any fix made — the specific defect that justified it.

- [ ] **Step 6: Commit**

```bash
git add docs/tasks/task-004-theme-and-cursor-affordances/manual-verification.md
git commit -m "docs(task-004): record manual Windows verification"
```

---

## Post-Plan: Code Review

Before opening a PR, run the code-review step — CLAUDE.md requires it and it is not skippable even when every task above is checked off. Invoke `superpowers:requesting-code-review`, which dispatches:

- `plan-adherence-reviewer` — every task above actually implemented
- `backend-guidelines-reviewer` — Go changes (`config`, `validation`, `app.go`, `main.go`, `theme_*.go`)
- `frontend-guidelines-reviewer` — TS/React changes

Findings land in `docs/tasks/task-004-theme-and-cursor-affordances/audit.md`. Dispatch fixes to `task-implementer`, never a bare `general-purpose` subagent.
