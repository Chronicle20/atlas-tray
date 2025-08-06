package tray

import (
	"testing"
)

// Test the TrayManager creation
func TestNew(t *testing.T) {
	tm := New(nil, nil)

	if tm == nil {
		t.Error("Expected TrayManager to be created")
	}
}

// Test Initialize method
func TestTrayManager_Initialize(t *testing.T) {
	tm := New(nil, nil)
	
	err := tm.Initialize()
	if err != nil {
		t.Errorf("Initialize should not return error: %v", err)
	}
}
