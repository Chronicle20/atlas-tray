# Input Validation System

This document describes the comprehensive input validation system implemented in the MapleStory Launcher to ensure data integrity, security, and user experience.

## Overview

The validation system operates on both frontend and backend levels:

- **Frontend Validation**: Provides immediate feedback to users as they type
- **Backend Validation**: Ensures data integrity and security before persistence
- **Sanitization**: Cleans user input to prevent common issues

## Architecture

### Backend Validation (`validation/` package)

The backend validation system is implemented in Go and provides:

1. **Validators**:
   - `InstallationValidator` - Validates installation entries
   - `ConfigValidator` - Validates entire configuration files
   - `SettingsValidator` - Validates application settings

2. **Input Sanitizer**:
   - Removes dangerous characters and patterns
   - Normalizes whitespace and formatting
   - Prevents injection attacks

3. **Validation Result System**:
   - Structured error reporting with codes and messages
   - Support for multiple errors per validation
   - Contextual error information

### Frontend Validation (`frontend/src/lib/validation.ts`)

The frontend validation mirrors backend rules and provides:

1. **Real-time Validation**: As users type in forms
2. **Visual Feedback**: Error highlighting and messages
3. **Sanitization**: Input cleaning before submission
4. **Type Safety**: TypeScript interfaces for validation results

## Validation Rules

### Installation Names

**Rules**:
- Required (cannot be empty)
- Maximum 100 characters
- Cannot contain: `< > : " | ? * / \`
- Cannot be Windows reserved names (CON, PRN, AUX, etc.)
- Cannot consist only of dots and whitespace

**Examples**:
```
✅ Valid: "MapleStory v97", "GMS 1.2.347", "Test Game"
❌ Invalid: "", "CON", "Game<Name>", "..."
```

### Executable Paths

**Rules**:
- Required (cannot be empty)
- Must be absolute paths
- Must exist on filesystem (backend only)
- Must have executable extension (.exe, .bat, .cmd, .com)
- Maximum 260 characters (Windows MAX_PATH limit)
- Cannot be a directory

**Examples**:
```
✅ Valid: "C:\\Games\\MapleStory\\MapleStory.exe"
❌ Invalid: "maplestory.exe", "C:\\Games\\readme.txt", ""
```

### Command Line Arguments

**Rules**:
- Optional field
- Maximum 1000 characters
- Must have balanced quotes
- Warns about dangerous patterns (del, format, shutdown, etc.)
- Must be parseable as command line arguments

**Examples**:
```
✅ Valid: "-windowed", "-config=\"my config.ini\"", ""
❌ Invalid: "del /s /q *", "-config=\"unclosed quote"
```

### Region Names

**Rules**:
- Required (cannot be empty)
- Maximum 50 characters
- Cannot contain: `< > : " | ? * / \`
- Cannot consist only of dots and whitespace
- Must be unique (case-insensitive)

**Examples**:
```
✅ Valid: "GMS", "North America", "KMS"
❌ Invalid: "", "Region|Name", "...", 
```

### Custom Icons

**Rules**:
- Optional field
- Must be image files (PNG, JPEG, GIF, BMP)
- Maximum 10MB file size
- Cannot be empty files
- Must exist on filesystem (backend only)

**Examples**:
```
✅ Valid: PNG/JPEG/GIF/BMP files under 10MB
❌ Invalid: text files, empty files, files over 10MB
```

## Error Codes

### Installation Name Errors
- `EMPTY_NAME` - Name is empty or whitespace only
- `NAME_TOO_LONG` - Name exceeds 100 characters
- `INVALID_CHARACTER` - Contains forbidden characters
- `RESERVED_NAME` - Windows reserved name (CON, PRN, etc.)
- `INVALID_NAME_FORMAT` - Only dots and whitespace
- `DUPLICATE_NAME` - Name already exists in region

### Path Errors
- `EMPTY_PATH` - Path is empty
- `RELATIVE_PATH` - Path is not absolute
- `FILE_NOT_FOUND` - File doesn't exist (backend only)
- `IS_DIRECTORY` - Path points to directory, not file
- `EMPTY_FILE` - File exists but is empty
- `INVALID_EXTENSION` - Wrong file extension
- `PATH_TOO_LONG` - Path exceeds Windows limit
- `ACCESS_ERROR` - Cannot access file (backend only)

### Arguments Errors
- `ARGS_TOO_LONG` - Arguments exceed 1000 characters
- `UNBALANCED_QUOTES` - Quotes are not properly balanced
- `DANGEROUS_PATTERN` - Contains potentially dangerous commands
- `INVALID_STRUCTURE` - Cannot parse as command line arguments

### Region Errors
- `EMPTY_REGION` - Region name is empty
- `REGION_TOO_LONG` - Region name exceeds 50 characters
- `INVALID_REGION_CHARACTER` - Contains forbidden characters
- `INVALID_REGION_FORMAT` - Only dots and whitespace

### Icon Errors
- `INVALID_FILE_TYPE` - Not an image file
- `UNSUPPORTED_FORMAT` - Unsupported image format
- `FILE_TOO_LARGE` - File exceeds size limit
- `EMPTY_FILE` - File is empty
- `ICON_NOT_FOUND` - Icon file doesn't exist (backend only)

## Frontend Integration

### Dialog Components

All dialog components (`AddEntryDialog`, `EditEntryDialog`, `RenameRegionDialog`) implement:

1. **Real-time Validation**: Validates fields as users type
2. **Visual Feedback**: Red borders and error messages for invalid fields
3. **Submit Prevention**: Disables submit button when validation fails
4. **Error Display**: Shows specific error messages with icons

### Validation Hooks

```typescript
import { useValidation } from '@/lib/validation'

const validation = useValidation()

// Validate a field
const errors = validation.validateInstallationName(name)

// Sanitize input
const cleanName = validation.sanitizeInstallationName(name)

// Validate complete installation
const result = validation.validateInstallation(installation, region, existingNames)
```

### State Management

Components track:
- `validationErrors`: Current validation errors by field
- `touched`: Which fields have been interacted with
- Form validation state for submit button enabling

## Backend Integration

### API Validation

All backend API methods that accept user input:
1. Sanitize input using `InputSanitizer`
2. Validate using appropriate validators
3. Return structured error responses on validation failure
4. Log validation attempts for security monitoring

### Example Backend Usage

```go
// Validate installation input
validator := validation.NewInstallationValidator()
sanitizer := validation.NewInputSanitizer()

// Sanitize inputs
sanitizedInstallation := config.Installation{
    Name: sanitizer.SanitizeInstallationName(installation.Name),
    Path: sanitizer.SanitizePath(installation.Path),
    Args: sanitizer.SanitizeArguments(installation.Args),
}

// Validate
result := validator.ValidateInstallation(sanitizedInstallation, region)
if result.HasErrors() {
    return fmt.Errorf("validation failed: %s", result.GetFirstError().Message)
}
```

## Security Considerations

### Input Sanitization

1. **Null Byte Removal**: Prevents null byte injection attacks
2. **Control Character Removal**: Removes potentially harmful control characters
3. **Path Cleaning**: Uses `filepath.Clean()` to normalize paths
4. **Whitespace Normalization**: Prevents whitespace-based attacks

### Command Line Argument Safety

1. **Dangerous Pattern Detection**: Warns about potentially harmful commands
2. **Quote Validation**: Ensures proper quote balancing
3. **Length Limits**: Prevents buffer overflow attempts
4. **Structure Validation**: Ensures arguments can be properly parsed

### File Path Security

1. **Absolute Path Requirement**: Prevents directory traversal
2. **Extension Validation**: Ensures executable file types
3. **Existence Verification**: Confirms files exist before use
4. **Size Limits**: Prevents excessively long paths

## Testing

### Backend Tests

Located in `validation/validation_test.go`:
- Comprehensive test coverage for all validation rules
- Edge case testing (empty inputs, boundary values)
- Security-focused tests (injection attempts, reserved names)

### Frontend Tests

Located in `frontend/src/lib/validation.test.ts`:
- Mirrors backend test coverage
- File validation testing with mock File objects
- Sanitization function testing
- Integration testing for complete validation flows

## Best Practices

### For Developers

1. **Always Validate**: Never trust user input, validate on both frontend and backend
2. **Sanitize First**: Clean input before validation
3. **Provide Feedback**: Show clear, actionable error messages
4. **Test Edge Cases**: Test boundary conditions and malicious input
5. **Log Validation**: Log validation failures for security monitoring

### For Users

1. **Clear Requirements**: Validation messages explain what's required
2. **Real-time Feedback**: Immediate feedback prevents frustration
3. **Helpful Examples**: Placeholder text shows expected formats
4. **Progressive Enhancement**: Basic functionality works even without JavaScript

## Performance Considerations

1. **Debounced Validation**: Frontend validation is debounced to avoid excessive calls
2. **Efficient Patterns**: Backend uses optimized regex patterns
3. **Early Returns**: Validation stops at first critical error
4. **Cached Results**: Validation results are cached where appropriate

## Future Enhancements

1. **Custom Validation Rules**: Allow users to define custom validation rules
2. **Internationalization**: Translate error messages to multiple languages
3. **Advanced File Validation**: Check file signatures, not just extensions
4. **Context-Aware Validation**: Different rules based on user context
5. **Validation Analytics**: Track common validation failures to improve UX