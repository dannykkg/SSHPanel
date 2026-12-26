package sshpool

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// startSilentSSHServer accepts one SSH connection and never answers global
// requests, like a peer whose network path silently died.
func startSilentSSHServer(t *testing.T, answer bool) string {
	t.Helper()
	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		sConn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
		if err != nil {
			return
		}
		t.Cleanup(func() { _ = sConn.Close() })
		go func() {
			for range chans {
			}
		}()
		for req := range reqs {
			if answer && req.WantReply {
				_ = req.Reply(false, nil)
			}
			// otherwise: swallow the request without replying
		}
	}()
	return ln.Addr().String()
}

func dialTestClient(t *testing.T, addr string) *ssh.Client {
	t.Helper()
	c, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User:            "u",
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestSendKeepaliveTimesOutOnSilentPeer(t *testing.T) {
	client := dialTestClient(t, startSilentSSHServer(t, false))
	start := time.Now()
	err := sendKeepalive(context.Background(), client, 300*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("keepalive took %v, expected ~300ms", d)
	}
	// The client must be closed so later requests fail fast.
	if _, _, err := client.SendRequest("x", true, nil); err == nil {
		t.Fatal("expected client to be closed after timeout")
	}
}

func TestSendKeepaliveHonorsContext(t *testing.T) {
	client := dialTestClient(t, startSilentSSHServer(t, false))
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := sendKeepalive(ctx, client, time.Minute); err != context.DeadlineExceeded {
		t.Fatalf("expected context deadline, got %v", err)
	}
}

func TestSendKeepaliveHealthyPeer(t *testing.T) {
	client := dialTestClient(t, startSilentSSHServer(t, true))
	if err := sendKeepalive(context.Background(), client, 5*time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
