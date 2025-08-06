//go:build wails

package tray

import (
	"embed"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed icon.ico
var trayIcon embed.FS

type TrayManager struct {
	app        *application.App
	window     *application.WebviewWindow
	systemTray *application.SystemTray
}

func New(app *application.App, window *application.WebviewWindow) *TrayManager {
	return &TrayManager{
		app:    app,
		window: window,
	}
}

func (tm *TrayManager) SetIcon(systemTray *application.SystemTray) {
	// Double-check system tray is valid
	if systemTray == nil {
		return
	}
	
	// Set icon with comprehensive error recovery
	defer func() {
		if r := recover(); r != nil {
			// Silently recover from any icon setting panics
			return
		}
	}()
	
	iconData, err := trayIcon.ReadFile("icon.ico")
	if err != nil || len(iconData) == 0 {
		// Silently continue if icon can't be loaded
		return
	}
	
	// Try setting icon with platform-specific logic
	func() {
		defer func() {
			if r := recover(); r != nil {
				// Ignore icon setting errors
				return
			}
		}()
		
		if runtime.GOOS == "darwin" {
			systemTray.SetTemplateIcon(iconData)
		} else {
			systemTray.SetIcon(iconData)
		}
	}()
}
