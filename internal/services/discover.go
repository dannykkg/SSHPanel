package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

type DiscoveredItem struct {
	Kind    string `json:"kind"` // "pm2" | "systemd" | "nginx" | "git"
	Label   string `json:"label"`
	Sub     string `json:"sub"`
	Target  string `json:"target"`
	Workdir string `json:"workdir"`
}

type CandidateDir struct {
	Dir string `json:"dir"`
	Tag string `json:"tag"`
}

type ScriptCandidate struct {
	Label      string `json:"label"`
	StartCmd   string `json:"startCmd"`
	StopCmd    string `json:"stopCmd"`
	RestartCmd string `json:"restartCmd"`
	StatusCmd  string `json:"statusCmd"`
}

type ConfigCandidate struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Format string `json:"format"` // "json" | "yaml" | "ini" | "env"
}

type DirScanResult struct {
	Dir     string            `json:"dir"`
	Scripts []ScriptCandidate `json:"scripts"`
	Logs    []string          `json:"logs"`
	Configs []ConfigCandidate `json:"configs"`
}

type WorkbenchLiveStatus struct {
	ItemID string `json:"itemId"`
	Status string `json:"status"` // "running" | "stopped" | "attention" | "offline"
	Detail string `json:"detail"`
	// probeFailed marks a status caused by a failed probe (timeout / transport / probe error)
	// rather than a real service state. Not sent to the frontend.
	probeFailed bool
}

// dirTagProject is the tag the remote directory scan prints for a plain project directory;
// localizeDirTag maps it to display text.
const dirTagProject = "project"

// localizeDirTag turns a scan tag such as "project · Git" into display text.
func localizeDirTag(tag string) string {
	parts := strings.Split(tag, " · ")
	for i, p := range parts {
		if p == dirTagProject {
			parts[i] = i18n.T("services.discover.tag_project")
		}
	}
	return strings.Join(parts, " · ")
}

// ProbeConfirmConfig controls rapid confirmation probing when a normal check detects an anomaly.
// Under healthy conditions only 1 probe runs; once an anomaly is seen, up to ConfirmRetries
// additional probes run spaced by RetryInterval before reporting an abnormal status.
type ProbeConfirmConfig struct {
	ConfirmRetries int
	RetryInterval  time.Duration
}

var DefaultProbeConfirm = ProbeConfirmConfig{
	ConfirmRetries: 3, // 1 initial + 3 rapid retries = 4 consecutive checks
	RetryInterval:  1500 * time.Millisecond,
}

type RefreshOptions struct {
	Confirm            ProbeConfirmConfig
	SkipConfirmItemIDs map[string]bool
}

func DiscoverHostServices(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID string) ([]DiscoveredItem, error) {
	var items []DiscoveredItem

	meta, _ := st.GetHost(hostID)
	isWin := pool.IsWindowsHost(hostID)

	if !isWin {
		if procs, err := ListPm2(ctx, pool, hostID); err == nil {
			for _, p := range procs {
				items = append(items, DiscoveredItem{
					Kind:    "pm2",
					Label:   p.Name,
					Sub:     p.Cwd,
					Target:  p.Name,
					Workdir: p.Cwd,
				})
			}
		}
	}

	if !isWin {
		if confs, err := ListNginxConfs(ctx, pool, hostID, meta.NginxDir); err == nil {
			for _, c := range confs {
				items = append(items, DiscoveredItem{
					Kind:    "nginx",
					Label:   c.Domain,
					Sub:     c.Name,
					Target:  c.Path,
					Workdir: path.Dir(c.Path),
				})
			}
		}
	}

	if !meta.IsLocal && !isWin {
		if units, err := ListSystemd(ctx, pool, hostID); err == nil {
			for _, u := range units {
				if u.ActiveState == "active" || u.ActiveState == "failed" {
					items = append(items, DiscoveredItem{
						Kind:    "systemd",
						Label:   u.Name,
						Sub:     u.Description,
						Target:  u.Name,
						Workdir: "/etc/systemd/system",
					})
				}
			}
		}
	}

	for _, r := range st.ListGitRepos(hostID) {
		items = append(items, DiscoveredItem{
			Kind:    "git",
			Label:   r.Name,
			Sub:     r.Path,
			Target:  r.ID,
			Workdir: r.Path,
		})
	}

	if containers, err := ListDockerContainers(ctx, pool, hostID); err == nil {
		for _, c := range containers {
			items = append(items, DiscoveredItem{
				Kind:    "docker",
				Label:   c.Name,
				Sub:     c.Image,
				Target:  c.Name,
				Workdir: "",
			})
		}
	}

	if projs, err := ListComposeProjects(ctx, st, pool, hostID); err == nil {
		for _, p := range projs {
			items = append(items, DiscoveredItem{
				Kind:    "compose",
				Label:   p.Name,
				Sub:     firstNonEmpty(p.ConfigFile, p.Status),
				Target:  firstNonEmpty(p.ConfigFile, p.Name),
				Workdir: p.WorkDir,
			})
		}
	}

	if !isWin {
		if procs, err := ListSupervisorProcs(ctx, pool, hostID); err == nil {
			for _, p := range procs {
				items = append(items, DiscoveredItem{
					Kind:    "supervisor",
					Label:   p.Name,
					Sub:     "Supervisor · " + p.State,
					Target:  p.Name,
					Workdir: "/etc/supervisor/conf.d",
				})
			}
		}

		if cdoc, err := DetectCaddy(ctx, pool, hostID); err == nil && cdoc.Installed {
			items = append(items, DiscoveredItem{
				Kind:    "caddy",
				Label:   "Caddy Web Server",
				Sub:     cdoc.Path,
				Target:  cdoc.Path,
				Workdir: path.Dir(cdoc.Path),
			})
		}
	}

	if items == nil {
		items = []DiscoveredItem{}
	}
	return items, nil
}

func ListCandidateDirs(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID string) ([]CandidateDir, error) {
	meta, _ := st.GetHost(hostID)
	if pool.IsWindowsHost(hostID) {
		return listWindowsCandidateDirs(ctx, meta, pool, hostID)
	}
	bases := `/var/www /opt "$HOME"`
	if meta.IsLocal {
		bases = `"$HOME/Documents" "$HOME/Projects" "$HOME/Code" "$HOME/workspace" "$HOME/dev" "$HOME"`
	}
	cmd := `for base in ` + bases + `; do
  if [ -d "$base" ]; then
    for d in "$base"/*/; do
      [ -d "$d" ] || continue
      d="${d%/}"
      tag="` + dirTagProject + `"
      [ -f "$d/package.json" ] && tag="Node.js"
      [ -d "$d/.git" ] && tag="$tag · Git"
      [ -f "$d/requirements.txt" ] || [ -d "$d/venv" ] && tag="Python"
      echo "$d|$tag"
    done
  fi
done | head -n 30`
	out, err := pool.Exec(ctx, hostID, "", cmd)
	if err != nil && out == "" {
		return []CandidateDir{}, nil
	}
	seen := make(map[string]bool)
	var dirs []CandidateDir
	for _, line := range strings.Split(out, "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "|", 2)
		if len(parts) != 2 || parts[0] == "" || seen[parts[0]] {
			continue
		}
		seen[parts[0]] = true
		dirs = append(dirs, CandidateDir{Dir: parts[0], Tag: localizeDirTag(parts[1])})
	}
	if meta, ok := st.GetHost(hostID); ok {
		for _, bm := range meta.Bookmarks {
			if bm != "/" && !seen[bm] {
				dirs = append(dirs, CandidateDir{Dir: bm, Tag: i18n.T("services.discover.tag_bookmark")})
				seen[bm] = true
			}
		}
	}
	if dirs == nil {
		dirs = []CandidateDir{}
	}
	return dirs, nil
}

func listWindowsCandidateDirs(ctx context.Context, meta store.HostMeta, pool *sshpool.Pool, hostID string) ([]CandidateDir, error) {
	ps := `$bases = @(
  (Join-Path $env:USERPROFILE 'Projects'),
  (Join-Path $env:USERPROFILE 'Code'),
  (Join-Path $env:USERPROFILE 'workspace'),
  (Join-Path $env:USERPROFILE 'Documents'),
  'D:\Projects', 'D:\Code', 'D:\workspace', 'C:\Projects'
)
$count = 0
foreach ($base in $bases) {
  if (-not (Test-Path -LiteralPath $base -PathType Container)) { continue }
  Get-ChildItem -LiteralPath $base -Directory -ErrorAction SilentlyContinue | ForEach-Object {
    if ($count -ge 30) { return }
    $p = $_.FullName
    $tag = '` + dirTagProject + `'
    if (Test-Path (Join-Path $p 'package.json')) { $tag = 'Node.js' }
    if ((Test-Path (Join-Path $p 'pyproject.toml')) -or (Test-Path (Join-Path $p 'requirements.txt'))) { $tag = 'Python' }
    if (Test-Path (Join-Path $p '.git')) { $tag = "$tag · Git" }
    Write-Output "$p|$tag"
    $count++
  }
}`
	out, _ := pool.Exec(ctx, hostID, "", ps)
	seen := make(map[string]bool)
	var dirs []CandidateDir
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "|", 2)
		if len(parts) != 2 || parts[0] == "" {
			continue
		}
		norm := sshpool.NormalizeSFTPPath("windows", parts[0])
		if seen[norm] {
			continue
		}
		seen[norm] = true
		dirs = append(dirs, CandidateDir{Dir: norm, Tag: localizeDirTag(parts[1])})
	}
	for _, bm := range meta.Bookmarks {
		norm := sshpool.NormalizeSFTPPath("windows", bm)
		if norm != "/" && !seen[norm] {
			dirs = append(dirs, CandidateDir{Dir: norm, Tag: i18n.T("services.discover.tag_bookmark")})
			seen[norm] = true
		}
	}
	if dirs == nil {
		dirs = []CandidateDir{}
	}
	return dirs, nil
}

func ScanDirScripts(ctx context.Context, pool *sshpool.Pool, hostID, dir string) (DirScanResult, error) {
	if pool.IsWindowsHost(hostID) {
		return scanWindowsDirScripts(ctx, pool, hostID, dir)
	}
	res := DirScanResult{
		Dir:     dir,
		Scripts: []ScriptCandidate{},
		Logs:    []string{},
		Configs: []ConfigCandidate{},
	}
	cmd := `echo "===SH==="; for f in *.sh; do [ -f "$f" ] || continue; has_case=0; grep -qE 'start\)|stop\)' "$f" 2>/dev/null && has_case=1; echo "$f|$has_case"; done; echo "===PKG==="; [ -f package.json ] && cat package.json 2>/dev/null; echo "===ECO==="; ls ecosystem.config.* 2>/dev/null; echo "===PY==="; ls main.py app.py server.py *_main.py 2>/dev/null; echo "===LOGS==="; ls *.log logs/*.log 2>/dev/null | head -n 8; echo "===CFGS==="; find . -maxdepth 2 -type f \( -name '*.yaml' -o -name '*.yml' -o -name '*.json' -o -name '*.ini' -o -name '.env' -o -name '.env.*' -o -name '*.properties' \) ! -path '*/node_modules/*' ! -path '*/.git/*' ! -path '*/dist/*' ! -path '*/build/*' ! -path '*/venv/*' 2>/dev/null | head -n 24`
	out, err := pool.Exec(ctx, hostID, dir, cmd)
	if err != nil && out == "" {
		return res, err
	}
	sec := splitMarkerSections(out)
	baseName := path.Base(dir)

	// 1. Shell scripts
	for _, line := range strings.Split(sec["SH"], "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "|", 2)
		if len(parts) != 2 || parts[0] == "" {
			continue
		}
		name := parts[0]
		if parts[1] == "1" {
			res.Scripts = append(res.Scripts, ScriptCandidate{
				Label:      i18n.T("services.discover.script_with_actions", "name", name),
				StartCmd:   "./" + name + " start",
				StopCmd:    "./" + name + " stop",
				RestartCmd: "./" + name + " restart",
				StatusCmd:  fmt.Sprintf("pgrep -f %s", sshpool.ShellQuote(baseName)),
			})
		} else {
			res.Scripts = append(res.Scripts, ScriptCandidate{
				Label:      name,
				StartCmd:   "./" + name,
				StopCmd:    fmt.Sprintf("pkill -f %s", sshpool.ShellQuote(name)),
				RestartCmd: "./" + name,
				StatusCmd:  fmt.Sprintf("pgrep -f %s", sshpool.ShellQuote(name)),
			})
		}
	}

	// 2. ecosystem.config.*
	for _, eco := range strings.Split(sec["ECO"], "\n") {
		eco = strings.TrimSpace(eco)
		if eco == "" {
			continue
		}
		res.Scripts = append(res.Scripts, ScriptCandidate{
			Label:      eco + " (PM2)",
			StartCmd:   "pm2 start " + eco,
			StopCmd:    "pm2 stop " + eco,
			RestartCmd: "pm2 reload " + eco,
			StatusCmd:  fmt.Sprintf("pm2 jlist | grep -q %s", sshpool.ShellQuote(baseName)),
		})
	}

	// 3. package.json scripts
	if pkgRaw := strings.TrimSpace(sec["PKG"]); pkgRaw != "" {
		var pkg struct {
			Name    string            `json:"name"`
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal([]byte(pkgRaw), &pkg) == nil {
			for _, k := range []string{"start", "serve", "prod", "dev"} {
				if _, ok := pkg.Scripts[k]; ok {
					procHint := baseName
					if pkg.Name != "" {
						procHint = pkg.Name
					}
					res.Scripts = append(res.Scripts, ScriptCandidate{
						Label:      "npm run " + k,
						StartCmd:   "nohup npm run " + k + " >> app.log 2>&1 &",
						StopCmd:    fmt.Sprintf("pkill -f %s", sshpool.ShellQuote(procHint)),
						RestartCmd: fmt.Sprintf("pkill -f %s; nohup npm run %s >> app.log 2>&1 &", sshpool.ShellQuote(procHint), k),
						StatusCmd:  fmt.Sprintf("pgrep -f %s", sshpool.ShellQuote(procHint)),
					})
				}
			}
		}
	}

	// 4. Python entrypoints
	for _, py := range strings.Split(sec["PY"], "\n") {
		py = strings.TrimSpace(py)
		if py == "" {
			continue
		}
		res.Scripts = append(res.Scripts, ScriptCandidate{
			Label:      py,
			StartCmd:   fmt.Sprintf("nohup python3 %s >> app.log 2>&1 &", py),
			StopCmd:    fmt.Sprintf("pkill -f %s", sshpool.ShellQuote(py)),
			RestartCmd: fmt.Sprintf("pkill -f %s; nohup python3 %s >> app.log 2>&1 &", sshpool.ShellQuote(py), py),
			StatusCmd:  fmt.Sprintf("pgrep -f %s", sshpool.ShellQuote(py)),
		})
	}

	// 5. Log files
	for _, lf := range strings.Split(sec["LOGS"], "\n") {
		lf = strings.TrimSpace(lf)
		if lf != "" {
			res.Logs = append(res.Logs, path.Join(dir, lf))
		}
	}

	// 6. Config files (filter out build/dependency manifests)
	res.Configs = filterConfigCandidates(dir, strings.Split(sec["CFGS"], "\n"))
	return res, nil
}

func scanWindowsDirScripts(ctx context.Context, pool *sshpool.Pool, hostID, dir string) (DirScanResult, error) {
	normDir := sshpool.NormalizeSFTPPath("windows", dir)
	res := DirScanResult{
		Dir:     normDir,
		Scripts: []ScriptCandidate{},
		Logs:    []string{},
		Configs: []ConfigCandidate{},
	}
	ps := `Write-Output "===PS1==="
Get-ChildItem -File -Filter '*.ps1' -ErrorAction SilentlyContinue | ForEach-Object { Write-Output $_.Name }
Write-Output "===BAT==="
Get-ChildItem -File -Include '*.bat','*.cmd' -ErrorAction SilentlyContinue | ForEach-Object { Write-Output $_.Name }
Write-Output "===PKG==="
if (Test-Path 'package.json') { Get-Content 'package.json' -Raw -Encoding UTF8 }
Write-Output "===PY==="
Get-ChildItem -File -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^(main|app|server|train|eval).*\.py$' -or $_.Name -in @('pyproject.toml','pytest.ini') } | ForEach-Object { Write-Output $_.Name }
Write-Output "===LOGS==="
Get-ChildItem -File -Filter '*.log' -ErrorAction SilentlyContinue | Select-Object -First 8 | ForEach-Object { Write-Output $_.Name }
if (Test-Path 'logs') { Get-ChildItem -Path 'logs' -File -Filter '*.log' -ErrorAction SilentlyContinue | Select-Object -First 6 | ForEach-Object { Write-Output ("logs/" + $_.Name) } }`
	out, err := pool.Exec(ctx, hostID, normDir, ps)
	if err != nil && out == "" {
		return res, err
	}
	sec := splitMarkerSections(strings.ReplaceAll(out, "\r\n", "\n"))
	for _, f := range strings.Split(sec["PS1"], "\n") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		res.Scripts = append(res.Scripts, ScriptCandidate{
			Label:      f + " (PowerShell)",
			StartCmd:   `.\` + f,
			RestartCmd: `.\` + f,
		})
	}
	for _, f := range strings.Split(sec["BAT"], "\n") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		res.Scripts = append(res.Scripts, ScriptCandidate{
			Label:      f + " (Batch)",
			StartCmd:   `cmd /c ` + f,
			RestartCmd: `cmd /c ` + f,
		})
	}
	if pkgRaw := strings.TrimSpace(sec["PKG"]); pkgRaw != "" {
		var pkg struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal([]byte(pkgRaw), &pkg) == nil {
			for _, k := range []string{"test", "dev", "start", "build"} {
				if _, ok := pkg.Scripts[k]; ok {
					res.Scripts = append(res.Scripts, ScriptCandidate{
						Label:      "npm run " + k,
						StartCmd:   "npm run " + k,
						RestartCmd: "npm run " + k,
					})
				}
			}
		}
	}
	hasPytest := false
	for _, py := range strings.Split(sec["PY"], "\n") {
		py = strings.TrimSpace(py)
		if py == "" {
			continue
		}
		if py == "pyproject.toml" || py == "pytest.ini" {
			hasPytest = true
			continue
		}
		res.Scripts = append(res.Scripts, ScriptCandidate{
			Label:      py + " (Python)",
			StartCmd:   "python " + py,
			RestartCmd: "python " + py,
		})
	}
	if hasPytest {
		res.Scripts = append(res.Scripts, ScriptCandidate{
			Label:      i18n.T("services.discover.pytest"),
			StartCmd:   "pytest",
			RestartCmd: "pytest",
		})
	}
	for _, lf := range strings.Split(sec["LOGS"], "\n") {
		lf = strings.TrimSpace(lf)
		if lf != "" {
			res.Logs = append(res.Logs, sshpool.JoinSFTPPath("windows", normDir, lf))
		}
	}
	return res, nil
}

var ignoredConfigNames = map[string]bool{
	"package.json":            true,
	"package-lock.json":       true,
	"pnpm-lock.yaml":          true,
	"yarn.lock":               true,
	"tsconfig.json":           true,
	"jsconfig.json":           true,
	"composer.json":           true,
	"composer.lock":           true,
	".eslintrc.json":          true,
	".prettierrc.json":        true,
	"components.json":         true,
	"manifest.json":           true,
	"launch.json":             true,
	"extensions.json":         true,
}

func filterConfigCandidates(dir string, rawLines []string) []ConfigCandidate {
	seen := make(map[string]bool)
	var out []ConfigCandidate
	for _, raw := range rawLines {
		rel := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "./"))
		if rel == "" {
			continue
		}
		base := strings.ToLower(path.Base(rel))
		if ignoredConfigNames[base] || strings.HasSuffix(base, ".lock") || strings.HasPrefix(base, "tsconfig.") {
			continue
		}
		fmtKind := detectFormatCandidate(base, "")
		if fmtKind == "raw" {
			continue
		}
		full := path.Join(dir, rel)
		if seen[full] {
			continue
		}
		seen[full] = true
		out = append(out, ConfigCandidate{
			Path:   full,
			Name:   rel,
			Format: fmtKind,
		})
		if len(out) >= 10 {
			break
		}
	}
	if out == nil {
		return []ConfigCandidate{}
	}
	return out
}

// RefreshAllStatus concurrently probes every host so offline hosts never block online ones,
// streaming metrics and per-card live workbench statuses via callbacks.
// When an anomaly is detected, it automatically performs rapid confirmation retries before
// emitting an abnormal state so transient blips never cause false alarms.
func RefreshAllStatus(ctx context.Context, st *store.Store, pool *sshpool.Pool, emitMetrics func(sshpool.HostMetrics), emitWb func(WorkbenchLiveStatus)) {
	RefreshAllStatusWithOptions(ctx, st, pool, RefreshOptions{Confirm: DefaultProbeConfirm}, emitMetrics, emitWb)
}

func RefreshAllStatusWithOptions(
	ctx context.Context,
	st *store.Store,
	pool *sshpool.Pool,
	opts RefreshOptions,
	emitMetrics func(sshpool.HostMetrics),
	emitWb func(WorkbenchLiveStatus),
) {
	cfg := opts.Confirm
	if cfg.ConfirmRetries < 0 {
		cfg.ConfirmRetries = 0
	}
	if cfg.RetryInterval <= 0 {
		cfg.RetryInterval = DefaultProbeConfirm.RetryInterval
	}

	hosts := st.ListHosts()
	wbItems := st.ListWorkbench()
	byHost := make(map[string][]store.WorkbenchItem)
	for _, w := range wbItems {
		byHost[w.HostID] = append(byHost[w.HostID], w)
	}

	var wg sync.WaitGroup
	for _, h := range hosts {
		wg.Add(1)
		go func(host store.HostMeta) {
			defer wg.Done()

			// Confirm host connectivity before declaring offline (rapid retries only on failure).
			metrics, hostAttempts := confirmProbe(
				ctx,
				cfg,
				func(pctx context.Context, attempt int) sshpool.HostMetrics {
					timeout := 8 * time.Second
					if attempt > 0 {
						timeout = 5 * time.Second
					}
					mctx, mcancel := context.WithTimeout(pctx, timeout)
					defer mcancel()
					return pool.CollectMetrics(mctx, host.ID)
				},
				func(m sshpool.HostMetrics) bool { return m.Online },
			)
			if emitMetrics != nil {
				emitMetrics(metrics)
			}

			items := byHost[host.ID]
			if !metrics.Online {
				detail := i18n.T("services.status.host_offline")
				if hostAttempts > 1 {
					detail = i18n.T("services.status.host_offline_confirmed", "n", hostAttempts)
				}
				for _, it := range items {
					if emitWb != nil {
						emitWb(WorkbenchLiveStatus{ItemID: it.ID, Status: "offline", Detail: detail})
					}
				}
				return
			}

			// Probe all pinned workbench items on this host with independent per-item timeouts.
			// Healthy items run only once; abnormal items trigger rapid confirmation retries.
			var caches hostProbeCaches
			for _, it := range items {
				itemCfg := cfg
				if opts.SkipConfirmItemIDs[it.ID] {
					itemCfg.ConfirmRetries = 0
				}

				status, attempts := confirmProbe(
					ctx,
					itemCfg,
					func(pctx context.Context, attempt int) WorkbenchLiveStatus {
						if attempt > 0 {
							switch it.Kind {
							case "pm2":
								caches.pm2Loaded = false
							case "docker", "compose":
								caches.dockerLoaded = false
							case "supervisor":
								caches.supLoaded = false
							}
						}
						itemCtx, itemCancel := context.WithTimeout(pctx, 6*time.Second)
						defer itemCancel()
						return probeWorkbenchItem(itemCtx, st, pool, host, it, &caches)
					},
					func(s WorkbenchLiveStatus) bool {
						if it.Kind == "git" {
							// For git repos, only retry on actual probe/transport errors, not dirty/behind states.
							return s.Status == "running" || !s.probeFailed
						}
						return s.Status == "running"
					},
				)

				if status.Status != "running" && attempts > 1 {
					status.Detail = i18n.T("services.status.confirmed_suffix", "detail", status.Detail, "n", attempts)
				}
				if emitWb != nil {
					emitWb(status)
				}
			}
		}(h)
	}
	wg.Wait()
}

// confirmProbe runs probe once; if isHealthy returns true, it finishes immediately in 1 attempt.
// If the first probe is unhealthy, it runs up to cfg.ConfirmRetries additional rapid probes
// spaced by cfg.RetryInterval, short-circuiting as soon as any retry reports healthy.
func confirmProbe[T any](
	ctx context.Context,
	cfg ProbeConfirmConfig,
	probe func(ctx context.Context, attempt int) T,
	isHealthy func(T) bool,
) (T, int) {
	res := probe(ctx, 0)
	if isHealthy(res) || cfg.ConfirmRetries <= 0 {
		return res, 1
	}

	attempts := 1
	for i := 1; i <= cfg.ConfirmRetries; i++ {
		if !sleepWithContext(ctx, cfg.RetryInterval) {
			return res, attempts
		}
		res = probe(ctx, i)
		attempts++
		if isHealthy(res) {
			return res, attempts
		}
	}
	return res, attempts
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

type hostProbeCaches struct {
	pm2Cache     []Pm2Process
	pm2Err       error
	pm2Loaded    bool
	dockerCache  []DockerContainer
	dockerErr    error
	dockerLoaded bool
	supCache     []SupervisorProc
	supErr       error
	supLoaded    bool
}

func probeWorkbenchItem(
	itemCtx context.Context,
	st *store.Store,
	pool *sshpool.Pool,
	host store.HostMeta,
	it store.WorkbenchItem,
	caches *hostProbeCaches,
) WorkbenchLiveStatus {
	var status WorkbenchLiveStatus
	status.ItemID = it.ID
	switch it.Kind {
	case "systemd":
		unit := strings.TrimSpace(it.Target)
		if unit == "" {
			unit = strings.TrimSpace(it.Title)
		}
		probeCmd := fmt.Sprintf(
			`_u=%s; echo "===ACTIVE==="; systemctl is-active "$_u" 2>&1; echo "===SHOW==="; systemctl show --no-pager -p LoadState,ActiveState,SubState "$_u" 2>&1`,
			sshpool.ShellQuote(unit),
		)
		out, err := pool.Exec(itemCtx, host.ID, "", probeCmd)
		status.Status, status.Detail, status.probeFailed = classifySystemdProbeResult(unit, out, err)
		if status.probeFailed {
			log.Printf("[workbench] systemd probe attention host=%s unit=%q err=%v out=%q", host.Alias, unit, err, strings.TrimSpace(out))
		}
	case "pm2":
		if !caches.pm2Loaded {
			caches.pm2Cache, caches.pm2Err = ListPm2(itemCtx, pool, host.ID)
			caches.pm2Loaded = true
		}
		if caches.pm2Err != nil && len(caches.pm2Cache) == 0 {
			status.Status = "attention"
			status.Detail = i18n.T("services.status.pm2_probe_failed")
		} else {
			found := false
			for _, p := range caches.pm2Cache {
				if p.Name == it.Target {
					found = true
					if p.Status == "online" {
						status.Status = "running"
						status.Detail = i18n.T("services.status.pm2_running", "mem", p.MemMB, "uptime", p.Uptime)
					} else {
						status.Status = "stopped"
						status.Detail = "PM2 " + p.Status
					}
					break
				}
			}
			if !found {
				status.Status = "stopped"
				status.Detail = i18n.T("services.status.pm2_not_found")
			}
		}
	case "docker":
		if !caches.dockerLoaded {
			caches.dockerCache, caches.dockerErr = ListDockerContainers(itemCtx, pool, host.ID)
			caches.dockerLoaded = true
		}
		if caches.dockerErr != nil && len(caches.dockerCache) == 0 {
			status.Status = "attention"
			status.Detail = i18n.T("services.status.docker_probe_failed")
		} else {
			found := false
			for _, c := range caches.dockerCache {
				if c.Name == it.Target || c.ID == it.Target {
					found = true
					if c.State == "running" {
						status.Status = "running"
						status.Detail = c.Status
					} else if c.State == "paused" || c.State == "restarting" {
						status.Status = "attention"
						status.Detail = c.Status
					} else {
						status.Status = "stopped"
						status.Detail = c.Status
					}
					break
				}
			}
			if !found {
				status.Status = "stopped"
				status.Detail = i18n.T("services.status.container_missing")
			}
		}
	case "compose":
		if !caches.dockerLoaded {
			caches.dockerCache, caches.dockerErr = ListDockerContainers(itemCtx, pool, host.ID)
			caches.dockerLoaded = true
		}
		if caches.dockerErr != nil && len(caches.dockerCache) == 0 {
			status.Status = "attention"
			status.Detail = i18n.T("services.status.compose_probe_failed")
		} else {
			projName := it.Title
			if it.Workdir != "" && (projName == "" || strings.Contains(projName, "/")) {
				projName = path.Base(it.Workdir)
			}
			running, total := 0, 0
			for _, c := range caches.dockerCache {
				if c.ComposeProject != "" && (c.ComposeProject == projName || c.ComposeProject == it.Target || c.ComposeProject == path.Base(it.Workdir)) {
					total++
					if c.State == "running" {
						running++
					}
				}
			}
			if total == 0 {
				status.Status = "stopped"
				status.Detail = i18n.T("services.status.compose_not_running")
			} else if running == total {
				status.Status = "running"
				status.Detail = i18n.T("services.status.compose_running", "running", running, "total", total)
			} else if running > 0 {
				status.Status = "attention"
				status.Detail = i18n.T("services.status.compose_partial", "running", running, "total", total)
			} else {
				status.Status = "stopped"
				status.Detail = i18n.T("services.status.compose_stopped", "total", total)
			}
		}
	case "supervisor":
		if !caches.supLoaded {
			caches.supCache, caches.supErr = ListSupervisorProcs(itemCtx, pool, host.ID)
			caches.supLoaded = true
		}
		if caches.supErr != nil && len(caches.supCache) == 0 {
			status.Status = "attention"
			status.Detail = i18n.T("services.status.supervisor_probe_failed")
		} else {
			found := false
			for _, p := range caches.supCache {
				if p.Name == it.Target {
					found = true
					switch p.State {
					case "RUNNING":
						status.Status = "running"
						status.Detail = firstNonEmpty(i18n.T("services.status.supervisor_running", "uptime", p.Uptime), p.Detail)
					case "STOPPED", "EXITED":
						status.Status = "stopped"
						status.Detail = p.State
					default:
						status.Status = "attention"
						status.Detail = p.State + " " + p.Detail
					}
					break
				}
			}
			if !found {
				status.Status = "stopped"
				status.Detail = i18n.T("services.status.supervisor_not_found")
			}
		}
	case "caddy":
		out, err := pool.Exec(itemCtx, host.ID, "", "systemctl is-active caddy 2>/dev/null || (pgrep -x caddy >/dev/null && echo active || echo inactive)")
		if err != nil && strings.TrimSpace(out) == "" {
			status.Status = "attention"
			status.Detail = i18n.T("services.status.caddy_probe_failed")
		} else if strings.TrimSpace(out) == "active" {
			status.Status = "running"
			status.Detail = i18n.T("services.status.caddy_running")
		} else {
			status.Status = "stopped"
			status.Detail = i18n.T("services.status.caddy_stopped")
		}
	case "nginx":
		// nginx -t only checks the config; a stopped nginx with a valid config
		// must not show as running, so check the master process first.
		alive, _ := pool.Exec(itemCtx, host.ID, "", nginxAliveCmd)
		switch strings.TrimSpace(lastNonEmptyLine(alive)) {
		case "inactive":
			status.Status = "stopped"
			status.Detail = i18n.T("services.status.nginx_stopped")
		default:
			ok, _ := TestNginx(itemCtx, pool, host.ID)
			if ok {
				status.Status = "running"
				status.Detail = i18n.T("services.status.nginx_ok")
			} else {
				status.Status = "attention"
				status.Detail = i18n.T("services.status.nginx_warn")
			}
		}
	case "git":
		if repo, ok := st.GetGitRepo(it.Target); ok {
			gs := InspectGitRepo(itemCtx, pool, repo)
			if gs.Error != "" {
				status.Status = "attention"
				status.Detail = i18n.T("services.status.git_probe_failed")
				status.probeFailed = true
			} else if gs.Behind > 0 {
				status.Status = "attention"
				status.Detail = i18n.T("services.status.git_behind", "branch", gs.Branch, "n", gs.Behind)
			} else if !gs.Clean {
				status.Status = "attention"
				status.Detail = i18n.T("services.status.git_dirty", "branch", gs.Branch)
			} else {
				status.Status = "running"
				status.Detail = i18n.T("services.status.git_up_to_date", "branch", gs.Branch)
			}
		} else {
			status.Status = "attention"
			status.Detail = i18n.T("services.status.git_repo_missing")
		}
	case "custom":
		if it.CustomCmds != nil && strings.TrimSpace(it.CustomCmds.StatusCmd) != "" {
			var cerr error
			if host.IsWindows() && it.CustomCmds.ExecEnv == "wsl" {
				_, cerr = pool.ExecWSL(itemCtx, host.ID, it.CustomCmds.WSLDistro, it.Workdir, it.CustomCmds.StatusCmd)
			} else {
				_, cerr = pool.Exec(itemCtx, host.ID, it.Workdir, it.CustomCmds.StatusCmd)
			}
			status.Status, status.Detail = classifyCustomStatus(cerr)
		} else {
			status.Status = "running"
			status.Detail = i18n.T("services.status.custom_no_status_cmd")
		}
	}
	return status
}

// nginxAliveCmd prints "active" when an nginx process runs (systemd unit or
// process name) and "inactive" otherwise. It matches process names only, never
// full command lines, which would match this very command.
const nginxAliveCmd = `if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet nginx 2>/dev/null; then echo active; ` +
	`elif pgrep -x nginx >/dev/null 2>&1; then echo active; ` +
	`elif ps -eo comm= 2>/dev/null | awk '{n=$0; sub(".*/","",n)} n=="nginx"{f=1} END{exit !f}'; then echo active; else echo inactive; fi`

func lastNonEmptyLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}

// classifySystemdProbe parses the combined `systemctl is-active` + `systemctl show` output,
// falling back cleanly across both sources and surfacing actual diagnostics on failure.
func classifySystemdProbe(unit, out string, err error) (string, string) {
	st, detail, _ := classifySystemdProbeResult(unit, out, err)
	return st, detail
}

// classifySystemdProbeResult is classifySystemdProbe that also reports whether the
// result comes from a failed probe rather than a real unit state.
func classifySystemdProbeResult(unit, out string, err error) (string, string, bool) {
	if strings.TrimSpace(unit) == "" {
		return "attention", i18n.T("services.status.unit_empty"), false
	}
	sec := splitMarkerSections(out)
	if showBlock, ok := sec["SHOW"]; ok {
		var loadState, activeState, subState string
		for _, line := range strings.Split(showBlock, "\n") {
			line = strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(line, "LoadState="):
				loadState = strings.TrimSpace(strings.TrimPrefix(line, "LoadState="))
			case strings.HasPrefix(line, "ActiveState="):
				activeState = strings.TrimSpace(strings.TrimPrefix(line, "ActiveState="))
			case strings.HasPrefix(line, "SubState="):
				subState = strings.TrimSpace(strings.TrimPrefix(line, "SubState="))
			}
		}
		if loadState == "not-found" {
			return "attention", i18n.T("services.status.unit_not_found", "unit", unit), false
		}
		switch activeState {
		case "active":
			if subState != "" {
				return "running", fmt.Sprintf("active (%s)", subState), false
			}
			return "running", "active (running)", false
		case "reloading":
			return "running", i18n.T("services.status.reloading"), false
		case "activating":
			return "attention", i18n.T("services.status.activating"), false
		case "deactivating":
			return "attention", i18n.T("services.status.deactivating"), false
		case "failed":
			return "attention", i18n.T("services.status.start_failed"), false
		case "inactive":
			return "stopped", i18n.T("services.status.stopped_state", "state", "inactive"), false
		}
	}

	if activeBlock, ok := sec["ACTIVE"]; ok {
		st, detail, fail := classifySystemdStatusResult(activeBlock, err)
		if fail == systemdProbeOK {
			return st, detail, false
		}
		if msg := firstDiagnosticLine(activeBlock); msg != "" {
			return "attention", i18n.T("services.status.probe_error", "msg", msg), true
		}
	}

	st, detail, fail := classifySystemdStatusResult(out, err)
	if fail == systemdProbeNoOutput {
		if msg := firstDiagnosticLine(sec["SHOW"]); msg != "" {
			return "attention", i18n.T("services.status.probe_error", "msg", msg), true
		}
		if msg := firstDiagnosticLine(out); msg != "" {
			return "attention", i18n.T("services.status.probe_error", "msg", msg), true
		}
	}
	return st, detail, fail != systemdProbeOK
}

func firstDiagnosticLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "===") {
			continue
		}
		runes := []rune(t)
		if len(runes) > 64 {
			return string(runes[:64]) + "…"
		}
		return t
	}
	return ""
}

// systemdProbeFailure tells why classifySystemdStatusResult could not read a unit state.
type systemdProbeFailure int

const (
	systemdProbeOK       systemdProbeFailure = iota // a real unit state was read
	systemdProbeTimeout                             // SSH timeout / transport error
	systemdProbeNoOutput                            // command returned nothing
	systemdProbeError                               // command printed an error
)

// classifySystemdStatus parses `systemctl is-active` output while distinguishing genuine
// stopped units from SSH timeouts / transport errors / stderr error text so probe errors never falsely report "stopped".
func classifySystemdStatus(out string, err error) (string, string) {
	st, detail, _ := classifySystemdStatusResult(out, err)
	return st, detail
}

func classifySystemdStatusResult(out string, err error) (string, string, systemdProbeFailure) {
	state := lastNonEmptyLine(out)
	switch state {
	case "active":
		return "running", "active (running)", systemdProbeOK
	case "reloading":
		return "running", i18n.T("services.status.reloading"), systemdProbeOK
	case "activating":
		return "attention", i18n.T("services.status.activating"), systemdProbeOK
	case "deactivating":
		return "attention", i18n.T("services.status.deactivating"), systemdProbeOK
	case "failed":
		return "attention", i18n.T("services.status.start_failed"), systemdProbeOK
	case "inactive", "dead", "maintenance":
		return "stopped", i18n.T("services.status.stopped_state", "state", state), systemdProbeOK
	}
	if err != nil {
		var sshExit *ssh.ExitError
		var execExit *exec.ExitError
		if !errors.As(err, &sshExit) && !errors.As(err, &execExit) {
			return "attention", i18n.T("services.status.probe_timeout"), systemdProbeTimeout
		}
	}
	if state == "" {
		return "attention", i18n.T("services.status.probe_no_output"), systemdProbeNoOutput
	}
	if msg := firstDiagnosticLine(out); msg != "" {
		return "attention", i18n.T("services.status.probe_error", "msg", msg), systemdProbeError
	}
	return "attention", i18n.T("services.status.probe_error", "msg", state), systemdProbeError
}

// classifyCustomStatus distinguishes a non-zero exit code (process not running) from
// SSH transport / context timeout errors so network jitter never falsely reports "stopped".
func classifyCustomStatus(err error) (string, string) {
	if err == nil {
		return "running", i18n.T("services.status.process_ok")
	}
	var sshExit *ssh.ExitError
	var execExit *exec.ExitError
	if errors.As(err, &sshExit) || errors.As(err, &execExit) {
		return "stopped", i18n.T("services.status.not_running")
	}
	return "attention", i18n.T("services.status.probe_timeout")
}
