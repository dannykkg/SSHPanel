//go:build !windows

package main

import "os/exec"

type sysTray struct{}

func startSysTray(_ []byte, _ trayHooks) *sysTray {
	return &sysTray{}
}

func (t *sysTray) Active() bool {
	return false
}

func (t *sysTray) UpdateStatus(_, _ string) {}

func (t *sysTray) Notify(_, _ string) {}

func (t *sysTray) Stop() {}

func hideConsoleWindow(_ *exec.Cmd) {}
