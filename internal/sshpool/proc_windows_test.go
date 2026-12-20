//go:build windows

package sshpool

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestBuildLocalWindowsPowerShellCmdHidesConsole(t *testing.T) {
	cmd := buildLocalWindowsPowerShellCmd("", "Write-Output ok")
	if cmd.SysProcAttr == nil {
		t.Fatalf("expected SysProcAttr to be initialized")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatalf("expected HideWindow=true")
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW flag to be set, got 0x%x", cmd.SysProcAttr.CreationFlags)
	}
}
