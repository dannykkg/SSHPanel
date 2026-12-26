//go:build !darwin

package main

func initMacPlatform() {}

func sanitizeMacWindowAppearance() {}

func setDockIcon(_ []byte) {}

func macAppIsHidden() bool { return false }
