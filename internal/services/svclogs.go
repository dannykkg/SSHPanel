package services

import (
	"context"
	"fmt"
	"strings"

	"sshpanel/internal/sshpool"
)

// TailComposeLogs returns the last lines of `docker compose logs` for a project.
func TailComposeLogs(ctx context.Context, pool *sshpool.Pool, hostID, workDir, configFile, projectName string, lines int) (string, error) {
	composeCmd, _, err := detectComposeCmd(ctx, pool, hostID)
	if err != nil {
		return "", err
	}
	n := sshpool.ClampLogLines(lines)
	cmd := fmt.Sprintf("%s logs --no-color --tail %d", buildComposeBaseCmd(composeCmd, workDir, configFile, projectName), n)
	if workDir != "" {
		cmd = "cd " + sshpool.ShellQuote(workDir) + " && " + cmd
	}
	out, _, err := runDockerCmd(ctx, pool, hostID, cmd)
	return out, err
}

// webServerLogCmd prints the web server's error log, falling back to its systemd
// journal when there is no log file (e.g. Caddy logging to stdout).
func webServerLogCmd(unit string, files []string, lines int) string {
	var b strings.Builder
	b.WriteString("LC_ALL=C; ")
	for i, f := range files {
		if i == 0 {
			b.WriteString("if ")
		} else {
			b.WriteString("elif ")
		}
		q := sshpool.ShellQuote(f)
		fmt.Fprintf(&b, "[ -s %s ]; then echo \"==> %s\"; tail -n %d %s; ", q, f, lines, q)
	}
	if len(files) > 0 {
		b.WriteString("elif ")
	} else {
		b.WriteString("if ")
	}
	fmt.Fprintf(&b, "command -v journalctl >/dev/null 2>&1; then journalctl -u %s -n %d --no-pager; else echo 'no log file or journal found'; fi", sshpool.ShellQuote(unit), lines)
	return b.String()
}

func tailWithSudoFallback(ctx context.Context, pool *sshpool.Pool, hostID, cmd string) (string, error) {
	out, err := pool.Exec(ctx, hostID, "", cmd+" 2>&1")
	low := strings.ToLower(out)
	if isConfigPermErr(out, err) || strings.Contains(low, "permission denied") ||
		strings.Contains(low, "insufficient permissions") || strings.Contains(low, "not seeing messages from other users") {
		return pool.ExecSudo(ctx, hostID, "", cmd+" 2>&1")
	}
	return out, err
}

// TailNginxLog returns the tail of the nginx error log (or its journal).
func TailNginxLog(ctx context.Context, pool *sshpool.Pool, hostID string, lines int) (string, error) {
	n := sshpool.ClampLogLines(lines)
	return tailWithSudoFallback(ctx, pool, hostID, webServerLogCmd("nginx", []string{"/var/log/nginx/error.log", "/usr/local/nginx/logs/error.log"}, n))
}

// TailCaddyLog returns the tail of Caddy's log (or its journal).
func TailCaddyLog(ctx context.Context, pool *sshpool.Pool, hostID string, lines int) (string, error) {
	n := sshpool.ClampLogLines(lines)
	return tailWithSudoFallback(ctx, pool, hostID, webServerLogCmd("caddy", []string{"/var/log/caddy/caddy.log", "/var/log/caddy/access.log"}, n))
}
