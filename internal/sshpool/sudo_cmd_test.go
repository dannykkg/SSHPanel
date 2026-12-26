//go:build !windows

package sshpool

import (
	"os/exec"
	"strings"
	"testing"
)

// The env/locale wrapper must survive a real POSIX shell: PATH from the outer
// shell reaches the inner one and the locale is C.
func TestSudoWrapperShellSemantics(t *testing.T) {
	inner := sudoInnerCmd("/tmp", `echo "$LC_ALL|$PATH|$(pwd -P)"`)
	// Same shape as the sudo command, with sudo itself left out.
	outer := `PATH="/opt/custom/bin:$PATH"; LC_ALL=zh_CN.UTF-8 ` + sudoEnvPrefix + "sh -c " + ShellQuote(inner)
	out, err := exec.Command("/bin/sh", "-c", outer).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	parts := strings.Split(strings.TrimSpace(string(out)), "|")
	if len(parts) != 3 || parts[0] != "C" || !strings.HasPrefix(parts[1], "/opt/custom/bin:") || !strings.HasSuffix(parts[2], "/tmp") {
		t.Fatalf("unexpected: %q", out)
	}
}
