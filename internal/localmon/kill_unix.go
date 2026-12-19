//go:build !windows

package localmon

import (
	"errors"
	"fmt"
	"syscall"
)

func killProcessPlatform(pid int, force bool) error {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(pid, sig); err != nil {
		if errors.Is(err, syscall.EPERM) {
			return fmt.Errorf("权限不足，无法结束进程 PID %d（可能属于 root 或系统保护进程）", pid)
		}
		if errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("进程 PID %d 已不存在", pid)
		}
		return err
	}
	return nil
}
