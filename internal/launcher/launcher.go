package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Launcher handles launching MapleStory executables
type Launcher struct{}

// New creates a new launcher instance
func New() *Launcher {
	return &Launcher{}
}

// Launch starts a MapleStory executable with optional arguments
func (l *Launcher) Launch(executablePath, args string) error {
	// Verify the executable exists
	if _, err := os.Stat(executablePath); os.IsNotExist(err) {
		return fmt.Errorf("executable not found: %s", executablePath)
	}

	var cmd *exec.Cmd
	
	// Parse command-line arguments if provided
	if args != "" {
		argSlice := parseArgs(args)
		cmd = exec.Command(executablePath, argSlice...)
	} else {
		cmd = exec.Command(executablePath)
	}

	// Set the working directory to the executable's directory
	cmd.Dir = getExecutableDir(executablePath)
	
	// Start the process without waiting for it to complete
	return cmd.Start()
}

// parseArgs parses a string of command-line arguments
func parseArgs(args string) []string {
	// Simple parsing - splits by spaces, but could be enhanced
	// to handle quoted arguments properly
	return strings.Fields(args)
}

// getExecutableDir returns the directory containing the executable
func getExecutableDir(executablePath string) string {
	// Get the directory portion of the path
	for i := len(executablePath) - 1; i >= 0; i-- {
		if executablePath[i] == '\\' || executablePath[i] == '/' {
			return executablePath[:i]
		}
	}
	return "."
}