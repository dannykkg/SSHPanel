//go:build windows

package localmon

import (
	"fmt"
	"os"
)

func killProcessPlatform(pid int, _ bool) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("未找到进程 PID %d: %w", pid, err)
	}
	if err := proc.Kill(); err != nil {
		return fmt.Errorf("结束进程 PID %d 失败: %w", pid, err)
	}
	return nil
}
