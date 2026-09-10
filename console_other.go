//go:build !windows

package main

import "errors"

// enableDebugConsole is a no-op outside Windows. The application targets
// Windows only; this stub exists so the rest of main.go compiles on the Linux
// dev host, where the process already has a console and its log output goes
// there anyway.
func enableDebugConsole() error {
	return errors.New("debug console is only supported on Windows")
}
