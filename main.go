//go:build !wails

package main

import (
	"fmt"
	"os"
)

func main() {
	// This is a stub main for testing purposes
	// The real main is in main_wails.go and requires Wails runtime
	fmt.Println("atlas-tray stub main - use 'go build -tags wails' for full application")
	os.Exit(0)
}
