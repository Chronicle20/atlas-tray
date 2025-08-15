@echo off
REM Windows Compatibility Test Script for Atlas Tray
REM This script runs comprehensive tray icon compatibility tests on Windows systems

echo =====================================
echo Atlas Tray Windows Compatibility Test
echo =====================================
echo.

REM Check if we're running on Windows
if not "%OS%"=="Windows_NT" (
    echo ERROR: This script must be run on Windows
    pause
    exit /b 1
)

REM Display system information
echo System Information:
systeminfo | findstr /B /C:"OS Name" /C:"OS Version" /C:"System Type"
echo.

REM Check if Go is installed
echo Checking Go installation...
go version >nul 2>&1
if %ERRORLEVEL% neq 0 (
    echo ERROR: Go is not installed or not in PATH
    echo Please install Go from https://golang.org/dl/
    pause
    exit /b 1
)

go version
echo.

REM Build the application if needed
echo Building Atlas Tray for Windows...
go build -o atlas-tray.exe
if %ERRORLEVEL% neq 0 (
    echo ERROR: Failed to build Atlas Tray
    pause
    exit /b 1
)
echo Build completed successfully.
echo.

REM Run automated compatibility tests
echo ==========================================
echo Running Automated Compatibility Tests...
echo ==========================================
echo.

echo Running core compatibility tests...
go test -v ./tray -run TestWindowsVersionCompatibility
if %ERRORLEVEL% neq 0 (
    echo WARNING: Some automated tests failed
    echo Review the output above for details
) else (
    echo All automated tests passed!
)
echo.

echo Running manual test guidance...
go test -v ./tray -run TestManualWindowsVersions
echo.

REM Run basic functional tests
echo ====================================
echo Running Basic Functional Tests...
echo ====================================
echo.

go test -v ./tray -run TestNewTrayManager
go test -v ./tray -run TestSetQuitCallback
go test -v ./tray -run TestWindowVisibilityCallback
go test -v ./tray -run TestWindowVisibilityMethods
echo.

REM Launch application for manual testing
echo =====================================
echo Starting Manual Testing Session...
echo =====================================
echo.

echo MANUAL TESTING INSTRUCTIONS:
echo ----------------------------
echo 1. The Atlas Tray application will launch momentarily
echo 2. Look for the tray icon in your system notification area
echo 3. Perform the following tests:
echo.
echo    a) LEFT-CLICK TEST:
echo       - Left-click the tray icon
echo       - Verify the main window appears/disappears
echo.
echo    b) RIGHT-CLICK TEST:
echo       - Right-click the tray icon
echo       - Verify context menu appears with 'Open Launcher' and 'Exit'
echo       - Test both menu options
echo.
echo    c) TOOLTIP TEST:
echo       - Hover over the tray icon
echo       - Verify tooltip shows 'MapleStory Launcher'
echo.
echo    d) HIGH-DPI TEST (if applicable):
echo       - If using high-DPI display, verify icon appears crisp
echo.
echo    e) MULTI-MONITOR TEST (if applicable):
echo       - If using multiple monitors, verify tray behavior
echo.
echo 4. Close the application via the tray context menu 'Exit' option
echo 5. Verify the tray icon disappears completely
echo.

echo Press any key to start the manual testing session...
pause

REM Launch the application for manual testing
echo Starting Atlas Tray for manual testing...
start "Atlas Tray Manual Test" atlas-tray.exe

echo.
echo Manual testing session started!
echo.
echo The application is now running. Please perform the manual tests
echo described above and note any issues.
echo.
echo When finished testing:
echo 1. Exit the application via the tray context menu
echo 2. Return to this window and press any key to continue
echo.

pause

REM Check if application is still running
tasklist | find "atlas-tray.exe" >nul
if %ERRORLEVEL% equ 0 (
    echo WARNING: Atlas Tray is still running
    echo Please exit the application via the tray context menu
    echo If needed, you can force-kill it with: taskkill /f /im atlas-tray.exe
    echo.
    pause
)

echo ================================
echo Test Session Summary
echo ================================
echo.
echo Please review the following:
echo.
echo 1. Automated Test Results:
echo    - Check the test output above for any failures
echo    - All core functionality tests should pass
echo.
echo 2. Manual Test Results:
echo    - Did the tray icon appear correctly?
echo    - Did left-click toggle window visibility?
echo    - Did right-click show the context menu?
echo    - Did the tooltip appear on hover?
echo    - Did the icon appear crisp on high-DPI displays?
echo    - Did the application exit cleanly?
echo.
echo 3. System Compatibility:
echo    - Note any visual or functional issues
echo    - Test on different Windows versions if possible
echo    - Test with different DPI settings
echo    - Test with different Windows themes
echo.

echo.
echo For comprehensive testing, please also:
echo - Test on Windows 7, 8.1, 10, and 11 if available
echo - Test with different display scaling (125%%, 150%%, 175%%, 200%%)
echo - Test with light and dark Windows themes
echo - Test with multiple monitor setups
echo.

echo Thank you for testing Atlas Tray compatibility!
echo.
echo If you found any issues, please report them with:
echo - Windows version and build number
echo - Display configuration (resolution, DPI, monitors)
echo - Detailed steps to reproduce the issue
echo - Screenshots if applicable
echo.

pause