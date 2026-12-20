package services

import (
	"strings"
	"testing"
)

func TestParseAndCompileCrontab(t *testing.T) {
	raw := `SHELL=/bin/bash
PATH=/usr/local/bin:/usr/bin:/bin

# 每日备份数据库
0 3 * * * /srv/backup.sh >> /var/log/bak.log 2>&1
# [sshpanel-disabled] */5 * * * * /srv/ping.sh
@reboot /srv/start.sh
`
	doc := ParseCrontab(raw, "user")
	if len(doc.EnvLines) != 2 {
		t.Fatalf("expected 2 env lines, got %d", len(doc.EnvLines))
	}
	if len(doc.Jobs) != 3 {
		t.Fatalf("expected 3 jobs, got %d: %+v", len(doc.Jobs), doc.Jobs)
	}
	if doc.Jobs[0].Comment != "每日备份数据库" || !doc.Jobs[0].Enabled || len(doc.Jobs[0].NextRuns) != 5 {
		t.Fatalf("unexpected job[0]: %+v", doc.Jobs[0])
	}
	if doc.Jobs[1].Enabled || doc.Jobs[1].Schedule != "*/5 * * * *" {
		t.Fatalf("unexpected job[1]: %+v", doc.Jobs[1])
	}
	if doc.Jobs[2].Schedule != "@reboot" {
		t.Fatalf("unexpected job[2]: %+v", doc.Jobs[2])
	}

	out, err := CompileCrontab(doc)
	if err != nil {
		t.Fatalf("CompileCrontab err: %v", err)
	}
	if !strings.Contains(out, "# [sshpanel-disabled] */5 * * * * /srv/ping.sh") {
		t.Fatalf("compiled crontab missing disabled marker:\n%s", out)
	}
}

func TestParseUFWAndListeningPorts(t *testing.T) {
	ufwSample := `Status: active

     To                         Action      From
     --                         ------      ----
[ 1] 22/tcp                     ALLOW IN    Anywhere                   # SSH
[ 2] 80/tcp                     ALLOW IN    Anywhere
[ 3] 443/tcp (v6)               ALLOW IN    Anywhere (v6)
`
	rules := parseUFWNumbered(ufwSample, map[int]bool{22: true})
	if len(rules) != 3 {
		t.Fatalf("expected 3 rules, got %d: %+v", len(rules), rules)
	}
	if !rules[0].Protected || rules[0].Comment != "SSH" {
		t.Fatalf("rule[0] unexpected: %+v", rules[0])
	}
	if !rules[2].V6 || rules[2].Port != "443" {
		t.Fatalf("rule[2] unexpected: %+v", rules[2])
	}

	ssSample := `Netid State  Recv-Q Send-Q Local Address:Port Peer Address:Port Process
tcp   LISTEN 0      511    0.0.0.0:80         0.0.0.0:*         users:(("nginx",pid=100,fd=6))
tcp   LISTEN 0      128    127.0.0.1:3306     0.0.0.0:*         users:(("mysqld",pid=200,fd=9))
`
	ports := parseListeningPorts(ssSample, rules)
	if len(ports) != 2 {
		t.Fatalf("expected 2 ports, got %d", len(ports))
	}
	if !ports[0].PublicBind || !ports[0].FirewallHas || ports[0].Process != "nginx" {
		t.Fatalf("port[0] unexpected: %+v", ports[0])
	}
	if ports[1].PublicBind || ports[1].FirewallHas {
		t.Fatalf("port[1] unexpected: %+v", ports[1])
	}
}

func TestParseSupervisorStatus(t *testing.T) {
	sample := `worker:worker_00                 RUNNING   pid 1234, uptime 2 days, 3:10:05
beat                             STOPPED   Oct 10 08:00 AM
broken                           FATAL     Exited too quickly (process log may have details)
`
	procs := parseSupervisorStatus(sample)
	if len(procs) != 3 {
		t.Fatalf("expected 3 procs, got %d", len(procs))
	}
	if procs[0].PID != 1234 || procs[0].State != "RUNNING" {
		t.Fatalf("proc[0] unexpected: %+v", procs[0])
	}
	if procs[2].State != "FATAL" {
		t.Fatalf("proc[2] unexpected: %+v", procs[2])
	}
}

func TestParseAndCompileCaddyfile(t *testing.T) {
	raw := `api.example.com {
	encode gzip
	reverse_proxy 127.0.0.1:8080
}

static.example.com, www.example.com {
	root * /var/www/site
	file_server
}
`
	doc := ParseCaddyfile("/etc/caddy/Caddyfile", raw)
	if !doc.CanStruct || len(doc.Blocks) != 2 {
		t.Fatalf("unexpected caddy doc: %+v", doc)
	}
	if doc.Blocks[0].Upstreams[0] != "127.0.0.1:8080" || doc.Blocks[0].Encode != "gzip" {
		t.Fatalf("block[0] unexpected: %+v", doc.Blocks[0])
	}
	if !doc.Blocks[1].FileServer || doc.Blocks[1].Root != "* /var/www/site" {
		t.Fatalf("block[1] unexpected: %+v", doc.Blocks[1])
	}
	compiled := CompileCaddyBlocks(doc.Blocks)
	if !strings.Contains(compiled, "reverse_proxy 127.0.0.1:8080") || !strings.Contains(compiled, "file_server") {
		t.Fatalf("compiled caddy unexpected:\n%s", compiled)
	}
}

func TestParseListeningPortsMacOSLsof(t *testing.T) {
	sample := `===LSOF===
COMMAND     PID  USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
nginx      1001 danny    6u  IPv4 0x1111111111111111      0t0  TCP *:8080 (LISTEN)
mysqld     2002 danny   24u  IPv4 0x2222222222222222      0t0  TCP 127.0.0.1:3306 (LISTEN)
redis-ser  3003 danny    7u  IPv6 0x3333333333333333      0t0  TCP [::1]:6379 (LISTEN)
`
	ports := parseListeningPorts(sample, nil)
	if len(ports) != 3 {
		t.Fatalf("expected 3 ports, got %d: %+v", len(ports), ports)
	}
	if ports[0].Port != 3306 || ports[0].Process != "mysqld" || ports[0].PublicBind {
		t.Fatalf("port[0] unexpected: %+v", ports[0])
	}
	if ports[1].Port != 6379 || ports[1].Proto != "tcp6" || ports[1].PublicBind {
		t.Fatalf("port[1] unexpected: %+v", ports[1])
	}
	if ports[2].Port != 8080 || !ports[2].PublicBind || ports[2].Process != "nginx" {
		t.Fatalf("port[2] unexpected: %+v", ports[2])
	}
}

func TestFirewallValidationAndCrontabHardening(t *testing.T) {
	// Firewall port & source validation (R-03)
	if err := validateFirewallPort("8080"); err != nil {
		t.Fatalf("valid port rejected: %v", err)
	}
	if err := validateFirewallPort("8000:8010"); err != nil {
		t.Fatalf("valid port range rejected: %v", err)
	}
	for _, bad := range []string{"80;id", "99999", "8010:8000", "$(whoami)", "http;rm"} {
		if err := validateFirewallPort(bad); err == nil {
			t.Errorf("expected bad port %q to be rejected", bad)
		}
	}
	if fam, err := validateFirewallSource("192.168.1.0/24"); err != nil || fam != "ipv4" {
		t.Fatalf("expected ipv4 CIDR valid, got fam=%q err=%v", fam, err)
	}
	if fam, err := validateFirewallSource("2001:db8::/32"); err != nil || fam != "ipv6" {
		t.Fatalf("expected ipv6 CIDR valid, got fam=%q err=%v", fam, err)
	}
	if _, err := validateFirewallSource("1.2.3.4;id"); err == nil {
		t.Fatalf("expected injected source IP to be rejected")
	}

	// Crontab Sunday 7 normalization, standalone comments preservation, UseRaw empty clear (B-09)
	runs, err := ComputeCronNextRuns("0 2 * * 7", 5)
	if err != nil || len(runs) != 5 {
		t.Fatalf("expected Sunday 7 cron expression to succeed with 5 runs, got %v (err=%v)", runs, err)
	}
	doc := ParseCrontab("# header comment\n\n# task comment\n0 3 * * 7 /bin/true\n# trailing note\n", "user")
	compiled, err := CompileCrontab(doc)
	if err != nil {
		t.Fatalf("CompileCrontab failed: %v", err)
	}
	if !strings.Contains(compiled, "# header comment") || !strings.Contains(compiled, "# trailing note") {
		t.Fatalf("standalone comments were dropped:\n%s", compiled)
	}

	// Git URL regex hardening (R-03)
	if httpsRemoteRe.MatchString("https://github.com;id/org/repo") {
		t.Fatalf("expected shell injection in HTTPS host to be rejected")
	}
	if sshRemoteRe.MatchString("git@host$(id):org/repo.git") {
		t.Fatalf("expected command substitution in SSH host to be rejected")
	}
}

func TestCaddyMultiRootAndFileServerArgsPreserved(t *testing.T) {
	raw := `files.example.com {
	root /api/* /srv/api
	root * /srv/web
	encode zstd gzip
	file_server browse
}
`
	doc := ParseCaddyfile("/etc/caddy/Caddyfile", raw)
	if !doc.CanStruct || len(doc.Blocks) != 1 {
		t.Fatalf("unexpected caddy doc: %+v", doc)
	}
	out := CompileCaddyBlocks(doc.Blocks)
	if !strings.Contains(out, "root /api/* /srv/api") || !strings.Contains(out, "root * /srv/web") {
		t.Fatalf("expected multiple root directives preserved:\n%s", out)
	}
	if !strings.Contains(out, "file_server browse") {
		t.Fatalf("expected file_server args preserved:\n%s", out)
	}
}
