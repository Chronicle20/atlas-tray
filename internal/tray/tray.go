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

func (tm *TrayManager) Initialize() error {
	defer func() {
		if r := recover(); r != nil {
			println("System tray initialization panic recovered:", r)
		}
	}()

	// Only enable system tray on supported platforms
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil
	}

	// Create system tray - correct Wails v3 API
	tm.systemTray = tm.app.SystemTray.New()
	if tm.systemTray == nil {
		return nil // Skip if system tray creation fails
	}

	// Set icon
	iconData, err := trayIcon.ReadFile("icon.ico")
	if err == nil && len(iconData) > 0 {
		if runtime.GOOS == "darwin" {
			tm.systemTray.SetTemplateIcon(iconData)
		} else {
			tm.systemTray.SetIcon(iconData)
		}
	}

	// Set label/tooltip
	tm.systemTray.SetLabel("MapleStory Launcher")

	// Create menu
	menu := tm.app.NewMenu()
	if menu != nil {
		menu.Add("Open Launcher").OnClick(func(ctx *application.Context) {
			if tm.window != nil {
				tm.window.Show()
				tm.window.Focus()
			}
		})

		menu.AddSeparator()

		menu.Add("Exit").OnClick(func(ctx *application.Context) {
			tm.app.Quit()
		})

		tm.systemTray.SetMenu(menu)
	}

	return nil
}
