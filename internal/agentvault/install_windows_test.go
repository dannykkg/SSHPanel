//go:build windows

package agentvault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Exercises the real HKCU\Environment PATH update. The original value is
// restored afterwards.
func TestInstallSpWindowsCopiesAndAddsToPath(t *testing.T) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Skipf("cannot open HKCU\\Environment: %v", err)
	}
	orig, origType, origErr := k.GetStringValue("Path")
	// Restore in Cleanup and close the key only afterwards: a deferred Close
	// would run first and make the restore fail silently.
	t.Cleanup(func() {
		defer k.Close()
		var rerr error
		if origErr == registry.ErrNotExist {
			rerr = k.DeleteValue("Path")
		} else if origType == registry.EXPAND_SZ {
			rerr = k.SetExpandStringValue("Path", orig)
		} else {
			rerr = k.SetStringValue("Path", orig)
		}
		if rerr != nil {
			t.Errorf("could not restore PATH: %v", rerr)
		}
		if now, _, _ := k.GetStringValue("Path"); origErr == nil && now != orig {
			t.Errorf("PATH not restored")
		}
	})

	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	src := filepath.Join(t.TempDir(), "sp.exe")
	if err := os.WriteFile(src, []byte("fake sp binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	dst, err := installSpWindows(src)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(local, "SSHPanel", "bin", "sp.exe")
	if dst != want {
		t.Fatalf("dst %q want %q", dst, want)
	}
	if b, _ := os.ReadFile(dst); string(b) != "fake sp binary" {
		t.Fatal("sp.exe not copied")
	}
	cur, curType, err := k.GetStringValue("Path")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(cur), strings.ToLower(filepath.Dir(want))) {
		t.Fatalf("PATH not updated: %q", cur)
	}
	if origErr == nil && curType != origType {
		t.Fatalf("PATH value type changed from %d to %d", origType, curType)
	}
	if origErr == nil && !strings.HasPrefix(cur, strings.TrimRight(orig, ";")) {
		t.Fatal("existing PATH entries must be kept in order")
	}
	// A second install must not add the folder twice.
	if _, err := installSpWindows(src); err != nil {
		t.Fatal(err)
	}
	again, _, _ := k.GetStringValue("Path")
	if strings.Count(strings.ToLower(again), strings.ToLower(filepath.Dir(want))) != 1 {
		t.Fatalf("folder added twice: %q", again)
	}
	st := GetSpStatus("")
	t.Logf("status after install: %+v", st)
}
