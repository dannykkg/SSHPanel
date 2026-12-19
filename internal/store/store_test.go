package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHostMetaWindowsDefaultsAndLegacyCompat(t *testing.T) {
	dir := t.TempDir()

	// Seed a legacy state.json without osFamily / shellType fields
	legacyJSON := `{
  "hosts": [
    {
      "id": "host-legacy",
      "alias": "legacy-linux",
      "name": "Legacy Linux",
      "host": "10.0.0.1",
      "port": 22,
      "username": "root",
      "authType": "ssh_key",
      "osName": "Ubuntu 24.04 LTS"
    }
  ],
  "settings": {"autoLockMinutes": 15, "theme": "dark"}
}`
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(legacyJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	st, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	legacy, ok := st.GetHost("host-legacy")
	if !ok {
		t.Fatal("expected legacy host to load")
	}
	if legacy.EffectiveOSFamily() != "linux" {
		t.Fatalf("expected legacy host OSFamily=linux, got %q", legacy.EffectiveOSFamily())
	}
	if legacy.IsWindows() {
		t.Fatal("legacy Linux host should not be detected as Windows")
	}

	// Save a Windows host and verify defaults
	winSaved, err := st.SaveHost(HostMeta{
		Alias:    "win-gpu",
		Name:     "Win11 RTX4090",
		Host:     "192.168.1.50",
		Port:     22,
		Username: "danny",
		AuthType: "password",
		OSFamily: "windows",
		OSName:   "Windows 11 Pro",
	})
	if err != nil {
		t.Fatalf("SaveHost windows failed: %v", err)
	}
	if !winSaved.IsWindows() {
		t.Fatal("expected saved host to be Windows")
	}
	if winSaved.ShellType != "powershell" {
		t.Fatalf("expected default Windows ShellType=powershell, got %q", winSaved.ShellType)
	}
	if len(winSaved.Bookmarks) == 0 || winSaved.Bookmarks[0] != "/C:/Users" {
		t.Fatalf("unexpected Windows default bookmarks: %v", winSaved.Bookmarks)
	}

	// UpdateHostPlatform should persist osName, osFamily, shellType
	if err := st.UpdateHostPlatform(winSaved.ID, "Windows Server 2022", "windows", "powershell"); err != nil {
		t.Fatalf("UpdateHostPlatform failed: %v", err)
	}
	got, _ := st.GetHost(winSaved.ID)
	if got.OSName != "Windows Server 2022" || got.OSFamily != "windows" || got.ShellType != "powershell" {
		t.Fatalf("unexpected updated host platform: %+v", got)
	}
}
