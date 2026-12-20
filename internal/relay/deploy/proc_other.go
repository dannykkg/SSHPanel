//go:build !windows

package deploy

import "os/exec"

func hideDeployConsoleWindow(_ *exec.Cmd) {}
