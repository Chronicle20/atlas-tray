package config

import (
	"fmt"
	"os"
	"sync"
	"testing"
)

// TestConfigManagerConcurrentAccess drives concurrent readers and writers
// against a single ConfigManager. Every bound method on App is callable
// concurrently from the frontend, and several read the configuration while
// others mutate it. Config is a map, so an unsynchronised read/write pair is a
// fatal runtime error ("concurrent map read and map write") rather than a
// recoverable panic - in a tray application with no console that is a silent
// process death.
func TestConfigManagerConcurrentAccess(t *testing.T) {
	tempDir := t.TempDir()

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	cm := NewConfigManager()
	if err := cm.LoadSettings(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}
	if err := cm.LoadConfig(); err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	const writers = 3
	const readers = 3
	const iterations = 10

	var wg sync.WaitGroup

	// Readers: GetConfig followed by a full traversal of the result, which is
	// what Wails does when it marshals the bound method's return value.
	for r := 0; r < readers; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				cfg := cm.GetConfig()
				for region, installations := range cfg {
					_ = region
					for _, installation := range installations {
						_ = installation.Name
					}
				}
				_ = cfg.GetRegions()

				validated, err := cm.GetConfigWithValidation()
				if err != nil {
					t.Errorf("GetConfigWithValidation failed: %v", err)
					return
				}
				_ = validated.GetRegions()

				_ = cm.IsLoaded()
				_ = cm.LoadError()
			}
		}()
	}

	// Writers: mutate the configuration through the supported entry point.
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()

			region := fmt.Sprintf("Region%d", w)
			for i := 0; i < iterations; i++ {
				installation := Installation{
					Name: fmt.Sprintf("v%d-%d", w, i),
					Path: "C:\\Games\\MapleStory.exe",
				}

				err := cm.UpdateConfigSafely(func(cfg Config) error {
					cfg.AddInstallation(region, installation)
					return nil
				})
				if err != nil {
					t.Errorf("UpdateConfigSafely failed: %v", err)
					return
				}
			}
		}(w)
	}

	wg.Wait()

	final := cm.GetConfig()
	for w := 0; w < writers; w++ {
		region := fmt.Sprintf("Region%d", w)
		if got := len(final.GetInstallations(region)); got != iterations {
			t.Errorf("Expected %d installations in region %s, got %d", iterations, region, got)
		}
	}
}

// TestGetConfigReturnsSnapshot pins the GetConfig contract: the caller gets a
// snapshot, not the manager's live map. Handing out the live map would keep the
// race alive for every caller no matter how well the manager locks internally,
// because the reference outlives the lock.
func TestGetConfigReturnsSnapshot(t *testing.T) {
	tempDir := t.TempDir()

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	cm := NewConfigManager()
	if err := cm.LoadSettings(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}
	if err := cm.LoadConfig(); err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	err := cm.UpdateConfigSafely(func(cfg Config) error {
		cfg.AddInstallation("GMS", Installation{Name: "v83", Path: "C:\\Games\\v83\\MapleStory.exe"})
		return nil
	})
	if err != nil {
		t.Fatalf("UpdateConfigSafely failed: %v", err)
	}

	snapshot := cm.GetConfig()
	snapshot.AddInstallation("EU", Installation{Name: "v92", Path: "C:\\Games\\v92\\MapleStory.exe"})
	snapshot.RemoveInstallation("GMS", 0)

	current := cm.GetConfig()
	if len(current.GetInstallations("EU")) != 0 {
		t.Error("Mutating the configuration returned by GetConfig must not add regions to the manager")
	}
	if len(current.GetInstallations("GMS")) != 1 {
		t.Error("Mutating the configuration returned by GetConfig must not remove installations from the manager")
	}

	// The installation slices must be copied too, not merely the outer map.
	snapshot = cm.GetConfig()
	snapshot["GMS"][0].Name = "tampered"
	if cm.GetConfig().GetInstallations("GMS")[0].Name != "v83" {
		t.Error("GetConfig must copy the installation slices, not share their backing arrays")
	}
}

// TestSettingsManagerConcurrentAccess exercises the settings manager the same
// way. App exposes GetSettings alongside UpdateWindowState and
// SetMinimizeToTrayOnClose, so the shared *Settings is read and written from
// concurrent frontend calls.
func TestSettingsManagerConcurrentAccess(t *testing.T) {
	tempDir := t.TempDir()

	originalAppData := os.Getenv("APPDATA")
	defer os.Setenv("APPDATA", originalAppData)
	os.Setenv("APPDATA", tempDir)

	sm := NewSettingsManager()
	if err := sm.Load(); err != nil {
		t.Fatalf("Failed to load settings: %v", err)
	}

	const goroutines = 3
	const iterations = 10

	var wg sync.WaitGroup

	for r := 0; r < goroutines; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				_ = sm.GetSettings()
				_ = sm.GetConfigPath()
				_ = sm.GetWindowState()
				_ = sm.GetMinimizeToTrayOnClose()
				_ = sm.ValidateSettings()
			}
		}()
	}

	for w := 0; w < goroutines; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				if err := sm.UpdateWindowState(i, i, 800+i, 600+i); err != nil {
					t.Errorf("UpdateWindowState failed: %v", err)
					return
				}
				if err := sm.UpdateWindowVisibility(i%2 == 0); err != nil {
					t.Errorf("UpdateWindowVisibility failed: %v", err)
					return
				}
				if err := sm.SetMinimizeToTrayOnClose(i%2 == 0); err != nil {
					t.Errorf("SetMinimizeToTrayOnClose failed: %v", err)
					return
				}
			}
		}(w)
	}

	wg.Wait()
}
