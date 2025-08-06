//go:build !wails

package main

import (
	"fmt"
)

func main() {
	// This is a stub main for testing purposes
	// The real main is in main_wails.go and requires Wails runtime
	fmt.Println("Atlas Tray - MapleStory Launcher")
	fmt.Println("")
	fmt.Println("This is a stub version built without Wails integration.")
	fmt.Println("The Wails v3 API compatibility needs to be updated.")
	fmt.Println("")
	fmt.Println("To build the full GUI application:")
	fmt.Println("  1. Update the Wails v3 API calls in main_wails.go and app.go")
	fmt.Println("  2. Use 'go build -tags wails' for the full application")
	fmt.Println("")
	fmt.Println("Current build completed successfully!")
}
