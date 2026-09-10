package launcher

import (
	"strings"
	"testing"

	"github.com/Chronicle20/atlas-tray/config"
)

// The extraction itself cannot succeed off Windows, so these tests pin the
// validation half of the method: the region and index checks must reject bad
// input before anything touches the icon extractor.
func TestGetInstallationIconDataURL_Validation(t *testing.T) {
	testConfig := config.Config{
		"NA": []config.Installation{
			{Name: "v83", Path: "/nonexistent/MapleStory.exe"},
		},
	}
	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	tests := []struct {
		name        string
		region      string
		index       int
		wantErrPart string
	}{
		{"unknown region", "EU", 0, "region 'EU' not found"},
		{"negative index", "NA", -1, "out of range"},
		{"index past end", "NA", 1, "out of range"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dataURL, err := manager.GetInstallationIconDataURL(tc.region, tc.index)
			if err == nil {
				t.Fatalf("GetInstallationIconDataURL(%q, %d) succeeded, want an error", tc.region, tc.index)
			}
			if !strings.Contains(err.Error(), tc.wantErrPart) {
				t.Errorf("error = %q, want it to contain %q", err, tc.wantErrPart)
			}
			if dataURL != "" {
				t.Errorf("dataURL = %q, want empty on error", dataURL)
			}
		})
	}
}

func TestGetInstallationIconDataURL_MissingExecutableNamesTheInstallation(t *testing.T) {
	testConfig := config.Config{
		"NA": []config.Installation{
			{Name: "v83", Path: "/nonexistent/MapleStory.exe"},
		},
	}
	manager := NewInstallationManager(testConfig)
	defer manager.Shutdown()

	_, err := manager.GetInstallationIconDataURL("NA", 0)
	if err == nil {
		t.Fatal("GetInstallationIconDataURL succeeded for a missing executable")
	}
	if !strings.Contains(err.Error(), "v83") {
		t.Errorf("error = %q, want it to name the installation", err)
	}
}
