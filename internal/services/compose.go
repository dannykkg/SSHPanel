package services

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

type ComposeProject struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	WorkDir    string `json:"workDir"`
	ConfigFile string `json:"configFile"`
	Running    int    `json:"running"`
	Total      int    `json:"total"`
	Source     string `json:"source"` // "auto" | "manual"
	SavedID    string `json:"savedId,omitempty"`
	ComposeCmd string `json:"composeCmd,omitempty"`
}

func detectComposeCmd(ctx context.Context, pool *sshpool.Pool, hostID string) (string, bool, error) {
	// docker compose version does not connect to the daemon; check DockerNeedsSudo separately
	// so live log streaming knows whether root/sudo is required to talk to dockerd.
	needsSudo, sudoErr := DockerNeedsSudo(ctx, pool, hostID)
	if sudoErr != nil && strings.Contains(sudoErr.Error(), "SUDO_PASSWORD_REQUIRED") {
		return "", true, sudoErr
	}
	out, _, err := runDockerCmd(ctx, pool, hostID, "docker compose version")
	if err == nil && strings.Contains(strings.ToLower(out), "compose") {
		return "docker compose", needsSudo, nil
	}
	out2, err2 := pool.Exec(ctx, hostID, "", "docker-compose --version 2>&1")
	if err2 == nil && strings.Contains(strings.ToLower(out2), "compose") {
		return "docker-compose", needsSudo, nil
	}
	return "", false, apperr.New("services.compose_not_found", "docker compose or docker-compose not found")
}

func ListComposeProjects(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID string) ([]ComposeProject, error) {
	composeCmd, _, err := detectComposeCmd(ctx, pool, hostID)
	if err != nil && strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
		// Let the UI ask for the sudo password instead of showing an empty list.
		return nil, err
	}
	saved := st.ListComposeProjects(hostID)
	byName := map[string]*ComposeProject{}

	// 1. Auto-discover via `docker compose ls --all --format json` (v2)
	if err == nil && composeCmd == "docker compose" {
		if out, _, lsErr := runDockerCmd(ctx, pool, hostID, "docker compose ls --all --format json"); lsErr == nil {
			for _, p := range parseComposeLSJSON(out) {
				p.ComposeCmd = composeCmd
				cp := p
				byName[p.Name] = &cp
			}
		}
	}

	// 2. Also inspect running/stopped containers with compose labels (covers compose v1 & stopped stacks)
	containers, cErr := ListDockerContainers(ctx, pool, hostID)
	if cErr != nil && strings.Contains(cErr.Error(), "SUDO_PASSWORD_REQUIRED") {
		return nil, cErr
	}
	if cErr == nil {
		counts := map[string][2]int{}  // [running, total]
		dirs := map[string][2]string{} // [workDir, configFile] from compose labels
		for _, c := range containers {
			if c.ComposeProject == "" {
				continue
			}
			if d := dirs[c.ComposeProject]; d[0] == "" && d[1] == "" {
				dirs[c.ComposeProject] = [2]string{c.ComposeWorkDir, c.ComposeConfig}
			}
			pair := counts[c.ComposeProject]
			pair[1]++
			if c.State == "running" {
				pair[0]++
			}
			counts[c.ComposeProject] = pair
		}
		for proj, pair := range counts {
			d := dirs[proj]
			if existing, ok := byName[proj]; ok {
				existing.Running = pair[0]
				existing.Total = pair[1]
				if existing.WorkDir == "" {
					existing.WorkDir = d[0]
				}
				if existing.ConfigFile == "" {
					existing.ConfigFile = d[1]
				}
			} else {
				status := fmt.Sprintf("running(%d/%d)", pair[0], pair[1])
				if pair[0] == 0 {
					status = fmt.Sprintf("exited(%d)", pair[1])
				}
				byName[proj] = &ComposeProject{
					ID:         "auto:" + proj,
					Name:       proj,
					Status:     status,
					Running:    pair[0],
					Total:      pair[1],
					WorkDir:    d[0],
					ConfigFile: d[1],
					Source:     "auto",
					ComposeCmd: composeCmd,
				}
			}
		}
	}

	// 3. Merge manually saved compose bindings
	for _, s := range saved {
		key := s.Name
		if key == "" {
			key = path.Base(s.Workdir)
		}
		if existing, ok := byName[key]; ok {
			existing.SavedID = s.ID
			if existing.WorkDir == "" {
				existing.WorkDir = s.Workdir
			}
			if existing.ConfigFile == "" {
				existing.ConfigFile = s.ConfigPath
			}
		} else {
			cfg := s.ConfigPath
			if cfg == "" {
				cfg = path.Join(s.Workdir, "docker-compose.yml")
			}
			byName[key] = &ComposeProject{
				ID:         s.ID,
				SavedID:    s.ID,
				Name:       key,
				Status:     "stopped",
				WorkDir:    s.Workdir,
				ConfigFile: cfg,
				Source:     "manual",
				ComposeCmd: composeCmd,
			}
		}
	}

	res := make([]ComposeProject, 0, len(byName))
	for _, p := range byName {
		if p.ConfigFile != "" && p.WorkDir == "" {
			p.WorkDir = path.Dir(p.ConfigFile)
		}
		res = append(res, *p)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}

var reComposeStatusCount = regexp.MustCompile(`(\w+)\((\d+)\)`)

func parseComposeLSJSON(out string) []ComposeProject {
	trimmed := strings.TrimSpace(out)
	if trimmed == "" || (!strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "{")) {
		return nil
	}
	var raw []struct {
		Name        string `json:"Name"`
		Status      string `json:"Status"`
		ConfigFiles string `json:"ConfigFiles"`
	}
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
		return nil
	}
	res := make([]ComposeProject, 0, len(raw))
	for _, r := range raw {
		cfg := strings.TrimSpace(strings.Split(r.ConfigFiles, ",")[0])
		wd := ""
		if cfg != "" {
			wd = path.Dir(cfg)
		}
		running, total := 0, 0
		for _, m := range reComposeStatusCount.FindAllStringSubmatch(r.Status, -1) {
			n, _ := strconv.Atoi(m[2])
			total += n
			if strings.EqualFold(m[1], "running") {
				running += n
			}
		}
		res = append(res, ComposeProject{
			ID:         "auto:" + r.Name,
			Name:       r.Name,
			Status:     r.Status,
			WorkDir:    wd,
			ConfigFile: cfg,
			Running:    running,
			Total:      total,
			Source:     "auto",
		})
	}
	return res
}

func ValidateComposeFile(ctx context.Context, pool *sshpool.Pool, hostID, workDir, content string) (bool, string, error) {
	composeCmd, needsSudo, err := detectComposeCmd(ctx, pool, hostID)
	if err != nil {
		return false, err.Error(), err
	}
	if workDir == "" {
		workDir = "/tmp"
	}
	cmd := fmt.Sprintf(
		`tmp="$(mktemp /tmp/.sp_compose_XXXXXX.yml)"; trap 'rm -f "$tmp"' EXIT; cat > "$tmp"; %s --project-directory %s -f "$tmp" config -q 2>&1`,
		composeCmd,
		sshpool.ShellQuote(workDir),
	)
	var out string
	if needsSudo {
		out, err = pool.ExecSudoWithStdin(ctx, hostID, "", cmd, []byte(content))
	} else {
		out, err = pool.ExecWithStdin(ctx, hostID, "", cmd, []byte(content))
	}
	if err != nil {
		if strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
			return false, err.Error(), err
		}
		return false, firstNonEmpty(strings.TrimSpace(out), err.Error()), nil
	}
	return true, i18n.T("services.compose.validate_ok"), nil
}

type ComposeFileReadResult struct {
	Content string `json:"content"`
	Exists  bool   `json:"exists"`
}

// ReadComposeFile reads a docker-compose.yml or .env file while clearly distinguishing
// missing files (Exists=false) from permission errors (escalates to ExecSudo rather than returning blank!).
func ReadComposeFile(ctx context.Context, pool *sshpool.Pool, hostID, filePath string) (ComposeFileReadResult, error) {
	if strings.TrimSpace(filePath) == "" {
		return ComposeFileReadResult{}, apperr.New("services.file_path_required", "file path is required")
	}
	content, err := pool.ReadTextFile(ctx, hostID, filePath)
	if err == nil {
		return ComposeFileReadResult{Content: content, Exists: true}, nil
	}
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "no such file") || strings.Contains(low, "not exist") {
		return ComposeFileReadResult{Content: "", Exists: false}, nil
	}
	if strings.Contains(low, "permission denied") || strings.Contains(low, "access denied") {
		q := sshpool.ShellQuote(filePath)
		checkOut, serr := pool.ExecSudo(ctx, hostID, "", fmt.Sprintf(`if [ ! -e %s ]; then printf '__SP_ENOENT__'; else cat -- %s; fi`, q, q))
		if serr != nil {
			return ComposeFileReadResult{}, serr
		}
		if checkOut == "__SP_ENOENT__" {
			return ComposeFileReadResult{Content: "", Exists: false}, nil
		}
		return ComposeFileReadResult{Content: checkOut, Exists: true}, nil
	}
	return ComposeFileReadResult{}, err
}

func SaveComposeFile(ctx context.Context, pool *sshpool.Pool, hostID, workDir, filePath, content string, isEnv bool) (string, error) {
	if strings.TrimSpace(filePath) == "" {
		return "", apperr.New("services.file_path_required", "file path is required")
	}
	if !isEnv {
		ok, msg, err := ValidateComposeFile(ctx, pool, hostID, workDir, content)
		if err != nil {
			return "", err
		}
		if !ok {
			return msg, apperr.New("services.compose_validate_failed", "Compose config validation failed: {detail}", "detail", msg)
		}
	}
	// Backup old file if it exists, preserve mode/owner, and write atomically via mktemp.
	writeCmd := fmt.Sprintf(
		`set -e; target=%s; dir="$(dirname "$target")"; if [ -f "$target" ]; then cp -p "$target" "$target.sshpanel.bak" 2>/dev/null || cp "$target" "$target.sshpanel.bak"; fi; tmp="$(mktemp "$dir/.sshpanel_compose_XXXXXX")"; trap 'rm -f "$tmp"' EXIT; cat > "$tmp"; if [ -f "$target" ]; then chmod --reference="$target" "$tmp" 2>/dev/null || chmod "$(stat -f '%%Lp' "$target" 2>/dev/null || stat -c '%%a' "$target" 2>/dev/null || echo 644)" "$tmp" 2>/dev/null || true; chown --reference="$target" "$tmp" 2>/dev/null || true; fi; mv -f "$tmp" "$target"`,
		sshpool.ShellQuote(filePath),
	)
	out, err := pool.ExecWithStdin(ctx, hostID, "", writeCmd+" 2>&1", []byte(content))
	if err != nil {
		if strings.Contains(strings.ToLower(out+err.Error()), "permission denied") {
			out2, err2 := pool.ExecSudoWithStdin(ctx, hostID, "", writeCmd+" 2>&1", []byte(content))
			if err2 != nil {
				return strings.TrimSpace(out2), err2
			}
			return i18n.T("services.compose.saved"), nil
		}
		return strings.TrimSpace(out), apperr.New("services.compose_save_failed", "save failed: {detail}", "detail", firstNonEmpty(strings.TrimSpace(out), err.Error()))
	}
	return i18n.T("services.compose.saved"), nil
}

func buildComposeBaseCmd(composeCmd, workDir, configFile, projectName string) string {
	var parts []string
	parts = append(parts, composeCmd)
	if workDir != "" {
		parts = append(parts, "--project-directory", sshpool.ShellQuote(workDir))
	}
	if configFile != "" {
		parts = append(parts, "-f", sshpool.ShellQuote(configFile))
	} else if workDir == "" && strings.TrimSpace(projectName) != "" {
		parts = append(parts, "-p", sshpool.ShellQuote(strings.TrimSpace(projectName)))
	}
	return strings.Join(parts, " ")
}

func RunComposeAction(ctx context.Context, pool *sshpool.Pool, hostID, workDir, configFile, action string) (string, error) {
	return RunComposeActionWithProject(ctx, pool, hostID, workDir, configFile, "", action)
}

func RunComposeActionWithProject(ctx context.Context, pool *sshpool.Pool, hostID, workDir, configFile, projectName, action string) (string, error) {
	composeCmd, _, err := detectComposeCmd(ctx, pool, hostID)
	if err != nil {
		return "", err
	}
	base := buildComposeBaseCmd(composeCmd, workDir, configFile, projectName)
	var cmd string
	switch action {
	case "up":
		cmd = base + " up -d"
	case "down":
		cmd = base + " down"
	case "restart":
		cmd = base + " restart"
	case "pull":
		cmd = base + " pull"
	case "pull-up":
		cmd = base + " pull && " + base + " up -d"
	default:
		return "", apperr.New("services.compose_unsupported_action", "unsupported Compose action: {action}", "action", action)
	}
	if workDir != "" {
		cmd = "cd " + sshpool.ShellQuote(workDir) + " && " + cmd
	}
	out, _, err := runDockerCmd(ctx, pool, hostID, cmd)
	return strings.TrimSpace(out), err
}

func ComposeLogStreamCmd(ctx context.Context, pool *sshpool.Pool, hostID, workDir, configFile, service string, tail int) (string, bool, error) {
	composeCmd, needsSudo, err := detectComposeCmd(ctx, pool, hostID)
	if err != nil {
		return "", false, err
	}
	if tail <= 0 || tail > 5000 {
		tail = 200
	}
	base := buildComposeBaseCmd(composeCmd, workDir, configFile, "")
	cmd := fmt.Sprintf("%s logs -f --tail %d", base, tail)
	if strings.TrimSpace(service) != "" {
		cmd += " " + sshpool.ShellQuote(service)
	}
	cmd += " 2>&1"
	return cmd, needsSudo, nil
}
