package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const corruptConfigJSON = `{"version":1,"data":{"NA":[{"name":"v83","path":"C:\\Games\\v83\\MapleStory.exe"` // truncated mid-object

// TestConfigManager_CorruptConfigIsNotOverwritten reproduces the shutdown path
// that destroyed a user's config: LoadConfig fails, the manager keeps its empty
// map, and OnShutdown calls SaveConfig unconditionally.
func TestConfigManager_CorruptConfigIsNotOverwritten(t *testing.T) {
	tempDir := t.TempDir()

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	configPath := filepath.Join(tempDir, "MapleLauncher", "config.json")
	if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
		t.Fatalf("Failed to create config directory: %v", err)
	}
	if err := os.WriteFile(configPath, []byte(corruptConfigJSON), 0644); err != nil {
		t.Fatalf("Failed to write corrupt config: %v", err)
	}

	cm := NewConfigManager()
	if err := cm.LoadSettings(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	// Load must fail, and the app deliberately tolerates that and keeps running
	// with an empty config.
	if err := cm.LoadConfig(); err == nil {
		t.Fatal("Expected LoadConfig to fail on a corrupt config file, got nil")
	}

	// The failure must be retrievable so a bound method can show it to the user;
	// a log line is invisible in a tray app.
	if cm.LoadError() == nil {
		t.Error("Expected LoadError to report the failed load, got nil")
	}
	if cm.IsLoaded() {
		t.Error("Expected IsLoaded to be false after a failed load")
	}

	// This is the shutdown path. It must refuse rather than truncate the file.
	if err := cm.SaveConfig(); err == nil {
		t.Error("Expected SaveConfig to refuse to overwrite a config that never loaded, got nil")
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("Failed to read config after shutdown: %v", err)
	}
	if !bytes.Equal(data, []byte(corruptConfigJSON)) {
		t.Errorf("Config file was modified.\nwant: %s\ngot:  %s", corruptConfigJSON, string(data))
	}

	// A backup must not have been minted from the corrupt file either.
	if _, err := os.Stat(configPath + ".backup"); !os.IsNotExist(err) {
		t.Error("Backup was created from a corrupt config file")
	}
}

// TestConfigManager_CorruptConfigDoesNotClobberBackup verifies that a config
// file which fails to parse never replaces an existing good backup.
func TestConfigManager_CorruptConfigDoesNotClobberBackup(t *testing.T) {
	tempDir := t.TempDir()

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	configPath := filepath.Join(tempDir, "MapleLauncher", "config.json")
	if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
		t.Fatalf("Failed to create config directory: %v", err)
	}

	goodBackup := `{"version":1,"data":{"NA":[{"name":"v83","path":"C:\\Games\\v83\\MapleStory.exe"}]}}`
	if err := os.WriteFile(configPath+".backup", []byte(goodBackup), 0644); err != nil {
		t.Fatalf("Failed to write backup: %v", err)
	}
	if err := os.WriteFile(configPath, []byte(corruptConfigJSON), 0644); err != nil {
		t.Fatalf("Failed to write corrupt config: %v", err)
	}

	cm := NewConfigManager()
	if err := cm.LoadSettings(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	if err := cm.createBackup(); err != nil {
		t.Fatalf("createBackup returned an error: %v", err)
	}

	data, err := os.ReadFile(configPath + ".backup")
	if err != nil {
		t.Fatalf("Failed to read backup: %v", err)
	}
	if string(data) != goodBackup {
		t.Errorf("Good backup was overwritten by the corrupt config.\nwant: %s\ngot:  %s", goodBackup, string(data))
	}
}

// TestConfigManager_SaveAfterSuccessfulLoad verifies the fix does not block the
// normal path: a config that loaded cleanly can still be saved.
func TestConfigManager_SaveAfterSuccessfulLoad(t *testing.T) {
	tempDir := t.TempDir()

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	configPath := filepath.Join(tempDir, "MapleLauncher", "config.json")
	if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
		t.Fatalf("Failed to create config directory: %v", err)
	}
	valid := `{"version":1,"data":{"NA":[{"name":"v83","path":"C:\\Games\\v83\\MapleStory.exe"}]}}`
	if err := os.WriteFile(configPath, []byte(valid), 0644); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}

	cm := NewConfigManager()
	if err := cm.LoadSettings(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}
	if err := cm.LoadConfig(); err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}
	if !cm.IsLoaded() {
		t.Error("Expected IsLoaded to be true after a successful load")
	}
	if cm.LoadError() != nil {
		t.Errorf("Expected no load error, got %v", cm.LoadError())
	}

	// GetConfig hands out a snapshot, so mutations have to go through
	// UpdateConfigSafely to reach the manager. UpdateConfigSafely saves too.
	err := cm.UpdateConfigSafely(func(cfg Config) error {
		cfg.AddInstallation("EU", Installation{Name: "v92", Path: "C:\\Games\\v92\\MapleStory.exe"})
		return nil
	})
	if err != nil {
		t.Fatalf("UpdateConfigSafely failed after a successful load: %v", err)
	}

	if err := cm.SaveConfig(); err != nil {
		t.Fatalf("SaveConfig failed after a successful load: %v", err)
	}

	cm2 := NewConfigManager()
	if err := cm2.LoadSettings(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}
	if err := cm2.LoadConfig(); err != nil {
		t.Fatalf("Failed to reload config: %v", err)
	}
	if len(cm2.GetConfig().GetInstallations("EU")) != 1 {
		t.Error("Expected the saved EU installation to survive a reload")
	}
}
