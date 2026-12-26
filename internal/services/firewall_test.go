package services

import (
	"strings"
	"testing"
)

func TestBuildAddFirewallRuleCmd(t *testing.T) {
	cases := []struct {
		name                         string
		backend, port, proto, action string
		from, fam                    string
		want                         []string
		notWant                      []string
	}{
		{name: "ufw range any splits protocols", backend: "ufw", port: "8000:8010", proto: "any", action: "allow",
			want: []string{"ufw allow '8000:8010/tcp'", "ufw allow '8000:8010/udp'"}},
		{name: "ufw dash range normalized", backend: "ufw", port: "8000-8010", proto: "tcp", action: "allow",
			want: []string{"'8000:8010/tcp'"}},
		{name: "ufw single port any", backend: "ufw", port: "8080", proto: "any", action: "allow",
			want: []string{"ufw allow '8080' 2>&1"}, notWant: []string{"/udp"}},
		{name: "ufw range from source any", backend: "ufw", port: "8000:8010", proto: "any", action: "allow", from: "1.2.3.4", fam: "ipv4",
			want: []string{"proto 'tcp'", "proto 'udp'"}},
		{name: "firewalld service name", backend: "firewalld", port: "http", proto: "tcp", action: "allow",
			want: []string{"--add-service='http'"}, notWant: []string{"--add-port"}},
		{name: "firewalld service from source", backend: "firewalld", port: "http", proto: "any", action: "allow", from: "10.0.0.0/8", fam: "ipv4",
			want: []string{`service name="http"`}, notWant: []string{"port port="}},
		{name: "firewalld deny service", backend: "firewalld", port: "mysql", proto: "tcp", action: "deny",
			want: []string{`rule family="ipv4" service name="mysql" drop`, `rule family="ipv6" service name="mysql" drop`}},
		{name: "firewalld port range", backend: "firewalld", port: "8000:8010", proto: "udp", action: "allow",
			want: []string{"--add-port='8000-8010/udp'"}},
	}
	for _, tc := range cases {
		cmd, err := buildAddFirewallRuleCmd(tc.backend, tc.port, tc.proto, tc.action, tc.from, tc.fam, tc.from != "", "")
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		for _, w := range tc.want {
			if !strings.Contains(cmd, w) {
				t.Errorf("%s: missing %q in %s", tc.name, w, cmd)
			}
		}
		for _, w := range tc.notWant {
			if strings.Contains(cmd, w) {
				t.Errorf("%s: unexpected %q in %s", tc.name, w, cmd)
			}
		}
	}
}

func TestBuildFirewalldEnableCmdPreAllowsSSH(t *testing.T) {
	cmd := buildFirewalldEnableCmd([]int{22, 2222})
	for _, w := range []string{
		"firewall-offline-cmd --add-port=2222/tcp",
		"systemctl enable --now firewalld && firewall-cmd --add-port=22/tcp && firewall-cmd --permanent --add-port=22/tcp",
		"firewall-cmd --permanent --add-port=2222/tcp",
	} {
		if !strings.Contains(cmd, w) {
			t.Errorf("missing %q in %s", w, cmd)
		}
	}
	if strings.Index(cmd, "firewall-offline-cmd") > strings.Index(cmd, "systemctl enable") {
		t.Errorf("offline pre-allow must run before firewalld starts: %s", cmd)
	}
}

func TestParseUFWNumberedInterfaceRules(t *testing.T) {
	out := `Status: active

     To                         Action      From
     --                         ------      ----
[ 1] 22/tcp                     ALLOW IN    Anywhere
[ 2] 8080/tcp on eth0           ALLOW IN    Anywhere
[ 3] Anywhere on wg0            ALLOW IN    10.8.0.0/24
[ 4] Anywhere                   ALLOW OUT   Anywhere on eth1 (out)
[ 5] 8080/tcp (v6) on eth0      ALLOW IN    Anywhere (v6)
`
	rules := parseUFWNumbered(out, map[int]bool{22: true})
	if len(rules) != 5 {
		t.Fatalf("expected 5 rules, got %d: %+v", len(rules), rules)
	}
	if r := rules[1]; r.Port != "8080" || r.Proto != "tcp" || r.Iface != "eth0" {
		t.Errorf("rule 2 = %+v", r)
	}
	if r := rules[2]; r.Port != "Anywhere" || r.Iface != "wg0" || r.From != "10.8.0.0/24" {
		t.Errorf("rule 3 = %+v", r)
	}
	if r := rules[3]; r.Iface != "eth1" || r.From != "Anywhere" {
		t.Errorf("rule 4 = %+v", r)
	}
	if r := rules[4]; !r.V6 || r.Port != "8080" || r.Proto != "tcp" || r.Iface != "eth0" {
		t.Errorf("rule 5 = %+v", r)
	}
	if !rules[0].Protected {
		t.Errorf("rule 1 should be protected")
	}
}
