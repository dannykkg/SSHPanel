package relay_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/relay/client"
	"sshpanel/internal/relay/node"
	"sshpanel/internal/relay/server"
	"sshpanel/internal/relay/wsconn"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func startMockSSHServer(t *testing.T, password string) (port int, cleanup func()) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate host key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}

	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == "tester" && string(pass) == password {
				return &ssh.Permissions{}, nil
			}
			return nil, fmt.Errorf("invalid credentials")
		},
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock ssh: %v", err)
	}

	go func() {
		for {
			nConn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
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
					go func(channel ssh.Channel, in <-chan *ssh.Request) {
						defer channel.Close()
						for req := range in {
							if req.Type == "exec" && len(req.Payload) >= 4 {
								cmdLen := int(req.Payload[0])<<24 | int(req.Payload[1])<<16 | int(req.Payload[2])<<8 | int(req.Payload[3])
								cmd := ""
								if 4+cmdLen <= len(req.Payload) {
									cmd = string(req.Payload[4 : 4+cmdLen])
								}
								_ = req.Reply(true, nil)
								if strings.Contains(cmd, "OSFAMILY=") {
									_, _ = io.WriteString(channel, "OSFAMILY=linux\nOSNAME=MockLinux 1.0\n")
								} else if strings.Contains(cmd, "echo hello-relay") {
									_, _ = io.WriteString(channel, "hello-relay-ok\n")
								} else {
									_, _ = io.WriteString(channel, "ok:"+cmd+"\n")
								}
								_, _ = channel.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
								return
							}
							_ = req.Reply(false, nil)
						}
					}(ch, chReqs)
				}
			}(nConn)
		}
	}()

	return ln.Addr().(*net.TCPAddr).Port, func() { _ = ln.Close() }
}

func TestRelayEndToEndSSHAndIsolation(t *testing.T) {
	tmp := t.TempDir()

	// 1. Start mock local sshd on 127.0.0.1:<random>
	sshPort, stopSSH := startMockSSHServer(t, "secret123")
	defer stopSSH()

	// 2. Start TLS sp-relay with two namespaces (alpha & beta) + self-signed cert pinning
	certPath := filepath.Join(tmp, "tls.crt")
	keyPath := filepath.Join(tmp, "tls.key")
	cert, fp, err := server.LoadOrGenerateSelfSignedCert(certPath, keyPath, []string{"127.0.0.1"})
	if err != nil {
		t.Fatalf("cert gen: %v", err)
	}

	relayStore, err := server.NewStateStore(filepath.Join(tmp, "relay-state.json"))
	if err != nil {
		t.Fatalf("relay state store: %v", err)
	}
	masterTokA := "spm_alpha_secret_token"
	masterTokB := "spm_beta_secret_token"
	if err := relayStore.EnsureNamespace("alpha", "Alpha", masterTokA, 10, 10); err != nil {
		t.Fatalf("ensure ns alpha: %v", err)
	}
	if err := relayStore.EnsureNamespace("beta", "Beta", masterTokB, 10, 10); err != nil {
		t.Fatalf("ensure ns beta: %v", err)
	}

	relaySrv := server.NewRelayServer(server.Config{
		CertFingerprint: fp,
	}, relayStore)

	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
	})
	if err != nil {
		t.Fatalf("tls listen: %v", err)
	}
	httpSrv := &http.Server{Handler: relaySrv.Handler()}
	go func() { _ = httpSrv.Serve(ln) }()
	defer httpSrv.Close()

	endpoint := "wss://" + ln.Addr().String()

	// 3. Setup master Store, Vault, Pool, and Relay client Manager
	st, err := store.NewStore(filepath.Join(tmp, "app-data"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	v := vault.NewVault(st.DataDir(), 0)
	defer v.Close()
	st.BindSecureBackend(v)
	if err := v.Init([]byte("master-pass-123")); err != nil {
		t.Fatalf("vault init: %v", err)
	}
	if err := st.SyncOnUnlock(); err != nil {
		t.Fatalf("sync on unlock: %v", err)
	}

	mgr := client.NewManager(st, v, nil)
	defer mgr.StopAll()

	// Verify mismatched TLS fingerprint is strictly rejected
	wrongFP := "sha256:" + strings.Repeat("0", 64)
	if _, err := mgr.CheckRelayStatus(context.Background(), endpoint, wrongFP, masterTokA, false); err == nil {
		t.Fatalf("expected TLS pin mismatch error, got nil")
	}

	// Verify valid TLS pin succeeds
	statusResp, err := mgr.CheckRelayStatus(context.Background(), endpoint, fp, masterTokA, false)
	if err != nil {
		t.Fatalf("check relay status: %v", err)
	}
	if statusResp.NamespaceID != "alpha" {
		t.Fatalf("expected namespace alpha, got %s", statusResp.NamespaceID)
	}

	// Save Relay A & Relay B profiles in master store + vault
	rpA, err := st.SaveRelay(store.RelayProfile{
		Name:            "Self-Hosted Alpha",
		Kind:            "self_hosted",
		Endpoint:        endpoint,
		CertFingerprint: fp,
		Enabled:         true,
	})
	if err != nil {
		t.Fatalf("save relay A: %v", err)
	}
	if err := v.SetRelaySecret(rpA.ID, &vault.RelaySecret{MasterToken: []byte(masterTokA)}); err != nil {
		t.Fatalf("set relay secret A: %v", err)
	}

	rpB, err := st.SaveRelay(store.RelayProfile{
		Name:            "Tenant Beta",
		Kind:            "official",
		Endpoint:        endpoint,
		CertFingerprint: fp,
		Enabled:         true,
	})
	if err != nil {
		t.Fatalf("save relay B: %v", err)
	}
	if err := v.SetRelaySecret(rpB.ID, &vault.RelaySecret{MasterToken: []byte(masterTokB)}); err != nil {
		t.Fatalf("set relay secret B: %v", err)
	}

	mgr.SyncSubscriptions()

	// 4. Master A creates JoinBundle; controlled node registers and comes online
	jb, err := mgr.CreateJoinBundle(context.Background(), rpA.ID, "home-nas", 10, 1)
	if err != nil {
		t.Fatalf("create join bundle: %v", err)
	}

	nodeCfg, err := node.RegisterWithBundle(context.Background(), jb.Bundle, "home-nas", "cli", sshPort, false, nil)
	if err != nil {
		t.Fatalf("register node: %v", err)
	}

	ag := node.NewAgent(nil)
	if err := ag.Start(nodeCfg); err != nil {
		t.Fatalf("start node agent: %v", err)
	}
	defer ag.Stop()

	// Wait until node is online in Relay A
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		nodesA, err := mgr.FetchNodes(context.Background(), rpA.ID)
		if err == nil && len(nodesA) == 1 && nodesA[0].Online && nodesA[0].SSHReady {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	nodesA, err := mgr.FetchNodes(context.Background(), rpA.ID)
	if err != nil || len(nodesA) != 1 || !nodesA[0].Online {
		t.Fatalf("expected 1 online node in alpha, got %+v (err=%v)", nodesA, err)
	}
	// Verify Relay node automatically reported its local sshd host public key (R-02)
	if strings.TrimSpace(nodesA[0].SSHHostKeyPub) == "" {
		t.Fatalf("expected node to report SSHHostKeyPub automatically, got empty")
	}

	// Verify multi-tenant isolation: Tenant Beta sees 0 nodes and cannot dial Alpha's node!
	nodesB, err := mgr.FetchNodes(context.Background(), rpB.ID)
	if err != nil || len(nodesB) != 0 {
		t.Fatalf("expected 0 nodes in beta, got %+v (err=%v)", nodesB, err)
	}
	if _, err := mgr.DialNode(context.Background(), rpB.ID, nodeCfg.NodeID); err == nil {
		t.Fatalf("expected cross-namespace dial from beta to alpha node to be rejected")
	}

	// 5. Connect sshpool.Pool end-to-end through Relay -> Node Agent -> Mock SSH Server
	pool := sshpool.NewPool(st, v)
	defer pool.CloseAll()
	pool.SetRelayDialer(mgr)

	hostMeta, err := st.SaveHost(store.HostMeta{
		Alias:       "home-nas",
		Name:        "Home NAS",
		Username:    "tester",
		AuthType:    "password",
		ConnMode:    "relay",
		RelayID:     rpA.ID,
		RelayNodeID: nodeCfg.NodeID,
	})
	if err != nil {
		t.Fatalf("save relay host: %v", err)
	}
	if err := v.SetHostSecret(hostMeta.ID, &vault.HostSecret{Password: []byte("secret123")}); err != nil {
		t.Fatalf("set host secret: %v", err)
	}

	testRes, err := pool.TestAndFetchHostKey(context.Background(), hostMeta, &vault.HostSecret{Password: []byte("secret123")})
	if err != nil {
		t.Fatalf("TestAndFetchHostKey over relay failed: %v", err)
	}
	if testRes.HostKeyPub == "" || testRes.OSName != "MockLinux 1.0" {
		t.Fatalf("unexpected test connect result: %+v", testRes)
	}

	out, err := pool.Exec(context.Background(), hostMeta.ID, "", "echo hello-relay")
	if err != nil {
		t.Fatalf("pool.Exec over relay failed: %v", err)
	}
	if !strings.Contains(out, "hello-relay-ok") {
		t.Fatalf("unexpected exec output: %q", out)
	}

	// 6. Revoke node from Master A -> agent should transition to revoked and stop reconnecting
	if err := mgr.RevokeNode(context.Background(), rpA.ID, nodeCfg.NodeID); err != nil {
		t.Fatalf("revoke node: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ag.Status().State == "revoked" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if ag.Status().State != "revoked" {
		t.Fatalf("expected agent state revoked, got %s", ag.Status().State)
	}
}

func TestRelayInstallScriptHardeningAndLocalSSHBanner(t *testing.T) {
	dataDir := t.TempDir()
	cert, fp, err := server.LoadOrGenerateSelfSignedCert(
		filepath.Join(dataDir, "tls.crt"),
		filepath.Join(dataDir, "tls.key"),
		[]string{"127.0.0.1"},
	)
	if err != nil {
		t.Fatalf("tls: %v", err)
	}
	pin := wsconn.CertPubKeyPinFromDER(cert.Certificate[0])
	if pin == "" {
		t.Fatalf("expected non-empty pubkey pin")
	}
	st, err := server.NewStateStore(filepath.Join(dataDir, "relay-state.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	srv := server.NewRelayServer(server.Config{
		CertFingerprint: fp,
		CertPubKeyPin:   pin,
	}, st)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
	})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	httpSrv := &http.Server{Handler: srv.Handler()}
	go httpSrv.Serve(ln)
	defer httpSrv.Close()

	httpClient := &http.Client{
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		Timeout:   5 * time.Second,
	}

	// 1. Malicious Host header must be rejected with 400 (R-01)
	badReq, _ := http.NewRequest("GET", "https://"+ln.Addr().String()+"/install-node.sh", nil)
	badReq.Host = `evil.com";id;#`
	resp, err := httpClient.Do(badReq)
	if err != nil {
		t.Fatalf("bad host req: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for malicious Host header, got %d", resp.StatusCode)
	}

	// 2. Valid install-node.sh must pin TLS pubkey (no bare curl -k) and include SHA-256 verification
	okResp, err := httpClient.Get("https://" + ln.Addr().String() + "/install-node.sh")
	if err != nil {
		t.Fatalf("valid install-node.sh req: %v", err)
	}
	bodyBytes, _ := io.ReadAll(okResp.Body)
	okResp.Body.Close()
	body := string(bodyBytes)
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", okResp.StatusCode)
	}
	if !strings.Contains(body, `curl -fsSLk --pinnedpubkey "${PINNED_PUBKEY}"`) || !strings.Contains(body, pin) {
		t.Fatalf("install script missing pinned curl command or pin:\n%s", body)
	}
	if !strings.Contains(body, `curl -fsSL "${BIN_URL}"`) {
		t.Fatalf("install script fallback branch must enforce TLS verification without -k:\n%s", body)
	}

	// 3. ProbeLocalSSH must reject non-SSH TCP services (R-04)
	fakeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer fakeLn.Close()
	go func() {
		for {
			c, err := fakeLn.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("HTTP/1.1 200 OK\r\n\r\n"))
			c.Close()
		}
	}()
	fakePort := fakeLn.Addr().(*net.TCPAddr).Port
	if node.ProbeLocalSSH(fakePort) {
		t.Fatalf("expected ProbeLocalSSH to reject non-SSH HTTP server on port %d", fakePort)
	}
}
