package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strings"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
)

var (
	validDirectiveKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,42}$`)
	knownBlockKeywords  = map[string]bool{
		"events": true, "http": true, "stream": true, "mail": true,
		"server": true, "location": true, "upstream": true,
		"map": true, "geo": true, "types": true, "if": true, "limit_except": true,
	}
	proseStopWords = map[string]bool{
		"the": true, "this": true, "that": true, "note": true, "see": true,
		"for": true, "example": true, "pass": true, "change": true, "default": true,
	}
)

type NginxConfSummary struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Domain string `json:"domain"`
	Blocks int    `json:"blocks"`
}

// NginxNode represents a recursive AST node inside any nginx config file:
// - kind == "directive": single/multi-line directive (enabled or commented-out disabled)
// - kind == "block": container block (main / events / http / stream / upstream / server / location / etc.)
// - kind == "comment": pure human explanatory comment preserved verbatim
type NginxNode struct {
	ID              string      `json:"id"`
	Kind            string      `json:"kind"` // "directive" | "block" | "comment"
	Key             string      `json:"key,omitempty"`
	Args            string      `json:"args,omitempty"`
	Value           string      `json:"value,omitempty"`
	RawBody         string      `json:"rawBody,omitempty"`
	Title           string      `json:"title,omitempty"`
	Enabled         bool        `json:"enabled"`
	TrailingComment string      `json:"trailingComment,omitempty"`
	Children        []NginxNode `json:"children,omitempty"`
}

type NginxDoc struct {
	Path           string `json:"path"`
	Name           string `json:"name"`
	Domain         string `json:"domain"`
	FallbackRaw    bool   `json:"fallbackRaw"`
	FallbackReason string `json:"fallbackReason,omitempty"`
	// FallbackReasonInfo carries the coded error behind FallbackReason.
	FallbackReasonInfo *apperr.Payload `json:"fallbackReasonInfo,omitempty"`
	Raw                string          `json:"raw"`
	Nodes              []NginxNode     `json:"nodes"`
}

type NginxSaveResult struct {
	OK         bool   `json:"ok"`
	RolledBack bool   `json:"rolledBack"`
	Reloaded   bool   `json:"reloaded"`
	Output     string `json:"output"`
}

type idCounter struct {
	n int
}

func (c *idCounter) next(prefix string) string {
	c.n++
	return fmt.Sprintf("%s-%d", prefix, c.n)
}

// ParseNginxSource parses any nginx config (both main nginx.conf with main/events/http/server
// and conf.d/*.conf site configs) into a lossless hierarchical tree, recognizing commented-out
// directives (`#error_log ...;`) and commented-out blocks (`#server { ... }`) as disabled nodes.
func ParseNginxSource(filePath, src string) NginxDoc {
	doc := NginxDoc{
		Path:  filePath,
		Name:  path.Base(filePath),
		Raw:   src,
		Nodes: []NginxNode{},
	}

	if err := validateNginxBraces(src); err != nil {
		doc.FallbackRaw = true
		doc.FallbackReason, doc.FallbackReasonInfo = err.Error(), apperr.ToPayload(err)
		return doc
	}

	counter := &idCounter{}
	rawNodes := parseNodeList(src, counter)

	// Group top-level non-block directives into a clean "全局配置 (main)" card when present
	var topDirectives []NginxNode
	var structured []NginxNode
	flushTopDirectives := func() {
		if len(topDirectives) == 0 {
			return
		}
		hasAnyDir := false
		for _, n := range topDirectives {
			if n.Kind == "directive" {
				hasAnyDir = true
				break
			}
		}
		if hasAnyDir {
			structured = append(structured, NginxNode{
				ID:       counter.next("blk"),
				Kind:     "block",
				Key:      "main",
				Title:    i18n.T("services.nginx.block_main"),
				Enabled:  true,
				Children: topDirectives,
			})
		} else {
			structured = append(structured, topDirectives...)
		}
		topDirectives = nil
	}

	for _, node := range rawNodes {
		if node.Kind == "block" {
			flushTopDirectives()
			structured = append(structured, node)
		} else {
			topDirectives = append(topDirectives, node)
		}
	}
	flushTopDirectives()

	doc.Nodes = structured
	doc.Domain = findFirstDomain(structured)
	if doc.Domain == "" {
		doc.Domain = strings.TrimSuffix(doc.Name, ".conf")
	}
	return doc
}

func CompileNginxDoc(doc NginxDoc) string {
	if doc.FallbackRaw {
		return doc.Raw
	}
	if len(doc.Nodes) == 0 {
		return ""
	}
	var out []string
	for _, n := range doc.Nodes {
		if n.Kind == "block" && n.Key == "main" {
			// Virtual top-level main wrapper compiles directly at indent 0 without outer braces
			var lines []string
			for _, child := range n.Children {
				lines = append(lines, compileNode(child, 0, !n.Enabled))
			}
			out = append(out, strings.Join(lines, "\n"))
		} else {
			out = append(out, compileNode(n, 0, false))
		}
	}
	res := strings.Join(out, "\n\n")
	if !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	return res
}

func compileNode(n NginxNode, indent int, forceDisabled bool) string {
	pad := strings.Repeat(" ", indent)
	disabled := forceDisabled || !n.Enabled

	switch n.Kind {
	case "comment":
		text := strings.TrimSpace(n.Value)
		if !strings.HasPrefix(text, "#") {
			text = "# " + text
		}
		return pad + text

	case "directive":
		prefix := pad
		if disabled {
			prefix = pad + "# "
		}
		val := strings.TrimSpace(n.Value)
		var stmt string
		if val == "" {
			stmt = n.Key + ";"
		} else {
			stmt = n.Key + " " + val + ";"
		}
		if n.TrailingComment != "" {
			stmt += " " + n.TrailingComment
		}
		lines := strings.Split(stmt, "\n")
		for i := range lines {
			if i == 0 {
				lines[i] = prefix + lines[i]
			} else {
				lines[i] = prefix + strings.TrimLeft(lines[i], " \t")
			}
		}
		return strings.Join(lines, "\n")

	case "block":
		header := n.Key
		if strings.TrimSpace(n.Args) != "" {
			header += " " + strings.TrimSpace(n.Args)
		}
		var sb strings.Builder
		if n.RawBody != "" {
			if disabled {
				sb.WriteString(pad + "# " + header + " {")
				for _, line := range strings.Split(n.RawBody, "\n") {
					if strings.TrimSpace(line) == "" {
						sb.WriteString("\n" + pad + "#")
					} else {
						sb.WriteString("\n" + pad + "# " + strings.TrimPrefix(line, pad))
					}
				}
				sb.WriteString("\n" + pad + "# }")
				return sb.String()
			}
			sb.WriteString(pad + header + " {" + n.RawBody + "}")
			return sb.String()
		}

		if disabled {
			sb.WriteString(pad + "# " + header + " {\n")
			for _, child := range n.Children {
				rendered := compileNode(child, indent+4, false)
				for _, line := range strings.Split(rendered, "\n") {
					if strings.TrimSpace(line) == "" {
						sb.WriteString(pad + "#\n")
					} else {
						// Prefix each inner line with "# " preserving relative indentation
						trimmedPad := strings.TrimPrefix(line, pad)
						sb.WriteString(pad + "# " + trimmedPad + "\n")
					}
				}
			}
			sb.WriteString(pad + "# }")
			return sb.String()
		}

		sb.WriteString(pad + header + " {\n")
		for i, child := range n.Children {
			if i > 0 && child.Kind == "block" {
				sb.WriteString("\n")
			}
			sb.WriteString(compileNode(child, indent+4, false) + "\n")
		}
		sb.WriteString(pad + "}")
		return sb.String()
	}
	return ""
}

func parseNodeList(src string, counter *idCounter) []NginxNode {
	var nodes []NginxNode
	i := 0
	n := len(src)

	for i < n {
		// Skip whitespace
		for i < n && (src[i] == ' ' || src[i] == '\t' || src[i] == '\r' || src[i] == '\n') {
			i++
		}
		if i >= n {
			break
		}

		// Comment line(s): check for commented-out block, commented-out directive, or plain comment
		if src[i] == '#' {
			node, nextIdx := parseCommentSequence(src, i, counter)
			if node != nil {
				nodes = append(nodes, *node)
			}
			i = nextIdx
			continue
		}

		// Active statement: either block (`key [args] { ... }`) or directive (`key [value];`)
		stmtEnd, isBlock, openBrace := scanNextStatement(src, i)
		if isBlock && openBrace > i {
			header := strings.TrimSpace(src[i:openBrace])
			body := src[openBrace+1 : stmtEnd-1]
			key, args := splitKeyArgs(header)
			// Preserve embedded Lua / script blocks verbatim without parsing their body as Nginx directives.
			if strings.HasSuffix(key, "_by_lua_block") || key == "lua_block" {
				nodes = append(nodes, NginxNode{
					ID:      counter.next("blk"),
					Kind:    "block",
					Key:     key,
					Args:    args,
					RawBody: body,
					Title:   makeBlockTitle(key, args, nil),
					Enabled: true,
				})
				i = stmtEnd
				continue
			}
			children := parseNodeList(body, counter)
			nodes = append(nodes, NginxNode{
				ID:       counter.next("blk"),
				Kind:     "block",
				Key:      key,
				Args:     args,
				Title:    makeBlockTitle(key, args, children),
				Enabled:  true,
				Children: children,
			})
			i = stmtEnd
			continue
		}

		rawStmt := strings.TrimSpace(src[i:stmtEnd])
		// Check trailing inline comment on same line after ';'
		trailing := ""
		j := stmtEnd
		for j < n && (src[j] == ' ' || src[j] == '\t') {
			j++
		}
		if j < n && src[j] == '#' {
			cEnd := j
			for cEnd < n && src[cEnd] != '\n' {
				cEnd++
			}
			trailing = strings.TrimSpace(src[j:cEnd])
			stmtEnd = cEnd
		}

		cleanStmt := strings.TrimSpace(strings.TrimSuffix(rawStmt, ";"))
		key, val := splitKeyArgs(cleanStmt)
		if key != "" {
			nodes = append(nodes, NginxNode{
				ID:              counter.next("dir"),
				Kind:            "directive",
				Key:             key,
				Value:           dedentMultilineValue(val),
				Enabled:         true,
				TrailingComment: trailing,
			})
		}
		i = stmtEnd
	}
	return nodes
}

func parseCommentSequence(src string, start int, counter *idCounter) (*NginxNode, int) {
	n := len(src)
	lineEnd := start
	for lineEnd < n && src[lineEnd] != '\n' {
		lineEnd++
	}
	rawLine := strings.TrimSpace(src[start:lineEnd])
	nextPos := lineEnd
	if nextPos < n && src[nextPos] == '\n' {
		nextPos++
	}

	// Skip decorative empty '#' lines cleanly
	uncommented := stripSingleHash(rawLine)
	if uncommented == "" {
		return nil, nextPos
	}

	// Legacy sshpanel off marker compatibility
	if strings.HasPrefix(rawLine, "# [sshpanel:block:off:") {
		return nil, nextPos
	}
	if strings.HasPrefix(rawLine, "# [sshpanel:off] ") {
		uncommented = strings.TrimSpace(strings.TrimPrefix(rawLine, "# [sshpanel:off] "))
	}

	// 1. Check for commented-out block (`#server {`, `#location ~ \.php$ {`, `#upstream foo {`, etc.)
	if isCommentedBlockStart(uncommented) {
		if blkNode, endIdx, ok := tryParseCommentedBlock(src, start, counter); ok {
			return &blkNode, endIdx
		}
	}

	// 2. Check for commented-out single-line directive (`#error_log logs/error.log;`, `#gzip on;`, `#pid logs/nginx.pid;`)
	if key, val, ok := tryParseDirectiveText(uncommented); ok {
		return &NginxNode{
			ID:      counter.next("dir"),
			Kind:    "directive",
			Key:     key,
			Value:   val,
			Enabled: false,
		}, nextPos
	}

	// 3. Check for commented-out multi-line directive (e.g. `#log_format main '...'` ending with `;` on a following `#` line)
	if firstTok, _ := splitKeyArgs(uncommented); validDirectiveKeyRe.MatchString(firstTok) && !proseStopWords[firstTok] && !hasUnquotedBrace(uncommented) {
		if multiNode, endIdx, ok := tryParseCommentedMultilineDirective(src, start, counter); ok {
			return &multiNode, endIdx
		}
	}

	// 4. Plain human explanatory comment — preserve verbatim!
	return &NginxNode{
		ID:      counter.next("cmt"),
		Kind:    "comment",
		Value:   rawLine,
		Enabled: true,
	}, nextPos
}

func stripSingleHash(line string) string {
	s := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(s, "#") {
		return s
	}
	s = strings.TrimPrefix(s, "#")
	if strings.HasPrefix(s, " ") {
		s = s[1:]
	}
	return strings.TrimSpace(s)
}

func stripOneCommentPrefixKeepIndent(line string) (string, bool) {
	s := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(s, "#") {
		return "", false
	}
	s = strings.TrimPrefix(s, "#")
	if strings.HasPrefix(s, " ") {
		s = s[1:]
	}
	return s, true
}

func isCommentedBlockStart(uncommented string) bool {
	if !strings.HasSuffix(uncommented, "{") {
		return false
	}
	header := strings.TrimSpace(strings.TrimSuffix(uncommented, "{"))
	key, _ := splitKeyArgs(header)
	return knownBlockKeywords[key]
}

func tryParseCommentedBlock(src string, start int, counter *idCounter) (NginxNode, int, bool) {
	n := len(src)
	pos := start
	var uncommentedLines []string
	depth := 0
	started := false

	for pos < n {
		lineEnd := pos
		for lineEnd < n && src[lineEnd] != '\n' {
			lineEnd++
		}
		raw := src[pos:lineEnd]
		nextPos := lineEnd
		if nextPos < n && src[nextPos] == '\n' {
			nextPos++
		}

		// Strip one leading '#' layer
		inner, isHash := stripOneCommentPrefixKeepIndent(raw)
		if !isHash {
			return NginxNode{}, start, false
		}
		uncommentedLines = append(uncommentedLines, inner)

		// Update brace balance on this uncommented line (ignoring quotes & nested '#')
		dDelta, ok := lineBraceDelta(inner)
		if !ok {
			return NginxNode{}, start, false
		}
		depth += dDelta
		if depth > 0 {
			started = true
		}
		pos = nextPos
		if started && depth == 0 {
			joined := strings.Join(uncommentedLines, "\n")
			if err := validateNginxBraces(joined); err != nil {
				return NginxNode{}, start, false
			}
			parsed := parseNodeList(joined, counter)
			if len(parsed) == 1 && parsed[0].Kind == "block" {
				blk := parsed[0]
				blk.Enabled = false
				return blk, pos, true
			}
			return NginxNode{}, start, false
		}
		if depth < 0 || len(uncommentedLines) > 120 {
			return NginxNode{}, start, false
		}
	}
	return NginxNode{}, start, false
}

func tryParseCommentedMultilineDirective(src string, start int, counter *idCounter) (NginxNode, int, bool) {
	n := len(src)
	pos := start
	var lines []string
	for pos < n && len(lines) < 12 {
		lineEnd := pos
		for lineEnd < n && src[lineEnd] != '\n' {
			lineEnd++
		}
		raw := src[pos:lineEnd]
		nextPos := lineEnd
		if nextPos < n && src[nextPos] == '\n' {
			nextPos++
		}
		inner, ok := stripOneCommentPrefixKeepIndent(raw)
		if !ok {
			return NginxNode{}, start, false
		}
		trimInner := strings.TrimSpace(inner)
		if trimInner == "" || hasUnquotedBrace(trimInner) {
			return NginxNode{}, start, false
		}
		lines = append(lines, trimInner)
		pos = nextPos
		if strings.HasSuffix(trimInner, ";") {
			joined := strings.Join(lines, "\n")
			if key, val, ok := tryParseDirectiveText(joined); ok {
				return NginxNode{
					ID:      counter.next("dir"),
					Kind:    "directive",
					Key:     key,
					Value:   val,
					Enabled: false,
				}, pos, true
			}
			return NginxNode{}, start, false
		}
	}
	return NginxNode{}, start, false
}

func tryParseDirectiveText(text string) (string, string, bool) {
	trim := strings.TrimSpace(text)
	if !strings.HasSuffix(trim, ";") {
		return "", "", false
	}
	body := strings.TrimSpace(strings.TrimSuffix(trim, ";"))
	if body == "" {
		return "", "", false
	}
	key, val := splitKeyArgs(body)
	if !validDirectiveKeyRe.MatchString(key) || proseStopWords[key] || knownBlockKeywords[key] {
		return "", "", false
	}
	// Require non-empty value for commented directives to avoid false positives on prose ending in ';'
	if strings.TrimSpace(val) == "" {
		return "", "", false
	}
	return key, val, true
}

func lineBraceDelta(line string) (int, bool) {
	delta := 0
	inSingle, inDouble, escaped := false, false, false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if (inSingle || inDouble) && ch == '\\' {
			escaped = true
			continue
		}
		if !inDouble && ch == '\'' {
			inSingle = !inSingle
			continue
		}
		if !inSingle && ch == '"' {
			inDouble = !inDouble
			continue
		}
		if inSingle || inDouble {
			continue
		}
		if ch == '#' && isCommentHashAt(line, i, 0) {
			break
		}
		if ch == '{' {
			delta++
		} else if ch == '}' {
			delta--
		}
	}
	return delta, !inSingle && !inDouble
}

func scanNextStatement(src string, start int) (end int, isBlock bool, openBrace int) {
	inSingle, inDouble, inComment, escaped := false, false, false, false
	for i := start; i < len(src); i++ {
		ch := src[i]
		if inComment {
			if ch == '\n' {
				inComment = false
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if (inSingle || inDouble) && ch == '\\' {
			escaped = true
			continue
		}
		if !inDouble && ch == '\'' {
			inSingle = !inSingle
			continue
		}
		if !inSingle && ch == '"' {
			inDouble = !inDouble
			continue
		}
		if inSingle || inDouble {
			continue
		}
		if ch == '#' && isCommentHashAt(src, i, start) {
			inComment = true
			continue
		}
		if ch == ';' {
			return i + 1, false, -1
		}
		if ch == '{' {
			closeIdx := findMatchingBrace(src, i)
			if closeIdx > i {
				return closeIdx + 1, true, i
			}
			return len(src), true, i
		}
	}
	return len(src), false, -1
}

func hasUnquotedBrace(s string) bool {
	inSingle, inDouble, escaped := false, false, false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if (inSingle || inDouble) && ch == '\\' {
			escaped = true
			continue
		}
		if !inDouble && ch == '\'' {
			inSingle = !inSingle
			continue
		}
		if !inSingle && ch == '"' {
			inDouble = !inDouble
			continue
		}
		if inSingle || inDouble {
			continue
		}
		if ch == '{' || ch == '}' {
			return true
		}
	}
	return false
}

func isCommentHashAt(s string, i, start int) bool {
	if i == start {
		return true
	}
	prev := s[i-1]
	return prev == ' ' || prev == '\t' || prev == '\n' || prev == '\r' || prev == ';' || prev == '{' || prev == '}'
}

func splitKeyArgs(s string) (string, string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	idx := strings.IndexAny(s, " \t\n")
	if idx == -1 {
		return s, ""
	}
	return s[:idx], strings.TrimSpace(s[idx+1:])
}

func dedentMultilineValue(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= 1 {
		return strings.TrimSpace(s)
	}
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, "\n")
}

func makeBlockTitle(key, args string, children []NginxNode) string {
	switch key {
	case "events":
		return i18n.T("services.nginx.block_events")
	case "http":
		return i18n.T("services.nginx.block_http")
	case "stream":
		return i18n.T("services.nginx.block_stream")
	case "upstream":
		return i18n.T("services.nginx.block_upstream", "args", args)
	case "server":
		var port, domain string
		for _, c := range children {
			if c.Kind != "directive" {
				continue
			}
			if port == "" && c.Key == "listen" {
				port = c.Value
			}
			if domain == "" && c.Key == "server_name" {
				if f := strings.Fields(c.Value); len(f) > 0 {
					domain = f[0]
				}
			}
		}
		if domain != "" && port != "" {
			return i18n.T("services.nginx.block_site_full", "domain", domain, "port", port)
		}
		if domain != "" {
			return i18n.T("services.nginx.block_site_domain", "domain", domain)
		}
		if port != "" {
			return i18n.T("services.nginx.block_site_port", "port", port)
		}
		return i18n.T("services.nginx.block_site")
	case "location":
		hasProxy, hasCache, hasWS := false, false, false
		for _, c := range children {
			if c.Kind == "directive" {
				if c.Key == "proxy_pass" || c.Key == "fastcgi_pass" {
					hasProxy = true
				}
				if c.Key == "expires" || (c.Key == "add_header" && strings.Contains(c.Value, "Cache-Control")) {
					hasCache = true
				}
				if c.Key == "proxy_set_header" && strings.Contains(c.Value, "Upgrade") {
					hasWS = true
				}
			}
		}
		if hasWS {
			return "WebSocket · " + args
		}
		if hasProxy {
			return i18n.T("services.nginx.block_proxy", "args", args)
		}
		if hasCache {
			return i18n.T("services.nginx.block_cache", "args", args)
		}
		return i18n.T("services.nginx.block_route", "args", args)
	default:
		if args != "" {
			return key + " " + args
		}
		return key
	}
}

func findFirstDomain(nodes []NginxNode) string {
	for _, n := range nodes {
		if n.Kind == "directive" && n.Enabled && n.Key == "server_name" {
			if f := strings.Fields(n.Value); len(f) > 0 && f[0] != "_" {
				return f[0]
			}
		}
		if len(n.Children) > 0 {
			if d := findFirstDomain(n.Children); d != "" {
				return d
			}
		}
	}
	return ""
}

func countBlocksRecursive(nodes []NginxNode) int {
	cnt := 0
	for _, n := range nodes {
		if n.Kind == "block" {
			cnt++
			cnt += countBlocksRecursive(n.Children)
		}
	}
	return cnt
}

func validateNginxBraces(src string) error {
	depth := 0
	inSingle, inDouble, inComment, escaped := false, false, false, false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inComment {
			if ch == '\n' {
				inComment = false
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if (inSingle || inDouble) && ch == '\\' {
			escaped = true
			continue
		}
		if !inDouble && ch == '\'' {
			inSingle = !inSingle
			continue
		}
		if !inSingle && ch == '"' {
			inDouble = !inDouble
			continue
		}
		if inSingle || inDouble {
			continue
		}
		if ch == '#' && isCommentHashAt(src, i, 0) {
			inComment = true
			continue
		}
		if ch == '{' {
			depth++
		} else if ch == '}' {
			depth--
			if depth < 0 {
				return apperr.New("services.nginx_extra_close_brace", "found an extra closing brace '}'; switched to source mode")
			}
		}
	}
	if depth != 0 {
		return apperr.New("services.nginx_unclosed_brace", "found an unclosed brace '{'; switched to source mode")
	}
	if inSingle || inDouble {
		return apperr.New("services.nginx_unclosed_quote", "found an unclosed quoted string; switched to source mode")
	}
	return nil
}

func findMatchingBrace(src string, openIdx int) int {
	depth := 0
	inSingle, inDouble, inComment, escaped := false, false, false, false
	for i := openIdx; i < len(src); i++ {
		ch := src[i]
		if inComment {
			if ch == '\n' {
				inComment = false
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if (inSingle || inDouble) && ch == '\\' {
			escaped = true
			continue
		}
		if !inDouble && ch == '\'' {
			inSingle = !inSingle
			continue
		}
		if !inSingle && ch == '"' {
			inDouble = !inDouble
			continue
		}
		if inSingle || inDouble {
			continue
		}
		if ch == '#' && isCommentHashAt(src, i, openIdx) {
			inComment = true
			continue
		}
		if ch == '{' {
			depth++
		} else if ch == '}' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// --- Remote Nginx operations ---

func summarizeNginxFile(ctx context.Context, pool *sshpool.Pool, hostID, filePath string) NginxConfSummary {
	name := path.Base(filePath)
	summary := NginxConfSummary{
		Name:   name,
		Path:   filePath,
		Domain: strings.TrimSuffix(name, ".conf"),
	}
	if content, rerr := pool.ReadTextFile(ctx, hostID, filePath); rerr == nil {
		doc := ParseNginxSource(filePath, content)
		summary.Domain = doc.Domain
		summary.Blocks = countBlocksRecursive(doc.Nodes)
	}
	return summary
}

func listConfsInDir(ctx context.Context, pool *sshpool.Pool, hostID, dir string) ([]NginxConfSummary, error) {
	entries, err := pool.ListDir(ctx, hostID, dir)
	if err != nil {
		return nil, err
	}
	acceptNoExt := strings.Contains(dir, "sites-enabled") || strings.Contains(dir, "sites-available")
	var out []NginxConfSummary
	for _, e := range entries {
		if e.IsDir || strings.HasPrefix(e.Name, ".") || strings.HasSuffix(e.Name, ".bak") {
			continue
		}
		if strings.HasSuffix(e.Name, ".conf") || acceptNoExt {
			out = append(out, summarizeNginxFile(ctx, pool, hostID, e.Path))
		}
	}
	return out, nil
}

func ListNginxConfs(ctx context.Context, pool *sshpool.Pool, hostID, dir string) ([]NginxConfSummary, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = "/etc/nginx/conf.d"
	}

	if strings.HasSuffix(dir, ".conf") {
		if _, err := pool.ReadTextFile(ctx, hostID, dir); err == nil {
			return []NginxConfSummary{summarizeNginxFile(ctx, pool, hostID, dir)}, nil
		}
	}

	out, err := listConfsInDir(ctx, pool, hostID, dir)
	if (err != nil || len(out) == 0) && dir == "/etc/nginx/conf.d" {
		if alt, aerr := listConfsInDir(ctx, pool, hostID, "/etc/nginx/sites-enabled"); aerr == nil && len(alt) > 0 {
			return alt, nil
		}
	}
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []NginxConfSummary{}
	}
	return out, nil
}

const resolveNginxBinSnippet = `_NGINX_BIN="$(command -v nginx 2>/dev/null || true)"
if [ -z "$_NGINX_BIN" ]; then
  for _p in /opt/homebrew/bin/nginx /usr/local/bin/nginx /usr/local/nginx/sbin/nginx /usr/local/openresty/nginx/sbin/nginx /www/server/nginx/sbin/nginx /usr/local/tengine/sbin/nginx /usr/sbin/nginx /sbin/nginx; do
    if [ -x "$_p" ]; then _NGINX_BIN="$_p"; break; fi
  done
fi
if [ -z "$_NGINX_BIN" ]; then
  _MP="$(ps -eo args 2>/dev/null | grep -E 'nginx: master process' | head -n1 | sed -E 's/.*master process[[:space:]]+([^[:space:]]+).*/\1/')"
  [ -n "$_MP" ] && [ -x "$_MP" ] && _NGINX_BIN="$_MP"
fi
`

func DetectNginxDirs(ctx context.Context, pool *sshpool.Pool, hostID string) []string {
	cmd := resolveNginxBinSnippet + `
conf_path=""
[ -n "$_NGINX_BIN" ] && conf_path="$("$_NGINX_BIN" -V 2>&1 | tr ' ' '\n' | grep '^--conf-path=' | head -n1 | cut -d= -f2)"
base_dir=""
[ -n "$conf_path" ] && base_dir="$(dirname "$conf_path")"
for p in \
  "$base_dir/servers" \
  "$base_dir/sites-enabled" \
  "$base_dir/conf.d" \
  "$base_dir/vhosts" \
  "$base_dir/vhost" \
  "$base_dir" \
  /opt/homebrew/etc/nginx/servers \
  /opt/homebrew/etc/nginx \
  /usr/local/etc/nginx/servers \
  /usr/local/etc/nginx \
  /etc/nginx/sites-enabled \
  /etc/nginx/conf.d \
  /etc/nginx/sites-available \
  /etc/nginx/vhosts \
  /etc/nginx/vhost \
  /usr/local/nginx/conf/vhost \
  /usr/local/nginx/conf/conf.d \
  /usr/local/nginx/conf \
  /usr/local/openresty/nginx/conf/conf.d \
  /usr/local/openresty/nginx/conf \
  /www/server/panel/vhost/nginx \
  /opt/1panel/apps/openresty/openresty/conf/conf.d \
  "$conf_path"; do
  [ -n "$p" ] || continue
  if [ -d "$p" ]; then
    cnt="$(ls -A "$p" 2>/dev/null | wc -l)"
    [ "$cnt" -gt 0 ] && echo "$p"
  elif [ -f "$p" ]; then
    echo "$p"
  fi
done
`
	out, _ := pool.Exec(ctx, hostID, "", cmd)
	seen := make(map[string]bool)
	var dirs []string
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(line)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		dirs = append(dirs, p)
	}
	if dirs == nil {
		dirs = []string{}
	}
	return dirs
}

func isNginxPermErr(out string, err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(out + " " + err.Error())
	return strings.Contains(low, "permission denied") ||
		strings.Contains(low, "operation not permitted") ||
		strings.Contains(low, "could not open error log") ||
		strings.Contains(low, "open() ") && strings.Contains(low, "failed (13:")
}

func ParseRemoteNginxConf(ctx context.Context, pool *sshpool.Pool, hostID, filePath string) (NginxDoc, error) {
	src, err := pool.ReadTextFile(ctx, hostID, filePath)
	if err != nil {
		if isNginxPermErr("", err) {
			sout, serr := pool.ExecSudo(ctx, hostID, "", "cat -- "+sshpool.ShellQuote(filePath))
			if serr != nil {
				return NginxDoc{}, serr
			}
			src = sout
		} else {
			return NginxDoc{}, err
		}
	}
	return ParseNginxSource(filePath, src), nil
}

// nginxBinMissingMarker is printed by the remote scripts when no nginx binary is found;
// localizeNginxOutput turns it into display text.
const nginxBinMissingMarker = "SSHPANEL_NGINX_BIN_NOT_FOUND"

func localizeNginxOutput(out string) string {
	if !strings.Contains(out, nginxBinMissingMarker) {
		return out
	}
	return strings.ReplaceAll(out, nginxBinMissingMarker, i18n.T("services.nginx.bin_not_found"))
}

func testNginxInternal(ctx context.Context, pool *sshpool.Pool, hostID string) (bool, string, error) {
	cmd := resolveNginxBinSnippet + `
if [ -z "$_NGINX_BIN" ]; then
  echo "` + nginxBinMissingMarker + `"
  exit 127
fi
"$_NGINX_BIN" -t 2>&1
`
	out, err := pool.Exec(ctx, hostID, "", cmd)
	if err != nil && isNginxPermErr(out, err) {
		sout, serr := pool.ExecSudo(ctx, hostID, "", cmd)
		if serr != nil {
			if strings.Contains(serr.Error(), "SUDO_PASSWORD_REQUIRED") {
				return false, serr.Error(), serr
			}
			return false, localizeNginxOutput(strings.TrimSpace(sout)), nil
		}
		return true, localizeNginxOutput(strings.TrimSpace(sout)), nil
	}
	if err != nil {
		return false, localizeNginxOutput(strings.TrimSpace(out)), nil
	}
	return true, localizeNginxOutput(strings.TrimSpace(out)), nil
}

func TestNginx(ctx context.Context, pool *sshpool.Pool, hostID string) (bool, string) {
	ok, out, _ := testNginxInternal(ctx, pool, hostID)
	return ok, out
}

func ReloadNginx(ctx context.Context, pool *sshpool.Pool, hostID string) (string, error) {
	cmd := resolveNginxBinSnippet + `
if [ -z "$_NGINX_BIN" ]; then
  echo "` + nginxBinMissingMarker + `"
  exit 127
fi
"$_NGINX_BIN" -s reload 2>&1
`
	out, err := pool.Exec(ctx, hostID, "", cmd)
	if err != nil && isNginxPermErr(out, err) {
		sout, serr := pool.ExecSudo(ctx, hostID, "", cmd)
		return localizeNginxOutput(sout), serr
	}
	return localizeNginxOutput(out), err
}

func SaveAndReloadNginx(ctx context.Context, pool *sshpool.Pool, hostID string, doc NginxDoc, doReload bool) (NginxSaveResult, error) {
	compiled := CompileNginxDoc(doc)
	rnd := make([]byte, 6)
	_, _ = rand.Read(rnd)
	randHex := hex.EncodeToString(rnd)
	bakPath := fmt.Sprintf("/tmp/.sshpanel_nginx_%s.bak", randHex)

	writeCmd := BuildAtomicWriteCommand(doc.Path, bakPath, randHex)
	usedSudo := false
	out, err := pool.ExecWithStdin(ctx, hostID, "", writeCmd+" 2>&1", []byte(compiled))
	if err != nil {
		if isNginxPermErr(out, err) {
			usedSudo = true
			out, err = pool.ExecSudoWithStdin(ctx, hostID, "", writeCmd+" 2>&1", []byte(compiled))
		}
	}
	if err != nil {
		return NginxSaveResult{OK: false, Output: firstNonEmpty(strings.TrimSpace(out), err.Error())}, err
	}

	execCleanup := func(c string) (string, error) {
		if usedSudo {
			return pool.ExecSudo(ctx, hostID, "", c)
		}
		o, e := pool.Exec(ctx, hostID, "", c)
		if e != nil && isNginxPermErr(o, e) {
			return pool.ExecSudo(ctx, hostID, "", c)
		}
		return o, e
	}

	ok, testOut, testErr := testNginxInternal(ctx, pool, hostID)
	if testErr != nil {
		// e.g. SUDO_PASSWORD_REQUIRED — roll back so we don't leave unverified config behind
		_, _ = execCleanup(buildRollbackCommand(doc.Path, bakPath))
		return NginxSaveResult{OK: false, Output: testErr.Error()}, testErr
	}
	if !ok {
		_, rbErr := execCleanup(buildRollbackCommand(doc.Path, bakPath))
		return NginxSaveResult{
			OK:         false,
			RolledBack: rbErr == nil,
			Output:     testOut,
		}, nil
	}

	reloaded := false
	if doReload {
		reloadOut, rerr := ReloadNginx(ctx, pool, hostID)
		if rerr != nil {
			if strings.Contains(rerr.Error(), "SUDO_PASSWORD_REQUIRED") {
				return NginxSaveResult{OK: false, Output: rerr.Error()}, rerr
			}
			return NginxSaveResult{
				OK:     false,
				Output: strings.TrimSpace(testOut + "\n" + reloadOut),
			}, nil
		}
		reloaded = true
	}

	_, _ = execCleanup("rm -f " + sshpool.ShellQuote(bakPath))
	return NginxSaveResult{
		OK:       true,
		Reloaded: reloaded,
		Output:   testOut,
	}, nil
}
