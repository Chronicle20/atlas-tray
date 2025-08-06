//go:build wails

package tray

import (
	"embed"
	"runtime"
	"time"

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
	// Create system tray - correct Wails v3 API
	tm.systemTray = tm.app.SystemTray.New()

	// Set icon
	iconData, err := trayIcon.ReadFile("icon.ico")
	if err == nil {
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

	menu.Add("Open Launcher").OnClick(func(ctx *application.Context) {
		tm.window.Show()
		tm.window.Focus()
	})

	menu.AddSeparator()

	menu.Add("Exit").OnClick(func(ctx *application.Context) {
		tm.app.Quit()
	})

	tm.systemTray.SetMenu(menu)

	// Attach window to system tray for click behavior
	tm.systemTray.AttachWindow(tm.window)
	tm.systemTray.WindowOffset(5)
	tm.systemTray.WindowDebounce(200 * time.Millisecond)

	return nil
}
