//go:build windows

package localmon

import (
	"os"

	"sshpanel/internal/apperr"
)

func killProcessPlatform(pid int, _ bool) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return apperr.Wrap(err, "localmon.process_not_found", "process PID {pid} not found", "pid", pid)
	}
	if err := proc.Kill(); err != nil {
		return apperr.Wrap(err, "localmon.kill_failed", "failed to end process PID {pid}", "pid", pid)
	}
	return nil
}
