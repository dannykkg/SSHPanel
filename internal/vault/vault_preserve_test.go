package vault

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// writeVaultFile encrypts an arbitrary secrets JSON the way a (possibly newer) build would.
func writeVaultFile(t *testing.T, dir string, pwd []byte, plain []byte) {
	t.Helper()
	params := Argon2Params{Time: 1, MemoryKB: 8 * 1024, Threads: 1}
	salt := make([]byte, 16)
	nonce := make([]byte, 12)
	_, _ = rand.Read(salt)
	_, _ = rand.Read(nonce)
	ct, err := encryptAESGCM(deriveKey(pwd, salt, params), nonce, plain)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(VaultFile{
		Version: 1, KDF: "argon2id",
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Argon2:     params,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
	})
	if err := os.WriteFile(filepath.Join(dir, "vault.enc"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readVaultPlain(t *testing.T, dir string, pwd []byte) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "vault.enc"))
	if err != nil {
		t.Fatal(err)
	}
	var vf VaultFile
	if err := json.Unmarshal(raw, &vf); err != nil {
		t.Fatal(err)
	}
	salt, _ := base64.StdEncoding.DecodeString(vf.Salt)
	nonce, _ := base64.StdEncoding.DecodeString(vf.Nonce)
	ct, _ := base64.StdEncoding.DecodeString(vf.Ciphertext)
	plain, err := decryptAESGCM(deriveKey(pwd, salt, vf.Argon2), nonce, ct)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(plain, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestVaultPersistKeepsFieldsFromNewerBuild(t *testing.T) {
	dir := t.TempDir()
	pwd := []byte("master-pass-123")
	writeVaultFile(t, dir, pwd, []byte(`{
		"hostCreds":{"h1":{"password":"b2xk","futureOtp":"keep-me"}},
		"gitCreds":{},
		"cloudCreds":{"acc1":{"accessKeyId":"AK","accessKeySecret":"SK"}},
		"cloudCacheKey":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"appState":{"hosts":[],"cloudAccounts":[{"id":"acc1"}]}
	}`))

	v := NewVault(dir, 15)
	defer v.Close()
	if err := v.Unlock(pwd); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if err := v.SetHostSecret("h1", &HostSecret{Password: []byte("new")}); err != nil {
		t.Fatal(err)
	}
	if err := v.SetHostSecret("h2", &HostSecret{Password: []byte("two")}); err != nil {
		t.Fatal(err)
	}

	m := readVaultPlain(t, dir, pwd)
	if _, ok := m["cloudCreds"]; !ok {
		t.Fatal("cloudCreds lost after save")
	}
	if _, ok := m["cloudCacheKey"]; !ok {
		t.Fatal("cloudCacheKey lost after save")
	}
	var hc map[string]map[string]any
	if err := json.Unmarshal(m["hostCreds"], &hc); err != nil {
		t.Fatal(err)
	}
	if hc["h1"]["password"] != base64.StdEncoding.EncodeToString([]byte("new")) {
		t.Fatalf("known field not updated: %v", hc["h1"])
	}
	if hc["h1"]["futureOtp"] != "keep-me" {
		t.Fatalf("unknown nested field lost: %v", hc["h1"])
	}

	// Lock and unlock again: preservation must keep working from what is on disk.
	v.Lock("test")
	if err := v.Unlock(pwd); err != nil {
		t.Fatal(err)
	}
	if err := v.DeleteHostSecret("h1"); err != nil {
		t.Fatal(err)
	}
	m = readVaultPlain(t, dir, pwd)
	if _, ok := m["cloudCreds"]; !ok {
		t.Fatal("cloudCreds lost after second save")
	}
	hc = nil
	if err := json.Unmarshal(m["hostCreds"], &hc); err != nil {
		t.Fatal(err)
	}
	if _, ok := hc["h1"]; ok {
		t.Fatal("deleted host secret came back")
	}

	// Changing the master password re-encrypts everything, unknown fields included.
	if err := v.ChangeMasterPassword(pwd, []byte("another-pass")); err != nil {
		t.Fatal(err)
	}
	m = readVaultPlain(t, dir, []byte("another-pass"))
	if _, ok := m["cloudCreds"]; !ok {
		t.Fatal("cloudCreds lost after password change")
	}
	if v.lastPlain == nil {
		t.Fatal("lastPlain should be kept while unlocked")
	}
	v.Lock("test")
	if v.lastPlain != nil {
		t.Fatal("lastPlain must be wiped on lock")
	}
}
