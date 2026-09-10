package validation

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/Chronicle20/atlas-tray/config"
)

// ValidationError represents a validation error with context
type ValidationError struct {
	Field   string `json:"field"`
	Value   string `json:"value"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("validation error in field '%s': %s", e.Field, e.Message)
}

// ValidationResult contains all validation errors found
type ValidationResult struct {
	Errors []ValidationError `json:"errors"`
	Valid  bool              `json:"valid"`
}

// NewValidationResult creates a new validation result
func NewValidationResult() *ValidationResult {
	return &ValidationResult{
		Errors: make([]ValidationError, 0),
		Valid:  true,
	}
}

// AddError adds a validation error
func (vr *ValidationResult) AddError(field, value, message, code string) {
	vr.Errors = append(vr.Errors, ValidationError{
		Field:   field,
		Value:   value,
		Message: message,
		Code:    code,
	})
	vr.Valid = false
}

// HasErrors returns true if there are validation errors
func (vr *ValidationResult) HasErrors() bool {
	return len(vr.Errors) > 0
}

// GetFirstError returns the first validation error, or nil if none
func (vr *ValidationResult) GetFirstError() *ValidationError {
	if len(vr.Errors) > 0 {
		return &vr.Errors[0]
	}
	return nil
}

// InstallationValidator provides validation for installation entries
type InstallationValidator struct{}

// NewInstallationValidator creates a new installation validator
func NewInstallationValidator() *InstallationValidator {
	return &InstallationValidator{}
}

// ValidateInstallation validates a complete installation entry
func (iv *InstallationValidator) ValidateInstallation(installation config.Installation, region string) *ValidationResult {
	result := NewValidationResult()

	// Validate installation name
	iv.validateName(installation.Name, result)

	// Validate executable path
	iv.validateExecutablePath(installation.Path, result)

	// Validate custom icon path (if provided)
	if installation.Icon != "" {
		iv.validateIconPath(installation.Icon, result)
	}

	// Validate command line arguments (if provided)
	if installation.Args != "" {
		iv.validateArguments(installation.Args, result)
	}

	// Validate region name
	iv.ValidateRegionName(region, result)

	return result
}

// validateName validates installation name
func (iv *InstallationValidator) validateName(name string, result *ValidationResult) {
	// Check if empty
	if strings.TrimSpace(name) == "" {
		result.AddError("name", name, "Installation name cannot be empty", "EMPTY_NAME")
		return
	}

	// Check length limits
	if len(name) > 100 {
		result.AddError("name", name, "Installation name cannot exceed 100 characters", "NAME_TOO_LONG")
		return
	}

	if len(name) < 1 {
		result.AddError("name", name, "Installation name must be at least 1 character", "NAME_TOO_SHORT")
		return
	}

	// Check for invalid characters (characters that might cause issues with file systems)
	invalidChars := []string{"<", ">", ":", "\"", "|", "?", "*", "/", "\\"}
	for _, char := range invalidChars {
		if strings.Contains(name, char) {
			result.AddError("name", name, fmt.Sprintf("Installation name cannot contain '%s'", char), "INVALID_CHARACTER")
			return
		}
	}

	// Check for reserved names (Windows reserved names)
	reservedNames := []string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9"}
	upperName := strings.ToUpper(strings.TrimSpace(name))
	for _, reserved := range reservedNames {
		if upperName == reserved {
			result.AddError("name", name, fmt.Sprintf("Installation name cannot be a reserved name: %s", reserved), "RESERVED_NAME")
			return
		}
	}

	// Check for names that are only whitespace or dots
	if strings.TrimSpace(name) == "" || strings.Trim(name, ". \t\n\r") == "" {
		result.AddError("name", name, "Installation name cannot consist only of whitespace or dots", "INVALID_NAME_FORMAT")
		return
	}
}

// validateExecutablePath validates the executable path
func (iv *InstallationValidator) validateExecutablePath(path string, result *ValidationResult) {
	// Check if empty
	if strings.TrimSpace(path) == "" {
		result.AddError("path", path, "Executable path cannot be empty", "EMPTY_PATH")
		return
	}

	// Check if path is absolute
	if !filepath.IsAbs(path) {
		result.AddError("path", path, "Executable path must be absolute", "RELATIVE_PATH")
		return
	}

	// Check if file exists
	fileInfo, err := os.Stat(path)
	if os.IsNotExist(err) {
		result.AddError("path", path, "Executable file does not exist", "FILE_NOT_FOUND")
		return
	}

	if err != nil {
		result.AddError("path", path, fmt.Sprintf("Cannot access executable file: %s", err.Error()), "ACCESS_ERROR")
		return
	}

	// Check if it's a directory instead of a file
	if fileInfo.IsDir() {
		result.AddError("path", path, "Path points to a directory, not an executable file", "IS_DIRECTORY")
		return
	}

	// Check if file is empty
	if fileInfo.Size() == 0 {
		result.AddError("path", path, "Executable file is empty", "EMPTY_FILE")
		return
	}

	// Note: Extension validation is disabled for now as it should be a warning, not an error
	// In a future version, we should implement a warning system separate from errors
	// The code below validates executable extensions but is commented out to avoid treating warnings as errors

	// ext := strings.ToLower(filepath.Ext(path))
	// validExts := []string{".exe", ".bat", ".cmd", ".com"}
	// isValidExt := false
	// for _, validExt := range validExts {
	//     if ext == validExt {
	//         isValidExt = true
	//         break
	//     }
	// }
	// if !isValidExt {
	//     result.AddWarning("path", path, fmt.Sprintf("File does not have a recognized executable extension. Expected: %s", strings.Join(validExts, ", ")), "INVALID_EXTENSION")
	// }

	// Check path length (Windows MAX_PATH limitation)
	if len(path) > 260 {
		result.AddError("path", path, "Path exceeds Windows MAX_PATH limit (260 characters)", "PATH_TOO_LONG")
		return
	}
}

// validateIconPath validates custom icon path
func (iv *InstallationValidator) validateIconPath(iconPath string, result *ValidationResult) {
	if strings.TrimSpace(iconPath) == "" {
		return // Empty icon path is valid (will use extracted icon)
	}

	// Check if path is absolute
	if !filepath.IsAbs(iconPath) {
		result.AddError("icon", iconPath, "Icon path must be absolute", "RELATIVE_ICON_PATH")
		return
	}

	// Check if file exists
	fileInfo, err := os.Stat(iconPath)
	if os.IsNotExist(err) {
		result.AddError("icon", iconPath, "Icon file does not exist", "ICON_NOT_FOUND")
		return
	}

	if err != nil {
		result.AddError("icon", iconPath, fmt.Sprintf("Cannot access icon file: %s", err.Error()), "ICON_ACCESS_ERROR")
		return
	}

	// Check if it's a directory instead of a file
	if fileInfo.IsDir() {
		result.AddError("icon", iconPath, "Icon path points to a directory, not a file", "ICON_IS_DIRECTORY")
		return
	}

	// Check if file is empty
	if fileInfo.Size() == 0 {
		result.AddError("icon", iconPath, "Icon file is empty", "EMPTY_ICON_FILE")
		return
	}

	// Check file size (reasonable limit for icons)
	maxIconSize := int64(10 * 1024 * 1024) // 10MB
	if fileInfo.Size() > maxIconSize {
		result.AddError("icon", iconPath, "Icon file is too large (maximum 10MB)", "ICON_TOO_LARGE")
		return
	}

	// Check if it has a valid image extension
	ext := strings.ToLower(filepath.Ext(iconPath))
	validIconExts := []string{".png", ".jpg", ".jpeg", ".gif", ".bmp", ".ico"}
	isValidIconExt := false
	for _, validExt := range validIconExts {
		if ext == validExt {
			isValidIconExt = true
			break
		}
	}

	if !isValidIconExt {
		result.AddError("icon", iconPath, fmt.Sprintf("Icon file does not have a recognized image extension. Expected: %s", strings.Join(validIconExts, ", ")), "INVALID_ICON_EXTENSION")
		return
	}
}

// validateArguments validates command line arguments
func (iv *InstallationValidator) validateArguments(args string, result *ValidationResult) {
	// Check length limit
	if len(args) > 1000 {
		result.AddError("args", args, "Command line arguments cannot exceed 1000 characters", "ARGS_TOO_LONG")
		return
	}

	// Check for balanced quotes
	if !iv.hasBalancedQuotes(args) {
		result.AddError("args", args, "Command line arguments have unbalanced quotes", "UNBALANCED_QUOTES")
		return
	}

	// Check for potentially dangerous patterns
	dangerousPatterns := []string{
		"rm -rf", "del /s", "format", "fdisk", "regedit", "net user", "shutdown", "restart",
		"powershell", "cmd.exe", "taskkill", "wmic", "sc delete", "reg delete",
	}

	lowerArgs := strings.ToLower(args)
	for _, pattern := range dangerousPatterns {
		if strings.Contains(lowerArgs, pattern) {
			result.AddError("args", args, fmt.Sprintf("Command line arguments contain potentially dangerous pattern: %s", pattern), "DANGEROUS_PATTERN")
			// This is a warning, continue validation
		}
	}

	// Validate argument structure by attempting to parse
	if err := iv.validateArgumentStructure(args); err != nil {
		result.AddError("args", args, fmt.Sprintf("Invalid argument structure: %s", err.Error()), "INVALID_STRUCTURE")
		return
	}
}

// hasBalancedQuotes checks if quotes are properly balanced in the arguments
func (iv *InstallationValidator) hasBalancedQuotes(args string) bool {
	doubleQuoteCount := 0
	singleQuoteCount := 0
	escapeNext := false

	for _, char := range args {
		if escapeNext {
			escapeNext = false
			continue
		}

		switch char {
		case '\\':
			escapeNext = true
		case '"':
			if !escapeNext {
				doubleQuoteCount++
			}
		case '\'':
			if !escapeNext {
				singleQuoteCount++
			}
		}
	}

	return doubleQuoteCount%2 == 0 && singleQuoteCount%2 == 0
}

// validateArgumentStructure validates that arguments can be properly parsed
func (iv *InstallationValidator) validateArgumentStructure(args string) error {
	// Simple argument parsing validation
	inQuotes := false
	escapeNext := false

	for i, char := range args {
		if escapeNext {
			escapeNext = false
			continue
		}

		switch char {
		case '\\':
			// Check if this is escaping a quote
			if i+1 < len(args) && (args[i+1] == '"' || args[i+1] == '\'') {
				escapeNext = true
			}
		case '"', '\'':
			inQuotes = !inQuotes
		}
	}

	if inQuotes {
		return fmt.Errorf("unclosed quote in arguments")
	}

	return nil
}

// ValidateRegionName validates region name
func (iv *InstallationValidator) ValidateRegionName(region string, result *ValidationResult) {
	// Check if empty
	if strings.TrimSpace(region) == "" {
		result.AddError("region", region, "Region name cannot be empty", "EMPTY_REGION")
		return
	}

	// Check length limits
	if len(region) > 50 {
		result.AddError("region", region, "Region name cannot exceed 50 characters", "REGION_TOO_LONG")
		return
	}

	// Check for invalid characters
	invalidChars := []string{"<", ">", ":", "\"", "|", "?", "*", "/", "\\"}
	for _, char := range invalidChars {
		if strings.Contains(region, char) {
			result.AddError("region", region, fmt.Sprintf("Region name cannot contain '%s'", char), "INVALID_REGION_CHARACTER")
			return
		}
	}

	// Check for names that are only whitespace or dots
	if strings.TrimSpace(region) == "" || strings.Trim(region, ". \t\n\r") == "" {
		result.AddError("region", region, "Region name cannot consist only of whitespace or dots", "INVALID_REGION_FORMAT")
		return
	}
}

// ConfigValidator provides validation for configuration files
type ConfigValidator struct{}

// NewConfigValidator creates a new configuration validator
func NewConfigValidator() *ConfigValidator {
	return &ConfigValidator{}
}

// ValidateConfig validates an entire configuration
func (cv *ConfigValidator) ValidateConfig(cfg config.Config) *ValidationResult {
	result := NewValidationResult()
	installationValidator := NewInstallationValidator()

	// Validate each region and its installations
	for region, installations := range cfg {
		// Validate region name
		installationValidator.ValidateRegionName(region, result)

		// Check for duplicate installation names within the region
		nameMap := make(map[string]int)
		for i, installation := range installations {
			// Validate each installation
			installationResult := installationValidator.ValidateInstallation(installation, region)
			if installationResult.HasErrors() {
				for _, err := range installationResult.Errors {
					result.AddError(fmt.Sprintf("region[%s].installation[%d].%s", region, i, err.Field), err.Value, err.Message, err.Code)
				}
			}

			// Check for duplicate names
			lowerName := strings.ToLower(strings.TrimSpace(installation.Name))
			if existingIndex, exists := nameMap[lowerName]; exists {
				result.AddError(fmt.Sprintf("region[%s].installation[%d].name", region, i), installation.Name, fmt.Sprintf("Duplicate installation name in region (conflicts with installation at index %d)", existingIndex), "DUPLICATE_NAME")
			} else {
				nameMap[lowerName] = i
			}
		}
	}

	return result
}

// SettingsValidator provides validation for application settings
type SettingsValidator struct{}

// NewSettingsValidator creates a new settings validator
func NewSettingsValidator() *SettingsValidator {
	return &SettingsValidator{}
}

// ValidateSettings validates application settings
func (sv *SettingsValidator) ValidateSettings(settings config.Settings) *ValidationResult {
	result := NewValidationResult()

	// Validate config path
	sv.validateConfigPath(settings.ConfigPath, result)

	// Validate window settings
	sv.validateWindowSettings(settings.Window, result)

	// Validate theme preference
	sv.validateTheme(settings.Theme, result)

	return result
}

// validateConfigPath validates the configuration file path
func (sv *SettingsValidator) validateConfigPath(configPath string, result *ValidationResult) {
	if strings.TrimSpace(configPath) == "" {
		result.AddError("configPath", configPath, "Configuration path cannot be empty", "EMPTY_CONFIG_PATH")
		return
	}

	if !filepath.IsAbs(configPath) {
		result.AddError("configPath", configPath, "Configuration path must be absolute", "RELATIVE_CONFIG_PATH")
		return
	}

	// Check if directory exists
	dir := filepath.Dir(configPath)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		result.AddError("configPath", configPath, "Configuration directory does not exist", "CONFIG_DIR_NOT_FOUND")
		return
	}

	// Check if it has proper extension
	ext := strings.ToLower(filepath.Ext(configPath))
	if ext != ".json" {
		result.AddError("configPath", configPath, "Configuration file must have .json extension", "INVALID_CONFIG_EXTENSION")
		return
	}

	// Check path length
	if len(configPath) > 260 {
		result.AddError("configPath", configPath, "Configuration path exceeds Windows MAX_PATH limit (260 characters)", "CONFIG_PATH_TOO_LONG")
		return
	}
}

// validateTheme validates the theme preference against the single accepted-value
// list in the config package. Unlike SettingsManager.Load's coercion, this
// rejects: a validator's job is to tell the caller the value is wrong, not to
// quietly repair it.
func (sv *SettingsValidator) validateTheme(theme string, result *ValidationResult) {
	if !config.IsValidTheme(theme) {
		result.AddError("theme", theme, "Theme must be one of: light, dark, system", "INVALID_THEME")
	}
}

// validateWindowSettings validates window configuration
func (sv *SettingsValidator) validateWindowSettings(window config.WindowState, result *ValidationResult) {
	// Validate dimensions
	if window.Width <= 0 {
		result.AddError("window.width", fmt.Sprintf("%d", window.Width), "Window width must be positive", "INVALID_WIDTH")
	} else if window.Width < 400 {
		result.AddError("window.width", fmt.Sprintf("%d", window.Width), "Window width is too small (minimum 400)", "WIDTH_TOO_SMALL")
	} else if window.Width > 7680 { // 8K display width
		result.AddError("window.width", fmt.Sprintf("%d", window.Width), "Window width is unreasonably large (maximum 7680)", "WIDTH_TOO_LARGE")
	}

	if window.Height <= 0 {
		result.AddError("window.height", fmt.Sprintf("%d", window.Height), "Window height must be positive", "INVALID_HEIGHT")
	} else if window.Height < 300 {
		result.AddError("window.height", fmt.Sprintf("%d", window.Height), "Window height is too small (minimum 300)", "HEIGHT_TOO_SMALL")
	} else if window.Height > 4320 { // 8K display height
		result.AddError("window.height", fmt.Sprintf("%d", window.Height), "Window height is unreasonably large (maximum 4320)", "HEIGHT_TOO_LARGE")
	}

	// Validate position (allow negative values for multi-monitor setups, but within reason)
	if window.X < -7680 || window.X > 7680 {
		result.AddError("window.x", fmt.Sprintf("%d", window.X), "Window X position is out of reasonable range (-7680 to 7680)", "X_OUT_OF_RANGE")
	}

	if window.Y < -4320 || window.Y > 4320 {
		result.AddError("window.y", fmt.Sprintf("%d", window.Y), "Window Y position is out of reasonable range (-4320 to 4320)", "Y_OUT_OF_RANGE")
	}
}

// InputSanitizer provides sanitization functions for user inputs
type InputSanitizer struct{}

// NewInputSanitizer creates a new input sanitizer
func NewInputSanitizer() *InputSanitizer {
	return &InputSanitizer{}
}

// SanitizeInstallationName sanitizes an installation name
func (is *InputSanitizer) SanitizeInstallationName(name string) string {
	// Trim whitespace
	name = strings.TrimSpace(name)

	// Remove any null bytes
	name = strings.ReplaceAll(name, "\x00", "")

	// Replace multiple consecutive spaces with single space
	re := regexp.MustCompile(`\s+`)
	name = re.ReplaceAllString(name, " ")

	// Remove leading/trailing dots and spaces
	name = strings.Trim(name, ". \t\n\r")

	return name
}

// SanitizeRegionName sanitizes a region name
func (is *InputSanitizer) SanitizeRegionName(region string) string {
	// Trim whitespace
	region = strings.TrimSpace(region)

	// Remove any null bytes
	region = strings.ReplaceAll(region, "\x00", "")

	// Replace multiple consecutive spaces with single space
	re := regexp.MustCompile(`\s+`)
	region = re.ReplaceAllString(region, " ")

	// Remove leading/trailing dots and spaces
	region = strings.Trim(region, ". \t\n\r")

	return region
}

// SanitizePath sanitizes a file path
func (is *InputSanitizer) SanitizePath(path string) string {
	// Trim whitespace
	path = strings.TrimSpace(path)

	// Remove any null bytes
	path = strings.ReplaceAll(path, "\x00", "")

	// An empty path must stay empty. filepath.Clean("") returns ".", which is
	// how an omitted optional path turned into a relative one: the Icon field
	// is only validated when non-empty, but sanitizing ran first and handed
	// validateIconPath a "." to reject with "Icon path must be absolute".
	if path == "" {
		return ""
	}

	// Convert to clean path
	path = filepath.Clean(path)

	return path
}

// SanitizeArguments sanitizes command line arguments
func (is *InputSanitizer) SanitizeArguments(args string) string {
	// Trim whitespace
	args = strings.TrimSpace(args)

	// Remove any null bytes
	args = strings.ReplaceAll(args, "\x00", "")

	// Remove any control characters except tabs and newlines
	var builder strings.Builder
	for _, r := range args {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' {
			continue // Skip control characters
		}
		builder.WriteRune(r)
	}

	return builder.String()
}
