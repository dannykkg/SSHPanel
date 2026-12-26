//go:build !windows

package agentvault

func installSpWindows(string) (string, error) { return "", nil }
