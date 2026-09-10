//go:build windows

package launcher

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestElevatedCommandLineRoundTrips proves an argument string survives
// parseArguments -> EscapeArg -> CommandLineToArgvW unchanged, so the elevated
// child sees the same argv the unelevated child would (FR-8). A path argument
// containing spaces is the case that breaks naive joining.
func TestElevatedCommandLineRoundTrips(t *testing.T) {
	tests := []struct {
		name string
		args string
		want []string
	}{
		{"empty", "", nil},
		{"simple", "-a -b", []string{"-a", "-b"}},
		{"quoted path with spaces", `"C:\Program Files\My Game\data" -windowed`, []string{`C:\Program Files\My Game\data`, "-windowed"}},
		{"embedded quote", `-title "Hello World"`, []string{"-title", "Hello World"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line, err := elevatedCommandLine(tt.args)
			if err != nil {
				t.Fatalf("elevatedCommandLine(%q) error = %v", tt.args, err)
			}
			if tt.want == nil {
				if line != "" {
					t.Fatalf("elevatedCommandLine(%q) = %q, want empty", tt.args, line)
				}
				return
			}

			// DecomposeCommandLine treats the first token as the program name,
			// which follows different quoting rules from the rest. Prepend a
			// placeholder and drop it, so only the parameter portion is checked.
			got, err := windows.DecomposeCommandLine("prog " + line)
			if err != nil {
				t.Fatalf("DecomposeCommandLine(%q) error = %v", line, err)
			}
			got = got[1:]

			if len(got) != len(tt.want) {
				t.Fatalf("round trip of %q gave %#v, want %#v", tt.args, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("argv[%d] = %q, want %q (full: %#v)", i, got[i], tt.want[i], got)
				}
			}
		})
	}
}

// TestIsProcessElevatedQueriesRealToken does not assert a value — the test host
// may or may not be elevated. It asserts the call completes without panicking
// or leaking, which is what a hand-rolled token query can get wrong.
func TestIsProcessElevatedQueriesRealToken(t *testing.T) {
	first := isProcessElevated()
	second := isProcessElevated()

	if first != second {
		t.Errorf("isProcessElevated is not stable: %v then %v", first, second)
	}
	t.Logf("test host elevated: %v", first)
}

// TestShellExecuteInfoSizeMatchesArchitecture guards the hand-rolled struct
// against a field-order or padding mistake. ShellExecuteEx rejects a
// SHELLEXECUTEINFOW whose cbSize does not match what it expects, and a silently
// wrong layout is exactly the class of 32/64-bit breakage this repo has paid
// for before.
func TestShellExecuteInfoSizeMatchesArchitecture(t *testing.T) {
	var info shellExecuteInfoW
	got := int(unsafe.Sizeof(info))

	// 112 bytes on amd64/arm64, 60 on 386. atlas-tray ships 64-bit.
	want := 112
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = 60
	}
	if got != want {
		t.Errorf("sizeof(SHELLEXECUTEINFOW) = %d, want %d", got, want)
	}
}
