package sshpool

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func mockSFTPPool(t *testing.T) (*Pool, string) {
	t.Helper()
	addr, port, _, stop := startMockSSHServer(t, "root", "pw")
	t.Cleanup(stop)
	dir := t.TempDir()
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewVault(dir, 15)
	t.Cleanup(v.Close)
	if err := v.Init([]byte("master-000")); err != nil {
		t.Fatal(err)
	}
	h, err := st.SaveHost(store.HostMeta{Alias: "mock", Host: addr, Port: port, Username: "root", AuthType: "password"})
	if err != nil {
		t.Fatal(err)
	}
	_ = v.SetHostSecret(h.ID, &vault.HostSecret{Password: []byte("pw")})
	p := NewPool(st, v)
	t.Cleanup(p.CloseAll)
	return p, h.ID
}

func TestRemoteFileOps(t *testing.T) {
	p, hid := mockSFTPPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := t.TempDir()

	newFile := filepath.Join(root, "new.txt")
	if err := p.CreateEmptyFile(ctx, hid, newFile); err != nil {
		t.Fatal(err)
	}
	if err := p.CreateEmptyFile(ctx, hid, newFile); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second create must report existing file, got %v", err)
	}
	if err := p.ChmodPath(ctx, hid, newFile, "640"); err != nil {
		t.Fatal(err)
	}
	// The mock SFTP server writes to the local disk; NTFS has no Unix modes.
	if fi, _ := os.Stat(newFile); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	if err := p.ChmodPath(ctx, hid, newFile, "99"); err == nil {
		t.Fatal("invalid octal must fail")
	}
	other := filepath.Join(root, "other.txt")
	_ = os.WriteFile(other, []byte("x"), 0o644)
	if err := p.RenamePath(ctx, hid, newFile, other); err == nil {
		t.Fatal("rename must not overwrite")
	}
	moved := filepath.Join(root, "moved.txt")
	if err := p.RenamePath(ctx, hid, newFile, moved); err != nil {
		t.Fatal(err)
	}
	if ok, _ := p.PathExists(ctx, hid, moved); !ok {
		t.Fatal("moved file missing")
	}
	if ok, _ := p.PathExists(ctx, hid, newFile); ok {
		t.Fatal("old path still exists")
	}
}

func TestUploadLocalPathsConflictsAndProgress(t *testing.T) {
	p, hid := mockSFTPPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	src, dst := t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(src, "a.txt"), []byte(strings.Repeat("a", 100_000)), 0o644)
	_ = os.MkdirAll(filepath.Join(src, "site", "css"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "site", "index.html"), []byte("<h1>hi</h1>"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "site", "css", "app.css"), []byte(strings.Repeat("c", 50_000)), 0o644)
	_ = os.WriteFile(filepath.Join(dst, "a.txt"), []byte("old"), 0o644)

	var mu sync.Mutex
	var pcts []int
	var final TransferProgress
	cb := func(tp TransferProgress) {
		mu.Lock()
		defer mu.Unlock()
		if tp.Done {
			final = tp
			return
		}
		pcts = append(pcts, tp.Pct)
	}

	// skip: existing a.txt untouched, folder uploaded recursively
	n, err := p.UploadLocalPaths(ctx, hid, "t1", []string{filepath.Join(src, "a.txt"), filepath.Join(src, "site")}, dst, ConflictSkip, cb)
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(b) != "old" {
		t.Fatal("skip must keep the existing file")
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "site", "css", "app.css")); len(b) != 50_000 {
		t.Fatal("nested file not uploaded")
	}
	if !final.Done || final.Pct != 100 || final.FileTotal != 2 {
		t.Fatalf("final %+v", final)
	}
	for i := 1; i < len(pcts); i++ {
		if pcts[i] < pcts[i-1] {
			t.Fatalf("progress went backwards: %v", pcts)
		}
	}

	// rename: a.txt -> "a (1).txt"
	if _, err := p.UploadLocalPaths(ctx, hid, "t2", []string{filepath.Join(src, "a.txt")}, dst, ConflictRename, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a (1).txt")); len(b) != 100_000 {
		t.Fatal("rename conflict did not create a (1).txt")
	}
	// overwrite
	if _, err := p.UploadLocalPaths(ctx, hid, "t3", []string{filepath.Join(src, "a.txt")}, dst, ConflictOverwrite, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); len(b) != 100_000 {
		t.Fatal("overwrite did not replace a.txt")
	}
}

func TestDownloadPathsProgressIsMonotonic(t *testing.T) {
	p, hid := mockSFTPPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	src, dst := t.TempDir(), t.TempDir()
	for _, n := range []string{"1.bin", "2.bin", "3.bin"} {
		_ = os.WriteFile(filepath.Join(src, n), make([]byte, 200_000), 0o644)
	}
	var pcts []int
	var final TransferProgress
	// The mock host is a Linux host whose files live on this machine's disk;
	// give it a forward-slash path on Windows.
	res, err := p.DownloadPaths(ctx, hid, "d1", []string{filepath.ToSlash(src)}, dst, func(tp TransferProgress) {
		if tp.Done {
			final = tp
		} else {
			pcts = append(pcts, tp.Pct)
		}
	})
	if err != nil || res.FileCount != 3 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	for i := 1; i < len(pcts); i++ {
		if pcts[i] < pcts[i-1] {
			t.Fatalf("progress went backwards: %v", pcts)
		}
	}
	if final.Pct != 100 || final.Total != 600_000 {
		t.Fatalf("final %+v", final)
	}
}

func TestFreeName(t *testing.T) {
	taken := map[string]bool{"a.txt": true, "a (1).txt": true, ".env": true}
	ex := func(n string) bool { return taken[n] }
	if got := FreeName("a.txt", ex); got != "a (2).txt" {
		t.Fatal(got)
	}
	if got := FreeName(".env", ex); got != ".env (1)" {
		t.Fatal(got)
	}
	if got := FreeName("b.txt", ex); got != "b.txt" {
		t.Fatal(got)
	}
}
