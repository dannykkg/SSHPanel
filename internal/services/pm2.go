package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
)

type Pm2Process struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	PID      int     `json:"pid"`
	Status   string  `json:"status"` // "online" | "stopped" | "errored"
	CPU      float64 `json:"cpu"`
	MemMB    int     `json:"memMb"`
	Restarts int     `json:"restarts"`
	Cwd      string  `json:"cwd"`
	Uptime   string  `json:"uptime"`
}

type pm2RawItem struct {
	PmID   int    `json:"pm_id"`
	Name   string `json:"name"`
	PID    int    `json:"pid"`
	Monit  struct {
		Memory int64   `json:"memory"`
		CPU    float64 `json:"cpu"`
	} `json:"monit"`
	Pm2Env struct {
		Status      string `json:"status"`
		PmCwd       string `json:"pm_cwd"`
		RestartTime int    `json:"restart_time"`
		PmUptime    int64  `json:"pm_uptime"`
	} `json:"pm2_env"`
}

func ListPm2(ctx context.Context, pool *sshpool.Pool, hostID string) ([]Pm2Process, error) {
	out, err := pool.Exec(ctx, hostID, "", "command -v pm2 >/dev/null 2>&1 && pm2 jlist 2>/dev/null || echo '[]'")
	if err != nil && strings.TrimSpace(out) == "" {
		return []Pm2Process{}, nil
	}
	return ParsePm2JSON(out), nil
}

func ParsePm2JSON(raw string) []Pm2Process {
	end := strings.LastIndexByte(raw, ']')
	if end <= 0 {
		return []Pm2Process{}
	}
	// PM2 may print "[PM2] ..." banner lines before the JSON array; try each '[' until valid JSON parses.
	var items []pm2RawItem
	parsed := false
	for offset := 0; offset < end; {
		idx := strings.IndexByte(raw[offset:end], '[')
		if idx < 0 {
			break
		}
		pos := offset + idx
		if err := json.Unmarshal([]byte(raw[pos:end+1]), &items); err == nil {
			parsed = true
			break
		}
		offset = pos + 1
	}
	if !parsed {
		return []Pm2Process{}
	}
	procs := make([]Pm2Process, 0, len(items))
	for _, it := range items {
		uptime := "—"
		if it.Pm2Env.Status == "online" && it.Pm2Env.PmUptime > 0 {
			uptime = formatDurationBrief(time.Since(time.UnixMilli(it.Pm2Env.PmUptime)))
		}
		procs = append(procs, Pm2Process{
			ID:       it.PmID,
			Name:     it.Name,
			PID:      it.PID,
			Status:   it.Pm2Env.Status,
			CPU:      it.Monit.CPU,
			MemMB:    int(it.Monit.Memory / (1024 * 1024)),
			Restarts: it.Pm2Env.RestartTime,
			Cwd:      it.Pm2Env.PmCwd,
			Uptime:   uptime,
		})
	}
	return procs
}

func ControlPm2(ctx context.Context, pool *sshpool.Pool, hostID, name, action string) (string, error) {
	switch action {
	case "start", "stop", "restart", "reload":
	default:
		return "", apperr.New("services.pm2_unsupported_action", "unsupported PM2 action: {action}", "action", action)
	}
	return pool.Exec(ctx, hostID, "", fmt.Sprintf("pm2 %s %s 2>&1", action, sshpool.ShellQuote(name)))
}

func TailPm2Log(ctx context.Context, pool *sshpool.Pool, hostID, name string, lines int) (string, error) {
	n := sshpool.ClampLogLines(lines)
	return pool.Exec(ctx, hostID, "", fmt.Sprintf("pm2 logs %s --lines %d --nostream 2>&1", sshpool.ShellQuote(name), n))
}

func formatDurationBrief(d time.Duration) string {
	if d < 0 {
		return i18n.T("services.duration.just_now")
	}
	days := int(d.Hours()) / 24
	if days > 0 {
		return i18n.T("services.duration.days", "n", days)
	}
	hrs := int(d.Hours())
	if hrs > 0 {
		return i18n.T("services.duration.hours", "n", hrs)
	}
	mins := int(d.Minutes())
	if mins > 0 {
		return i18n.T("services.duration.minutes", "n", mins)
	}
	return i18n.T("services.duration.just_now")
}
