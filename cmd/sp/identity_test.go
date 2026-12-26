//go:build !windows

package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshpanel/internal/agentvault"
)

func TestNativeOpenSSHOptsPinAgentKey(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "sp-id-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := dir + "/ag.sock"
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kr := agent.NewKeyring()
	if err := kr.Add(agent.AddedKey{PrivateKey: priv}); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _ = agent.ServeAgent(kr, c) }()
		}
	}()

	path, err := writeAgentIdentityPub(sock)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	signer, _ := ssh.NewSignerFromKey(priv)
	if want := string(ssh.MarshalAuthorizedKey(signer.PublicKey())); string(b) != want {
		t.Fatalf("pub file = %q, want %q", b, want)
	}

	opts, _ := buildCommonOpenSSHOpts("/usr/local/bin/sp", agentvault.RPCResponse{AgentSock: sock, SessionTicket: "t"}, path)
	joined := strings.Join(opts, " ")
	for _, want := range []string{"IdentitiesOnly=yes", "IdentityFile=" + path, "PasswordAuthentication=no"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("opts missing %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "IdentitiesOnly=no") {
		t.Fatalf("opts must not allow default identity fallback: %s", joined)
	}

	if _, err := writeAgentIdentityPub(dir + "/missing.sock"); err == nil {
		t.Fatal("expected error for an expired agent socket")
	}
}
