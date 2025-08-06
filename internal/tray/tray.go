package tray

import (
	"context"
	"fmt"
)

// TrayManager handles system tray functionality
type TrayManager struct {
	ctx context.Context
	showWindowCallback func()
	exitCallback       func()
}

// New creates a new tray manager
func New(ctx context.Context) *TrayManager {
	return &TrayManager{
		ctx: ctx,
	}
}

// SetCallbacks sets the callback functions for tray actions
func (tm *TrayManager) SetCallbacks(showWindow, exit func()) {
	tm.showWindowCallback = showWindow
	tm.exitCallback = exit
}

// Initialize sets up the system tray icon and context menu
func (tm *TrayManager) Initialize() error {
	// TODO: Implement system tray using Wails runtime
	// This will involve:
	// 1. Setting up tray icon
	// 2. Creating context menu with "Open Launcher" and "Exit" options
	// 3. Handling left-click (show/hide window) and right-click (context menu)
	
	fmt.Println("Tray initialization - to be implemented with Wails runtime")
	return nil
}

// ShowWindow triggers the show window callback
func (tm *TrayManager) ShowWindow() {
	if tm.showWindowCallback != nil {
		tm.showWindowCallback()
	}
}

// Exit triggers the exit callback
func (tm *TrayManager) Exit() {
	if tm.exitCallback != nil {
		tm.exitCallback()
	}
}