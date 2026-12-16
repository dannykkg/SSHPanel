package sshpool

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func startMockSSHServer(t *testing.T, expectedUser, expectedPass string) (string, int, string, func()) {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}

	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == expectedUser && string(pass) == expectedPass {
				return &ssh.Permissions{}, nil
			}
			return nil, io.EOF
		},
	}
	cfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	go func() {
		for {
			nConn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				sConn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				defer sConn.Close()
				go ssh.DiscardRequests(reqs)
				for newChan := range chans {
					if newChan.ChannelType() != "session" {
						_ = newChan.Reject(ssh.UnknownChannelType, "unknown")
						continue
					}
					ch, chReqs, err := newChan.Accept()
					if err != nil {
						continue
					}
					go func(c ssh.Channel, in <-chan *ssh.Request) {
						defer c.Close()
						for req := range in {
							switch req.Type {
							case "subsystem":
								if len(req.Payload) >= 4 && string(req.Payload[4:]) == "sftp" {
									_ = req.Reply(true, nil)
									srv, err := sftp.NewServer(c)
									if err == nil {
										_ = srv.Serve()
										_ = srv.Close()
									}
									return
								}
								_ = req.Reply(false, nil)
							case "exec":
								_ = req.Reply(true, nil)
								var payload struct{ Cmd string }
								_ = ssh.Unmarshal(req.Payload, &payload)
								if strings.Contains(payload.Cmd, "echo-hello") {
									_, _ = io.WriteString(c, "hello-from-mock-ssh\n")
								}
								_ = c.CloseWrite()
								_, _ = c.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
								return
							default:
								_ = req.Reply(false, nil)
							}
						}
					}(ch, chReqs)
				}
			}(nConn)
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	pubLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hostSigner.PublicKey())))
	return host, port, pubLine, func() { _ = ln.Close() }
}

func TestPoolRealSSHAuthTOFUAndSFTPGuards(t *testing.T) {
	addr, port, expectedPub, stop := startMockSSHServer(t, "root", "pass-999")
	defer stop()

	dir := t.TempDir()
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewVault(dir, 15)
	defer v.Close()
	if err := v.Init([]byte("master-000")); err != nil {
		t.Fatal(err)
	}

	h, err := st.SaveHost(store.HostMeta{
		Alias:    "local-mock",
		Name:     "Mock Linux",
		Host:     addr,
		Port:     port,
		Username: "root",
		AuthType: "password",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = v.SetHostSecret(h.ID, &vault.HostSecret{Password: []byte("pass-999")})

	pool := NewPool(st, v)
	defer pool.CloseAll()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Exec + TOFU HostKey capture
	out, err := pool.Exec(ctx, h.ID, "", "echo-hello")
	if err != nil || !strings.Contains(out, "hello-from-mock-ssh") {
		t.Fatalf("Exec failed: out=%q err=%v", out, err)
	}
	updatedHost, _ := st.GetHost(h.ID)
	if updatedHost.HostKeyPub != expectedPub {
		t.Fatalf("TOFU host key mismatch: got %q want %q", updatedHost.HostKeyPub, expectedPub)
	}

	// 2. SFTP text write/read + binary NUL guard + 2MB size guard
	workDir := t.TempDir()
	txtFile := workDir + "/hello.conf"
	if err := pool.WriteTextFile(ctx, h.ID, txtFile, "server_name test;\n"); err != nil {
		t.Fatalf("WriteTextFile failed: %v", err)
	}
	gotTxt, err := pool.ReadTextFile(ctx, h.ID, txtFile)
	if err != nil || gotTxt != "server_name test;\n" {
		t.Fatalf("ReadTextFile mismatch: %q (%v)", gotTxt, err)
	}

	// Binary guard
	binFile := workDir + "/bin.dat"
	if err := pool.WriteTextFile(ctx, h.ID, binFile, "PNG\x00\x01\x02binary"); err != nil {
		t.Fatalf("write bin: %v", err)
	}
	if _, err := pool.ReadTextFile(ctx, h.ID, binFile); err == nil || !strings.Contains(err.Error(), ErrBinaryFile.Error()) {
		t.Fatalf("expected ErrBinaryFile, got %v", err)
	}

	// 2MB guard
	bigFile := workDir + "/huge.log"
	if err := pool.WriteTextFile(ctx, h.ID, bigFile, string(bytes.Repeat([]byte("A"), MaxEditableFileBytes+10))); err != nil {
		t.Fatalf("write big: %v", err)
	}
	if _, err := pool.ReadTextFile(ctx, h.ID, bigFile); err == nil || !strings.Contains(err.Error(), ErrFileTooLarge.Error()) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}

	// 3. Tampered HostKeyPub must block connection!
	pool.CloseHost(h.ID)
	_ = st.UpdateHostKeyPub(h.ID, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITamperedKey")
	if _, err := pool.Exec(ctx, h.ID, "", "echo-hello"); err == nil {
		t.Fatalf("expected connection block on host key mismatch!")
	}

	// 4. ScopedAgentRouter mount & unmount isolation
	_, kPriv, _ := ed25519.GenerateKey(rand.Reader)
	pemBlk, _ := ssh.MarshalPrivateKey(kPriv, "")
	rawKey, _, err := ParsePrivateKey(pem.EncodeToMemory(pemBlk), nil)
	if err != nil {
		t.Fatalf("ParsePrivateKey: %v", err)
	}
	router := NewScopedAgentRouter()
	if keys, _ := router.List(); len(keys) != 0 {
		t.Fatalf("expected empty router initially")
	}
	unmount, err := router.MountTemporary(rawKey, "git")
	if err != nil {
		t.Fatalf("MountTemporary: %v", err)
	}
	if keys, _ := router.List(); len(keys) != 1 {
		t.Fatalf("expected 1 mounted key")
	}
	unmount()
	if keys, _ := router.List(); len(keys) != 0 {
		t.Fatalf("expected 0 keys after unmount")
	}
}

func TestScopedAgentRouterRSASHA2SignWithFlags(t *testing.T) {
	rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	router := NewScopedAgentRouter()
	unmount, err := router.MountTemporary(rsaPriv, "git-rsa")
	if err != nil {
		t.Fatal(err)
	}
	defer unmount()

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	go func() { _ = agent.ServeAgent(router, c2) }()

	agClient := agent.NewClient(c1)
	keys, err := agClient.List()
	if err != nil || len(keys) != 1 {
		t.Fatalf("expected 1 key, got %d (%v)", len(keys), err)
	}
	sig, err := agClient.SignWithFlags(keys[0], []byte("git-challenge"), agent.SignatureFlagRsaSha256)
	if err != nil {
		t.Fatalf("SignWithFlags failed: %v", err)
	}
	if sig.Format != ssh.KeyAlgoRSASHA256 {
		t.Fatalf("expected %q, got %q", ssh.KeyAlgoRSASHA256, sig.Format)
	}
}

func TestClampLogLinesAndRangeGuards(t *testing.T) {
	if got := ClampLogLines(0); got != DefaultLogFetchLines {
		t.Fatalf("ClampLogLines(0) = %d, want %d", got, DefaultLogFetchLines)
	}
	if got := ClampLogLines(-5); got != DefaultLogFetchLines {
		t.Fatalf("ClampLogLines(-5) = %d, want %d", got, DefaultLogFetchLines)
	}
	if got := ClampLogLines(500); got != 500 {
		t.Fatalf("ClampLogLines(500) = %d, want 500", got)
	}
	if got := ClampLogLines(5000); got != MaxLogFetchLines {
		t.Fatalf("ClampLogLines(5000) = %d, want %d", got, MaxLogFetchLines)
	}

	var p Pool
	if _, err := p.ReadFileLineRange(context.Background(), "h1", "/var/log/app.log", 1, 1001); err == nil || !strings.Contains(err.Error(), "1000") {
		t.Fatalf("expected 1000-line cap error, got %v", err)
	}
	if _, err := p.ReadFileLineRange(context.Background(), "h1", "/var/log/app.log", 50, 10); err == nil {
		t.Fatalf("expected invalid range error when end < start")
	}

	total, body := parseFileLineRangeOutput("===TOTAL===\n  4820\n===DATA===\nline-10\nline-11\n")
	if total != 4820 || body != "line-10\nline-11\n" {
		t.Fatalf("parseFileLineRangeOutput mismatch: total=%d body=%q", total, body)
	}
}
