package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupImportAndReset(t *testing.T) {
	dir := t.TempDir()
	v := NewVault(dir, 15)
	defer v.Close()
	if err := v.Init([]byte("old-master")); err != nil {
		t.Fatal(err)
	}
	if err := v.SetHostSecret("h1", &HostSecret{Password: []byte("p1")}); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "b.enc")
	if err := v.ExportBackup(backup); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(backup)
	if err := VerifyBackup(raw, []byte("nope")); err == nil {
		t.Fatal("wrong password must fail")
	}
	if err := VerifyBackup([]byte("not json"), []byte("old-master")); err == nil {
		t.Fatal("garbage must fail")
	}

	// Change data and password after the backup, then restore it.
	_ = v.SetHostSecret("h2", &HostSecret{Password: []byte("p2")})
	if err := v.ChangeMasterPassword([]byte("old-master"), []byte("new-master")); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ImportBackup(raw, []byte("wrong")); err == nil {
		t.Fatal("import with wrong password must fail")
	}
	if v.State() != StateUnlocked {
		t.Fatal("failed import must not touch the current vault")
	}
	kept, err := v.ImportBackup(raw, []byte("old-master"))
	if err != nil {
		t.Fatal(err)
	}
	if v.State() != StateLocked || !strings.Contains(kept, "before-import") {
		t.Fatalf("state=%s kept=%s", v.State(), kept)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatal("previous vault must be kept")
	}
	if err := v.Unlock([]byte("old-master")); err != nil {
		t.Fatal(err)
	}
	if !v.HasHostSecret("h1") || v.HasHostSecret("h2") {
		t.Fatal("restored vault has the wrong content")
	}

	kept2, err := v.Reset()
	if err != nil {
		t.Fatal(err)
	}
	if v.State() != StateUninitialized {
		t.Fatalf("state after reset: %s", v.State())
	}
	if _, err := os.Stat(kept2); err != nil {
		t.Fatal("reset must keep the old file")
	}
	if err := v.Init([]byte("fresh")); err != nil {
		t.Fatal(err)
	}
	if v.HasHostSecret("h1") {
		t.Fatal("reset vault must start empty")
	}
}
