//go:build !windows

package main

// osPrefersDarkTheme is a stub outside Windows. It reports "unknown" rather
// than "light" so that resolveThemeForStartup exercises its FR-13 fallback path
// on the Linux dev host, which is the only place that path can be tested.
func osPrefersDarkTheme() (dark bool, known bool) {
	return false, false
}
