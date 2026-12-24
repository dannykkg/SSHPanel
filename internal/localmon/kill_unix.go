//go:build !windows

package localmon

import (
	"errors"
	"syscall"

	"sshpanel/internal/apperr"
)

func killProcessPlatform(pid int, force bool) error {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(pid, sig); err != nil {
		if errors.Is(err, syscall.EPERM) {
			return apperr.New("localmon.kill_permission_denied", "permission denied ending process PID {pid} (it may belong to root or be a protected system process)", "pid", pid)
		}
		if errors.Is(err, syscall.ESRCH) {
			return apperr.New("localmon.process_gone", "process PID {pid} no longer exists", "pid", pid)
		}
		return err
	}
	return nil
}
