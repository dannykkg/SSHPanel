package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAutoBackupBoundedRetentionAndGuard(t *testing.T) {
	dir := t.TempDir()
	v := NewVault(dir, 15)
	defer v.Close()

	cur := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	v.nowFn = func() time.Time { return cur }

	pwd := []byte("master-pass-123")
	if err := v.Init(pwd); err != nil {
		t.Fatal(err)
	}

	// Simulate 40 daily saves across 6 weeks — verify strict caps (1 prev + 7 daily + 4 weekly).
	for day := 0; day < 40; day++ {
		cur = cur.Add(24 * time.Hour)
		if err := v.SetHostSecret(fmt.Sprintf("host-%02d", day), &HostSecret{
			Password: []byte(fmt.Sprintf("secret-%02d", day)),
		}); err != nil {
			t.Fatal(err)
		}
	}

	bdir := v.AutoBackupDir()
	daily := listTierFiles(bdir, dailyBackupPrefix)
	weekly := listTierFiles(bdir, weeklyBackupPrefix)
	if len(daily) != maxDailyBackups {
		t.Fatalf("expected %d daily backups, got %d: %v", maxDailyBackups, len(daily), daily)
	}
	if len(weekly) != maxWeeklyBackups {
		t.Fatalf("expected %d weekly backups, got %d: %v", maxWeeklyBackups, len(weekly), weekly)
	}
	if _, err := os.Stat(filepath.Join(bdir, prevBackupName)); err != nil {
		t.Fatalf("expected %s to exist: %v", prevBackupName, err)
	}

	// Simulate 5 sudden shrink events (>25% drop from >4KB) — guard must trigger and cap at 3.
	bigPayload := strings.Repeat("A", 12000)
	for i := 0; i < 5; i++ {
		cur = cur.Add(10 * time.Second)
		if err := v.SetEncryptedState([]byte(fmt.Sprintf(`{"blob":"%s-%d"}`, bigPayload, i))); err != nil {
			t.Fatal(err)
		}
		cur = cur.Add(10 * time.Second)
		if err := v.SetEncryptedState([]byte(`{"blob":"tiny"}`)); err != nil {
			t.Fatal(err)
		}
	}

	guards := listTierFiles(bdir, guardBackupPrefix)
	if len(guards) != maxGuardBackups {
		t.Fatalf("expected %d guard backups, got %d: %v", maxGuardBackups, len(guards), guards)
	}

	list, err := v.ListAutoBackups()
	if err != nil {
		t.Fatal(err)
	}
	maxTotal := 1 + maxGuardBackups + maxDailyBackups + maxWeeklyBackups
	if len(list) > maxTotal {
		t.Fatalf("total auto backups %d exceeded hard cap %d", len(list), maxTotal)
	}

	// Verify the latest guard backup is a valid, restorable vault containing the big payload.
	guardPath := filepath.Join(bdir, guards[len(guards)-1])
	guardRaw, err := os.ReadFile(guardPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyBackup(guardRaw, pwd); err != nil {
		t.Fatalf("guard backup failed verification: %v", err)
	}
	kept, err := v.ImportBackup(guardRaw, pwd)
	if err != nil {
		t.Fatalf("import guard backup failed: %v", err)
	}
	if kept == "" {
		t.Fatal("expected replaced vault to be preserved beside vault.enc")
	}
	if err := v.Unlock(pwd); err != nil {
		t.Fatalf("unlock after restoring guard backup failed: %v", err)
	}
	restoredState, err := v.GetEncryptedState()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(restoredState), bigPayload) {
		t.Fatal("restored guard backup did not preserve pre-shrink state")
	}
}

func TestAutoBackupUnlockDedup(t *testing.T) {
	dir := t.TempDir()
	v := NewVault(dir, 15)
	defer v.Close()

	cur := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	v.nowFn = func() time.Time { return cur }

	pwd := []byte("pass-1234")
	if err := v.Init(pwd); err != nil {
		t.Fatal(err)
	}
	v.Lock("test")

	// Day 1 unlock creates 1 daily + 1 weekly snapshot.
	if err := v.Unlock(pwd); err != nil {
		t.Fatal(err)
	}
	v.Lock("test")

	// Day 2 unlock with identical unchanged vault.enc should NOT create a redundant copy.
	cur = cur.Add(24 * time.Hour)
	if err := v.Unlock(pwd); err != nil {
		t.Fatal(err)
	}
	if daily := listTierFiles(v.AutoBackupDir(), dailyBackupPrefix); len(daily) != 1 {
		t.Fatalf("expected unchanged vault unlock to skip duplicate daily copy, got %v", daily)
	}
}
