package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"sshpanel/internal/sshpool"
)

const cronDisabledMarker = "# [sshpanel-disabled] "

type CronJob struct {
	ID       string   `json:"id"`
	Schedule string   `json:"schedule"`
	Command  string   `json:"command"`
	Comment  string   `json:"comment"`
	Enabled  bool     `json:"enabled"`
	NextRuns []string `json:"nextRuns,omitempty"`
	LineNo   int      `json:"lineNo"`
}

type CronTabDoc struct {
	Scope     string    `json:"scope"` // "user" | "root"
	EnvLines  []string  `json:"envLines"`
	Jobs      []CronJob `json:"jobs"`
	Raw       string    `json:"raw"`
	OtherLines []string `json:"-"`
}

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

func ComputeCronNextRuns(expr string, count int) ([]string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, errors.New("调度表达式不能为空")
	}
	if strings.EqualFold(expr, "@reboot") {
		return []string{"系统重启时执行 (@reboot)"}, nil
	}
	sched, err := cronParser.Parse(expr)
	if err != nil {
		return nil, fmt.Errorf("Cron 表达式无效: %w", err)
	}
	if count <= 0 || count > 10 {
		count = 5
	}
	now := time.Now()
	out := make([]string, 0, count)
	t := now
	for i := 0; i < count; i++ {
		t = sched.Next(t)
		out = append(out, t.Format("2006-01-02 15:04 (Mon)"))
	}
	return out, nil
}

func ParseCrontab(raw, scope string) CronTabDoc {
	doc := CronTabDoc{
		Scope:    scope,
		EnvLines: []string{},
		Jobs:     []CronJob{},
		Raw:      raw,
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var pendingComment string
	jobIdx := 0

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			pendingComment = ""
			continue
		}
		if strings.HasPrefix(trimmed, cronDisabledMarker) {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, cronDisabledMarker))
			if sched, cmd, ok := splitCronLine(rest); ok {
				jobIdx++
				nexts, _ := ComputeCronNextRuns(sched, 5)
				doc.Jobs = append(doc.Jobs, CronJob{
					ID:       fmt.Sprintf("cron-%d", jobIdx),
					Schedule: sched,
					Command:  cmd,
					Comment:  pendingComment,
					Enabled:  false,
					NextRuns: nexts,
					LineNo:   i + 1,
				})
				pendingComment = ""
				continue
			}
		}
		if strings.HasPrefix(trimmed, "#") {
			c := strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			if c != "" {
				if pendingComment != "" {
					pendingComment += " | " + c
				} else {
					pendingComment = c
				}
			}
			continue
		}
		// Environment variable line like PATH=/usr/bin:/bin or SHELL=/bin/bash
		if eq := strings.IndexByte(trimmed, '='); eq > 0 && !strings.ContainsAny(trimmed[:eq], " \t@*") {
			doc.EnvLines = append(doc.EnvLines, trimmed)
			pendingComment = ""
			continue
		}
		if sched, cmd, ok := splitCronLine(trimmed); ok {
			jobIdx++
			nexts, _ := ComputeCronNextRuns(sched, 5)
			doc.Jobs = append(doc.Jobs, CronJob{
				ID:       fmt.Sprintf("cron-%d", jobIdx),
				Schedule: sched,
				Command:  cmd,
				Comment:  pendingComment,
				Enabled:  true,
				NextRuns: nexts,
				LineNo:   i + 1,
			})
			pendingComment = ""
		}
	}
	return doc
}

func splitCronLine(line string) (schedule, command string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", "", false
	}
	if strings.HasPrefix(line, "@") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return "", "", false
		}
		idx := strings.Index(line, fields[0]) + len(fields[0])
		return fields[0], strings.TrimSpace(line[idx:]), true
	}
	// Standard 5-field schedule
	parts := make([]string, 0, 5)
	pos := 0
	for len(parts) < 5 && pos < len(line) {
		for pos < len(line) && (line[pos] == ' ' || line[pos] == '\t') {
			pos++
		}
		start := pos
		for pos < len(line) && line[pos] != ' ' && line[pos] != '\t' {
			pos++
		}
		if pos > start {
			parts = append(parts, line[start:pos])
		}
	}
	if len(parts) < 5 {
		return "", "", false
	}
	cmd := strings.TrimSpace(line[pos:])
	if cmd == "" {
		return "", "", false
	}
	return strings.Join(parts, " "), cmd, true
}

func CompileCrontab(doc CronTabDoc) (string, error) {
	var b strings.Builder
	for _, env := range doc.EnvLines {
		if e := strings.TrimSpace(env); e != "" {
			b.WriteString(e)
			b.WriteByte('\n')
		}
	}
	if len(doc.EnvLines) > 0 && len(doc.Jobs) > 0 {
		b.WriteByte('\n')
	}
	for _, job := range doc.Jobs {
		sched := strings.TrimSpace(job.Schedule)
		cmd := strings.TrimSpace(job.Command)
		if sched == "" || cmd == "" {
			return "", errors.New("存在空的调度表达式或执行命令")
		}
		if _, err := ComputeCronNextRuns(sched, 1); err != nil {
			return "", fmt.Errorf("任务 %q 的调度表达式无效: %w", cmd, err)
		}
		if c := strings.TrimSpace(job.Comment); c != "" {
			b.WriteString("# " + c + "\n")
		}
		line := sched + " " + cmd
		if !job.Enabled {
			line = cronDisabledMarker + line
		}
		b.WriteString(line + "\n")
	}
	return b.String(), nil
}

func ListCrontab(ctx context.Context, pool *sshpool.Pool, hostID, scope string) (CronTabDoc, error) {
	if scope != "root" {
		scope = "user"
	}
	var out string
	var err error
	if scope == "root" {
		out, err = pool.ExecSudo(ctx, hostID, "", "crontab -l 2>&1")
	} else {
		out, err = pool.Exec(ctx, hostID, "", "crontab -l 2>&1")
	}
	if err != nil {
		low := strings.ToLower(out)
		if strings.Contains(low, "no crontab for") {
			return CronTabDoc{Scope: scope, EnvLines: []string{}, Jobs: []CronJob{}, Raw: ""}, nil
		}
		if strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
			return CronTabDoc{}, err
		}
		return CronTabDoc{}, fmt.Errorf("读取 Crontab 失败: %s", firstNonEmpty(strings.TrimSpace(out), err.Error()))
	}
	return ParseCrontab(out, scope), nil
}

func SaveCrontab(ctx context.Context, pool *sshpool.Pool, hostID string, doc CronTabDoc, rawOverride string) error {
	content := rawOverride
	if strings.TrimSpace(content) == "" {
		compiled, err := CompileCrontab(doc)
		if err != nil {
			return err
		}
		content = compiled
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	cmd := `crontab -l > /tmp/.sshpanel_crontab.bak 2>/dev/null || true; crontab - 2>&1`
	var out string
	var err error
	if doc.Scope == "root" {
		out, err = pool.ExecSudoWithStdin(ctx, hostID, "", cmd, []byte(content))
	} else {
		out, err = pool.ExecWithStdin(ctx, hostID, "", cmd, []byte(content))
	}
	if err != nil {
		if strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
			return err
		}
		return fmt.Errorf("保存 Crontab 失败: %s", firstNonEmpty(strings.TrimSpace(out), err.Error()))
	}
	return nil
}

func RunCronJobNow(ctx context.Context, pool *sshpool.Pool, hostID, scope string, envLines []string, command string) (string, error) {
	cmd := strings.TrimSpace(command)
	if cmd == "" {
		return "", errors.New("命令不能为空")
	}
	var prefix strings.Builder
	for _, e := range envLines {
		e = strings.TrimSpace(e)
		if e != "" && strings.Contains(e, "=") {
			k, v, _ := strings.Cut(e, "=")
			prefix.WriteString(fmt.Sprintf("export %s=%s; ", k, sshpool.ShellQuote(strings.Trim(v, `"'`))))
		}
	}
	fullCmd := prefix.String() + cmd + " 2>&1"
	if scope == "root" {
		return pool.ExecSudo(ctx, hostID, "", fullCmd)
	}
	return pool.Exec(ctx, hostID, "", fullCmd)
}
