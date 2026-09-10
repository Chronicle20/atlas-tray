# First-Run Experience Testing

This document describes the testing implementation for the MapleStory Launcher's first-run experience.

## Overview

The first-run experience is a critical aspect of user onboarding. When users install and launch the MapleStory Launcher for the first time, the application must:

1. **Create configuration directories** at `%APPDATA%/MapleLauncher/`
2. **Initialize default settings** with sensible defaults
3. **Display the main launcher window** (or tray icon based on settings)

## Test Implementation

### Unit Tests (`first_run_test.go`)

The unit tests validate the first-run experience through comprehensive scenarios:

#### `TestFirstRunExperience`
- **Directory Creation**: Verifies that `%APPDATA%/MapleLauncher/` is created
- **Default Settings**: Validates default settings values (window size, position, tray behavior)
- **Configuration Files**: Ensures `settings.json` and `config.json` are created properly
- **App Startup**: Tests the complete application startup process
- **Settings Validation**: Confirms that settings are valid after initialization
- **File Permissions**: Verifies correct file and directory permissions

#### `TestFirstRunErrorHandling`
- **Read-only Directory**: Tests behavior when configuration directory is read-only
- **Invalid Config Path**: Validates error handling for invalid configuration paths

### Integration Test (`scripts/test_first_run_integration.sh`)

The integration test script provides end-to-end validation:

1. **Clean Environment Setup**: Creates isolated test environment with temporary `APPDATA`
2. **Application Startup**: Launches the actual executable in test mode
3. **Directory Verification**: Confirms all expected directories and files are created
4. **Content Validation**: Checks that configuration files contain correct default values
5. **Permission Testing**: Validates file and directory permissions
6. **Graceful Shutdown**: Ensures the application terminates cleanly

## Running the Tests

### Unit Tests
```bash
# Run all first-run tests
go test -v -run "TestFirstRun.*"

# Run specific test
go test -v -run TestFirstRunExperience
go test -v -run TestFirstRunErrorHandling
```

### Integration Test
```bash
# Make sure the application is built first
go build -o bin/atlas-tray

# Run the integration test
./scripts/test_first_run_integration.sh
```

## Expected Behavior

### On First Run

1. **Directory Structure Created**:
   ```
   %APPDATA%/MapleLauncher/
   ├── settings.json    # Application settings
   └── config.json      # Installation configurations (created on first save)
   ```

2. **Default Settings** (`settings.json`):
   ```json
   {
     "configPath": "%APPDATA%/MapleLauncher/config.json",
     "window": {
       "x": 100,
       "y": 100,
       "width": 800,
       "height": 600,
       "visible": false
     },
     "minimizeToTrayOnClose": true
   }
   ```

3. **Empty Configuration** (`config.json`):
   ```json
   {}
   ```

### File Permissions

- **Directories**: `755` (owner: read/write/execute, group/others: read/execute)
- **Files**: `644` (owner: read/write, group/others: read-only)

## Error Handling

The first-run experience includes robust error handling:

- **Missing APPDATA**: Falls back to default behavior with appropriate error logging
- **Permission Issues**: Graceful degradation with informative error messages
- **Corrupted Files**: Automatic recovery with backup/reset mechanisms
- **Invalid Paths**: Safe handling with fallback to defaults

## Test Coverage

The tests cover:

✅ **Happy Path**: Normal first-run initialization  
✅ **Error Conditions**: Permission issues, invalid paths, missing directories  
✅ **Settings Validation**: Verification of default values and constraints  
✅ **File Operations**: Creation, permissions, content validation  
✅ **Application Lifecycle**: Startup, initialization, shutdown  
✅ **Cross-platform**: Works on Windows and Unix-like systems  

## Maintenance

When modifying the first-run experience:

1. **Update Tests**: Ensure tests reflect any changes to default settings or behavior
2. **Validate Integration**: Run both unit and integration tests
3. **Check Documentation**: Update this documentation if behavior changes
4. **Test Edge Cases**: Consider new error conditions that might arise

## Troubleshooting

### Common Issues

- **Test Failures**: Ensure `APPDATA` environment variable is properly set in test environment
- **Permission Errors**: Verify test has write access to temporary directories
- **Integration Test Fails**: Check that the application builds successfully first

### Platform-Specific Notes

- **Windows**: Uses `%APPDATA%` environment variable
- **Linux/macOS**: Tests use `APPDATA` environment variable for compatibility
- **Permissions**: Some permission tests are skipped on Windows due to different permission models

## Related Files

- `first_run_test.go` - Unit tests for first-run experience
- `scripts/test_first_run_integration.sh` - Integration test script
- `config/settings.go` - Settings management implementation
- `config/config.go` - Configuration management implementation
- `app.go` - Application startup logic