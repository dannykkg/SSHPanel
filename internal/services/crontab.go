package services

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
)

const cronDisabledMarker = "# [sshpanel-disabled] "

var safeEnvKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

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
	Scope      string    `json:"scope"` // "user" | "root"
	EnvLines   []string  `json:"envLines"`
	Jobs       []CronJob `json:"jobs"`
	Raw        string    `json:"raw"`
	OtherLines []string  `json:"otherLines,omitempty"`
	UseRaw     bool      `json:"useRaw,omitempty"`
}

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// normalizeCronSunday7 maps standard Linux/Vixie cron Sunday=7 in field 5 (DOW) to 0 for robfig/cron.
func normalizeCronSunday7(expr string) string {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return expr
	}
	dow := fields[4]
	if !strings.Contains(dow, "7") {
		return expr
	}
	parts := strings.Split(dow, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		step := ""
		base := p
		if idx := strings.IndexByte(p, '/'); idx >= 0 {
			base = p[:idx]
			step = p[idx:]
		}
		if base == "7" {
			out = append(out, "0"+step)
			continue
		}
		if dash := strings.IndexByte(base, '-'); dash >= 0 {
			a, b := base[:dash], base[dash+1:]
			if b == "7" {
				if a == "0" || a == "1" {
					// e.g. 1-7 or 0-7 covers every day of week
					out = append(out, "0-6"+step)
				} else if a == "7" {
					out = append(out, "0"+step)
				} else {
					out = append(out, a+"-6"+step, "0"+step)
				}
				continue
			}
			if a == "7" {
				out = append(out, "0-"+b+step)
				continue
			}
		}
		out = append(out, p)
	}
	fields[4] = strings.Join(out, ",")
	return strings.Join(fields, " ")
}

func ComputeCronNextRuns(expr string, count int) ([]string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, apperr.New("services.cron_schedule_required", "schedule expression is required")
	}
	if strings.EqualFold(expr, "@reboot") {
		return []string{i18n.T("services.cron.on_reboot")}, nil
	}
	sched, err := cronParser.Parse(normalizeCronSunday7(expr))
	if err != nil {
		return nil, apperr.Wrap(err, "services.cron_invalid_expr", "invalid cron expression")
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
		Scope:      scope,
		EnvLines:   []string{},
		Jobs:       []CronJob{},
		Raw:        raw,
		OtherLines: []string{},
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var pendingComments []string
	jobIdx := 0

	flushPendingAsOther := func() {
		for _, c := range pendingComments {
			doc.OtherLines = append(doc.OtherLines, "# "+c)
		}
		pendingComments = nil
	}

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flushPendingAsOther()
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
					Comment:  strings.Join(pendingComments, " | "),
					Enabled:  false,
					NextRuns: nexts,
					LineNo:   i + 1,
				})
				pendingComments = nil
				continue
			}
		}
		if strings.HasPrefix(trimmed, "#") {
			c := strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			if c != "" {
				pendingComments = append(pendingComments, c)
			}
			continue
		}
		// Environment variable line like PATH=/usr/bin:/bin or SHELL=/bin/bash
		if eq := strings.IndexByte(trimmed, '='); eq > 0 && !strings.ContainsAny(trimmed[:eq], " \t@*") {
			flushPendingAsOther()
			doc.EnvLines = append(doc.EnvLines, trimmed)
			continue
		}
		if sched, cmd, ok := splitCronLine(trimmed); ok {
			jobIdx++
			nexts, _ := ComputeCronNextRuns(sched, 5)
			doc.Jobs = append(doc.Jobs, CronJob{
				ID:       fmt.Sprintf("cron-%d", jobIdx),
				Schedule: sched,
				Command:  cmd,
				Comment:  strings.Join(pendingComments, " | "),
				Enabled:  true,
				NextRuns: nexts,
				LineNo:   i + 1,
			})
			pendingComments = nil
		}
	}
	flushPendingAsOther()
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
	for _, other := range doc.OtherLines {
		if o := strings.TrimSpace(other); o != "" {
			b.WriteString(o)
			b.WriteByte('\n')
		}
	}
	if len(doc.OtherLines) > 0 && (len(doc.EnvLines) > 0 || len(doc.Jobs) > 0) {
		b.WriteByte('\n')
	}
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
			return "", apperr.New("services.cron_empty_job", "a job has an empty schedule or command")
		}
		if _, err := ComputeCronNextRuns(sched, 1); err != nil {
			return "", apperr.Wrap(err, "services.cron_job_invalid_schedule", "invalid schedule for job {cmd}", "cmd", strconv.Quote(cmd))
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
		return CronTabDoc{}, apperr.New("services.cron_read_failed", "failed to read crontab: {detail}", "detail", firstNonEmpty(strings.TrimSpace(out), err.Error()))
	}
	return ParseCrontab(out, scope), nil
}

func SaveCrontab(ctx context.Context, pool *sshpool.Pool, hostID string, doc CronTabDoc, rawOverride string) error {
	var content string
	if doc.UseRaw || rawOverride != "" {
		content = rawOverride
	} else {
		compiled, err := CompileCrontab(doc)
		if err != nil {
			return err
		}
		content = compiled
	}
	if strings.TrimSpace(content) == "" {
		// Clearing all crontab entries cleanly
		clearCmd := `crontab -r 2>&1 || true`
		var out string
		var err error
		if doc.Scope == "root" {
			out, err = pool.ExecSudo(ctx, hostID, "", clearCmd)
		} else {
			out, err = pool.Exec(ctx, hostID, "", clearCmd)
		}
		if err != nil {
			if strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
				return err
			}
			return apperr.New("services.cron_clear_failed", "failed to clear crontab: {detail}", "detail", firstNonEmpty(strings.TrimSpace(out), err.Error()))
		}
		return nil
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	// Create a private backup under umask 077 with mktemp and remove it once installation succeeds
	cmd := `umask 077; _BAK="$(mktemp /tmp/.sshpanel_crontab_XXXXXX.bak)"; crontab -l > "$_BAK" 2>/dev/null || rm -f "$_BAK"; if crontab - 2>&1; then rm -f "$_BAK"; else _RC=$?; exit $_RC; fi`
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
		return apperr.New("services.cron_save_failed", "failed to save crontab: {detail}", "detail", firstNonEmpty(strings.TrimSpace(out), err.Error()))
	}
	return nil
}

func RunCronJobNow(ctx context.Context, pool *sshpool.Pool, hostID, scope string, envLines []string, command string) (string, error) {
	cmd := strings.TrimSpace(command)
	if cmd == "" {
		return "", apperr.New("services.command_required", "command is required")
	}
	var prefix strings.Builder
	for _, e := range envLines {
		e = strings.TrimSpace(e)
		if e != "" && strings.Contains(e, "=") {
			k, v, _ := strings.Cut(e, "=")
			k = strings.TrimSpace(k)
			if !safeEnvKeyRe.MatchString(k) {
				return "", apperr.New("services.invalid_env_name", "invalid environment variable name: {name}", "name", strconv.Quote(k))
			}
			prefix.WriteString(fmt.Sprintf("export %s=%s; ", k, sshpool.ShellQuote(strings.Trim(strings.TrimSpace(v), `"'`))))
		}
	}
	fullCmd := prefix.String() + cmd + " 2>&1"
	if scope == "root" {
		return pool.ExecSudo(ctx, hostID, "", fullCmd)
	}
	return pool.Exec(ctx, hostID, "", fullCmd)
}
