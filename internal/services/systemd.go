package services

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

var safeUnitRegex = regexp.MustCompile(`^[a-zA-Z0-9@_.\-]+$`)
var portFromAddrRe = regexp.MustCompile(`:(\d+)$`)

type SystemdUnit struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	ActiveState string `json:"activeState"` // "active" | "inactive" | "failed"
	SubState    string `json:"subState"`
	Enabled     bool   `json:"enabled"`
}

type SystemdUnitBlock struct {
	Section string `json:"section"`
	Body    string `json:"body"`
}

type SystemdContext struct {
	Unit             string              `json:"unit"`
	Workdir          string              `json:"workdir"`
	ConfigPath       string              `json:"configPath"`
	Ports            []string            `json:"ports"`
	Endpoint         string              `json:"endpoint"`
	WebURL           string              `json:"webUrl"`
	SuggestedActions []store.QuickAction `json:"suggestedActions"`
}

func ListSystemd(ctx context.Context, pool *sshpool.Pool, hostID string) ([]SystemdUnit, error) {
	cmd := `echo "===UNITS==="; systemctl list-units --type=service --all --no-pager --no-legend --plain 2>/dev/null; echo "===ENABLED==="; systemctl list-unit-files --type=service --no-pager --no-legend --plain 2>/dev/null`
	out, err := pool.Exec(ctx, hostID, "", cmd)
	if err != nil && out == "" {
		return nil, err
	}

	enabledMap := make(map[string]bool)
	var units []SystemdUnit
	section := ""
	for _, line := range strings.Split(out, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "===UNITS===" {
			section = "units"
			continue
		}
		if trim == "===ENABLED===" {
			section = "enabled"
			continue
		}
		if trim == "" {
			continue
		}
		if section == "enabled" {
			f := strings.Fields(trim)
			if len(f) >= 2 && f[1] == "enabled" {
				enabledMap[f[0]] = true
			}
			continue
		}
		if section == "units" {
			f := strings.Fields(trim)
			if len(f) < 4 {
				continue
			}
			desc := ""
			if len(f) > 4 {
				desc = strings.Join(f[4:], " ")
			}
			state := f[2]
			if state != "active" && state != "failed" {
				state = "inactive"
			}
			units = append(units, SystemdUnit{
				Name:        f[0],
				ActiveState: state,
				SubState:    f[3],
				Description: desc,
			})
		}
	}
	for i := range units {
		units[i].Enabled = enabledMap[units[i].Name]
	}
	if units == nil {
		units = []SystemdUnit{}
	}
	return units, nil
}

func isSystemdPermErr(out string, err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(out + " " + err.Error())
	return strings.Contains(low, "interactive authentication required") ||
		strings.Contains(low, "access denied") ||
		strings.Contains(low, "permission denied") ||
		strings.Contains(low, "operation not permitted") ||
		strings.Contains(low, "not authorized") ||
		strings.Contains(low, "authentication is required") ||
		strings.Contains(low, "insufficient permissions")
}

func ControlSystemd(ctx context.Context, pool *sshpool.Pool, hostID, unit, action string) (string, error) {
	if !safeUnitRegex.MatchString(unit) {
		return "", apperr.New("services.invalid_unit_name", "invalid service name: {unit}", "unit", unit)
	}
	switch action {
	case "start", "stop", "restart", "reload":
	default:
		return "", apperr.New("services.unsupported_action", "unsupported action: {action}", "action", action)
	}
	cmd := fmt.Sprintf("systemctl %s %s 2>&1", action, sshpool.ShellQuote(unit))
	out, err := pool.Exec(ctx, hostID, "", cmd)
	if err != nil && isSystemdPermErr(out, err) {
		return pool.ExecSudo(ctx, hostID, "", cmd)
	}
	return out, err
}

func GetSystemdUnitBlocks(ctx context.Context, pool *sshpool.Pool, hostID, unit string) ([]SystemdUnitBlock, error) {
	if !safeUnitRegex.MatchString(unit) {
		return nil, apperr.New("services.invalid_unit_name", "invalid service name: {unit}", "unit", unit)
	}
	out, err := pool.Exec(ctx, hostID, "", "systemctl cat --no-pager "+sshpool.ShellQuote(unit))
	if err != nil && out == "" {
		return nil, err
	}
	return ParseINISections(out), nil
}

func ParseINISections(src string) []SystemdUnitBlock {
	var blocks []SystemdUnitBlock
	curSection := ""
	var buf []string
	flush := func() {
		if curSection != "" {
			blocks = append(blocks, SystemdUnitBlock{
				Section: curSection,
				Body:    strings.TrimSpace(strings.Join(buf, "\n")),
			})
		} else if len(buf) > 0 {
			blocks = append(blocks, SystemdUnitBlock{
				Section: i18n.T(iniGlobalSectionKey),
				Body:    strings.TrimSpace(strings.Join(buf, "\n")),
			})
		}
		buf = nil
	}
	for _, line := range strings.Split(src, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]") && !strings.HasPrefix(trim, "#") {
			flush()
			curSection = trim
			continue
		}
		buf = append(buf, line)
	}
	flush()
	if blocks == nil {
		blocks = []SystemdUnitBlock{}
	}
	return blocks
}

func CompileINISections(blocks []SystemdUnitBlock) string {
	var parts []string
	for _, b := range blocks {
		body := strings.TrimRight(b.Body, "\n")
		if b.Section == "" || isINIGlobalSectionLabel(b.Section) {
			if strings.TrimSpace(body) != "" {
				parts = append(parts, body)
			}
		} else {
			parts = append(parts, b.Section+"\n"+body)
		}
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// InspectSystemdContext inspects a systemd unit's WorkingDirectory, ExecStart config paths (-c/--config),
// and listening ports via MainPID so pinned services (like Gitea, MinIO, etc.) automatically get real context.
func InspectSystemdContext(ctx context.Context, pool *sshpool.Pool, hostID, hostAddr, unit string) SystemdContext {
	res := SystemdContext{
		Unit:             unit,
		Workdir:          "/etc/systemd/system",
		Ports:            []string{},
		SuggestedActions: []store.QuickAction{},
	}
	if !safeUnitRegex.MatchString(unit) {
		return res
	}

	cmd := fmt.Sprintf(`
echo "===SHOW==="
systemctl show %s -p WorkingDirectory,ExecStart,MainPID,Environment,EnvironmentFiles --no-pager 2>/dev/null
pid="$(systemctl show %s -p MainPID --value 2>/dev/null)"
echo "===PORTS==="
if [ -n "$pid" ] && [ "$pid" != "0" ]; then
  ss -tlnp 2>/dev/null | grep "pid=$pid," | awk '{print $4}'
fi
`, sshpool.ShellQuote(unit), sshpool.ShellQuote(unit))

	out, err := pool.Exec(ctx, hostID, "", cmd)
	if err != nil && out == "" {
		return res
	}

	sec := splitMarkerSections(out)
	var execStart, envLine, envFiles, workdir string
	for _, line := range strings.Split(sec["SHOW"], "\n") {
		if strings.HasPrefix(line, "WorkingDirectory=") {
			workdir = strings.TrimSpace(strings.TrimPrefix(line, "WorkingDirectory="))
		} else if strings.HasPrefix(line, "ExecStart=") {
			execStart = strings.TrimSpace(strings.TrimPrefix(line, "ExecStart="))
		} else if strings.HasPrefix(line, "Environment=") {
			envLine = strings.TrimSpace(strings.TrimPrefix(line, "Environment="))
		} else if strings.HasPrefix(line, "EnvironmentFiles=") {
			envFiles = strings.TrimSpace(strings.TrimPrefix(line, "EnvironmentFiles="))
		}
	}

	if workdir != "" {
		res.Workdir = workdir
	} else {
		// Check common env vars like GITEA_WORK_DIR=...
		for _, tok := range strings.Fields(envLine) {
			tok = strings.Trim(tok, `"'`)
			if strings.HasPrefix(tok, "GITEA_WORK_DIR=") {
				res.Workdir = strings.TrimPrefix(tok, "GITEA_WORK_DIR=")
			}
		}
	}

	// Extract config file path from ExecStart (e.g. -c /etc/gitea/app.ini or --config=/path)
	res.ConfigPath = extractConfigPathFromExec(execStart)
	if res.ConfigPath == "" && envFiles != "" {
		// Parse EnvironmentFiles format: "/etc/app/.env (ignore_errors=no)"
		for _, tok := range strings.Fields(envFiles) {
			clean := strings.TrimPrefix(strings.Trim(tok, `"'`), "-")
			if strings.HasPrefix(clean, "/") {
				res.ConfigPath = clean
				break
			}
		}
	}
	if res.Workdir == "/etc/systemd/system" && res.ConfigPath != "" {
		res.Workdir = path.Dir(res.ConfigPath)
	}

	// Parse listening ports from ss -tlnp (non-root users cannot see pid= for other users' processes, so try passwordless sudo best-effort)
	portsOut := sec["PORTS"]
	if strings.TrimSpace(portsOut) == "" {
		sudoPortsCmd := fmt.Sprintf(`pid="$(systemctl show %s -p MainPID --value 2>/dev/null)"; if [ -n "$pid" ] && [ "$pid" != "0" ]; then sudo -n ss -tlnp 2>/dev/null | grep "pid=$pid," | awk '{print $4}'; fi`, sshpool.ShellQuote(unit))
		if spOut, serr := pool.Exec(ctx, hostID, "", sudoPortsCmd); serr == nil && strings.TrimSpace(spOut) != "" {
			portsOut = spOut
		}
	}
	seenPort := make(map[string]bool)
	for _, line := range strings.Split(portsOut, "\n") {
		m := portFromAddrRe.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) == 2 && !seenPort[m[1]] {
			seenPort[m[1]] = true
			res.Ports = append(res.Ports, m[1])
		}
	}
	if len(res.Ports) > 0 {
		res.Endpoint = ":" + strings.Join(res.Ports, ", :")
		// Pick first likely HTTP port for convenience WebURL suggestion
		for _, pStr := range res.Ports {
			if pNum, err := strconv.Atoi(pStr); err == nil && pNum != 22 && pNum != 222 && pNum != 2222 {
				if pNum == 443 {
					res.WebURL = "https://" + hostAddr
				} else if pNum == 80 {
					res.WebURL = "http://" + hostAddr
				} else {
					res.WebURL = fmt.Sprintf("http://%s:%d", hostAddr, pNum)
				}
				break
			}
		}
	}

	// Helpful preset quick actions for well-known self-hosted apps (e.g. Gitea)
	lowerUnit := strings.ToLower(unit)
	if strings.Contains(lowerUnit, "gitea") {
		cfgArg := ""
		if res.ConfigPath != "" {
			cfgArg = " -c " + sshpool.ShellQuote(res.ConfigPath)
		}
		giteaBin := extractBinaryFromExec(execStart)
		if giteaBin == "" {
			giteaBin = "gitea"
		}
		qBin := sshpool.ShellQuote(giteaBin)
		res.SuggestedActions = []store.QuickAction{
			{ID: store.NewID("qa"), Label: i18n.T("services.gitea.qa_doctor"), Cmd: fmt.Sprintf("%s doctor check%s", qBin, cfgArg)},
			{ID: store.NewID("qa"), Label: i18n.T("services.gitea.qa_version"), Cmd: fmt.Sprintf("%s --version", qBin)},
			{ID: store.NewID("qa"), Label: i18n.T("services.gitea.qa_backup"), Cmd: fmt.Sprintf("%s dump%s -f /tmp/gitea-backup-$(date +%%Y%%m%%d-%%H%%M).zip", qBin, cfgArg)},
		}
	}

	return res
}

func extractBinaryFromExec(execStart string) string {
	// systemctl show ExecStart format: { path=/usr/local/bin/gitea ; argv[]=/usr/local/bin/gitea web -c /etc/gitea/app.ini ; ... }
	if idx := strings.Index(execStart, "path="); idx >= 0 {
		rest := execStart[idx+5:]
		if end := strings.IndexAny(rest, " ;}"); end > 0 {
			return strings.TrimSpace(rest[:end])
		}
	}
	return ""
}

func extractConfigPathFromExec(execStart string) string {
	idx := strings.Index(execStart, "argv[]=")
	argsPart := execStart
	if idx >= 0 {
		argsPart = execStart[idx+7:]
		if end := strings.Index(argsPart, " ;"); end > 0 {
			argsPart = argsPart[:end]
		}
	}
	tokens := strings.Fields(argsPart)
	for i := 0; i < len(tokens); i++ {
		t := strings.Trim(tokens[i], `"'`)
		if (t == "-c" || t == "--config" || t == "-config" || t == "--conf") && i+1 < len(tokens) {
			next := strings.Trim(tokens[i+1], `"'`)
			if strings.HasPrefix(next, "/") {
				return next
			}
		}
		for _, pref := range []string{"--config=", "-config=", "--conf=", "-c="} {
			if strings.HasPrefix(t, pref) {
				val := strings.Trim(strings.TrimPrefix(t, pref), `"'`)
				if strings.HasPrefix(val, "/") {
					return val
				}
			}
		}
	}
	return ""
}

func TailSystemdLog(ctx context.Context, pool *sshpool.Pool, hostID, unit string, lines int) (string, error) {
	if !safeUnitRegex.MatchString(unit) {
		return "", apperr.New("services.invalid_unit_name", "invalid service name: {unit}", "unit", unit)
	}
	n := sshpool.ClampLogLines(lines)
	cmd := fmt.Sprintf("journalctl -u %s -n %d --no-pager 2>&1", sshpool.ShellQuote(unit), n)
	out, err := pool.Exec(ctx, hostID, "", cmd)
	low := strings.ToLower(out)
	if isSystemdPermErr(out, err) ||
		strings.Contains(low, "no journal files were opened due to insufficient permissions") ||
		strings.Contains(low, "not seeing messages from other users") {
		return pool.ExecSudo(ctx, hostID, "", cmd)
	}
	return out, err
}
