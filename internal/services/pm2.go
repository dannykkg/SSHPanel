package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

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
	start := strings.IndexByte(raw, '[')
	end := strings.LastIndexByte(raw, ']')
	if start == -1 || end <= start {
		return []Pm2Process{}
	}
	var items []pm2RawItem
	if err := json.Unmarshal([]byte(raw[start:end+1]), &items); err != nil {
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
		return "", fmt.Errorf("不支持的 PM2 操作: %s", action)
	}
	return pool.Exec(ctx, hostID, "", fmt.Sprintf("pm2 %s %s 2>&1", action, sshpool.ShellQuote(name)))
}

func TailPm2Log(ctx context.Context, pool *sshpool.Pool, hostID, name string, lines int) (string, error) {
	if lines <= 0 {
		lines = 100
	}
	return pool.Exec(ctx, hostID, "", fmt.Sprintf("pm2 logs %s --lines %d --nostream 2>&1", sshpool.ShellQuote(name), lines))
}

func formatDurationBrief(d time.Duration) string {
	if d < 0 {
		return "刚刚"
	}
	days := int(d.Hours()) / 24
	if days > 0 {
		return fmt.Sprintf("%d 天", days)
	}
	hrs := int(d.Hours())
	if hrs > 0 {
		return fmt.Sprintf("%d 小时", hrs)
	}
	mins := int(d.Minutes())
	if mins > 0 {
		return fmt.Sprintf("%d 分钟", mins)
	}
	return "刚刚"
}
