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
