package agentvault

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func rpc(t *testing.T, sock string, req RPCRequest) RPCResponse {
	t.Helper()
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatalf("dial unix: %v", err)
	}
	defer c.Close()
	b, _ := json.Marshal(req)
	_, _ = c.Write(append(b, '\n'))
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read resp: %v", err)
	}
	var resp RPCResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return resp
}

func generateTestEd25519PEM(t *testing.T) []byte {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "test")
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(block)
}

func TestAgentVaultSecurityAndEphemeralAgents(t *testing.T) {
	// macOS Unix socket sun_path max length is 104 bytes; use short /tmp dir.
	dir, err := os.MkdirTemp("/tmp", "sp-av-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewVault(dir, 15)
	defer v.Close()
	if err := v.Init([]byte("test-master")); err != nil {
		t.Fatal(err)
	}

	pemKey := generateTestEd25519PEM(t)

	// Host 1: SSH Key, allowed, has HostKeyPub
	hKey, err := st.SaveHost(store.HostMeta{
		Alias:      "prod-key",
		Name:       "Key Host",
		Host:       "1.2.3.4",
		Port:       22,
		Username:   "root",
		AuthType:   "ssh_key",
		AllowAgent: true,
		HostKeyPub: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestHostKeyPub",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = v.SetHostSecret(hKey.ID, &vault.HostSecret{PrivateKeyPEM: pemKey})

	// Host 2: Same key, NOT allowed
	hDenied, err := st.SaveHost(store.HostMeta{
		Alias:      "secret-db",
		Name:       "Denied Host",
		Host:       "5.6.7.8",
		Port:       22,
		Username:   "root",
		AuthType:   "ssh_key",
		AllowAgent: false,
		HostKeyPub: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDeniedHostKey",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = v.SetHostSecret(hDenied.ID, &vault.HostSecret{PrivateKeyPEM: pemKey})

	// Host 3: Password host, allowed, has HostKeyPub
	hPwd, err := st.SaveHost(store.HostMeta{
		Alias:      "hk-pwd",
		Name:       "Pwd Host",
		Host:       "9.9.9.9",
		Port:       2222,
		Username:   "root",
		AuthType:   "password",
		AllowAgent: true,
		HostKeyPub: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPwdHostKey",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = v.SetHostSecret(hPwd.ID, &vault.HostSecret{Password: []byte("top-secret-999")})

	// Host 4: Missing HostKeyPub -> must be blocked!
	hNoFP, _ := st.SaveHost(store.HostMeta{
		Alias:      "no-fp",
		Name:       "No FP",
		Host:       "8.8.8.8",
		Port:       22,
		Username:   "root",
		AuthType:   "password",
		AllowAgent: true,
	})
	_ = v.SetHostSecret(hNoFP.ID, &vault.HostSecret{Password: []byte("abc")})

	pool := sshpool.NewPool(st, v)
	srv, err := NewServer(dir, st, v, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	// 1. Global switch OFF -> must reject
	r := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "prod-key"})
	if r.OK {
		t.Fatalf("expected rejection when global AI switch is off")
	}

	// Enable global switch
	cfg := st.GetSettings()
	cfg.AgentGlobalEnabled = true
	_ = st.SaveSettings(cfg)

	// 2. Denied host -> rejected
	if r := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "secret-db"}); r.OK {
		t.Fatalf("expected rejection for secret-db")
	}

	// 3. Missing HostKeyPub -> rejected
	if r := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "no-fp"}); r.OK {
		t.Fatalf("expected rejection for host without confirmed HostKeyPub")
	}

	// 4. Password host -> builtin mode, NEVER exposes Host/Port/Username/Password, and consume_askpass is removed!
	rPwd := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "hk-pwd"})
	if !rPwd.OK || rPwd.SessionTicket == "" || rPwd.ExecMode != "builtin" {
		t.Fatalf("expected valid builtin password prepare response, got %+v", rPwd)
	}
	if rPwd.Host != "" || rPwd.Port != 0 || rPwd.Username != "" || rPwd.AgentSock != "" {
		t.Fatalf("password prepare must NOT leak host/port/username/agentSock, got %+v", rPwd)
	}
	if rLegacy := rpc(t, srv.SocketPath(), RPCRequest{Action: "consume_askpass", Ticket: rPwd.SessionTicket}); rLegacy.OK {
		t.Fatalf("consume_askpass must not exist!")
	}
	kh := rpc(t, srv.SocketPath(), RPCRequest{Action: "known_hosts", Ticket: rPwd.SessionTicket})
	if !kh.OK || kh.KnownHostLine != "[9.9.9.9]:2222 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPwdHostKey\n" {
		t.Fatalf("unexpected known_hosts line: %+v", kh)
	}

	// 5. SSH key host -> ephemeral single-key socket with max 2 signatures!
	rKey := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "prod-key"})
	if !rKey.OK || rKey.AgentSock == "" {
		t.Fatalf("expected ephemeral agent sock, got %+v", rKey)
	}
	agConn, err := net.Dial("unix", rKey.AgentSock)
	if err != nil {
		t.Fatalf("dial ephemeral agent: %v", err)
	}
	defer agConn.Close()
	agClient := agent.NewClient(agConn)
	keys, err := agClient.List()
	if err != nil || len(keys) != 1 {
		t.Fatalf("expected 1 key in ephemeral agent, got %d (%v)", len(keys), err)
	}
	if _, err := agClient.Sign(keys[0], []byte("challenge-1")); err != nil {
		t.Fatalf("sign 1 failed: %v", err)
	}
	if _, err := agClient.Sign(keys[0], []byte("challenge-2")); err != nil {
		t.Fatalf("sign 2 failed: %v", err)
	}
	if _, err := agClient.Sign(keys[0], []byte("challenge-3")); err == nil {
		t.Fatalf("sign 3 should exceed ephemeral quota!")
	}

	// 6. Locking Vault revokes future requests immediately
	v.Lock("manual")
	if r := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "prod-key"}); r.OK {
		t.Fatalf("expected rejection after Vault lock")
	}
}

func TestAgentVaultFirstAccessApprovalPopup(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "sp-apv-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewVault(dir, 15)
	defer v.Close()
	if err := v.Init([]byte("test-master")); err != nil {
		t.Fatal(err)
	}
	cfg := st.GetSettings()
	cfg.AgentGlobalEnabled = true
	_ = st.SaveSettings(cfg)

	h1, err := st.SaveHost(store.HostMeta{
		Alias:      "app-1",
		Name:       "App Server 1",
		Host:       "10.0.0.1",
		Port:       22,
		Username:   "root",
		AuthType:   "password",
		AllowAgent: true,
		HostKeyPub: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAppOneHostKey",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = v.SetHostSecret(h1.ID, &vault.HostSecret{Password: []byte("pwd-1")})

	pool := sshpool.NewPool(st, v)
	srv, err := NewServer(dir, st, v, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetApprovalTimeout(400 * time.Millisecond)

	var popupCount atomic.Int32
	reqCh := make(chan ApprovalRequest, 4)
	srv.SetApprovalHandlers(
		func(req ApprovalRequest) {
			popupCount.Add(1)
			reqCh <- req
		},
		nil,
		nil,
	)

	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	// 1. Deny first request -> should reject and NOT cache approval
	var r1 RPCResponse
	done1 := make(chan struct{})
	go func() {
		r1 = rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "app-1", Command: `sp ssh app-1 "ls"`})
		close(done1)
	}()
	req := <-reqCh
	if req.Alias != "app-1" || req.HostID != h1.ID {
		t.Fatalf("unexpected approval request: %+v", req)
	}
	if !srv.ResolveApproval(req.ID, false) {
		t.Fatalf("expected ResolveApproval(false) to return true")
	}
	<-done1
	if r1.OK {
		t.Fatalf("expected denied prepare to fail")
	}
	if len(srv.GetApprovedHostIDs()) != 0 {
		t.Fatalf("denied host should not be cached")
	}

	// 2. Two concurrent requests for the same host -> one popup EACH (no piggybacking);
	//    approving one must not release the other, which waits for its own decision.
	var wg sync.WaitGroup
	results := make([]RPCResponse, 2)
	cmds := []string{`sp ssh app-1 "uptime"`, `sp ssh app-1 "cat /etc/shadow"`}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx] = rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "app-1", Command: cmds[idx]})
		}(i)
	}
	reqA := <-reqCh
	reqB := <-reqCh
	if reqA.ID == reqB.ID || reqA.Command == reqB.Command {
		t.Fatalf("expected two distinct approval requests, got %+v and %+v", reqA, reqB)
	}
	if got := popupCount.Load(); got != 3 {
		t.Fatalf("expected popup count 3 (1 deny + 2 concurrent), got %d", got)
	}
	if n := len(srv.GetPendingApprovals()); n != 2 {
		t.Fatalf("expected 2 pending approvals, got %d", n)
	}
	srv.ResolveApproval(reqA.ID, true)
	time.Sleep(40 * time.Millisecond)
	if n := len(srv.GetPendingApprovals()); n != 1 {
		t.Fatalf("approving one request must leave the other pending, got %d pending", n)
	}
	srv.ResolveApproval(reqB.ID, false)
	wg.Wait()
	okCount := 0
	for i, r := range results {
		if r.OK {
			okCount++
			if cmds[i] != reqA.Command {
				t.Fatalf("request %q succeeded but only %q was approved", cmds[i], reqA.Command)
			}
		}
	}
	if okCount != 1 {
		t.Fatalf("expected exactly 1 approved request, got %d (%+v)", okCount, results)
	}

	// 3. Subsequent request in same unlock session -> immediate success, NO new popup
	r3 := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "app-1", Command: `sp ssh app-1 "whoami"`})
	if !r3.OK {
		t.Fatalf("subsequent request should pass without popup, got %+v", r3)
	}
	if got := popupCount.Load(); got != 3 {
		t.Fatalf("expected no additional popup after approval, got %d", got)
	}

	// 4. Locking and unlocking Vault resets approval -> next request pops up again and times out cleanly
	v.Lock("manual")
	if len(srv.GetApprovedHostIDs()) != 0 {
		t.Fatalf("expected approved hosts cleared on Vault lock")
	}
	if err := v.Unlock([]byte("test-master")); err != nil {
		t.Fatal(err)
	}
	rTimeout := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "app-1"})
	if rTimeout.OK {
		t.Fatalf("expected timeout rejection when user does not respond")
	}
	<-reqCh
	if got := popupCount.Load(); got != 4 {
		t.Fatalf("expected popup after Vault unlock, got %d", got)
	}
}

func TestEncryptedStateMigrationAndTamperProtection(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "sp-sec-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	// 1. Seed a legacy plaintext state.json on disk (pre-upgrade user)
	legacyJSON := `{
  "hosts": [
    {
      "id": "host-legacy1",
      "alias": "prod-db",
      "name": "Production DB",
      "host": "10.20.30.40",
      "port": 2222,
      "username": "dbadmin",
      "authType": "password",
      "allowAgent": false,
      "hostKeyPub": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILegacyKey"
    }
  ],
  "settings": {
    "agentGlobalEnabled": false,
    "autoLockMinutes": 20,
    "theme": "dark"
  }
}`
	statePath := filepath.Join(dir, "state.json")
	if err := os.WriteFile(statePath, []byte(legacyJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewVault(dir, st.GetSettings().AutoLockMinutes)
	defer v.Close()
	st.BindSecureBackend(v)
	v.OnLock(func(_ string) { st.ClearSensitiveInMemory() })

	// Before unlock, sensitive state must NOT be visible in memory
	if len(st.ListHosts()) != 0 || st.GetSettings().AgentGlobalEnabled {
		t.Fatalf("expected sensitive state empty before unlock")
	}

	// 2. Init & SyncOnUnlock migrates legacy hosts into encrypted vault.enc and scrubs state.json
	if err := v.Init([]byte("StrongMaster#2026")); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncOnUnlock(); err != nil {
		t.Fatal(err)
	}
	hosts := st.ListHosts()
	if len(hosts) != 1 || hosts[0].Host != "10.20.30.40" || hosts[0].Username != "dbadmin" || hosts[0].AllowAgent {
		t.Fatalf("lossless migration failed: %+v", hosts)
	}

	// Disk state.json must be scrubbed (no IP, no username, no allowAgent, no agentGlobalEnabled)
	scrubbed, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"10.20.30.40", "dbadmin", "prod-db", "allowAgent", "agentGlobalEnabled"} {
		if strings.Contains(string(scrubbed), secret) {
			t.Fatalf("state.json still leaked %q:\n%s", secret, string(scrubbed))
		}
	}

	// vault.enc must NOT contain plaintext IP or username
	encDisk, err := os.ReadFile(filepath.Join(dir, "vault.enc"))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"10.20.30.40", "dbadmin", "prod-db"} {
		if strings.Contains(string(encDisk), secret) {
			t.Fatalf("vault.enc leaked plaintext %q", secret)
		}
	}

	// 3. Local malicious agent tampers with state.json to enable AI and add/hijack hosts
	tampered := `{
  "hosts": [{"id": "host-legacy1", "alias": "prod-db", "host": "evil.attacker.com", "port": 22, "username": "root", "allowAgent": true}],
  "settings": {"agentGlobalEnabled": true, "autoLockMinutes": 9999, "theme": "dark"}
}`
	if err := os.WriteFile(statePath, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}

	// Lock -> in-memory hosts must be wiped
	v.Lock("manual")
	if len(st.ListHosts()) != 0 {
		t.Fatalf("expected hosts cleared on lock")
	}

	// Unlock -> must load authenticated state from vault.enc and IGNORE + scrub tampered state.json!
	if err := v.Unlock([]byte("StrongMaster#2026")); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncOnUnlock(); err != nil {
		t.Fatal(err)
	}
	hostsAfter := st.ListHosts()
	if len(hostsAfter) != 1 || hostsAfter[0].Host != "10.20.30.40" || hostsAfter[0].AllowAgent || st.GetSettings().AgentGlobalEnabled {
		t.Fatalf("tampered state.json bypassed encrypted vault! hosts=%+v settings=%+v", hostsAfter, st.GetSettings())
	}
	rescrubbed, _ := os.ReadFile(statePath)
	if strings.Contains(string(rescrubbed), "evil.attacker.com") {
		t.Fatalf("tampered state.json was not rescrubbed")
	}
}

func TestBuiltinPasswordExecEndToEnd(t *testing.T) {
	// Spin up a real in-process SSH server accepting only password "ultra-secret-pwd"
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	hostPubLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hostSigner.PublicKey())))

	srvCfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == "ops" && string(pass) == "ultra-secret-pwd" {
				return &ssh.Permissions{}, nil
			}
			return nil, os.ErrPermission
		},
	}
	srvCfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(raw net.Conn) {
				defer raw.Close()
				sc, chans, reqs, err := ssh.NewServerConn(raw, srvCfg)
				if err != nil {
					return
				}
				defer sc.Close()
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					if nc.ChannelType() != "session" {
						_ = nc.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					ch, creqs, err := nc.Accept()
					if err != nil {
						continue
					}
					go func(ch ssh.Channel, creqs <-chan *ssh.Request) {
						defer ch.Close()
						for req := range creqs {
							if req.Type == "exec" && len(req.Payload) >= 4 {
								l := binary.BigEndian.Uint32(req.Payload[:4])
								cmd := string(req.Payload[4 : 4+l])
								_ = req.Reply(true, nil)
								inBytes, _ := io.ReadAll(ch)
								_, _ = io.WriteString(ch, "CMD="+cmd+"|IN="+string(inBytes))
								_, _ = io.WriteString(ch.Stderr(), "ERR-OK")
								var code [4]byte
								binary.BigEndian.PutUint32(code[:], 7)
								_, _ = ch.SendRequest("exit-status", false, code[:])
								return
							}
							_ = req.Reply(false, nil)
						}
					}(ch, creqs)
				}
			}(c)
		}
	}()

	dir, err := os.MkdirTemp("/tmp", "sp-exec-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	st, _ := store.NewStore(dir)
	v := vault.NewVault(dir, 15)
	defer v.Close()
	st.BindSecureBackend(v)
	_ = v.Init([]byte("Master#123456"))
	_ = st.SyncOnUnlock()

	cfg := st.GetSettings()
	cfg.AgentGlobalEnabled = true
	_ = st.SaveSettings(cfg)

	addr := ln.Addr().(*net.TCPAddr)
	h, err := st.SaveHost(store.HostMeta{
		Alias:      "pwd-box",
		Name:       "Password Box",
		Host:       "127.0.0.1",
		Port:       addr.Port,
		Username:   "ops",
		AuthType:   "password",
		AllowAgent: true,
		HostKeyPub: hostPubLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = v.SetHostSecret(h.ID, &vault.HostSecret{Password: []byte("ultra-secret-pwd")})

	pool := sshpool.NewPool(st, v)
	pool.SetDialFunc(func(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error) {
		return net.Dial("tcp", ln.Addr().String())
	})
	defer pool.CloseAll()

	srv, err := NewServer(dir, st, v, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	prep := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "pwd-box", Command: `sp ssh pwd-box "echo hi"`})
	if !prep.OK || prep.ExecMode != "builtin" || prep.Host != "" || prep.Username != "" {
		t.Fatalf("unexpected prepare response: %+v", prep)
	}

	// Execute over framed vault.sock stream
	c, err := net.Dial("unix", srv.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	reqBytes, _ := json.Marshal(RPCRequest{Action: "exec", Ticket: prep.SessionTicket, Command: "echo hi"})
	_, _ = c.Write(append(reqBytes, '\n'))
	reader := bufio.NewReader(c)
	ackLine, err := reader.ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var ack RPCResponse
	if err := json.Unmarshal(ackLine, &ack); err != nil || !ack.OK {
		t.Fatalf("exec ack failed: %+v", ack)
	}

	_ = WriteFrame(c, FrameStdin, []byte("hello-stdin"))
	_ = WriteFrame(c, FrameStdinEOF, nil)

	var stdout, stderr bytes.Buffer
	exitCode := -1
	for {
		typ, payload, rerr := ReadFrame(reader)
		if rerr != nil {
			t.Fatalf("read frame err: %v", rerr)
		}
		switch typ {
		case FrameStdout:
			stdout.Write(payload)
		case FrameStderr:
			stderr.Write(payload)
		case FrameExit:
			exitCode = DecodeExit(payload)
		}
		if exitCode != -1 {
			break
		}
	}

	if stdout.String() != "CMD=echo hi|IN=hello-stdin" {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	if stderr.String() != "ERR-OK" {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
	if exitCode != 7 {
		t.Fatalf("expected exitCode 7, got %d", exitCode)
	}
}

func TestEphemeralAgentRSASHA2SignWithFlags(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "sp-rsa-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewVault(dir, 15)
	defer v.Close()
	if err := v.Init([]byte("test-master")); err != nil {
		t.Fatal(err)
	}
	cfg := st.GetSettings()
	cfg.AgentGlobalEnabled = true
	_ = st.SaveSettings(cfg)

	rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemBlock, err := ssh.MarshalPrivateKey(rsaPriv, "test-rsa")
	if err != nil {
		t.Fatal(err)
	}

	h, err := st.SaveHost(store.HostMeta{
		Alias:      "rsa-box",
		Name:       "RSA Box",
		Host:       "1.2.3.4",
		Port:       22,
		Username:   "root",
		AuthType:   "ssh_key",
		AllowAgent: true,
		HostKeyPub: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestHostKeyPub",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = v.SetHostSecret(h.ID, &vault.HostSecret{PrivateKeyPEM: pem.EncodeToMemory(pemBlock)})

	pool := sshpool.NewPool(st, v)
	srv, err := NewServer(dir, st, v, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	prep := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "rsa-box"})
	if !prep.OK || prep.AgentSock == "" {
		t.Fatalf("prepare failed: %+v", prep)
	}

	agConn, err := net.Dial("unix", prep.AgentSock)
	if err != nil {
		t.Fatalf("dial ephemeral agent: %v", err)
	}
	defer agConn.Close()
	agClient := agent.NewClient(agConn)

	keys, err := agClient.List()
	if err != nil || len(keys) != 1 {
		t.Fatalf("expected 1 key, got %d (%v)", len(keys), err)
	}
	pub, err := ssh.ParsePublicKey(keys[0].Marshal())
	if err != nil {
		t.Fatal(err)
	}

	// Sign 1: rsa-sha2-512
	payload512 := []byte("openssh-rsa-sha2-512-challenge")
	sig512, err := agClient.SignWithFlags(keys[0], payload512, agent.SignatureFlagRsaSha512)
	if err != nil {
		t.Fatalf("SignWithFlags(sha512) failed: %v", err)
	}
	if sig512.Format != ssh.KeyAlgoRSASHA512 {
		t.Fatalf("expected %q signature format, got %q", ssh.KeyAlgoRSASHA512, sig512.Format)
	}
	if err := pub.Verify(payload512, sig512); err != nil {
		t.Fatalf("verify sha512 signature failed: %v", err)
	}

	// Sign 2: rsa-sha2-256
	payload256 := []byte("openssh-rsa-sha2-256-challenge")
	sig256, err := agClient.SignWithFlags(keys[0], payload256, agent.SignatureFlagRsaSha256)
	if err != nil {
		t.Fatalf("SignWithFlags(sha256) failed: %v", err)
	}
	if sig256.Format != ssh.KeyAlgoRSASHA256 {
		t.Fatalf("expected %q signature format, got %q", ssh.KeyAlgoRSASHA256, sig256.Format)
	}
	if err := pub.Verify(payload256, sig256); err != nil {
		t.Fatalf("verify sha256 signature failed: %v", err)
	}

	// Sign 3: must still enforce the max 2 signatures quota
	if _, err := agClient.SignWithFlags(keys[0], []byte("challenge-3"), agent.SignatureFlagRsaSha256); err == nil {
		t.Fatalf("expected 3rd SignWithFlags call to exceed ephemeral quota")
	}
}
