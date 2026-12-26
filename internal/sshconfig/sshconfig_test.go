package sshconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseConfig(t *testing.T) {
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	_ = os.MkdirAll(filepath.Join(sshDir, "conf.d"), 0o700)
	write := func(p, s string) { _ = os.WriteFile(p, []byte(s), 0o600) }
	write(filepath.Join(sshDir, "config"), `
# global
Include conf.d/*.conf

Host bastion
  HostName 1.2.3.4
  User jump
  Port 2222
  IdentityFile ~/.ssh/id_jump

Host web-* !web-test
  User deploy
  IdentityFile ~/.ssh/id_web

Host web-1 web-2
  HostName=10.0.0.%h
  ProxyJump bastion
  User ignored-because-first-wins

Host web-test
  HostName 10.0.9.9

Host "quoted host" plain
  HostName "example.com"

Match host *.corp
  User nobody

Host *
  User root
  ServerAliveInterval 30
`)
	write(filepath.Join(sshDir, "conf.d", "a.conf"), `Host db
  HostName db.internal
  ProxyJump jump@1.2.3.4:2222
`)

	res, err := Parse(filepath.Join(sshDir, "config"), home)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Entry{}
	for _, e := range res.Entries {
		by[e.Alias] = e
	}
	if len(res.Files) != 2 {
		t.Fatalf("files %v", res.Files)
	}
	if e := by["bastion"]; e.HostName != "1.2.3.4" || e.User != "jump" || e.Port != 2222 || len(e.IdentityFiles) != 1 || e.IdentityFiles[0] != filepath.Join(sshDir, "id_jump") {
		t.Fatalf("bastion %+v", e)
	}
	// web-1: User from the earlier "web-*" block wins; identity accumulates.
	if e := by["web-1"]; e.User != "deploy" || e.HostName != "10.0.0.web-1" || e.ProxyJump != "bastion" || len(e.IdentityFiles) != 1 {
		t.Fatalf("web-1 %+v", e)
	}
	// web-test is negated out of web-*, so it gets User root from Host *.
	if e := by["web-test"]; e.User != "root" || len(e.IdentityFiles) != 0 {
		t.Fatalf("web-test %+v", e)
	}
	if e := by["db"]; e.HostName != "db.internal" || e.User != "root" || e.ProxyJump != "jump@1.2.3.4:2222" {
		t.Fatalf("db (from Include) %+v", e)
	}
	if e := by["quoted host"]; e.HostName != "example.com" {
		t.Fatalf("quoted %+v", e)
	}
	if _, ok := by["*"]; ok {
		t.Fatal("wildcard must not be an entry")
	}
	if len(res.Warnings) == 0 {
		t.Fatal("Match block should produce a warning")
	}
}

func TestParseProxyJump(t *testing.T) {
	hops := ParseProxyJump("bastion, ops@10.0.0.1:2200 ,[2001:db8::1]:22")
	if len(hops) != 3 || hops[0].Host != "bastion" || hops[1].User != "ops" || hops[1].Port != 2200 || hops[2].Host != "2001:db8::1" || hops[2].Port != 22 {
		t.Fatalf("%+v", hops)
	}
}

func TestIncludeLoopIsSafe(t *testing.T) {
	home := t.TempDir()
	d := filepath.Join(home, ".ssh")
	_ = os.MkdirAll(d, 0o700)
	_ = os.WriteFile(filepath.Join(d, "config"), []byte("Include config\nHost a\n  HostName a.example\n"), 0o600)
	res, err := Parse(filepath.Join(d, "config"), home)
	if err != nil || len(res.Entries) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}
