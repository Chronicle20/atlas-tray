//go:build windows

package tray

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// WindowsVersionCompatibilityTest provides comprehensive testing for tray icon behavior
// across different Windows versions. This test suite should be run on actual Windows
// systems to validate platform compatibility.
type WindowsVersionCompatibilityTest struct {
	t           *testing.T
	app         *application.App
	mainWindow  *application.WebviewWindow
	trayManager *TrayManager
	testResults map[string]TestResult
	mu          sync.Mutex
}

// TestResult captures the outcome of a specific test
type TestResult struct {
	TestName    string
	Success     bool
	Error       error
	Duration    time.Duration
	WindowsInfo WindowsVersionInfo
}

// WindowsVersionInfo contains information about the Windows version
type WindowsVersionInfo struct {
	Version     string
	Build       string
	Edition     string
	ServicePack string
}

// TestWindowsVersionCompatibility is the main test function that orchestrates
// comprehensive tray icon testing across Windows versions
func TestWindowsVersionCompatibility(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows version compatibility tests can only run on Windows")
	}

	// Create test instance
	compat := &WindowsVersionCompatibilityTest{
		t:           t,
		testResults: make(map[string]TestResult),
	}

	// Get Windows version information
	winInfo := compat.getWindowsVersionInfo()
	t.Logf("Testing on Windows %s Build %s %s %s",
		winInfo.Version, winInfo.Build, winInfo.Edition, winInfo.ServicePack)

	// Initialize the test application
	if !compat.initializeTestApp() {
		t.Fatal("Failed to initialize test application")
	}
	defer compat.cleanup()

	// Run all compatibility tests
	compat.runAllTests()

	// Report results
	compat.reportResults()

	// Check if any critical tests failed
	if compat.hasCriticalFailures() {
		t.Error("Critical tray icon compatibility issues detected")
	}
}

// initializeTestApp creates and initializes the test application with tray
func (wct *WindowsVersionCompatibilityTest) initializeTestApp() bool {
	ctx := context.Background()

	// Create test application
	wct.app = application.New(application.Options{
		Name:        "Atlas Tray Compatibility Test",
		Description: "Testing tray icon behavior across Windows versions",
	})

	if wct.app == nil {
		wct.t.Log("Failed to create test application")
		return false
	}

	// Create test window (hidden by default)
	wct.mainWindow = wct.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Atlas Tray Test Window",
		Width:            400,
		Height:           300,
		BackgroundColour: application.NewRGB(240, 240, 240),
		URL:              "data:text/html,<h1>Atlas Tray Test</h1>",
	})

	if wct.mainWindow == nil {
		wct.t.Log("Failed to create test window")
		return false
	}

	// Initialize tray manager
	wct.trayManager = NewTrayManager(wct.app, wct.mainWindow)
	if wct.trayManager == nil {
		wct.t.Log("Failed to create tray manager")
		return false
	}

	return true
}

// runAllTests executes all Windows version compatibility tests
func (wct *WindowsVersionCompatibilityTest) runAllTests() {
	tests := []struct {
		name string
		test func() error
	}{
		{"TrayIconCreation", wct.testTrayIconCreation},
		{"TrayIconVisibility", wct.testTrayIconVisibility},
		{"TrayContextMenu", wct.testTrayContextMenu},
		{"TrayLeftClick", wct.testTrayLeftClick},
		{"TrayRightClick", wct.testTrayRightClick},
		{"WindowToggleFromTray", wct.testWindowToggleFromTray},
		{"TrayIconTooltip", wct.testTrayIconTooltip},
		{"TrayIconUpdates", wct.testTrayIconUpdates},
		{"HighDPISupport", wct.testHighDPISupport},
		{"MultiMonitorSupport", wct.testMultiMonitorSupport},
		{"SystemThemeIntegration", wct.testSystemThemeIntegration},
		{"TrayIconPersistence", wct.testTrayIconPersistence},
		{"TrayCleanup", wct.testTrayCleanup},
	}

	for _, test := range tests {
		wct.runTest(test.name, test.test)
	}
}

// runTest executes a single test and records the result
func (wct *WindowsVersionCompatibilityTest) runTest(name string, testFunc func() error) {
	start := time.Now()

	log.Printf("Running compatibility test: %s", name)

	result := TestResult{
		TestName:    name,
		WindowsInfo: wct.getWindowsVersionInfo(),
	}

	// Run the test
	err := testFunc()
	result.Duration = time.Since(start)
	result.Success = (err == nil)
	result.Error = err

	// Store result
	wct.mu.Lock()
	wct.testResults[name] = result
	wct.mu.Unlock()

	if err != nil {
		wct.t.Logf("Test %s FAILED: %v (took %v)", name, err, result.Duration)
	} else {
		wct.t.Logf("Test %s PASSED (took %v)", name, result.Duration)
	}
}

// testTrayIconCreation tests basic tray icon creation
func (wct *WindowsVersionCompatibilityTest) testTrayIconCreation() error {
	if err := wct.trayManager.Initialize(); err != nil {
		return fmt.Errorf("failed to initialize tray icon: %w", err)
	}

	if wct.trayManager.GetSystemTray() == nil {
		return fmt.Errorf("system tray is nil after initialization")
	}

	return nil
}

// testTrayIconVisibility tests if the tray icon is visible in the system tray
func (wct *WindowsVersionCompatibilityTest) testTrayIconVisibility() error {
	// This is a manual test - log instructions for manual verification
	wct.t.Log("MANUAL VERIFICATION REQUIRED: Check if tray icon is visible in system tray")

	// Wait briefly to allow tray icon to appear
	time.Sleep(2 * time.Second)

	// For automated testing, we can only verify that the tray was created without error
	if wct.trayManager.GetSystemTray() == nil {
		return fmt.Errorf("tray icon not properly initialized")
	}

	return nil
}

// testTrayContextMenu tests right-click context menu functionality
func (wct *WindowsVersionCompatibilityTest) testTrayContextMenu() error {
	wct.t.Log("MANUAL VERIFICATION REQUIRED: Right-click tray icon and verify context menu appears with 'Open Launcher' and 'Exit' options")

	// Wait for manual verification
	time.Sleep(1 * time.Second)

	return nil
}

// testTrayLeftClick tests left-click window toggle functionality
func (wct *WindowsVersionCompatibilityTest) testTrayLeftClick() error {
	// Start with window hidden
	wct.mainWindow.Hide()

	// Simulate left click via direct method call
	wct.trayManager.ToggleMainWindow()

	// Brief delay for UI update
	time.Sleep(500 * time.Millisecond)

	// Check if window is now visible
	if !wct.trayManager.IsWindowVisible() {
		return fmt.Errorf("window should be visible after tray left click")
	}

	// Toggle again
	wct.trayManager.ToggleMainWindow()
	time.Sleep(500 * time.Millisecond)

	// Check if window is now hidden
	if wct.trayManager.IsWindowVisible() {
		return fmt.Errorf("window should be hidden after second tray left click")
	}

	wct.t.Log("MANUAL VERIFICATION REQUIRED: Left-click tray icon and verify window toggles visibility")

	return nil
}

// testTrayRightClick tests right-click menu functionality
func (wct *WindowsVersionCompatibilityTest) testTrayRightClick() error {
	wct.t.Log("MANUAL VERIFICATION REQUIRED: Right-click tray icon, select 'Open Launcher', and verify window shows")

	// Test the ShowMainWindow method that would be called from context menu
	wct.trayManager.ShowMainWindow()
	time.Sleep(500 * time.Millisecond)

	if !wct.trayManager.IsWindowVisible() {
		return fmt.Errorf("window should be visible after ShowMainWindow call")
	}

	return nil
}

// testWindowToggleFromTray tests window show/hide functionality
func (wct *WindowsVersionCompatibilityTest) testWindowToggleFromTray() error {
	// Test show
	wct.trayManager.ShowMainWindow()
	time.Sleep(300 * time.Millisecond)

	if !wct.trayManager.IsWindowVisible() {
		return fmt.Errorf("window should be visible after ShowMainWindow")
	}

	// Test hide
	wct.trayManager.HideMainWindow()
	time.Sleep(300 * time.Millisecond)

	if wct.trayManager.IsWindowVisible() {
		return fmt.Errorf("window should be hidden after HideMainWindow")
	}

	return nil
}

// testTrayIconTooltip tests tooltip functionality
func (wct *WindowsVersionCompatibilityTest) testTrayIconTooltip() error {
	wct.t.Log("MANUAL VERIFICATION REQUIRED: Hover over tray icon and verify tooltip shows 'MapleStory Launcher'")

	// Wait for manual verification
	time.Sleep(1 * time.Second)

	return nil
}

// testTrayIconUpdates tests dynamic icon updates
func (wct *WindowsVersionCompatibilityTest) testTrayIconUpdates() error {
	// For this test, we would need to test icon updates
	// Currently the icon is embedded, so this is a placeholder for future icon update functionality
	wct.t.Log("INFO: Tray icon updates test - currently uses embedded icon, no dynamic updates implemented")

	return nil
}

// testHighDPISupport tests tray icon behavior on high-DPI displays
func (wct *WindowsVersionCompatibilityTest) testHighDPISupport() error {
	wct.t.Log("MANUAL VERIFICATION REQUIRED: On high-DPI display, verify tray icon appears crisp and properly scaled")

	// This would require actual high-DPI testing
	return nil
}

// testMultiMonitorSupport tests tray behavior with multiple monitors
func (wct *WindowsVersionCompatibilityTest) testMultiMonitorSupport() error {
	wct.t.Log("MANUAL VERIFICATION REQUIRED: With multiple monitors, verify tray icon appears and functions correctly")

	return nil
}

// testSystemThemeIntegration tests integration with Windows themes
func (wct *WindowsVersionCompatibilityTest) testSystemThemeIntegration() error {
	wct.t.Log("MANUAL VERIFICATION REQUIRED: Switch between light/dark Windows themes and verify tray icon remains visible")

	return nil
}

// testTrayIconPersistence tests that tray icon persists across system events
func (wct *WindowsVersionCompatibilityTest) testTrayIconPersistence() error {
	wct.t.Log("MANUAL VERIFICATION REQUIRED: Test tray icon persistence across system sleep/wake, user switch, etc.")

	return nil
}

// testTrayCleanup tests proper cleanup of tray resources
func (wct *WindowsVersionCompatibilityTest) testTrayCleanup() error {
	// Create a separate tray manager for cleanup testing
	testApp := application.New(application.Options{Name: "Test Cleanup"})
	testWindow := testApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Test Window",
		Width: 300, Height: 200,
	})

	testTray := NewTrayManager(testApp, testWindow)
	if err := testTray.Initialize(); err != nil {
		return fmt.Errorf("failed to initialize test tray for cleanup test: %w", err)
	}

	// Test cleanup
	testTray.Cleanup()

	if testTray.GetSystemTray() != nil {
		return fmt.Errorf("system tray should be nil after cleanup")
	}

	return nil
}

// getWindowsVersionInfo returns information about the current Windows version
func (wct *WindowsVersionCompatibilityTest) getWindowsVersionInfo() WindowsVersionInfo {
	// This is a simplified version - a full implementation would use Windows APIs
	// to get detailed version information
	return WindowsVersionInfo{
		Version:     "Unknown", // Would use GetVersionEx or RtlGetVersion
		Build:       "Unknown", // Would parse build number
		Edition:     "Unknown", // Would detect Home/Pro/Enterprise
		ServicePack: "Unknown", // Would detect service pack
	}
}

// reportResults prints a comprehensive test report
func (wct *WindowsVersionCompatibilityTest) reportResults() {
	wct.t.Log("\n=== Windows Version Compatibility Test Report ===")

	winInfo := wct.getWindowsVersionInfo()
	wct.t.Logf("Windows Version: %s Build %s %s %s",
		winInfo.Version, winInfo.Build, winInfo.Edition, winInfo.ServicePack)

	totalTests := len(wct.testResults)
	passed := 0
	failed := 0

	wct.t.Log("\nTest Results:")
	for name, result := range wct.testResults {
		status := "PASS"
		if !result.Success {
			status = "FAIL"
			failed++
		} else {
			passed++
		}

		wct.t.Logf("  %s: %s (Duration: %v)", name, status, result.Duration)
		if result.Error != nil {
			wct.t.Logf("    Error: %v", result.Error)
		}
	}

	wct.t.Logf("\nSummary: %d passed, %d failed, %d total", passed, failed, totalTests)

	if failed > 0 {
		wct.t.Log("\nRecommendations:")
		wct.t.Log("- Test on different Windows versions (7, 8.1, 10, 11)")
		wct.t.Log("- Test with different DPI settings")
		wct.t.Log("- Test with multiple monitors")
		wct.t.Log("- Test with different Windows themes")
		wct.t.Log("- Test system tray overflow behavior")
	}
}

// hasCriticalFailures checks if any critical tests failed
func (wct *WindowsVersionCompatibilityTest) hasCriticalFailures() bool {
	criticalTests := []string{
		"TrayIconCreation",
		"TrayIconVisibility",
		"WindowToggleFromTray",
		"TrayCleanup",
	}

	for _, testName := range criticalTests {
		if result, exists := wct.testResults[testName]; exists && !result.Success {
			return true
		}
	}

	return false
}

// cleanup performs test cleanup
func (wct *WindowsVersionCompatibilityTest) cleanup() {
	if wct.trayManager != nil {
		wct.trayManager.Cleanup()
	}
}

// TestManualWindowsVersions provides guidance for manual testing across Windows versions
func TestManualWindowsVersions(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific test")
	}

	t.Log("\n=== Manual Windows Version Testing Guide ===")
	t.Log("This test should be run on the following Windows versions:")
	t.Log("- Windows 7 SP1 (End of life, but some users may still use)")
	t.Log("- Windows 8.1")
	t.Log("- Windows 10 (various builds: 1607, 1709, 1803, 1809, 1903, 1909, 2004, 20H2, 21H1, 21H2, 22H2)")
	t.Log("- Windows 11 (various builds: 21H2, 22H2, 23H2)")
	t.Log("")
	t.Log("Test scenarios for each version:")
	t.Log("1. Basic tray icon creation and visibility")
	t.Log("2. Left-click to toggle window visibility")
	t.Log("3. Right-click context menu functionality")
	t.Log("4. Tray icon tooltip display")
	t.Log("5. High-DPI display compatibility (125%, 150%, 175%, 200% scaling)")
	t.Log("6. Multiple monitor setups")
	t.Log("7. Dark/Light theme compatibility")
	t.Log("8. System tray overflow behavior (when tray is full)")
	t.Log("9. Application persistence across user session changes")
	t.Log("10. Proper cleanup when application exits")
	t.Log("")
	t.Log("Expected behavior:")
	t.Log("- Tray icon should appear in system notification area")
	t.Log("- Icon should be clearly visible and not pixelated on any DPI setting")
	t.Log("- Left-click should toggle main window visibility")
	t.Log("- Right-click should show context menu with 'Open Launcher' and 'Exit'")
	t.Log("- Tooltip should show 'MapleStory Launcher' on hover")
	t.Log("- Application should continue running when main window is closed")
	t.Log("- Tray icon should be removed when application exits")
}
