package validation

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Chronicle20/atlas-tray/config"
)

func TestInstallationValidator_ValidateName(t *testing.T) {
	validator := NewInstallationValidator()

	tests := []struct {
		name        string
		input       string
		expectError bool
		errorCode   string
	}{
		{
			name:        "Valid name",
			input:       "MapleStory v97",
			expectError: false,
		},
		{
			name:        "Empty name",
			input:       "",
			expectError: true,
			errorCode:   "EMPTY_NAME",
		},
		{
			name:        "Whitespace only name",
			input:       "   ",
			expectError: true,
			errorCode:   "EMPTY_NAME",
		},
		{
			name:        "Name too long",
			input:       "This is a very long installation name that exceeds the maximum allowed length of 100 characters and should fail validation",
			expectError: true,
			errorCode:   "NAME_TOO_LONG",
		},
		{
			name:        "Name with invalid character",
			input:       "MapleStory<v97>",
			expectError: true,
			errorCode:   "INVALID_CHARACTER",
		},
		{
			name:        "Reserved name CON",
			input:       "CON",
			expectError: true,
			errorCode:   "RESERVED_NAME",
		},
		{
			name:        "Reserved name com1",
			input:       "com1",
			expectError: true,
			errorCode:   "RESERVED_NAME",
		},
		{
			name:        "Name with only dots",
			input:       "...",
			expectError: true,
			errorCode:   "INVALID_NAME_FORMAT",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := NewValidationResult()
			validator.validateName(test.input, result)

			if test.expectError {
				if !result.HasErrors() {
					t.Errorf("Expected validation error for input '%s'", test.input)
				} else if result.Errors[0].Code != test.errorCode {
					t.Errorf("Expected error code '%s', got '%s'", test.errorCode, result.Errors[0].Code)
				}
			} else {
				if result.HasErrors() {
					t.Errorf("Unexpected validation error for input '%s': %s", test.input, result.Errors[0].Message)
				}
			}
		})
	}
}

func TestInstallationValidator_ValidateExecutablePath(t *testing.T) {
	validator := NewInstallationValidator()

	// Create a temporary directory and files for testing
	tempDir := t.TempDir()

	// Create a valid executable file
	validExePath := filepath.Join(tempDir, "maplestory.exe")
	validExeFile, err := os.Create(validExePath)
	if err != nil {
		t.Fatal("Failed to create test executable:", err)
	}

	_, err = validExeFile.WriteString("dummy executable content")
	if err != nil {
		validExeFile.Close()
		t.Fatal("Failed to write test executable content:", err)
	}

	err = validExeFile.Close()
	if err != nil {
		t.Fatal("Failed to close test executable:", err)
	}

	// Create an empty file
	emptyExePath := filepath.Join(tempDir, "empty.exe")
	emptyFile, err := os.Create(emptyExePath)
	if err != nil {
		t.Fatal("Failed to create empty test file:", err)
	}
	emptyFile.Close()

	// Create a text file (wrong extension)
	textFilePath := filepath.Join(tempDir, "readme.txt")
	textFile, err := os.Create(textFilePath)
	if err != nil {
		t.Fatal("Failed to create text test file:", err)
	}

	_, err = textFile.WriteString("This is a text file")
	if err != nil {
		textFile.Close()
		t.Fatal("Failed to write text file content:", err)
	}

	err = textFile.Close()
	if err != nil {
		t.Fatal("Failed to close text file:", err)
	}

	tests := []struct {
		name        string
		input       string
		expectError bool
		errorCode   string
	}{
		{
			name:        "Valid executable path",
			input:       validExePath,
			expectError: false,
		},
		{
			name:        "Empty path",
			input:       "",
			expectError: true,
			errorCode:   "EMPTY_PATH",
		},
		{
			name:        "Relative path",
			input:       "maplestory.exe",
			expectError: true,
			errorCode:   "RELATIVE_PATH",
		},
		{
			name:        "Non-existent file",
			input:       filepath.Join(tempDir, "nonexistent.exe"),
			expectError: true,
			errorCode:   "FILE_NOT_FOUND",
		},
		{
			name:        "Directory path",
			input:       tempDir,
			expectError: true,
			errorCode:   "IS_DIRECTORY",
		},
		{
			name:        "Empty file",
			input:       emptyExePath,
			expectError: true,
			errorCode:   "EMPTY_FILE",
		},
		{
			name:        "Wrong extension",
			input:       textFilePath,
			expectError: false, // Extension validation is disabled for now (should be warning, not error)
			errorCode:   "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := NewValidationResult()
			validator.validateExecutablePath(test.input, result)

			if test.expectError {
				if !result.HasErrors() {
					t.Errorf("Expected validation error for input '%s'", test.input)
				} else {
					found := false
					for _, err := range result.Errors {
						if err.Code == test.errorCode {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("Expected error code '%s', but it was not found in errors: %v", test.errorCode, result.Errors)
					}
				}
			} else {
				if result.HasErrors() {
					// Check if it's just a warning about extension
					hasNonWarningError := false
					for _, err := range result.Errors {
						if err.Code != "INVALID_EXTENSION" {
							hasNonWarningError = true
							break
						}
					}
					if hasNonWarningError {
						t.Errorf("Unexpected validation error for input '%s': %v", test.input, result.Errors)
					}
				}
			}
		})
	}
}

func TestInstallationValidator_ValidateArguments(t *testing.T) {
	validator := NewInstallationValidator()

	tests := []struct {
		name        string
		input       string
		expectError bool
		errorCode   string
	}{
		{
			name:        "Valid simple arguments",
			input:       "-windowed -nosound",
			expectError: false,
		},
		{
			name:        "Valid quoted arguments",
			input:       "-config=\"my config.ini\" -path=\"C:\\Program Files\\Game\"",
			expectError: false,
		},
		{
			name:        "Empty arguments",
			input:       "",
			expectError: false,
		},
		{
			name:        "Arguments too long",
			input:       string(make([]byte, 1001)), // 1001 characters
			expectError: true,
			errorCode:   "ARGS_TOO_LONG",
		},
		{
			name:        "Unbalanced quotes",
			input:       "-config=\"my config.ini",
			expectError: true,
			errorCode:   "UNBALANCED_QUOTES",
		},
		{
			name:        "Dangerous pattern - del",
			input:       "-script=\"del /s /q *.log\"",
			expectError: true,
			errorCode:   "DANGEROUS_PATTERN",
		},
		{
			name:        "Unclosed quote structure",
			input:       "-arg \"unclosed",
			expectError: true,
			errorCode:   "UNBALANCED_QUOTES", // This is caught first by the quote balance check
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := NewValidationResult()
			validator.validateArguments(test.input, result)

			if test.expectError {
				if !result.HasErrors() {
					t.Errorf("Expected validation error for input '%s'", test.input)
				} else {
					found := false
					for _, err := range result.Errors {
						if err.Code == test.errorCode {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("Expected error code '%s', but it was not found in errors: %v", test.errorCode, result.Errors)
					}
				}
			} else {
				// Check if any non-warning errors exist
				hasHardError := false
				for _, err := range result.Errors {
					if err.Code != "DANGEROUS_PATTERN" { // DANGEROUS_PATTERN is a warning
						hasHardError = true
						break
					}
				}
				if hasHardError {
					t.Errorf("Unexpected validation error for input '%s': %v", test.input, result.Errors)
				}
			}
		})
	}
}

func TestInstallationValidator_ValidateRegionName(t *testing.T) {
	validator := NewInstallationValidator()

	tests := []struct {
		name        string
		input       string
		expectError bool
		errorCode   string
	}{
		{
			name:        "Valid region name",
			input:       "North America",
			expectError: false,
		},
		{
			name:        "Valid short region",
			input:       "NA",
			expectError: false,
		},
		{
			name:        "Empty region",
			input:       "",
			expectError: true,
			errorCode:   "EMPTY_REGION",
		},
		{
			name:        "Region too long",
			input:       "This is a very long region name that exceeds the fifty character limit and should fail validation",
			expectError: true,
			errorCode:   "REGION_TOO_LONG",
		},
		{
			name:        "Region with invalid character",
			input:       "North|America",
			expectError: true,
			errorCode:   "INVALID_REGION_CHARACTER",
		},
		{
			name:        "Region with only dots",
			input:       "...",
			expectError: true,
			errorCode:   "INVALID_REGION_FORMAT",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := NewValidationResult()
			validator.ValidateRegionName(test.input, result)

			if test.expectError {
				if !result.HasErrors() {
					t.Errorf("Expected validation error for input '%s'", test.input)
				} else if result.Errors[0].Code != test.errorCode {
					t.Errorf("Expected error code '%s', got '%s'", test.errorCode, result.Errors[0].Code)
				}
			} else {
				if result.HasErrors() {
					t.Errorf("Unexpected validation error for input '%s': %s", test.input, result.Errors[0].Message)
				}
			}
		})
	}
}

func TestConfigValidator_ValidateConfig(t *testing.T) {
	validator := NewConfigValidator()
	tempDir := t.TempDir()

	// Create a valid executable file for testing
	validExePath := filepath.Join(tempDir, "maplestory.exe")
	validExeFile, err := os.Create(validExePath)
	if err != nil {
		t.Fatal("Failed to create test executable:", err)
	}

	// Write some content to make it a non-empty file
	_, err = validExeFile.WriteString("dummy executable content")
	if err != nil {
		validExeFile.Close()
		t.Fatal("Failed to write test executable content:", err)
	}

	err = validExeFile.Close()
	if err != nil {
		t.Fatal("Failed to close test executable:", err)
	}

	// Verify the file was created successfully
	if _, err := os.Stat(validExePath); os.IsNotExist(err) {
		t.Fatal("Test executable file was not created successfully")
	}

	tests := []struct {
		name        string
		config      config.Config
		expectError bool
		description string
	}{
		{
			name: "Valid config",
			config: config.Config{
				"NA": []config.Installation{
					{
						Name: "MapleStory v97",
						Path: validExePath,
						Args: "-windowed",
					},
				},
			},
			expectError: false,
			description: "Should accept valid configuration",
		},
		{
			name: "Duplicate installation names",
			config: config.Config{
				"NA": []config.Installation{
					{
						Name: "MapleStory",
						Path: validExePath,
					},
					{
						Name: "maplestory", // Same name, different case
						Path: validExePath,
					},
				},
			},
			expectError: true,
			description: "Should reject duplicate installation names (case insensitive)",
		},
		{
			name: "Invalid installation",
			config: config.Config{
				"NA": []config.Installation{
					{
						Name: "", // Invalid empty name
						Path: validExePath,
					},
				},
			},
			expectError: true,
			description: "Should reject invalid installation",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := validator.ValidateConfig(test.config)

			if test.expectError {
				if !result.HasErrors() {
					t.Errorf("%s: Expected validation errors but got none", test.description)
				}
			} else {
				if result.HasErrors() {
					t.Errorf("%s: Unexpected validation errors: %v", test.description, result.Errors)
				}
			}
		})
	}
}

func TestSettingsValidator_ValidateSettings(t *testing.T) {
	validator := NewSettingsValidator()
	tempDir := t.TempDir()

	tests := []struct {
		name        string
		settings    config.Settings
		expectError bool
		description string
	}{
		{
			name: "Valid settings",
			settings: config.Settings{
				ConfigPath: filepath.Join(tempDir, "config.json"),
				Window: config.WindowState{
					X:      100,
					Y:      100,
					Width:  800,
					Height: 600,
				},
				MinimizeToTrayOnClose: true,
				Theme:                 config.ThemeLight,
			},
			expectError: false,
			description: "Should accept valid settings",
		},
		{
			name: "Invalid window dimensions",
			settings: config.Settings{
				ConfigPath: filepath.Join(tempDir, "config.json"),
				Window: config.WindowState{
					X:      0,
					Y:      0,
					Width:  -100, // Invalid negative width
					Height: 0,    // Invalid zero height
				},
				MinimizeToTrayOnClose: true,
				Theme:                 config.ThemeLight,
			},
			expectError: true,
			description: "Should reject invalid window dimensions",
		},
		{
			name: "Empty config path",
			settings: config.Settings{
				ConfigPath: "", // Invalid empty path
				Window: config.WindowState{
					X:      100,
					Y:      100,
					Width:  800,
					Height: 600,
				},
				MinimizeToTrayOnClose: true,
				Theme:                 config.ThemeLight,
			},
			expectError: true,
			description: "Should reject empty config path",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := validator.ValidateSettings(test.settings)

			if test.expectError {
				if !result.HasErrors() {
					t.Errorf("%s: Expected validation errors but got none", test.description)
				}
			} else {
				if result.HasErrors() {
					t.Errorf("%s: Unexpected validation errors: %v", test.description, result.Errors)
				}
			}
		})
	}
}

func TestInputSanitizer_SanitizeInstallationName(t *testing.T) {
	sanitizer := NewInputSanitizer()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Normal name",
			input:    "MapleStory v97",
			expected: "MapleStory v97",
		},
		{
			name:     "Name with extra whitespace",
			input:    "  MapleStory   v97  ",
			expected: "MapleStory v97",
		},
		{
			name:     "Name with multiple spaces",
			input:    "MapleStory     v97",
			expected: "MapleStory v97",
		},
		{
			name:     "Name with null bytes",
			input:    "MapleStory\x00v97",
			expected: "MapleStoryv97",
		},
		{
			name:     "Name with leading/trailing dots",
			input:    "...MapleStory v97...",
			expected: "MapleStory v97",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := sanitizer.SanitizeInstallationName(test.input)
			if result != test.expected {
				t.Errorf("Expected '%s', got '%s'", test.expected, result)
			}
		})
	}
}

func TestInputSanitizer_SanitizePath(t *testing.T) {
	sanitizer := NewInputSanitizer()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Normal path",
			input:    "C:\\Program Files\\Game\\game.exe",
			expected: "C:\\Program Files\\Game\\game.exe",
		},
		{
			name:     "Path with extra whitespace",
			input:    "  C:\\Program Files\\Game\\game.exe  ",
			expected: "C:\\Program Files\\Game\\game.exe",
		},
		{
			name:     "Path with null bytes",
			input:    "C:\\Program Files\\Game\x00\\game.exe",
			expected: "C:\\Program Files\\Game\\game.exe",
		},
		{
			// filepath.Clean("") is ".", so an omitted optional path used to
			// come back as a relative one. AddInstallation sanitizes before it
			// validates, which turned a blank Custom Icon field into
			// "Icon path must be absolute".
			name:     "Empty path stays empty",
			input:    "",
			expected: "",
		},
		{
			name:     "Whitespace-only path stays empty",
			input:    "   ",
			expected: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := sanitizer.SanitizePath(test.input)
			if result != test.expected {
				t.Errorf("Expected '%s', got '%s'", test.expected, result)
			}
		})
	}
}

// TestOmittedIconSurvivesSanitizeThenValidate covers the order the app actually
// uses: ValidateInstallationInput (app.go:600-616) sanitizes every field and
// only then validates. validateIconPath skips an empty icon, so the defect was
// invisible when validating directly - it only appeared once sanitizing had
// already rewritten "" as ".". Reported as a blank, optional Custom Icon field
// failing with "validation failed: Icon path must be absolute".
func TestOmittedIconSurvivesSanitizeThenValidate(t *testing.T) {
	sanitizer := NewInputSanitizer()
	validator := NewInstallationValidator()

	exePath := filepath.Join(t.TempDir(), "MapleStory.exe")
	if err := os.WriteFile(exePath, []byte("stub"), 0o755); err != nil {
		t.Fatalf("failed to create stub executable: %v", err)
	}

	installation := config.Installation{
		Name: sanitizer.SanitizeInstallationName("v83"),
		Path: sanitizer.SanitizePath(exePath),
		Icon: sanitizer.SanitizePath(""),
		Args: sanitizer.SanitizeArguments(""),
	}

	result := validator.ValidateInstallation(installation, sanitizer.SanitizeRegionName("GMS"))

	for _, err := range result.Errors {
		t.Errorf("unexpected validation error: field=%s code=%s message=%s", err.Field, err.Code, err.Message)
	}
}

func TestValidationResult(t *testing.T) {
	result := NewValidationResult()

	// Test initial state
	if result.HasErrors() {
		t.Error("New validation result should not have errors")
	}

	if !result.Valid {
		t.Error("New validation result should be valid")
	}

	if result.GetFirstError() != nil {
		t.Error("New validation result should not have first error")
	}

	// Add an error
	result.AddError("test", "value", "Test error message", "TEST_ERROR")

	if !result.HasErrors() {
		t.Error("Validation result should have errors after adding one")
	}

	if result.Valid {
		t.Error("Validation result should not be valid after adding error")
	}

	firstError := result.GetFirstError()
	if firstError == nil {
		t.Error("Should have first error after adding one")
	} else {
		if firstError.Field != "test" {
			t.Errorf("Expected field 'test', got '%s'", firstError.Field)
		}
		if firstError.Code != "TEST_ERROR" {
			t.Errorf("Expected code 'TEST_ERROR', got '%s'", firstError.Code)
		}
	}
}

func TestValidationError_Error(t *testing.T) {
	err := ValidationError{
		Field:   "testField",
		Value:   "testValue",
		Message: "Test error message",
		Code:    "TEST_CODE",
	}

	expected := "validation error in field 'testField': Test error message"
	if err.Error() != expected {
		t.Errorf("Expected '%s', got '%s'", expected, err.Error())
	}
}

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
