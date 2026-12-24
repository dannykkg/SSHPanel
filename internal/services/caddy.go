package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path"
	"strings"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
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

	actOut, _ := pool.Exec(ctx, hostID, "", "(systemctl is-active --quiet caddy 2>/dev/null || pgrep -x caddy >/dev/null 2>&1) && echo active || echo inactive")
	doc.Running = strings.TrimSpace(actOut) == "active"

	pathOut, _ := pool.Exec(ctx, hostID, "", `for p in /opt/homebrew/etc/Caddyfile /usr/local/etc/Caddyfile /etc/caddy/Caddyfile /etc/Caddyfile; do if [ -f "$p" ]; then echo "$p"; break; fi; done`)
	cfgPath := strings.TrimSpace(pathOut)
	if cfgPath == "" {
		cfgPath = "/etc/caddy/Caddyfile"
	}
	doc.Path = cfgPath

	raw, err := pool.ReadTextFile(ctx, hostID, cfgPath)
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "no such file") || strings.Contains(low, "not exist") {
			raw = ""
		} else {
			// Escalate via sudo if readable only by root/caddy; NEVER silently return empty on ErrSudoPasswordRequired or read error!
			sout, serr := pool.ExecSudo(ctx, hostID, "", fmt.Sprintf(`if [ ! -e %s ]; then printf '__SP_ENOENT__'; else cat -- %s; fi`, sshpool.ShellQuote(cfgPath), sshpool.ShellQuote(cfgPath)))
			if serr != nil {
				return doc, serr
			}
			if sout == "__SP_ENOENT__" {
				raw = ""
			} else {
				raw = sout
			}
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
				doc.Reason = i18n.T("services.caddy.reason_global")
				depth += strings.Count(trimmed, "{") - strings.Count(trimmed, "}")
				continue
			}
			if strings.HasPrefix(trimmed, "(") {
				doc.CanStruct = false
				doc.Reason = i18n.T("services.caddy.reason_snippet")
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
						if cur.Root == "" {
							cur.Root = strings.Join(fields[1:], " ")
						} else {
							cur.RawDirectives = append(cur.RawDirectives, trimmed)
						}
					case "file_server":
						if len(fields) == 1 && !cur.FileServer {
							cur.FileServer = true
						} else {
							cur.RawDirectives = append(cur.RawDirectives, trimmed)
						}
					case "encode":
						if cur.Encode == "" {
							cur.Encode = strings.Join(fields[1:], " ")
						} else {
							cur.RawDirectives = append(cur.RawDirectives, trimmed)
						}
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
		doc.Reason = i18n.T("services.caddy.reason_braces")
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
	return true, firstNonEmpty(strings.TrimSpace(out), i18n.T("services.caddy.validate_ok")), nil
}

func SaveAndReloadCaddy(ctx context.Context, pool *sshpool.Pool, hostID, cfgPath, content string, doReload bool) (NginxSaveResult, error) {
	if strings.TrimSpace(cfgPath) == "" {
		return NginxSaveResult{}, apperr.New("services.caddyfile_path_required", "Caddyfile path is required")
	}
	ok, msg, err := ValidateCaddyfile(ctx, pool, hostID, cfgPath, content)
	if err != nil {
		return NginxSaveResult{OK: false, Output: err.Error()}, err
	}
	if !ok {
		return NginxSaveResult{OK: false, Output: msg}, apperr.New("services.caddy_validate_failed", "Caddyfile validation failed: {detail}", "detail", msg)
	}

	rnd := make([]byte, 6)
	_, _ = rand.Read(rnd)
	randHex := hex.EncodeToString(rnd)
	bakPath := fmt.Sprintf("/tmp/.sshpanel_caddy_%s.bak", randHex)
	writeCmd := BuildAtomicWriteCommand(cfgPath, bakPath, randHex)
	out, err := pool.ExecSudoWithStdin(ctx, hostID, "", writeCmd+" 2>&1", []byte(content))
	if err != nil {
		return NginxSaveResult{OK: false, Output: strings.TrimSpace(out)}, err
	}
	if !doReload {
		_, _ = pool.ExecSudo(ctx, hostID, "", "rm -f "+sshpool.ShellQuote(bakPath))
		return NginxSaveResult{OK: true, Output: i18n.T("services.caddy.saved")}, nil
	}

	reloadCmd := fmt.Sprintf(
		`systemctl reload caddy 2>&1 || caddy reload --config %s --adapter caddyfile 2>&1`,
		sshpool.ShellQuote(cfgPath),
	)
	rout, rerr := pool.ExecSudo(ctx, hostID, "", reloadCmd)
	if rerr != nil {
		// Auto rollback on reload failure, preserving symlinks
		rbCmd := buildRollbackCommand(cfgPath, bakPath)
		if _, rbErr := pool.ExecSudo(ctx, hostID, "", rbCmd); rbErr == nil {
			return NginxSaveResult{OK: false, RolledBack: true, Output: strings.TrimSpace(rout)}, apperr.New("services.caddy_reload_failed_rolled_back", "Caddy reload failed (original config restored): {detail}", "detail", firstNonEmpty(strings.TrimSpace(rout), rerr.Error()))
		}
		return NginxSaveResult{OK: false, RolledBack: false, Output: strings.TrimSpace(rout)}, apperr.New("services.caddy_reload_failed", "Caddy reload failed and the rollback also failed (backup at {backup}): {detail}", "backup", bakPath, "detail", firstNonEmpty(strings.TrimSpace(rout), rerr.Error()))
	}
	_, _ = pool.ExecSudo(ctx, hostID, "", "rm -f "+sshpool.ShellQuote(bakPath))
	return NginxSaveResult{OK: true, Reloaded: true, Output: firstNonEmpty(strings.TrimSpace(rout), i18n.T("services.caddy.reloaded"))}, nil
}

func ReloadCaddy(ctx context.Context, pool *sshpool.Pool, hostID, cfgPath string) (string, error) {
	if cfgPath == "" {
		cfgPath = "/etc/caddy/Caddyfile"
	}
	out, err := pool.ExecSudo(ctx, hostID, "", fmt.Sprintf(`systemctl reload caddy 2>&1 || caddy reload --config %s --adapter caddyfile 2>&1`, sshpool.ShellQuote(cfgPath)))
	return strings.TrimSpace(out), err
}
