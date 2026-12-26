// Package sshconfig reads the user's OpenSSH client config (~/.ssh/config) far
// enough to import hosts: Host blocks, Include, HostName, User, Port,
// IdentityFile and ProxyJump, with OpenSSH's first-value-wins rule.
package sshconfig

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Entry is one concrete host alias with its resolved settings.
type Entry struct {
	Alias         string   `json:"alias"`
	HostName      string   `json:"hostName"`
	User          string   `json:"user"`
	Port          int      `json:"port"`
	IdentityFiles []string `json:"identityFiles"`
	ProxyJump     string   `json:"proxyJump,omitempty"`
	Source        string   `json:"source"` // file the Host line came from
	Line          int      `json:"line"`
}

// Result is the parse output.
type Result struct {
	Entries  []Entry  `json:"entries"`
	Warnings []string `json:"warnings"`
	Files    []string `json:"files"`
}

type block struct {
	patterns []string
	opts     [][2]string // key (lowercase), value, in file order
	source   string
	line     int
	match    bool // Match block (not evaluated)
}

const maxIncludeDepth = 16

// Parse reads configPath (normally ~/.ssh/config). homeDir expands "~".
func Parse(configPath, homeDir string) (Result, error) {
	p := &parser{home: homeDir, sshDir: filepath.Join(homeDir, ".ssh"), seen: map[string]bool{}}
	cur := &block{patterns: []string{"*"}, source: configPath} // options before the first Host apply to all
	p.blocks = append(p.blocks, cur)
	if err := p.parseFile(configPath, 0, &cur); err != nil {
		return Result{}, err
	}
	return p.resolve(), nil
}

type parser struct {
	home, sshDir string
	blocks       []*block
	warnings     []string
	files        []string
	seen         map[string]bool
}

func (p *parser) expand(s string) string {
	if s == "~" {
		return p.home
	}
	if strings.HasPrefix(s, "~/") {
		return filepath.Join(p.home, s[2:])
	}
	return s
}

func (p *parser) parseFile(file string, depth int, cur **block) error {
	if depth > maxIncludeDepth {
		p.warnings = append(p.warnings, "include depth exceeded at "+file)
		return nil
	}
	abs, _ := filepath.Abs(file)
	if p.seen[abs] {
		return nil
	}
	p.seen[abs] = true
	f, err := os.Open(file)
	if err != nil {
		if depth == 0 {
			return err
		}
		p.warnings = append(p.warnings, "cannot read "+file)
		return nil
	}
	defer f.Close()
	p.files = append(p.files, file)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	ln := 0
	for sc.Scan() {
		ln++
		key, args := splitLine(sc.Text())
		if key == "" {
			continue
		}
		switch key {
		case "host":
			*cur = &block{patterns: args, source: file, line: ln}
			p.blocks = append(p.blocks, *cur)
		case "match":
			*cur = &block{source: file, line: ln, match: true}
			p.blocks = append(p.blocks, *cur)
			p.warnings = append(p.warnings, file+":"+strconv.Itoa(ln)+": Match blocks are skipped")
		case "include":
			for _, pat := range args {
				pat = p.expand(pat)
				if !filepath.IsAbs(pat) {
					pat = filepath.Join(p.sshDir, pat)
				}
				matches, _ := filepath.Glob(pat)
				sort.Strings(matches)
				for _, m := range matches {
					// An Include inside a Host block stays scoped to that block in
					// OpenSSH; options in the included file before its own Host
					// line therefore apply to the current block.
					if err := p.parseFile(m, depth+1, cur); err != nil {
						return err
					}
				}
			}
		default:
			if len(args) > 0 {
				(*cur).opts = append((*cur).opts, [2]string{key, strings.Join(args, " ")})
			}
		}
	}
	return sc.Err()
}

// splitLine returns the lowercase keyword and its arguments, handling
// "Key=Value", quotes and comments.
func splitLine(line string) (string, []string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", nil
	}
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return strings.ToLower(line), nil
	}
	key := strings.ToLower(line[:i])
	rest := strings.TrimLeft(line[i:], " \t")
	rest = strings.TrimPrefix(rest, "=")
	rest = strings.TrimSpace(rest)
	var args []string
	var b strings.Builder
	inQ := false
	for _, r := range rest {
		switch {
		case r == '"':
			inQ = !inQ
		case (r == ' ' || r == '\t') && !inQ:
			if b.Len() > 0 {
				args = append(args, b.String())
				b.Reset()
			}
		case r == '#' && !inQ && b.Len() == 0:
			if b.Len() > 0 {
				args = append(args, b.String())
			}
			return key, args
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() > 0 {
		args = append(args, b.String())
	}
	return key, args
}

// matchHost applies OpenSSH Host pattern rules (globs, "!" negation).
func matchHost(patterns []string, alias string) bool {
	ok := false
	for _, pat := range patterns {
		neg := strings.HasPrefix(pat, "!")
		pat = strings.TrimPrefix(pat, "!")
		m, _ := path.Match(strings.ToLower(pat), strings.ToLower(alias))
		if m && neg {
			return false
		}
		if m {
			ok = true
		}
	}
	return ok
}

func isConcrete(pat string) bool {
	return pat != "" && !strings.ContainsAny(pat, "*?!")
}

func (p *parser) resolve() Result {
	res := Result{Warnings: p.warnings, Files: p.files}
	seen := map[string]bool{}
	for _, b := range p.blocks {
		if b.match {
			continue
		}
		for _, alias := range b.patterns {
			if !isConcrete(alias) || seen[alias] {
				continue
			}
			seen[alias] = true
			e := Entry{Alias: alias, Source: b.source, Line: b.line}
			set := map[string]bool{}
			for _, ob := range p.blocks {
				if ob.match || !matchHost(ob.patterns, alias) {
					continue
				}
				for _, kv := range ob.opts {
					k, v := kv[0], kv[1]
					if k == "identityfile" {
						e.IdentityFiles = append(e.IdentityFiles, p.expandTokens(v, alias))
						continue
					}
					if set[k] {
						continue // first obtained value wins
					}
					set[k] = true
					switch k {
					case "hostname":
						e.HostName = strings.ReplaceAll(v, "%h", alias)
					case "user":
						e.User = v
					case "port":
						e.Port, _ = strconv.Atoi(v)
					case "proxyjump":
						if !strings.EqualFold(v, "none") {
							e.ProxyJump = v
						}
					}
				}
			}
			if e.HostName == "" {
				e.HostName = alias
			}
			if e.Port == 0 {
				e.Port = 22
			}
			res.Entries = append(res.Entries, e)
		}
	}
	return res
}

func (p *parser) expandTokens(v, alias string) string {
	v = strings.NewReplacer("%d", p.home, "%h", alias, "%%", "%").Replace(v)
	v = p.expand(v)
	if !filepath.IsAbs(v) {
		v = filepath.Join(p.home, v)
	}
	return v
}

// JumpHop is one ProxyJump element.
type JumpHop struct {
	User, Host string
	Port       int
}

// ParseProxyJump splits "a,user@b:2222" into hops.
func ParseProxyJump(v string) []JumpHop {
	var out []JumpHop
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(strings.TrimPrefix(part, "ssh://"))
		if part == "" {
			continue
		}
		h := JumpHop{}
		if at := strings.LastIndex(part, "@"); at >= 0 {
			h.User, part = part[:at], part[at+1:]
		}
		if strings.HasPrefix(part, "[") {
			if end := strings.Index(part, "]"); end > 0 {
				h.Host = part[1:end]
				if strings.HasPrefix(part[end+1:], ":") {
					h.Port, _ = strconv.Atoi(part[end+2:])
				}
			}
		} else if c := strings.LastIndex(part, ":"); c >= 0 && strings.Count(part, ":") == 1 {
			h.Host = part[:c]
			h.Port, _ = strconv.Atoi(part[c+1:])
		} else {
			h.Host = part
		}
		out = append(out, h)
	}
	return out
}

// DefaultIdentityFiles are the keys OpenSSH tries when none is configured.
func DefaultIdentityFiles(home string) []string {
	d := filepath.Join(home, ".ssh")
	return []string{filepath.Join(d, "id_ed25519"), filepath.Join(d, "id_ecdsa"), filepath.Join(d, "id_rsa")}
}
