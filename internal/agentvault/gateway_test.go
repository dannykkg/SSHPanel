package agentvault

import (
	"os"
	"testing"
	"time"

	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func newGatewayServer(t *testing.T) (*Server, *vault.Vault, store.HostMeta, chan ApprovalRequest, chan string) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "sp-gw-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewVault(dir, 15)
	t.Cleanup(v.Close)
	if err := v.Init([]byte("test-master")); err != nil {
		t.Fatal(err)
	}
	cfg := st.GetSettings()
	cfg.AgentGlobalEnabled = true
	_ = st.SaveSettings(cfg)
	h, err := st.SaveHost(store.HostMeta{Alias: "k1", Name: "Key host", Host: "10.0.0.1", Port: 22, Username: "root", AuthType: "ssh_key", AllowAgent: true,
		HostKeyPub: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGatewayTestKey"})
	if err != nil {
		t.Fatal(err)
	}
	_ = v.SetHostSecret(h.ID, &vault.HostSecret{PrivateKeyPEM: generateTestEd25519PEM(t)})
	srv, err := NewServer(dir, st, v, sshpool.NewPool(st, v))
	if err != nil {
		t.Fatal(err)
	}
	srv.SetApprovalTimeout(2 * time.Second)
	reqs := make(chan ApprovalRequest, 4)
	locked := make(chan string, 4)
	srv.SetApprovalHandlers(func(r ApprovalRequest) { reqs <- r }, nil, nil)
	srv.SetOnLockedRequest(func(a string) { locked <- a })
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	return srv, v, h, reqs, locked
}

func TestApproveOnceIsNotRemembered(t *testing.T) {
	srv, _, h, reqs, _ := newGatewayServer(t)
	for i := 0; i < 2; i++ {
		done := make(chan RPCResponse, 1)
		go func() { done <- rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "k1", Command: "sp ssh k1 uptime"}) }()
		r := <-reqs
		if !srv.ResolveApprovalOnce(r.ID) {
			t.Fatal("resolve once failed")
		}
		if resp := <-done; !resp.OK || resp.ExecMode != "native" {
			t.Fatalf("round %d: %+v", i, resp)
		}
		if len(srv.GetApprovedHostIDs()) != 0 {
			t.Fatal("once-approval must not remember the host")
		}
	}
	_ = h
}

func TestWindowsClientGetsBuiltinChannel(t *testing.T) {
	srv, _, h, reqs, _ := newGatewayServer(t)
	go func() { r := <-reqs; srv.ResolveApproval(r.ID, true) }()
	resp := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "k1", ClientOS: "windows"})
	if !resp.OK || resp.ExecMode != "builtin" || resp.AgentSock != "" || resp.Host != "" {
		t.Fatalf("windows client must not get a socket agent or the address: %+v", resp)
	}
	_ = h
}

func TestStatusAndLockedNotice(t *testing.T) {
	srv, v, _, _, locked := newGatewayServer(t)
	st := rpc(t, srv.SocketPath(), RPCRequest{Action: "status"})
	if !st.OK || st.Status == nil || st.Status.Vault != "unlocked" || !st.Status.MasterSwitch || st.Status.AllowedHosts != 1 {
		t.Fatalf("status %+v", st.Status)
	}
	v.Lock("manual")
	st = rpc(t, srv.SocketPath(), RPCRequest{Action: "status"})
	if st.Status.Vault != "locked" || st.Status.AllowedHosts != 0 {
		t.Fatalf("locked status must not reveal hosts: %+v", st.Status)
	}
	if r := rpc(t, srv.SocketPath(), RPCRequest{Action: "prepare", Alias: "k1"}); r.OK {
		t.Fatal("prepare must fail while locked")
	}
	select {
	case a := <-locked:
		if a != "k1" {
			t.Fatalf("alias %q", a)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no locked-request notice")
	}
}
