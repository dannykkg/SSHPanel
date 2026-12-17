package services

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"sshpanel/internal/sshpool"
)

type CaddySiteBlock struct {
	ID         string   `json:"id"`
	Addresses  []string `json:"addresses"`
	Upstreams  []string `json:"upstreams,omitempty"`
	Root       string   `json:"root,omitempty"`
	FileServer bool     `json:"fileServer,omitempty"`
	Encode     string   `json:"encode,omitempty"`
	RawDirectives []string `json:"rawDirectives"`
}

type CaddyDoc struct {
	Path      string           `json:"path"`
	Raw       string           `json:"raw"`
	Blocks    []CaddySiteBlock `json:"blocks"`
	CanStruct bool             `json:"canStruct"`
	Reason    string           `json:"reason,omitempty"`
	Installed bool             `json:"installed"`
	Running   bool             `json:"running"`
	Version   string           `json:"version,omitempty"`
}

func DetectCaddy(ctx context.Context, pool *sshpool.Pool, hostID string) (CaddyDoc, error) {
	doc := CaddyDoc{Blocks: []CaddySiteBlock{}}
	verOut, verErr := pool.Exec(ctx, hostID, "", "caddy version 2>&1")
	if verErr != nil && strings.Contains(strings.ToLower(verOut), "command not found") {
		return doc, nil
	}
	doc.Installed = true
	doc.Version = strings.TrimSpace(strings.Split(verOut, "\n")[0])

	actOut, _ := pool.Exec(ctx, hostID, "", "systemctl is-active caddy 2>/dev/null || pgrep -x caddy >/dev/null && echo active || echo inactive")
	doc.Running = strings.TrimSpace(actOut) == "active"

	pathOut, _ := pool.Exec(ctx, hostID, "", `for p in /opt/homebrew/etc/Caddyfile /usr/local/etc/Caddyfile /etc/caddy/Caddyfile /etc/Caddyfile; do if [ -f "$p" ]; then echo "$p"; break; fi; done`)
	cfgPath := strings.TrimSpace(pathOut)
	if cfgPath == "" {
		cfgPath = "/etc/caddy/Caddyfile"
	}
	doc.Path = cfgPath

	raw, err := pool.ReadTextFile(ctx, hostID, cfgPath)
	if err != nil {
		// Try sudo cat if readable only by root/caddy
		sout, serr := pool.ExecSudo(ctx, hostID, "", "cat "+sshpool.ShellQuote(cfgPath)+" 2>&1")
		if serr == nil {
			raw = sout
		} else {
			doc.Raw = ""
			return doc, nil
		}
	}
	parsed := ParseCaddyfile(cfgPath, raw)
	parsed.Installed = doc.Installed
	parsed.Running = doc.Running
	parsed.Version = doc.Version
	return parsed, nil
}

func ParseCaddyfile(filePath, raw string) CaddyDoc {
	doc := CaddyDoc{
		Path:      filePath,
		Raw:       raw,
		Blocks:    []CaddySiteBlock{},
		CanStruct: true,
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	depth := 0
	var cur *CaddySiteBlock
	idx := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if depth == 0 {
			if strings.HasPrefix(trimmed, "{") {
				// Global options block -> safer to edit in raw mode if non-trivial
				doc.CanStruct = false
				doc.Reason = "包含全局选项块 { ... }，建议在源码模式中编辑"
				depth += strings.Count(trimmed, "{") - strings.Count(trimmed, "}")
				continue
			}
			if strings.HasPrefix(trimmed, "(") {
				doc.CanStruct = false
				doc.Reason = "包含命名片段 (snippet)，建议在源码模式中编辑"
			}
			if strings.HasSuffix(trimmed, "{") {
				header := strings.TrimSpace(strings.TrimSuffix(trimmed, "{"))
				addrs := []string{}
				for _, a := range strings.Split(header, ",") {
					for _, f := range strings.Fields(a) {
						if f != "" {
							addrs = append(addrs, f)
						}
					}
				}
				idx++
				cur = &CaddySiteBlock{
					ID:            fmt.Sprintf("caddy-%d", idx),
					Addresses:     addrs,
					RawDirectives: []string{},
				}
				depth = 1
			}
			continue
		}

		openCnt := strings.Count(trimmed, "{")
		closeCnt := strings.Count(trimmed, "}")
		if depth == 1 && trimmed == "}" {
			if cur != nil {
				doc.Blocks = append(doc.Blocks, *cur)
				cur = nil
			}
			depth = 0
			continue
		}
		depth += openCnt - closeCnt
		if cur != nil {
			if depth == 1 && openCnt == 0 && closeCnt == 0 {
				fields := strings.Fields(trimmed)
				if len(fields) > 0 {
					switch fields[0] {
					case "reverse_proxy":
						if len(fields) > 1 {
							cur.Upstreams = append(cur.Upstreams, strings.Join(fields[1:], " "))
						}
					case "root":
						cur.Root = strings.Join(fields[1:], " ")
					case "file_server":
						cur.FileServer = true
					case "encode":
						cur.Encode = strings.Join(fields[1:], " ")
					default:
						cur.RawDirectives = append(cur.RawDirectives, trimmed)
					}
				}
			} else {
				// Nested block inside site block (e.g. handle /api/* { ... }) -> keep raw directive line
				cur.RawDirectives = append(cur.RawDirectives, trimmed)
				if depth <= 0 {
					doc.Blocks = append(doc.Blocks, *cur)
					cur = nil
					depth = 0
				}
			}
		}
	}
	if depth != 0 {
		doc.CanStruct = false
		doc.Reason = "花括号未完全配对，已切换为源码模式"
	}
	return doc
}

func CompileCaddyBlocks(blocks []CaddySiteBlock) string {
	var b strings.Builder
	for i, blk := range blocks {
		if i > 0 {
			b.WriteByte('\n')
		}
		addrs := strings.Join(blk.Addresses, ", ")
		if strings.TrimSpace(addrs) == "" {
			continue
		}
		b.WriteString(addrs + " {\n")
		if blk.Encode != "" {
			b.WriteString("\tencode " + blk.Encode + "\n")
		}
		if blk.Root != "" {
			b.WriteString("\troot " + blk.Root + "\n")
		}
		if blk.FileServer {
			b.WriteString("\tfile_server\n")
		}
		for _, u := range blk.Upstreams {
			if strings.TrimSpace(u) != "" {
				b.WriteString("\treverse_proxy " + strings.TrimSpace(u) + "\n")
			}
		}
		for _, d := range blk.RawDirectives {
			if strings.TrimSpace(d) != "" {
				b.WriteString("\t" + d + "\n")
			}
		}
		b.WriteString("}\n")
	}
	return b.String()
}

func ValidateCaddyfile(ctx context.Context, pool *sshpool.Pool, hostID, cfgPath, content string) (bool, string, error) {
	dir := path.Dir(cfgPath)
	if dir == "" || dir == "." {
		dir = "/etc/caddy"
	}
	cmd := fmt.Sprintf(
		`tmp="$(mktemp /tmp/.sp_caddy_XXXXXX)"; trap 'rm -f "$tmp"' EXIT; cat > "$tmp"; cd %s 2>/dev/null || true; caddy validate --config "$tmp" --adapter caddyfile 2>&1`,
		sshpool.ShellQuote(dir),
	)
	out, err := pool.ExecWithStdin(ctx, hostID, "", cmd, []byte(content))
	if err != nil {
		return false, firstNonEmpty(strings.TrimSpace(out), err.Error()), nil
	}
	return true, firstNonEmpty(strings.TrimSpace(out), "Caddyfile 校验通过"), nil
}

func SaveAndReloadCaddy(ctx context.Context, pool *sshpool.Pool, hostID, cfgPath, content string, doReload bool) (NginxSaveResult, error) {
	if strings.TrimSpace(cfgPath) == "" {
		return NginxSaveResult{}, errors.New("Caddyfile 路径不能为空")
	}
	ok, msg, err := ValidateCaddyfile(ctx, pool, hostID, cfgPath, content)
	if err != nil {
		return NginxSaveResult{OK: false, Output: err.Error()}, err
	}
	if !ok {
		return NginxSaveResult{OK: false, Output: msg}, errors.New("Caddyfile 语法校验失败: " + msg)
	}

	bakPath := fmt.Sprintf("/tmp/.sshpanel_caddy_%d.bak", 1)
	writeCmd := fmt.Sprintf(
		`set -e; target=%s; bak=%s; if [ -f "$target" ]; then cp -a "$target" "$bak"; fi; tmp="$target.sshpanel.tmp.$$"; cat > "$tmp"; mv "$tmp" "$target"`,
		sshpool.ShellQuote(cfgPath),
		sshpool.ShellQuote(bakPath),
	)
	out, err := pool.ExecSudoWithStdin(ctx, hostID, "", writeCmd+" 2>&1", []byte(content))
	if err != nil {
		return NginxSaveResult{OK: false, Output: strings.TrimSpace(out)}, err
	}
	if !doReload {
		return NginxSaveResult{OK: true, Output: "已校验并保存 Caddyfile"}, nil
	}

	reloadCmd := fmt.Sprintf(
		`systemctl reload caddy 2>&1 || caddy reload --config %s --adapter caddyfile 2>&1`,
		sshpool.ShellQuote(cfgPath),
	)
	rout, rerr := pool.ExecSudo(ctx, hostID, "", reloadCmd)
	if rerr != nil {
		// Auto rollback on reload failure
		_, _ = pool.ExecSudo(ctx, hostID, "", fmt.Sprintf(`if [ -f %s ]; then cp -a %s %s; fi`, sshpool.ShellQuote(bakPath), sshpool.ShellQuote(bakPath), sshpool.ShellQuote(cfgPath)))
		return NginxSaveResult{OK: false, Output: strings.TrimSpace(rout)}, fmt.Errorf("Caddy 重载失败（已自动回滚原配置）: %s", firstNonEmpty(strings.TrimSpace(rout), rerr.Error()))
	}
	return NginxSaveResult{OK: true, Output: firstNonEmpty(strings.TrimSpace(rout), "Caddy 配置已校验并平滑重载")}, nil
}

func ReloadCaddy(ctx context.Context, pool *sshpool.Pool, hostID, cfgPath string) (string, error) {
	if cfgPath == "" {
		cfgPath = "/etc/caddy/Caddyfile"
	}
	out, err := pool.ExecSudo(ctx, hostID, "", fmt.Sprintf(`systemctl reload caddy 2>&1 || caddy reload --config %s --adapter caddyfile 2>&1`, sshpool.ShellQuote(cfgPath)))
	return strings.TrimSpace(out), err
}
