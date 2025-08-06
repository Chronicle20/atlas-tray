//go:build !wails

package tray

// Stub implementation for testing without Wails dependencies
type TrayManager struct{}

func New(app interface{}, window interface{}) *TrayManager {
	return &TrayManager{}
}

func (tm *TrayManager) Initialize() error {
	return nil
}
