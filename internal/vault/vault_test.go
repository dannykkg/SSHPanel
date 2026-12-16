package vault

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestVaultLifecycleAndZeroing(t *testing.T) {
	dir := t.TempDir()
	v := NewVault(dir, 15)
	defer v.Close()

	if v.State() != StateUninitialized {
		t.Fatalf("expected uninitialized, got %s", v.State())
	}
	if err := v.RequireUnlocked(); err != ErrVaultUninitialized {
		t.Fatalf("expected ErrVaultUninitialized, got %v", err)
	}

	if err := v.Init([]byte("master-pass-123")); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if v.State() != StateUnlocked {
		t.Fatalf("expected unlocked, got %s", v.State())
	}

	// Store host secret & git secret
	if err := v.SetHostSecret("h1", &HostSecret{
		Password:      []byte("s3cr3t-pwd"),
		PrivateKeyPEM: []byte("-----BEGIN TEST KEY-----\nabc\n-----END TEST KEY-----"),
	}); err != nil {
		t.Fatalf("SetHostSecret failed: %v", err)
	}
	if err := v.SetGitSecret(&GitSecret{
		ID:       "gc-1",
		Kind:     "https_token",
		Token:    []byte("ghp_testtoken123"),
		Username: "danny",
	}); err != nil {
		t.Fatalf("SetGitSecret failed: %v", err)
	}

	// Ensure vault.enc on disk does NOT contain plaintext secrets
	rawDisk, err := os.ReadFile(filepath.Join(dir, "vault.enc"))
	if err != nil {
		t.Fatalf("read vault.enc: %v", err)
	}
	if bytes.Contains(rawDisk, []byte("s3cr3t-pwd")) || bytes.Contains(rawDisk, []byte("ghp_testtoken123")) {
		t.Fatalf("vault.enc leaked plaintext secret on disk!")
	}

	// Lock & verify locked guard
	lockedEvent := false
	v.OnLock(func(reason string) { lockedEvent = true })
	v.Lock("manual")
	if !lockedEvent || v.State() != StateLocked {
		t.Fatalf("expected locked state and callback")
	}
	if _, err := v.GetHostSecretCopy("h1"); err != ErrVaultLocked {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}

	// Wrong password fails
	if err := v.Unlock([]byte("wrong-pass")); err != ErrWrongPassword {
		t.Fatalf("expected ErrWrongPassword, got %v", err)
	}

	// Correct password unlocks & restores secrets
	if err := v.Unlock([]byte("master-pass-123")); err != nil {
		t.Fatalf("Unlock failed: %v", err)
	}
	hs, err := v.GetHostSecretCopy("h1")
	if err != nil {
		t.Fatalf("GetHostSecretCopy: %v", err)
	}
	if string(hs.Password) != "s3cr3t-pwd" {
		t.Fatalf("password mismatch: %q", hs.Password)
	}
	hs.Zero()
	if hs.Password != nil {
		t.Fatalf("expected Zero to clear password")
	}

	gs, err := v.GetGitSecretCopy("gc-1")
	if err != nil || string(gs.Token) != "ghp_testtoken123" {
		t.Fatalf("git secret mismatch: %v %+v", err, gs)
	}
	gs.Zero()

	// Change master password
	if err := v.ChangeMasterPassword([]byte("wrong"), []byte("new-pass-456")); err != ErrWrongPassword {
		t.Fatalf("expected wrong old password error, got %v", err)
	}
	if err := v.ChangeMasterPassword([]byte("master-pass-123"), []byte("new-pass-456")); err != nil {
		t.Fatalf("ChangeMasterPassword failed: %v", err)
	}
	v.Lock("test")
	if err := v.Unlock([]byte("master-pass-123")); err != ErrWrongPassword {
		t.Fatalf("old password should no longer work")
	}
	if err := v.Unlock([]byte("new-pass-456")); err != nil {
		t.Fatalf("new password unlock failed: %v", err)
	}
}
