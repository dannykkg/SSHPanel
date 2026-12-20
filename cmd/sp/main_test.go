package main

import (
	"errors"
	"strings"
	"testing"

	"sshpanel/internal/agentvault"
)

func TestParseSSHArgs(t *testing.T) {
	cases := []struct {
		args      []string
		wantIdx   int
		wantAlias string
	}{
		{[]string{"aliyun-main", "pm2 status"}, 0, "aliyun-main"},
		{[]string{"-L", "3306:127.0.0.1:3306", "hk-edge"}, 2, "hk-edge"},
		{[]string{"-l", "root", "aliyun-main", "rsync", "--server", "-vlogDtprze.iLsfxCIvu", ".", "/var/www"}, 2, "aliyun-main"},
		{[]string{"-o", "ServerAliveInterval=30", "ubuntu@tokyo-lab", "uptime"}, 2, "tokyo-lab"},
	}
	for _, tc := range cases {
		idx, alias, err := ParseSSHArgs(tc.args)
		if err != nil {
			t.Fatalf("args %v unexpected err: %v", tc.args, err)
		}
		if idx != tc.wantIdx || alias != tc.wantAlias {
			t.Fatalf("args %v: got (%d, %q), want (%d, %q)", tc.args, idx, alias, tc.wantIdx, tc.wantAlias)
		}
	}
}

func TestFormatGuide(t *testing.T) {
	out := formatGuide([]agentvault.AllowedHost{
		{Alias: "aliyun-main", Name: "阿里云主节点", AuthType: "ssh_key", BypassTun: true, OSName: "Ubuntu 24.04", HostKeyReady: true},
		{Alias: "hk-pwd", Name: "香港节点", AuthType: "password", BypassTun: false, HostKeyReady: false},
	}, nil)
	for _, want := range []string{
		"sp list",
		"sp ssh <alias>",
		"sp scp",
		"aliyun-main",
		"绕过TUN",
		"Ubuntu 24.04",
		"hk-pwd",
		"待首连确认指纹",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("guide missing %q:\n%s", want, out)
		}
	}

	errOut := formatGuide(nil, errors.New("vault 已锁定"))
	if !strings.Contains(errOut, "vault 已锁定") {
		t.Fatalf("guide error output missing reason:\n%s", errOut)
	}
}

func TestCombinedShortFlagsAndHelpers(t *testing.T) {
	// Combined short flags like -tl root or -4p 2222 (B-08)
	idx, alias, err := ParseSSHArgs([]string{"-tl", "root", "aliyun-main", "uptime"})
	if err != nil || idx != 2 || alias != "aliyun-main" {
		t.Fatalf("-tl root failed: idx=%d alias=%q err=%v", idx, alias, err)
	}
	idx2, alias2, err2 := ParseSSHArgs([]string{"-4p", "2222", "hk-edge"})
	if err2 != nil || idx2 != 2 || alias2 != "hk-edge" {
		t.Fatalf("-4p 2222 failed: idx=%d alias=%q err=%v", idx2, alias2, err2)
	}
	// Combined flag with attached argument (-lroot)
	idx3, alias3, err3 := ParseSSHArgs([]string{"-tlroot", "tokyo-lab"})
	if err3 != nil || idx3 != 1 || alias3 != "tokyo-lab" {
		t.Fatalf("-tlroot failed: idx=%d alias=%q err=%v", idx3, alias3, err3)
	}

	// stripLoginFlag removes -l user, -luser, and splits -tl user -> -t
	stripped := stripLoginFlag([]string{"-tl", "other", "-v", "uptime"})
	if strings.Join(stripped, " ") != "-t -v uptime" {
		t.Fatalf("stripLoginFlag unexpected: %v", stripped)
	}

	// quoteOpenSSHPath quotes paths with spaces
	if got := quoteOpenSSHPath("/Users/my user/bin/sp"); got != `"/Users/my user/bin/sp"` {
		t.Fatalf("quoteOpenSSHPath unexpected: %q", got)
	}

	// formatSCPHost brackets IPv6
	if got := formatSCPHost("2001:db8::1"); got != "[2001:db8::1]" {
		t.Fatalf("formatSCPHost IPv6 unexpected: %q", got)
	}
	if got := formatSCPHost("10.0.0.1"); got != "10.0.0.1" {
		t.Fatalf("formatSCPHost IPv4 unexpected: %q", got)
	}
}
