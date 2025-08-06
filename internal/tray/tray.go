//go:build wails

package tray

import (
	"embed"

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

func (tm *TrayManager) Initialize() error {
	// TODO: System tray implementation - Wails v3 API needs to be updated
	// Temporarily disabled to allow build to complete
	return nil
}
