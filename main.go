package main

import (
	"log"

	"github.com/Chronicle20/atlas-tray/config"
	"github.com/Chronicle20/atlas-tray/tray"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Build-time variables set by ldflags
var (
	version   = "dev"
	buildDate = "unknown"
)

// main function serves as the application's entry point. It initializes the MapleStory Launcher application,
// creates the main window, and runs the application. It handles any errors that might occur during startup.
func main() {

	// Create the app service instance first so we can reference it
	appService := NewApp()

	// Load settings early to get window state for initial window creation
	if err := appService.settingsManager.Load(); err != nil {
		log.Printf("Warning: Failed to load settings for window state, using defaults: %v", err)
	}

	// Open the debug console before anything else can fail. This is the first
	// thing after settings load precisely so that a later startup failure has
	// somewhere to be seen; opening it any later would miss the window in which
	// this application has historically died.
	if appService.settingsManager.GetDebugConsole() {
		if err := enableDebugConsole(); err != nil {
			// Nothing to report this to - if there were, the console would not
			// be needed. A dev build lands here because it already has one.
			_ = err
		} else {
			// enableDebugConsole redirects the standard logger itself, which
			// also undoes the log.SetOutput(io.Discard) that
			// build_production.go's init applied.
			log.Println("Debug console enabled via settings.json")
		}
	}

	// Get saved window state
	windowState := appService.settingsManager.GetWindowState()

	// Create a new Wails application by providing the necessary options.
	// Variables 'Name' and 'Description' are for application metadata.
	// 'Assets' configures the asset server with the 'FS' variable pointing to the frontend files.
	// 'Services' contains the main application service.
	// 'Mac' options tailor the application when running an macOS.
	// The gate is constructed before the application because the interceptor
	// closure has to be in Options at application.New time. Its window and
	// trayAvailable fields are filled in below, once both exist - see the
	// ordering note on minimizeGate.
	gate := &minimizeGate{app: appService}

	app := createAppWithBuildOptions(appService, gate)

	// Create a new window with the necessary options using saved window state.
	// 'Title' is the title of the window.
	// 'Mac' options tailor the window when running on macOS.
	// 'BackgroundColour' is the background colour of the window.
	// 'URL' is the URL that will be loaded into the webview.
	// Match the native window background to the persisted theme so a Dark user
	// does not get a white flash before WebView2 paints (FR-12, NFR-2).
	// Settings are already loaded above, so this is a field read.
	//
	// 10, 10, 11 is hsl(240 10% 3.9%) - the --background token in
	// frontend/src/index.css:76 - converted: L=3.9% -> 0.039*255 ~= 9.95, with
	// the 10% saturation at hue 240 nudging blue one step up. Re-derive this if
	// that token ever changes.
	//
	// FR-14: this is not repainted on a runtime theme change. The native colour
	// is only visible during startup and briefly at the window edges during a
	// resize, and it corrects itself on the next launch. Accepted limitation.
	backgroundColour := application.NewRGB(255, 255, 255)
	if resolveThemeForStartup(appService.settingsManager.GetTheme()) == config.ThemeDark {
		backgroundColour = application.NewRGB(10, 10, 11)
	}

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "MapleStory Launcher",
		Width:  windowState.Width,
		Height: windowState.Height,
		X:      windowState.X,
		Y:      windowState.Y,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: backgroundColour,
		URL:              "/",
	})

	// Initialize system tray manager
	trayManager := tray.NewTrayManager(app, mainWindow)

	// Wiring order is load-bearing: Initialize builds the context menu, so both
	// of these must be registered first. Doing it after Initialize fails
	// silently — the menu item just never appears.
	appService.setQuitFunc(func() { app.Quit() })
	if !appService.IsElevated() {
		trayManager.SetRestartAsAdministratorCallback(func() {
			if err := appService.RestartAsAdministrator(); err != nil {
				log.Printf("Failed to restart as administrator: %v", err)
			}
		})
	}

	trayErr := trayManager.Initialize()
	if trayErr != nil {
		log.Printf("Warning: Failed to initialize system tray: %v", trayErr)
	}

	// Decide window visibility only once the application is actually running.
	//
	// WebviewWindow.Show returns early while globalApplication.impl is nil
	// (webview_window.go:455), so calling it before app.Run() silently does
	// nothing. Both branches below used to run before Run and were therefore
	// dead: with the tray broken the fallback never showed a window, and a
	// session saved as visible never came back. Combined with the Hide() inside
	// tray Initialize, the window could not be shown at startup by any path.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		switch {
		case trayErr != nil:
			// No tray to reach the app from - the window is the only way in.
			log.Println("System tray unavailable - showing window as fallback")
			mainWindow.Show()
		case windowState.Visible:
			log.Println("Restoring window to visible state from previous session")
			mainWindow.Show()
		default:
			log.Println("System tray initialized successfully - window hidden per saved state")
		}
	})

	// Connect tray manager to the app service for proper integration
	appService.SetTrayManager(trayManager)

	// Set up window visibility callback to track state changes
	trayManager.SetWindowVisibilityCallback(func(visible bool) {
		if err := appService.UpdateWindowVisibility(visible); err != nil {
			log.Printf("Warning: Failed to save window visibility state: %v", err)
		}
	})

	log.Println("Tray manager connected to app service with visibility tracking")

	// Turn the close button into "minimise to tray".
	//
	// This must be a hook, not a listener. Wails registers its own listener on
	// Common.WindowClosing that destroys the window
	// (webview_window.go:281-286), and HandleWindowEvent
	// (webview_window.go:833-859) runs every hook first, aborting the whole
	// listener set the moment one cancels the event; listeners themselves each
	// run in their own goroutine and cannot stop anything. That is why the
	// frontend's Events.On("common:WindowClosing") handler never worked: it was
	// dispatched alongside the destroy listener, and the bool it awaited from
	// HandleWindowClose had nowhere to go.
	//
	// With no tray the close is allowed through - cancelling it would leave a
	// window the user cannot dismiss and no icon to restore it from.
	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if trayErr != nil {
			return
		}
		if !appService.HandleWindowClose() {
			e.Cancel()
		}
	})

	// Turn the minimise button into "hide to tray", the counterpart of the
	// close hook above.
	//
	// Unlike close, this cannot be a Wails event: events.Windows.WindowMinimise
	// is emitted from the SIZE_MINIMIZED arm (webview_window_windows.go:1827),
	// i.e. after Windows has already animated the window into the taskbar.
	// Consuming SC_MINIMIZE in the WndProcInterceptor is what makes it
	// flash-free. The mechanics live in minimize.go.
	//
	// Both fields are written here, before app.Run(), on the goroutine that
	// calls it - which is the ordering minimizeGate documents as required.
	//
	// With no tray the interception is disabled entirely: hiding a window with
	// no icon to restore it from would make the app unreachable (FR-6).
	gate.window = mainWindow
	gate.trayAvailable = trayErr == nil

	// Run the application. This blocks until the application has been exited.
	err := app.Run()

	// If an error occurred while running the application, log it and exit.
	if err != nil {
		log.Fatal(err)
	}
}

// resolveThemeForStartup collapses a stored preference into the theme that is
// actually about to be rendered. It is the Go mirror of the frontend's
// applyResolved, and exists as a named function rather than an inline
// expression because it is the only part of the native-background work that can
// be tested on the Linux dev host.
//
// "system" consults the OS; when that cannot be determined the answer is light,
// per FR-13.
func resolveThemeForStartup(preference string) string {
	switch preference {
	case config.ThemeDark:
		return config.ThemeDark
	case config.ThemeSystem:
		if dark, known := osPrefersDarkTheme(); known && dark {
			return config.ThemeDark
		}
		return config.ThemeLight
	default:
		return config.ThemeLight
	}
}
