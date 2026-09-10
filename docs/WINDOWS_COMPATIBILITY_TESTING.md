# Windows Version Compatibility Testing Guide

This document provides comprehensive guidance for testing the Atlas Tray system tray icon behavior across different Windows versions.

## Overview

The Atlas Tray application relies on system tray functionality that can behave differently across Windows versions due to changes in the Windows Shell, DPI handling, and tray icon management. This testing guide ensures compatibility across all supported Windows versions.

## Supported Windows Versions

### Primary Support Targets
- **Windows 10** (builds 1607+) - Primary target platform
- **Windows 11** (all builds) - Primary target platform

### Extended Compatibility Testing
- **Windows 8.1** - Limited support, testing recommended
- **Windows 7 SP1** - End of life, testing optional but recommended for legacy users

## Test Environment Setup

### Prerequisites
1. Physical or virtual machines with target Windows versions
2. Different monitor configurations (single, dual, high-DPI)
3. Various Windows theme settings (Light, Dark, High Contrast)
4. Different DPI scaling levels (100%, 125%, 150%, 175%, 200%)

### Build Requirements
- Go 1.24+ with Windows build tools
- Wails v3 development environment
- Windows SDK for native API access

## Automated Test Execution

### Running Compatibility Tests

```bash
# Run the automated compatibility test suite
go test -v ./tray -run TestWindowsVersionCompatibility

# Run manual testing guidance
go test -v ./tray -run TestManualWindowsVersions
```

### Test Categories

1. **Core Functionality Tests**
   - Tray icon creation and initialization
   - System tray visibility validation
   - Basic window toggle operations

2. **Interaction Tests**
   - Left-click behavior validation
   - Right-click context menu testing
   - Menu item selection validation

3. **Visual Tests** (Manual Verification Required)
   - Icon visibility across themes
   - High-DPI scaling validation
   - Multi-monitor behavior

4. **System Integration Tests**
   - Resource cleanup validation
   - System event handling
   - Application lifecycle management

## Manual Testing Procedures

### Basic Functionality Testing

#### Test 1: Tray Icon Visibility
1. Launch the Atlas Tray application
2. Verify the tray icon appears in the system notification area
3. Check icon visibility with different Windows themes:
   - Light theme
   - Dark theme
   - High contrast themes
4. Verify icon remains visible when system tray overflows

**Expected Result**: Icon should be clearly visible in all theme configurations.

#### Test 2: Left-Click Behavior
1. Start with the main window hidden
2. Left-click the tray icon
3. Verify main window appears and gains focus
4. Left-click the tray icon again
5. Verify main window hides

**Expected Result**: Window should toggle visibility with each left-click.

#### Test 3: Right-Click Context Menu
1. Right-click the tray icon
2. Verify context menu appears with:
   - "Open Launcher" option
   - Separator line
   - "Exit" option
3. Select "Open Launcher"
4. Verify main window shows and gains focus
5. Right-click tray icon again
6. Select "Exit"
7. Verify application closes completely

**Expected Result**: Context menu should function correctly with proper application behavior.

#### Test 4: Tooltip Display
1. Hover mouse over tray icon
2. Verify tooltip appears showing "MapleStory Launcher"
3. Move mouse away and verify tooltip disappears

**Expected Result**: Tooltip should appear promptly and display correct text.

### High-DPI Testing

#### Test 5: DPI Scaling Compatibility
1. Test on displays with different DPI settings:
   - 100% scaling (96 DPI)
   - 125% scaling (120 DPI)
   - 150% scaling (144 DPI)
   - 175% scaling (168 DPI)
   - 200% scaling (192 DPI)

For each DPI setting:
1. Launch the application
2. Verify tray icon is sharp and properly scaled
3. Test all basic functionality (clicks, menu, tooltip)

**Expected Result**: Icon should appear crisp and functional at all DPI levels.

### Multi-Monitor Testing

#### Test 6: Multiple Monitor Configuration
1. Set up multi-monitor configuration
2. Launch application on different monitors
3. Verify tray icon behavior:
   - Icon appears on primary monitor's tray
   - Window shows on correct monitor when toggled
   - Context menu appears on correct monitor

**Expected Result**: Consistent behavior across all monitor configurations.

### System Integration Testing

#### Test 7: System Event Handling
1. Launch application and verify tray icon
2. Test system events:
   - Lock/unlock screen
   - Switch user accounts
   - System sleep/wake
   - Fast user switching
3. Verify tray icon persists and remains functional

**Expected Result**: Tray icon should survive system events and remain functional.

#### Test 8: Application Lifecycle
1. Launch application multiple times
2. Verify only one tray icon appears
3. Close application via tray context menu
4. Verify tray icon is completely removed
5. Check Windows Task Manager for any remaining processes

**Expected Result**: Clean startup and shutdown with no resource leaks.

## Version-Specific Testing Notes

### Windows 11 Specific
- Test with new Start menu and taskbar design
- Verify behavior with Microsoft Teams integration in system tray
- Test with Windows 11's updated notification area management

### Windows 10 Specific
- Test across different builds (1607, 1809, 1903, 1909, 2004, 20H2, 21H1, 21H2, 22H2)
- Verify behavior with Windows 10 action center integration
- Test with various Windows 10 theme variations

### Windows 8.1 Specific
- Test traditional desktop vs. Modern UI interaction
- Verify tray icon behavior when switching between desktop and Start screen

### Windows 7 Specific (Legacy)
- Test with Windows 7 classic themes
- Verify compatibility with Windows 7 notification area customization
- Test with different Windows 7 service pack levels

## Performance Validation

### Resource Usage Testing
1. Launch application and monitor resource usage:
   - Memory consumption should be < 50MB
   - CPU usage should be < 1% when idle
   - Handle count should remain stable

2. Long-running stability test:
   - Run application for 24+ hours
   - Monitor for memory leaks
   - Verify tray icon remains responsive

### Stress Testing
1. Rapid interaction testing:
   - Quickly toggle window 100+ times
   - Rapidly open/close context menu
   - Verify no UI freezing or crashes

## Known Issues and Workarounds

### Windows 10/11 Issues
- **Issue**: Tray icon may disappear in overflow area
- **Workaround**: Users can customize notification area to always show icon

### High-DPI Issues
- **Issue**: Blurry icons on some high-DPI displays
- **Workaround**: Use vector-based icons or multiple icon sizes

### Virtual Machine Limitations
- Some tray functionality may be limited in VM environments
- Test on physical hardware when possible

## Reporting Test Results

### Test Report Template
```
Windows Version: [Version] [Build] [Edition]
Test Date: [Date]
Hardware: [CPU] [RAM] [GPU]
Display Configuration: [Resolution] [DPI] [Multi-monitor Y/N]

Test Results:
[ ] Basic tray icon visibility
[ ] Left-click window toggle
[ ] Right-click context menu
[ ] Tooltip display
[ ] High-DPI compatibility
[ ] Multi-monitor support
[ ] System event handling
[ ] Resource cleanup

Issues Found:
[Describe any issues with reproduction steps]

Performance Notes:
[Memory usage, CPU usage, responsiveness observations]
```

### Submitting Results
1. Create test reports for each Windows version tested
2. Include screenshots of any visual issues
3. Submit performance monitoring data for long-running tests
4. Report any compatibility issues with specific reproduction steps

## Automation Improvements

Future enhancements to automated testing:
1. Windows API integration for programmatic tray icon detection
2. Screen capture comparison for visual regression testing
3. Automated DPI switching for comprehensive DPI testing
4. Integration with Windows Hardware Compatibility testing tools

## Conclusion

Thorough Windows version compatibility testing ensures the Atlas Tray application provides a consistent, reliable experience across all supported Windows platforms. Regular testing across the specified versions and configurations helps maintain compatibility as the application evolves.

For questions or issues with compatibility testing, please refer to the development team or create an issue in the project repository.