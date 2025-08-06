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
	// Set icon with error recovery
	iconData, err := trayIcon.ReadFile("icon.ico")
	if err != nil || len(iconData) == 0 {
		// Silently continue if icon can't be loaded
		return
	}
	
	// Defer icon setting to avoid potential initialization race
	defer func() {
		if r := recover(); r != nil {
			// Silently recover from icon setting panics
			return
		}
	}()
	
	if runtime.GOOS == "darwin" {
		systemTray.SetTemplateIcon(iconData)
	} else {
		systemTray.SetIcon(iconData)
	}
}
