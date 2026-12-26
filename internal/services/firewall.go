package services

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"sshpanel/internal/apperr"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

type FirewallRule struct {
	ID        string `json:"id"` // UFW rule number or firewalld port/service spec
	Port      string `json:"port"`
	Proto     string `json:"proto"`  // tcp | udp | any
	Action    string `json:"action"` // ALLOW | DENY | REJECT
	From      string `json:"from"`   // Anywhere | CIDR
	Comment   string `json:"comment,omitempty"`
	Iface     string `json:"iface,omitempty"` // UFW "on eth0"
	V6        bool   `json:"v6,omitempty"`
	Protected bool   `json:"protected,omitempty"`
}

type ListeningPort struct {
	Proto       string `json:"proto"`
	Addr        string `json:"addr"`
	Port        int    `json:"port"`
	Process     string `json:"process"`
	PublicBind  bool   `json:"publicBind"`  // 0.0.0.0 / :: / *
	FirewallHas bool   `json:"firewallHas"` // matched by an ALLOW rule
}

type FirewallStatus struct {
	Backend        string          `json:"backend"` // "ufw" | "firewalld" | "none"
	Enabled        bool            `json:"enabled"`
	DefaultIn      string          `json:"defaultIn,omitempty"`
	DefaultOut     string          `json:"defaultOut,omitempty"`
	Zone           string          `json:"zone,omitempty"`
	ProtectedPorts []int           `json:"protectedPorts"`
	Rules          []FirewallRule  `json:"rules"`
	ListeningPorts []ListeningPort `json:"listeningPorts"`
	RawOutput      string          `json:"rawOutput,omitempty"`
}

func GetFirewallStatus(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID string) (FirewallStatus, error) {
	protected := detectProtectedSSHPorts(ctx, st, pool, hostID)
	protectedSet := map[int]bool{}
	for _, p := range protected {
		protectedSet[p] = true
	}

	// Detect backend
	det, _ := pool.Exec(ctx, hostID, "", `if command -v ufw >/dev/null 2>&1; then echo ufw; elif command -v firewall-cmd >/dev/null 2>&1; then echo firewalld; else echo none; fi`)
	backend := strings.TrimSpace(det)
	if backend == "" {
		backend = "none"
	}

	stRes := FirewallStatus{
		Backend:        backend,
		ProtectedPorts: protected,
		Rules:          []FirewallRule{},
		ListeningPorts: []ListeningPort{},
	}

	switch backend {
	case "ufw":
		out, err := pool.ExecSudo(ctx, hostID, "", "LC_ALL=C ufw status verbose 2>&1; echo '---NUM---'; LC_ALL=C ufw status numbered 2>&1")
		if err != nil {
			if strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
				return FirewallStatus{}, err
			}
		}
		parts := strings.SplitN(out, "---NUM---", 2)
		verboseOut := parts[0]
		numOut := ""
		if len(parts) == 2 {
			numOut = parts[1]
		}
		stRes.RawOutput = strings.TrimSpace(verboseOut)
		stRes.Enabled = strings.Contains(strings.ToLower(verboseOut), "status: active")
		for _, line := range strings.Split(verboseOut, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "Default:") {
				l := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "Default:"))
				for _, seg := range strings.Split(l, ",") {
					seg = strings.TrimSpace(seg)
					if strings.HasSuffix(seg, "(incoming)") {
						stRes.DefaultIn = strings.TrimSpace(strings.TrimSuffix(seg, "(incoming)"))
					} else if strings.HasSuffix(seg, "(outgoing)") {
						stRes.DefaultOut = strings.TrimSpace(strings.TrimSuffix(seg, "(outgoing)"))
					}
				}
			}
		}
		stRes.Rules = parseUFWNumbered(numOut, protectedSet)

	case "firewalld":
		stateOut, err := pool.ExecSudo(ctx, hostID, "", "firewall-cmd --state 2>&1")
		if err != nil && strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
			return FirewallStatus{}, err
		}
		stRes.Enabled = strings.TrimSpace(stateOut) == "running"
		if stRes.Enabled {
			out, _ := pool.ExecSudo(ctx, hostID, "", "firewall-cmd --list-all 2>&1")
			stRes.RawOutput = strings.TrimSpace(out)
			stRes.Zone, stRes.Rules = parseFirewalldListAll(out, protectedSet)
		} else {
			stRes.RawOutput = strings.TrimSpace(stateOut)
		}
	}

	// Cross-compare with listening ports via ss -tulpn (Linux) or lsof (macOS)
	portCmd := `if command -v ss >/dev/null 2>&1; then ss -tulpn 2>/dev/null; elif command -v lsof >/dev/null 2>&1; then echo "===LSOF==="; lsof -nP -iTCP -sTCP:LISTEN 2>/dev/null; else netstat -tulpn 2>/dev/null || true; fi`
	stRes.ListeningPorts = parseListeningPorts(execPreferSudo(ctx, pool, hostID, backend != "none", portCmd), stRes.Rules)
	return stRes, nil
}

// execPreferSudo runs cmd with sudo when useSudo is set (process names in ss -p and
// sshd -T need root), and falls back to the plain user when sudo is unavailable.
func execPreferSudo(ctx context.Context, pool *sshpool.Pool, hostID string, useSudo bool, cmd string) string {
	if useSudo {
		if out, err := pool.ExecSudo(ctx, hostID, "", cmd); err == nil && strings.TrimSpace(out) != "" {
			return out
		}
	}
	out, _ := pool.Exec(ctx, hostID, "", cmd)
	return out
}

func detectProtectedSSHPorts(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID string) []int {
	if meta, ok := st.GetHost(hostID); ok && meta.IsLocal {
		return []int{}
	}
	ports := map[int]bool{22: true}
	if meta, ok := st.GetHost(hostID); ok && meta.Port > 0 {
		ports[meta.Port] = true
	}
	// $SSH_CONNECTION gives the port of this very session; sshd -T and ss -p (both
	// need root) add every other port sshd listens on.
	out := execPreferSudo(ctx, pool, hostID, true, `echo "$SSH_CONNECTION" | awk '{print $4}'; sshd -T 2>/dev/null | awk '$1=="port"{print $2}'; ss -tlnp 2>/dev/null | grep '"sshd"' | awk '{print $4}'`)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if idx := strings.LastIndexByte(line, ':'); idx >= 0 {
			line = line[idx+1:]
		}
		if p, err := strconv.Atoi(line); err == nil && p > 0 && p <= 65535 {
			ports[p] = true
		}
	}
	res := make([]int, 0, len(ports))
	for p := range ports {
		res = append(res, p)
	}
	sort.Ints(res)
	return res
}

var reUFWNumLine = regexp.MustCompile(`^\[\s*(\d+)\]\s+(.+?)\s{2,}(ALLOW|DENY|REJECT|LIMIT)(?:\s+(?:IN|OUT|FWD))?\s+(.+)$`)

func parseUFWNumbered(out string, protected map[int]bool) []FirewallRule {
	rules := []FirewallRule{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		m := reUFWNumLine.FindStringSubmatch(line)
		if len(m) != 5 {
			continue
		}
		id := m[1]
		toSpec := strings.TrimSpace(m[2])
		action := strings.TrimSpace(m[3])
		fromRaw := strings.TrimSpace(m[4])

		comment := ""
		if idx := strings.Index(fromRaw, "#"); idx >= 0 {
			comment = strings.TrimSpace(fromRaw[idx+1:])
			fromRaw = strings.TrimSpace(fromRaw[:idx])
		}
		v6 := strings.Contains(toSpec, "(v6)") || strings.Contains(fromRaw, "(v6)")
		toSpec = strings.TrimSpace(strings.ReplaceAll(toSpec, "(v6)", ""))
		fromRaw = strings.TrimSpace(strings.ReplaceAll(fromRaw, "(v6)", ""))
		fromRaw = strings.TrimSpace(strings.TrimSuffix(fromRaw, "(out)"))
		// Interface-bound rules: "22/tcp on eth0" (in) or "Anywhere on eth0" (out side).
		var iface string
		toSpec, iface = cutUFWIface(toSpec)
		if iface == "" {
			fromRaw, iface = cutUFWIface(fromRaw)
		}

		port := toSpec
		proto := "any"
		if slash := strings.IndexByte(toSpec, '/'); slash > 0 {
			port = toSpec[:slash]
			proto = toSpec[slash+1:]
		}
		isProt := false
		if p, err := strconv.Atoi(port); err == nil && protected[p] {
			isProt = true
		} else if strings.EqualFold(port, "ssh") || strings.EqualFold(port, "OpenSSH") {
			isProt = true
		}

		rules = append(rules, FirewallRule{
			ID:        id,
			Port:      port,
			Proto:     proto,
			Action:    action,
			From:      fromRaw,
			Comment:   comment,
			Iface:     iface,
			V6:        v6,
			Protected: isProt,
		})
	}
	return rules
}

// cutUFWIface splits "22/tcp on eth0" into ("22/tcp", "eth0").
func cutUFWIface(spec string) (string, string) {
	if i := strings.Index(spec, " on "); i >= 0 {
		return strings.TrimSpace(spec[:i]), strings.TrimSpace(spec[i+4:])
	}
	return spec, ""
}

func parseFirewalldListAll(out string, protected map[int]bool) (string, []FirewallRule) {
	zone := "public"
	rules := []FirewallRule{}
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasSuffix(t, "(active)") {
			zone = strings.Fields(t)[0]
		} else if strings.HasPrefix(t, "services:") {
			for _, svc := range strings.Fields(strings.TrimPrefix(t, "services:")) {
				isProt := strings.EqualFold(svc, "ssh")
				rules = append(rules, FirewallRule{
					ID:        "service:" + svc,
					Port:      svc,
					Proto:     "service",
					Action:    "ALLOW",
					From:      "Anywhere",
					Protected: isProt,
				})
			}
		} else if strings.HasPrefix(t, "ports:") {
			for _, pSpec := range strings.Fields(strings.TrimPrefix(t, "ports:")) {
				port, proto, _ := strings.Cut(pSpec, "/")
				isProt := false
				if pn, err := strconv.Atoi(port); err == nil && protected[pn] {
					isProt = true
				}
				rules = append(rules, FirewallRule{
					ID:        "port:" + pSpec,
					Port:      port,
					Proto:     firstNonEmpty(proto, "tcp"),
					Action:    "ALLOW",
					From:      "Anywhere",
					Protected: isProt,
				})
			}
		} else if strings.HasPrefix(t, "rich rules:") {
			continue
		} else if strings.HasPrefix(t, "rule ") {
			rules = append(rules, FirewallRule{
				ID:     "rich:" + t,
				Port:   t,
				Proto:  "rich",
				Action: "RICH",
				From:   "custom",
			})
		}
	}
	return zone, rules
}

var reSSProc = regexp.MustCompile(`"([^"]+)"`)

func parseListeningPorts(out string, rules []FirewallRule) []ListeningPort {
	allowed := map[int]bool{}
	for _, r := range rules {
		if r.Action != "ALLOW" && r.Action != "LIMIT" {
			continue
		}
		if p, err := strconv.Atoi(r.Port); err == nil {
			allowed[p] = true
		} else if strings.EqualFold(r.Port, "ssh") || strings.EqualFold(r.Port, "OpenSSH") {
			allowed[22] = true
		} else if strings.EqualFold(r.Port, "http") {
			allowed[80] = true
		} else if strings.EqualFold(r.Port, "https") {
			allowed[443] = true
		} else if strings.Contains(r.Port, ":") || strings.Contains(r.Port, "-") {
			sep := ":"
			if strings.Contains(r.Port, "-") {
				sep = "-"
			}
			a, b, ok := strings.Cut(r.Port, sep)
			if ok {
				p1, e1 := strconv.Atoi(a)
				p2, e2 := strconv.Atoi(b)
				if e1 == nil && e2 == nil && p2-p1 <= 1000 {
					for p := p1; p <= p2; p++ {
						allowed[p] = true
					}
				}
			}
		}
	}

	seen := map[string]bool{}
	res := []ListeningPort{}

	if idx := strings.Index(out, "===LSOF==="); idx >= 0 {
		lsofOut := out[idx+len("===LSOF==="):]
		for _, line := range strings.Split(lsofOut, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 9 || fields[0] == "COMMAND" {
				continue
			}
			proc := fields[0]
			proto := "tcp"
			for _, f := range fields {
				if f == "IPv6" {
					proto = "tcp6"
					break
				}
			}
			addrField := ""
			for i := len(fields) - 1; i >= 1; i-- {
				if fields[i] == "(LISTEN)" {
					continue
				}
				if strings.Contains(fields[i], ":") {
					addrField = fields[i]
					break
				}
			}
			cIdx := strings.LastIndexByte(addrField, ':')
			if cIdx < 0 {
				continue
			}
			addr := strings.Trim(addrField[:cIdx], "[]")
			port, err := strconv.Atoi(addrField[cIdx+1:])
			if err != nil || port <= 0 {
				continue
			}
			pKey := fmt.Sprintf("%s:%s:%d", proto, addr, port)
			if seen[pKey] {
				continue
			}
			seen[pKey] = true
			pub := addr == "0.0.0.0" || addr == "*" || addr == "::" || addr == ""
			res = append(res, ListeningPort{
				Proto:       proto,
				Addr:        firstNonEmpty(addr, "*"),
				Port:        port,
				Process:     proc,
				PublicBind:  pub,
				FirewallHas: allowed[port],
			})
		}
		sort.Slice(res, func(i, j int) bool {
			if res[i].Port != res[j].Port {
				return res[i].Port < res[j].Port
			}
			return res[i].Proto < res[j].Proto
		})
		return res
	}

	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		proto := strings.ToLower(fields[0])
		if !strings.HasPrefix(proto, "tcp") && !strings.HasPrefix(proto, "udp") {
			continue
		}
		localAddr := fields[4]
		if !strings.Contains(localAddr, ":") {
			localAddr = fields[3]
		}
		idx := strings.LastIndexByte(localAddr, ':')
		if idx < 0 {
			continue
		}
		addr := strings.Trim(localAddr[:idx], "[]")
		port, err := strconv.Atoi(localAddr[idx+1:])
		if err != nil || port <= 0 {
			continue
		}
		proc := ""
		if m := reSSProc.FindStringSubmatch(line); len(m) == 2 {
			proc = m[1]
		}
		pKey := fmt.Sprintf("%s:%s:%d", proto, addr, port)
		if seen[pKey] {
			continue
		}
		seen[pKey] = true
		pub := addr == "0.0.0.0" || addr == "*" || addr == "::" || addr == ""
		res = append(res, ListeningPort{
			Proto:       proto,
			Addr:        firstNonEmpty(addr, "*"),
			Port:        port,
			Process:     proc,
			PublicBind:  pub,
			FirewallHas: allowed[port],
		})
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].Port != res[j].Port {
			return res[i].Port < res[j].Port
		}
		return res[i].Proto < res[j].Proto
	})
	return res
}

type FirewallRuleInput struct {
	Backend string `json:"backend"` // "ufw" | "firewalld"
	Port    string `json:"port"`    // e.g. "8080" or "8000:8010" or "http"
	Proto   string `json:"proto"`   // "tcp" | "udp" | "any"
	Action  string `json:"action"`  // "allow" | "deny"
	From    string `json:"from"`    // "" | "Anywhere" | "1.2.3.4/32"
	Comment string `json:"comment"`
}

var fwServiceNameRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,31}$`)

func validateFirewallPort(port string) error {
	if p, err := strconv.Atoi(port); err == nil {
		if p < 1 || p > 65535 {
			return apperr.New("services.port_out_of_range", "port {port} is out of range (1-65535)", "port", p)
		}
		return nil
	}
	sep := ""
	if strings.Contains(port, ":") {
		sep = ":"
	} else if strings.Contains(port, "-") {
		sep = "-"
	}
	if sep != "" {
		parts := strings.Split(port, sep)
		if len(parts) == 2 {
			p1, e1 := strconv.Atoi(parts[0])
			p2, e2 := strconv.Atoi(parts[1])
			if e1 == nil && e2 == nil && p1 >= 1 && p1 <= 65535 && p2 >= 1 && p2 <= 65535 && p1 <= p2 {
				return nil
			}
		}
		return apperr.New("services.invalid_port_range", "invalid port range: {port}", "port", strconv.Quote(port))
	}
	if fwServiceNameRe.MatchString(port) {
		return nil
	}
	return apperr.New("services.invalid_port", "invalid port or service name: {port}", "port", strconv.Quote(port))
}

func validateFirewallSource(from string) (family string, err error) {
	if ip := net.ParseIP(from); ip != nil {
		if ip.To4() != nil {
			return "ipv4", nil
		}
		return "ipv6", nil
	}
	if ip, _, cerr := net.ParseCIDR(from); cerr == nil && ip != nil {
		if ip.To4() != nil {
			return "ipv4", nil
		}
		return "ipv6", nil
	}
	return "", apperr.New("services.invalid_source", "invalid source IP or CIDR: {from}", "from", strconv.Quote(from))
}

func AddFirewallRule(ctx context.Context, pool *sshpool.Pool, hostID string, in FirewallRuleInput) (string, error) {
	port := strings.TrimSpace(in.Port)
	if port == "" {
		return "", apperr.New("services.port_required", "port is required")
	}
	if err := validateFirewallPort(port); err != nil {
		return "", err
	}
	proto := strings.ToLower(strings.TrimSpace(in.Proto))
	if proto == "" {
		proto = "tcp"
	}
	switch proto {
	case "tcp", "udp", "any":
	default:
		return "", apperr.New("services.unsupported_protocol", "unsupported protocol {proto} (only tcp / udp / any)", "proto", strconv.Quote(in.Proto))
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "", "allow":
		action = "allow"
	case "deny", "reject":
	default:
		return "", apperr.New("services.unsupported_firewall_action", "unsupported firewall action: {action}", "action", strconv.Quote(in.Action))
	}
	from := strings.TrimSpace(in.From)
	fromFamily := ""
	hasFrom := from != "" && !strings.EqualFold(from, "anywhere")
	if hasFrom {
		fam, err := validateFirewallSource(from)
		if err != nil {
			return "", err
		}
		fromFamily = fam
	}

	cmd, err := buildAddFirewallRuleCmd(in.Backend, port, proto, action, from, fromFamily, hasFrom, strings.TrimSpace(in.Comment))
	if err != nil {
		return "", err
	}

	out, err := pool.ExecSudo(ctx, hostID, "", cmd)
	if err != nil {
		return strings.TrimSpace(out), err
	}
	return strings.TrimSpace(out), nil
}

// isFirewallServiceName reports whether port is a named service ("http") rather
// than a number or range.
func isFirewallServiceName(port string) bool {
	_, err := strconv.Atoi(port)
	return err != nil && !strings.ContainsAny(port, ":-")
}

func buildAddFirewallRuleCmd(backend, port, proto, action, from, fromFamily string, hasFrom bool, comment string) (string, error) {
	isService := isFirewallServiceName(port)
	isRange := !isService && strings.ContainsAny(port, ":-")
	protos := []string{proto}
	if proto == "any" {
		protos = []string{"tcp", "udp"}
	}
	switch backend {
	case "ufw":
		// UFW writes ranges as 8000:8010 and refuses a range without tcp/udp,
		// so "any" becomes one rule per protocol.
		uPort := strings.ReplaceAll(port, "-", ":")
		ruleProtos := []string{""}
		if proto == "tcp" || proto == "udp" {
			ruleProtos = []string{proto}
		} else if isRange {
			ruleProtos = protos
		}
		var cmds []string
		for _, pr := range ruleProtos {
			parts := []string{"ufw", action}
			if hasFrom {
				parts = append(parts, "from", sshpool.ShellQuote(from), "to", "any", "port", sshpool.ShellQuote(uPort))
				if pr != "" {
					parts = append(parts, "proto", sshpool.ShellQuote(pr))
				}
			} else {
				spec := uPort
				if pr != "" {
					spec = uPort + "/" + pr
				}
				parts = append(parts, sshpool.ShellQuote(spec))
			}
			if comment != "" {
				parts = append(parts, "comment", sshpool.ShellQuote(comment))
			}
			cmds = append(cmds, strings.Join(parts, " ")+" 2>&1")
		}
		return strings.Join(cmds, " && "), nil
	case "firewalld":
		p := strings.ReplaceAll(port, ":", "-")
		rAct := "accept"
		if action == "deny" {
			rAct = "drop"
		} else if action == "reject" {
			rAct = "reject"
		}
		// Rich-rule target: a named service or a port per protocol.
		targets := []string{}
		if isService {
			targets = append(targets, fmt.Sprintf(`service name="%s"`, p))
		} else {
			for _, pr := range protos {
				targets = append(targets, fmt.Sprintf(`port port="%s" protocol="%s"`, p, pr))
			}
		}
		var cmds []string
		switch {
		case hasFrom:
			for _, tg := range targets {
				rich := fmt.Sprintf(`rule family="%s" source address="%s" %s %s`, fromFamily, from, tg, rAct)
				cmds = append(cmds, "firewall-cmd --permanent --add-rich-rule="+sshpool.ShellQuote(rich))
			}
		case action == "deny" || action == "reject":
			for _, fam := range []string{"ipv4", "ipv6"} {
				for _, tg := range targets {
					rich := fmt.Sprintf(`rule family="%s" %s %s`, fam, tg, rAct)
					cmds = append(cmds, "firewall-cmd --permanent --add-rich-rule="+sshpool.ShellQuote(rich))
				}
			}
		case isService:
			cmds = append(cmds, "firewall-cmd --permanent --add-service="+sshpool.ShellQuote(p))
		default:
			for _, pr := range protos {
				cmds = append(cmds, "firewall-cmd --permanent --add-port="+sshpool.ShellQuote(p+"/"+pr))
			}
		}
		cmds = append(cmds, "firewall-cmd --reload 2>&1")
		return strings.Join(cmds, " && "), nil
	default:
		return "", apperr.New("services.firewall_not_detected", "no supported firewall detected (ufw / firewalld)")
	}
}

func DeleteFirewallRule(ctx context.Context, pool *sshpool.Pool, hostID, backend, ruleID string) (string, error) {
	ruleID = strings.TrimSpace(ruleID)
	if ruleID == "" {
		return "", apperr.New("services.firewall_rule_id_required", "rule ID is required")
	}
	var cmd string
	switch backend {
	case "ufw":
		if _, err := strconv.Atoi(ruleID); err != nil {
			return "", apperr.New("services.invalid_ufw_rule_number", "invalid UFW rule number")
		}
		cmd = fmt.Sprintf("ufw --force delete %s 2>&1", ruleID)
	case "firewalld":
		switch {
		case strings.HasPrefix(ruleID, "port:"):
			spec := strings.TrimPrefix(ruleID, "port:")
			cmd = fmt.Sprintf("firewall-cmd --permanent --remove-port=%s && firewall-cmd --reload 2>&1", sshpool.ShellQuote(spec))
		case strings.HasPrefix(ruleID, "service:"):
			spec := strings.TrimPrefix(ruleID, "service:")
			cmd = fmt.Sprintf("firewall-cmd --permanent --remove-service=%s && firewall-cmd --reload 2>&1", sshpool.ShellQuote(spec))
		case strings.HasPrefix(ruleID, "rich:"):
			spec := strings.TrimPrefix(ruleID, "rich:")
			cmd = fmt.Sprintf("firewall-cmd --permanent --remove-rich-rule=%s && firewall-cmd --reload 2>&1", sshpool.ShellQuote(spec))
		default:
			return "", apperr.New("services.unknown_firewalld_rule", "unrecognized firewalld rule")
		}
	default:
		return "", apperr.New("services.unsupported_firewall_backend", "unsupported firewall backend")
	}
	out, err := pool.ExecSudo(ctx, hostID, "", cmd)
	return strings.TrimSpace(out), err
}

func ToggleFirewall(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID, backend string, enable bool) (string, error) {
	var cmd string
	switch backend {
	case "ufw":
		if enable {
			// Ensure SSH ports are allowed before enabling UFW so the user cannot lock themselves out.
			ports := detectProtectedSSHPorts(ctx, st, pool, hostID)
			var pre []string
			for _, p := range ports {
				pre = append(pre, fmt.Sprintf("ufw allow %d/tcp", p))
			}
			cmd = strings.Join(pre, " && ") + " && ufw --force enable 2>&1"
		} else {
			cmd = "ufw disable 2>&1"
		}
	case "firewalld":
		if enable {
			cmd = buildFirewalldEnableCmd(detectProtectedSSHPorts(ctx, st, pool, hostID))
		} else {
			cmd = "systemctl stop firewalld 2>&1"
		}
	default:
		return "", apperr.New("services.firewall_not_detected", "no supported firewall detected (ufw / firewalld)")
	}
	out, err := pool.ExecSudo(ctx, hostID, "", cmd)
	return strings.TrimSpace(out), err
}

// buildFirewalldEnableCmd starts firewalld without locking out SSH: the SSH ports
// are written to the permanent config while the daemon is still stopped
// (firewall-offline-cmd), then added to the runtime and permanent config again
// once it runs. Any failure after start stops the chain with a non-zero exit.
func buildFirewalldEnableCmd(ports []int) string {
	var offline, online []string
	for _, p := range ports {
		spec := fmt.Sprintf("%d/tcp", p)
		offline = append(offline, "firewall-offline-cmd --add-port="+spec+" >/dev/null 2>&1 || true")
		online = append(online, "firewall-cmd --add-port="+spec, "firewall-cmd --permanent --add-port="+spec)
	}
	parts := []string{}
	if len(offline) > 0 {
		parts = append(parts, "if ! systemctl is-active --quiet firewalld && command -v firewall-offline-cmd >/dev/null 2>&1; then "+strings.Join(offline, "; ")+"; fi")
	}
	chain := append([]string{"systemctl enable --now firewalld"}, online...)
	parts = append(parts, strings.Join(chain, " && ")+" 2>&1")
	return strings.Join(parts, "; ")
}
