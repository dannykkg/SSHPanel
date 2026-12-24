package services

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"sshpanel/internal/apperr"
	"sshpanel/internal/sshpool"
)

type SupervisorProc struct {
	Name   string `json:"name"`
	State  string `json:"state"` // RUNNING | STOPPED | FATAL | BACKOFF | STARTING | EXITED
	PID    int    `json:"pid"`
	Uptime string `json:"uptime"`
	Detail string `json:"detail"`
}

type SupervisorConfFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// ErrSupervisorNotInstalled is returned when supervisorctl is missing on the host.
var ErrSupervisorNotInstalled = apperr.New("services.supervisor_not_installed", "supervisorctl not found (Supervisor is not installed on this host)")

func runSupervisorCmd(ctx context.Context, pool *sshpool.Pool, hostID, cmd string) (string, bool, error) {
	out, err := pool.Exec(ctx, hostID, "", cmd+" 2>&1")
	low := strings.ToLower(out)
	if strings.Contains(low, "command not found") {
		return out, false, ErrSupervisorNotInstalled
	}
	if err != nil && (strings.Contains(low, "permission denied") ||
		strings.Contains(low, "http://localhost") ||
		strings.Contains(low, "no config file found") ||
		strings.Contains(low, "could not find config file") ||
		strings.Contains(low, "error: <class 'permissionerror'>")) {
		sout, serr := pool.ExecSudo(ctx, hostID, "", cmd+" 2>&1")
		return sout, true, serr
	}
	return out, false, err
}

func ListSupervisorProcs(ctx context.Context, pool *sshpool.Pool, hostID string) ([]SupervisorProc, error) {
	out, _, err := runSupervisorCmd(ctx, pool, hostID, "supervisorctl status")
	if err != nil {
		if strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") || errors.Is(err, ErrSupervisorNotInstalled) {
			return nil, err
		}
		// supervisorctl status exits 3 when a process is stopped/fatal; still parse output if valid lines exist.
		procs := parseSupervisorStatus(out)
		if len(procs) > 0 {
			return procs, nil
		}
		if strings.TrimSpace(out) == "" {
			return []SupervisorProc{}, nil
		}
		return nil, apperr.New("services.supervisor_status_failed", "failed to read Supervisor status: {detail}", "detail", strings.TrimSpace(out))
	}
	return parseSupervisorStatus(out), nil
}

var reSupStatus = regexp.MustCompile(`^(\S+)\s+(RUNNING|STOPPED|STARTING|BACKOFF|STOPPING|EXITED|FATAL|UNKNOWN)\s*(.*)$`)
var reSupPID = regexp.MustCompile(`pid\s+(\d+),\s*uptime\s+(\S+)`)

func parseSupervisorStatus(out string) []SupervisorProc {
	res := []SupervisorProc{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		m := reSupStatus.FindStringSubmatch(line)
		if len(m) != 4 {
			continue
		}
		p := SupervisorProc{
			Name:   m[1],
			State:  m[2],
			Detail: strings.TrimSpace(m[3]),
		}
		if pm := reSupPID.FindStringSubmatch(p.Detail); len(pm) == 3 {
			p.PID, _ = strconv.Atoi(pm[1])
			p.Uptime = pm[2]
		}
		res = append(res, p)
	}
	return res
}

func ControlSupervisorProc(ctx context.Context, pool *sshpool.Pool, hostID, name, action string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", apperr.New("services.process_name_required", "process name is required")
	}
	switch action {
	case "start", "stop", "restart":
	default:
		return "", apperr.New("services.supervisor_unsupported_action", "unsupported Supervisor action: {action}", "action", action)
	}
	cmd := fmt.Sprintf("supervisorctl %s %s", action, sshpool.ShellQuote(name))
	out, _, err := runSupervisorCmd(ctx, pool, hostID, cmd)
	return strings.TrimSpace(out), err
}

func SupervisorRereadUpdate(ctx context.Context, pool *sshpool.Pool, hostID string) (string, error) {
	out, _, err := runSupervisorCmd(ctx, pool, hostID, "supervisorctl reread && supervisorctl update")
	return strings.TrimSpace(out), err
}

func ListSupervisorConfs(ctx context.Context, pool *sshpool.Pool, hostID string) ([]SupervisorConfFile, error) {
	cmd := `for d in /etc/supervisor/conf.d /etc/supervisord.d; do if [ -d "$d" ]; then ls -1 "$d"/*.conf "$d"/*.ini 2>/dev/null; fi; done`
	out, _ := pool.Exec(ctx, hostID, "", cmd)
	res := []SupervisorConfFile{}
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(line)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		res = append(res, SupervisorConfFile{
			Name: path.Base(p),
			Path: p,
		})
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Path < res[j].Path })
	return res, nil
}

func TailSupervisorLog(ctx context.Context, pool *sshpool.Pool, hostID, name string, stderr bool) (string, error) {
	stream := "stdout"
	if stderr {
		stream = "stderr"
	}
	cmd := fmt.Sprintf("supervisorctl tail -16384 %s %s", sshpool.ShellQuote(name), stream)
	out, _, err := runSupervisorCmd(ctx, pool, hostID, cmd)
	return out, err
}

func SupervisorLogStreamCmd(ctx context.Context, pool *sshpool.Pool, hostID, name string, stderr bool) (string, bool, error) {
	stream := "stdout"
	if stderr {
		stream = "stderr"
	}
	_, needsSudo, err := runSupervisorCmd(ctx, pool, hostID, "supervisorctl pid")
	if err != nil && strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
		return "", false, err
	}
	return fmt.Sprintf("supervisorctl tail -f %s %s 2>&1", sshpool.ShellQuote(name), stream), needsSudo, nil
}
