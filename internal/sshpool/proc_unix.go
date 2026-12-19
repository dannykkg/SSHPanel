//go:build !windows

package sshpool

import (
	"os/exec"
	"syscall"
	"time"
)

func setProcessGroup(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err == nil && pgid > 0 {
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
		go func(id int) {
			time.Sleep(150 * time.Millisecond)
			_ = syscall.Kill(-id, syscall.SIGKILL)
		}(pgid)
		return
	}
	_ = cmd.Process.Kill()
}
