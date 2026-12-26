package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func writeKey(t *testing.T, path string, passphrase []byte) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	var blk *pem.Block
	var err error
	if passphrase != nil {
		blk, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "", passphrase)
	} else {
		blk, err = ssh.MarshalPrivateKey(priv, "")
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(blk), 0o600); err != nil {
		t.Fatal(err)
	}
	signer, _ := ssh.NewSignerFromKey(priv)
	_ = os.WriteFile(path+".pub", ssh.MarshalAuthorizedKey(signer.PublicKey()), 0o644)
}

func TestImportSSHConfigEndToEnd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	_ = os.MkdirAll(sshDir, 0o700)
	writeKey(t, filepath.Join(sshDir, "id_shared"), nil)
	writeKey(t, filepath.Join(sshDir, "id_secret"), []byte("pp"))
	_ = os.WriteFile(filepath.Join(sshDir, "config"), []byte(`
Host bastion
  HostName 1.2.3.4
  User ops
  IdentityFile ~/.ssh/id_shared
Host app-1 app.2
  HostName 10.0.0.5
  User deploy
  ProxyJump bastion
  IdentityFile ~/.ssh/id_shared
Host vault-box
  HostName 10.0.0.9
  IdentityFile ~/.ssh/id_secret
Host nokey
  HostName 10.0.0.10
  IdentityFile ~/.ssh/does_not_exist
`), 0o600)

	dataDir := t.TempDir()
	st, err := store.NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewVault(dataDir, 15)
	defer v.Close()
	st.BindSecureBackend(v)
	if err := v.Init([]byte("master-pw")); err != nil {
		t.Fatal(err)
	}
	_ = st.SyncOnUnlock()
	a := &App{ctx: context.Background(), store: st, vault: v, pool: sshpool.NewPool(st, v)}

	scan, err := a.ScanSSHConfig()
	if err != nil || !scan.Found || len(scan.Candidates) != 5 {
		t.Fatalf("scan %+v %v", scan, err)
	}
	by := map[string]SSHImportCandidate{}
	for _, c := range scan.Candidates {
		by[c.Alias] = c
	}
	if by["app.2"].ImportAlias != "app-2" {
		t.Fatalf("alias sanitize: %q", by["app.2"].ImportAlias)
	}
	if by["vault-box"].KeyStatus != "encrypted" || by["vault-box"].KeyFingerprint == "" {
		t.Fatalf("encrypted key: %+v", by["vault-box"])
	}
	if by["nokey"].KeyStatus != "missing" || by["app-1"].JumpAlias != "bastion" {
		t.Fatalf("nokey/jump: %+v %+v", by["nokey"], by["app-1"])
	}

	var items []SSHImportItem
	for _, c := range scan.Candidates {
		items = append(items, SSHImportItem{Alias: c.Alias, ImportAlias: c.ImportAlias})
	}
	res, err := a.ImportSSHHosts(SSHImportRequest{Items: items, Passphrases: map[string]string{filepath.Join(sshDir, "id_secret"): "pp"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 5 || res.KeysAdded != 2 || res.KeysReused != 2 || len(res.NeedSecret) != 1 {
		t.Fatalf("result %+v", res)
	}
	keys, _ := v.ListSSHKeys()
	if len(keys) != 2 {
		t.Fatalf("keys %d", len(keys))
	}
	var shared vault.SSHKeyMeta
	for _, k := range keys {
		if k.Name == "id_shared" {
			shared = k
		}
	}
	if len(shared.HostIDs) != 3 {
		t.Fatalf("shared key should be used by 3 hosts: %+v", shared)
	}
	hosts := map[string]store.HostMeta{}
	for _, h := range st.ListHosts() {
		hosts[h.Alias] = h
	}
	if hosts["app-1"].ConnMode != "jump" || hosts["app-1"].JumpHostID != hosts["bastion"].ID {
		t.Fatalf("jump not linked: %+v", hosts["app-1"])
	}
	sec, err := v.GetHostSecretCopy(hosts["app-1"].ID)
	if err != nil || len(sec.PrivateKeyPEM) == 0 {
		t.Fatalf("host secret resolves through the library: %v", err)
	}
	// Rotating the shared key changes it for every host using it.
	writeKey(t, filepath.Join(sshDir, "id_new"), nil)
	newPem, _ := os.ReadFile(filepath.Join(sshDir, "id_new"))
	if err := a.RotateSSHKey(shared.ID, string(newPem), ""); err != nil {
		t.Fatal(err)
	}
	sec2, _ := v.GetHostSecretCopy(hosts["bastion"].ID)
	if string(sec2.PrivateKeyPEM) != string(newPem) {
		t.Fatal("rotation did not apply to bastion")
	}
	if err := a.DeleteSSHKey(shared.ID); err == nil {
		t.Fatal("deleting a key in use must fail")
	}
	// Scanning again marks the existing hosts and the known keys.
	scan2, _ := a.ScanSSHConfig()
	for _, c := range scan2.Candidates {
		if c.Alias == "vault-box" && (!c.Exists || c.KeyStatus != "inlibrary") {
			t.Fatalf("rescan: %+v", c)
		}
	}
}
