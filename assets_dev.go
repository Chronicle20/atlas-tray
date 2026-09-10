//go:build dev

package main

import "embed"

// Development build - embed with fallback for empty directory
// This allows testing to pass even when frontend/dist is empty

//go:embed frontend/dist/placeholder.json
var assets embed.FS
