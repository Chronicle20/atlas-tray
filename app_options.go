package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// windowsAppOptions builds the Windows half of application.Options. It is
// shared by both createAppWithBuildOptions definitions (build_dev.go and
// build_production.go) so the two cannot drift - they previously carried an
// identical copy of this block.
//
// A nil gate leaves WndProcInterceptor nil, which Wails checks before calling
// (application_windows.go:239).
func windowsAppOptions(gate *minimizeGate) application.WindowsOptions {
	opts := application.WindowsOptions{
		// This is the Windows counterpart of the Mac
		// ApplicationShouldTerminateAfterLastWindowClosed option, and it is the
		// one that matters for our only target platform. Without it,
		// unregisterWindow (application_windows.go:341) posts a quit message as
		// soon as the last window closes, so closing the launcher window would
		// exit the process instead of leaving it running in the tray.
		DisableQuitOnLastWindowClosed: true,
	}

	if gate != nil {
		// Called for every message in the application, on the UI thread. See
		// minimize.go for why this is an interceptor rather than a subclass or
		// a WindowMinimise listener.
		opts.WndProcInterceptor = gate.intercept
	}

	return opts
}
