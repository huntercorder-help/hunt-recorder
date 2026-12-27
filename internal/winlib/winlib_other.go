//go:build !windows

// Package winlib is only of use on Windows.
package winlib

func Windows() string           { return "" }
func System(name string) string { return name }
