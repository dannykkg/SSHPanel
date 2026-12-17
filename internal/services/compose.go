package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

type ComposeProject struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	WorkDir     string `json:"workDir"`
	ConfigFile  string `json:"configFile"`
	Running     int    `json:"running"`
	Total       int    `json:"total"`
	Source      string `json:"source"` // "auto" | "manual"
	SavedID     string `json:"savedId,omitempty"`
	ComposeCmd  string `json:"composeCmd,omitempty"`
}

func detectComposeCmd(ctx context.Context, pool *sshpool.Pool, hostID string) (string, bool, error) {
	out, needsSudo, err := runDockerCmd(ctx, pool, hostID, "docker compose version")
	if err == nil && strings.Contains(strings.ToLower(out), "compose") {
		return "docker compose", needsSudo, nil
	}
	out2, err2 := pool.Exec(ctx, hostID, "", "docker-compose --version 2>&1")
	if err2 == nil && strings.Contains(strings.ToLower(out2), "compose") {
		return "docker-compose", needsSudo, nil
	}
	return "", false, errors.New("未检测到 docker compose 或 docker-compose")
}

func ListComposeProjects(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID string) ([]ComposeProject, error) {
	composeCmd, _, err := detectComposeCmd(ctx, pool, hostID)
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
	if containers, cErr := ListDockerContainers(ctx, pool, hostID); cErr == nil {
		counts := map[string][2]int{} // [running, total]
		for _, c := range containers {
			if c.ComposeProject == "" {
				continue
			}
			pair := counts[c.ComposeProject]
			pair[1]++
			if c.State == "running" {
				pair[0]++
			}
			counts[c.ComposeProject] = pair
		}
		for proj, pair := range counts {
			if existing, ok := byName[proj]; ok {
				existing.Running = pair[0]
				existing.Total = pair[1]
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
	return true, "Compose 语法校验通过", nil
}

func SaveComposeFile(ctx context.Context, pool *sshpool.Pool, hostID, workDir, filePath, content string, isEnv bool) (string, error) {
	if strings.TrimSpace(filePath) == "" {
		return "", errors.New("文件路径不能为空")
	}
	if !isEnv {
		ok, msg, err := ValidateComposeFile(ctx, pool, hostID, workDir, content)
		if err != nil {
			return "", err
		}
		if !ok {
			return msg, errors.New("Compose 配置校验失败: " + msg)
		}
	}
	// Backup old file if it exists, then write atomically (fallback to ExecSudoWithStdin if permission denied).
	writeCmd := fmt.Sprintf(
		`set -e; target=%s; if [ -f "$target" ]; then cp -a "$target" "$target.sshpanel.bak"; fi; tmp="$target.sshpanel.tmp.$$"; cat > "$tmp"; mv "$tmp" "$target"`,
		sshpool.ShellQuote(filePath),
	)
	out, err := pool.ExecWithStdin(ctx, hostID, "", writeCmd+" 2>&1", []byte(content))
	if err != nil {
		if strings.Contains(strings.ToLower(out+err.Error()), "permission denied") {
			out2, err2 := pool.ExecSudoWithStdin(ctx, hostID, "", writeCmd+" 2>&1", []byte(content))
			if err2 != nil {
				return strings.TrimSpace(out2), err2
			}
			return "保存成功（已自动备份）", nil
		}
		return strings.TrimSpace(out), fmt.Errorf("保存失败: %s", firstNonEmpty(strings.TrimSpace(out), err.Error()))
	}
	return "保存成功（已自动备份）", nil
}

func buildComposeBaseCmd(composeCmd, workDir, configFile string) string {
	var parts []string
	parts = append(parts, composeCmd)
	if workDir != "" {
		parts = append(parts, "--project-directory", sshpool.ShellQuote(workDir))
	}
	if configFile != "" {
		parts = append(parts, "-f", sshpool.ShellQuote(configFile))
	}
	return strings.Join(parts, " ")
}

func RunComposeAction(ctx context.Context, pool *sshpool.Pool, hostID, workDir, configFile, action string) (string, error) {
	composeCmd, _, err := detectComposeCmd(ctx, pool, hostID)
	if err != nil {
		return "", err
	}
	base := buildComposeBaseCmd(composeCmd, workDir, configFile)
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
		return "", fmt.Errorf("不支持的 Compose 操作: %s", action)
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
	base := buildComposeBaseCmd(composeCmd, workDir, configFile)
	cmd := fmt.Sprintf("%s logs -f --tail %d", base, tail)
	if strings.TrimSpace(service) != "" {
		cmd += " " + sshpool.ShellQuote(service)
	}
	cmd += " 2>&1"
	return cmd, needsSudo, nil
}
