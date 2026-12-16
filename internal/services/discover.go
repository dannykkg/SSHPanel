package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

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

type DirScanResult struct {
	Dir     string            `json:"dir"`
	Scripts []ScriptCandidate `json:"scripts"`
	Logs    []string          `json:"logs"`
}

type WorkbenchLiveStatus struct {
	ItemID string `json:"itemId"`
	Status string `json:"status"` // "running" | "stopped" | "attention" | "offline"
	Detail string `json:"detail"`
}

func DiscoverHostServices(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID string) ([]DiscoveredItem, error) {
	var items []DiscoveredItem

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

	meta, _ := st.GetHost(hostID)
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

	for _, r := range st.ListGitRepos(hostID) {
		items = append(items, DiscoveredItem{
			Kind:    "git",
			Label:   r.Name,
			Sub:     r.Path,
			Target:  r.ID,
			Workdir: r.Path,
		})
	}

	if items == nil {
		items = []DiscoveredItem{}
	}
	return items, nil
}

func ListCandidateDirs(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID string) ([]CandidateDir, error) {
	cmd := `for base in /var/www /opt "$HOME"; do
  if [ -d "$base" ]; then
    for d in "$base"/*/; do
      [ -d "$d" ] || continue
      d="${d%/}"
      tag="项目目录"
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
		dirs = append(dirs, CandidateDir{Dir: parts[0], Tag: parts[1]})
	}
	if meta, ok := st.GetHost(hostID); ok {
		for _, bm := range meta.Bookmarks {
			if bm != "/" && !seen[bm] {
				dirs = append(dirs, CandidateDir{Dir: bm, Tag: "收藏目录"})
				seen[bm] = true
			}
		}
	}
	if dirs == nil {
		dirs = []CandidateDir{}
	}
	return dirs, nil
}

func ScanDirScripts(ctx context.Context, pool *sshpool.Pool, hostID, dir string) (DirScanResult, error) {
	res := DirScanResult{
		Dir:     dir,
		Scripts: []ScriptCandidate{},
		Logs:    []string{},
	}
	cmd := `echo "===SH==="; for f in *.sh; do [ -f "$f" ] || continue; has_case=0; grep -qE 'start\)|stop\)' "$f" 2>/dev/null && has_case=1; echo "$f|$has_case"; done; echo "===PKG==="; [ -f package.json ] && cat package.json 2>/dev/null; echo "===ECO==="; ls ecosystem.config.* 2>/dev/null; echo "===PY==="; ls main.py app.py server.py *_main.py 2>/dev/null; echo "===LOGS==="; ls *.log logs/*.log 2>/dev/null | head -n 8`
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
				Label:      name + "（含 start / stop / restart）",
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
	return res, nil
}

// RefreshAllStatus concurrently probes every host so offline hosts never block online ones,
// streaming metrics and per-card live workbench statuses via callbacks.
func RefreshAllStatus(ctx context.Context, st *store.Store, pool *sshpool.Pool, emitMetrics func(sshpool.HostMetrics), emitWb func(WorkbenchLiveStatus)) {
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

			// Give metrics collection its own timeout budget so slow initial dial/handshake
			// never starves subsequent workbench item probes on the same host.
			mctx, mcancel := context.WithTimeout(ctx, 8*time.Second)
			metrics := pool.CollectMetrics(mctx, host.ID)
			mcancel()
			if emitMetrics != nil {
				emitMetrics(metrics)
			}

			items := byHost[host.ID]
			if !metrics.Online {
				for _, it := range items {
					if emitWb != nil {
						emitWb(WorkbenchLiveStatus{ItemID: it.ID, Status: "offline", Detail: "主机离线"})
					}
				}
				return
			}

			// Probe all pinned workbench items on this host with independent per-item timeouts
			var pm2Cache []Pm2Process
			var pm2Err error
			pm2Loaded := false
			for _, it := range items {
				itemCtx, itemCancel := context.WithTimeout(ctx, 6*time.Second)
				var status WorkbenchLiveStatus
				status.ItemID = it.ID
				switch it.Kind {
				case "systemd":
					out, err := pool.Exec(itemCtx, host.ID, "", "systemctl is-active "+sshpool.ShellQuote(it.Target)+" 2>/dev/null")
					status.Status, status.Detail = classifySystemdStatus(out, err)
				case "pm2":
					if !pm2Loaded {
						pm2Cache, pm2Err = ListPm2(itemCtx, pool, host.ID)
						pm2Loaded = true
					}
					if pm2Err != nil && len(pm2Cache) == 0 {
						status.Status = "attention"
						status.Detail = "PM2 状态检测超时或连接异常"
					} else {
						found := false
						for _, p := range pm2Cache {
							if p.Name == it.Target {
								found = true
								if p.Status == "online" {
									status.Status = "running"
									status.Detail = fmt.Sprintf("%d MB · 已运行 %s", p.MemMB, p.Uptime)
								} else {
									status.Status = "stopped"
									status.Detail = "PM2 " + p.Status
								}
								break
							}
						}
						if !found {
							status.Status = "stopped"
							status.Detail = "未在 PM2 列表中找到"
						}
					}
				case "nginx":
					ok, _ := TestNginx(itemCtx, pool, host.ID)
					if ok {
						status.Status = "running"
						status.Detail = "Nginx 配置正常"
					} else {
						status.Status = "attention"
						status.Detail = "nginx -t 存在告警"
					}
				case "git":
					if repo, ok := st.GetGitRepo(it.Target); ok {
						gs := InspectGitRepo(itemCtx, pool, repo)
						if gs.Error != "" {
							status.Status = "attention"
							status.Detail = "仓库检测超时或异常"
						} else if gs.Behind > 0 {
							status.Status = "attention"
							status.Detail = fmt.Sprintf("分支 %s · 落后 %d 个提交", gs.Branch, gs.Behind)
						} else if !gs.Clean {
							status.Status = "attention"
							status.Detail = fmt.Sprintf("分支 %s · 工作区有修改", gs.Branch)
						} else {
							status.Status = "running"
							status.Detail = fmt.Sprintf("分支 %s · 已是最新", gs.Branch)
						}
					} else {
						status.Status = "attention"
						status.Detail = "未找到绑定仓库"
					}
				case "custom":
					if it.CustomCmds != nil && strings.TrimSpace(it.CustomCmds.StatusCmd) != "" {
						_, cerr := pool.Exec(itemCtx, host.ID, it.Workdir, it.CustomCmds.StatusCmd)
						status.Status, status.Detail = classifyCustomStatus(cerr)
					} else {
						status.Status = "running"
						status.Detail = "已挂载（未配置状态检测命令）"
					}
				}
				itemCancel()
				if emitWb != nil {
					emitWb(status)
				}
			}
		}(h)
	}
	wg.Wait()
}

func lastNonEmptyLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}

// classifySystemdStatus parses `systemctl is-active` output while distinguishing genuine
// stopped units from SSH timeouts / transport errors so transient probe errors never falsely report "stopped".
func classifySystemdStatus(out string, err error) (string, string) {
	state := lastNonEmptyLine(out)
	switch state {
	case "active":
		return "running", "active (running)"
	case "reloading":
		return "running", "正在重载 (reloading)"
	case "activating":
		return "attention", "正在启动 (activating)"
	case "deactivating":
		return "attention", "正在停止 (deactivating)"
	case "failed":
		return "attention", "启动失败"
	case "inactive":
		return "stopped", "已停止 (inactive)"
	}
	if err != nil {
		var exitErr *ssh.ExitError
		if !errors.As(err, &exitErr) {
			return "attention", "状态检测超时或连接异常"
		}
	}
	if state == "" {
		return "attention", "状态检测无返回"
	}
	return "stopped", "已停止 (" + state + ")"
}

// classifyCustomStatus distinguishes a non-zero exit code (process not running) from
// SSH transport / context timeout errors so network jitter never falsely reports "stopped".
func classifyCustomStatus(err error) (string, string) {
	if err == nil {
		return "running", "进程检测正常"
	}
	var exitErr *ssh.ExitError
	if errors.As(err, &exitErr) {
		return "stopped", "未运行"
	}
	return "attention", "状态检测超时或连接异常"
}
