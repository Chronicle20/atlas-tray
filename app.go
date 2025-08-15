package main

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// App struct represents the main application
type App struct {
	ctx context.Context
	app *application.App
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{}
}

// OnStartup is called when the app starts, before the first window is shown
// This is ideal for initializing your application state
func (a *App) OnStartup(ctx context.Context, options application.ServiceOptions) error {
	a.ctx = ctx
	return nil
}

// OnShutdown is called when the app is shutting down
// Any cleanup code should go here
func (a *App) OnShutdown(ctx context.Context) error {
	return nil
}