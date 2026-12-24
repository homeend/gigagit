//go:build !windows

package domain

// shortPath: only Windows has short names.
func shortPath(string) string { return "" }
