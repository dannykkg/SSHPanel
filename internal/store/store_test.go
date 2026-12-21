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

func TestHostMetaCloudProviderNormalized(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	cases := map[string]string{
		" Aliyun ":      "aliyun",
		"tencent":       "tencent",
		"":              "",
		"bad provider!": "",
		"<script>":      "",
	}
	i := 0
	for in, want := range cases {
		i++
		saved, err := st.SaveHost(HostMeta{
			Alias:         "cp-" + string(rune('a'+i)),
			Name:          "cp",
			Host:          "10.0.0.9",
			Username:      "root",
			CloudProvider: in,
		})
		if err != nil {
			t.Fatalf("SaveHost(%q) failed: %v", in, err)
		}
		if saved.CloudProvider != want {
			t.Fatalf("CloudProvider(%q) = %q, want %q", in, saved.CloudProvider, want)
		}
	}

	local, err := st.SaveHost(HostMeta{ID: LocalHostID, IsLocal: true, CloudProvider: "aws"})
	if err != nil {
		t.Fatalf("SaveHost local failed: %v", err)
	}
	if local.CloudProvider != "" {
		t.Fatalf("local host should not carry a provider tag, got %q", local.CloudProvider)
	}
}

func TestHostGroups(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	g, err := st.SaveHostGroup(HostGroup{Name: "  生产环境 "})
	if err != nil || g.ID == "" || g.Name != "生产环境" {
		t.Fatalf("SaveHostGroup create = %+v, %v", g, err)
	}
	if _, err := st.SaveHostGroup(HostGroup{Name: "生产环境"}); err == nil {
		t.Fatal("expected duplicate group name to be rejected")
	}
	if _, err := st.SaveHostGroup(HostGroup{Name: "  "}); err == nil {
		t.Fatal("expected empty group name to be rejected")
	}

	h, err := st.SaveHost(HostMeta{Alias: "web1", Name: "web1", Host: "10.0.0.1", Username: "root", GroupID: g.ID})
	if err != nil || h.GroupID != g.ID {
		t.Fatalf("SaveHost with group = %+v, %v", h, err)
	}
	ghost, err := st.SaveHost(HostMeta{Alias: "web2", Name: "web2", Host: "10.0.0.2", Username: "root", GroupID: "hgrp-missing"})
	if err != nil || ghost.GroupID != "" {
		t.Fatalf("SaveHost with unknown group should drop it, got %+v, %v", ghost, err)
	}

	if _, err := st.SetHostGroup(ghost.ID, g.ID); err != nil {
		t.Fatalf("SetHostGroup failed: %v", err)
	}
	if _, err := st.SetHostGroup(ghost.ID, "hgrp-missing"); err == nil {
		t.Fatal("expected SetHostGroup to reject unknown group")
	}
	if _, err := st.SetHostGroup(LocalHostID, g.ID); err == nil {
		t.Fatal("expected local host to be excluded from groups")
	}

	renamed, err := st.SaveHostGroup(HostGroup{ID: g.ID, Name: "Prod"})
	if err != nil || renamed.Name != "Prod" {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}

	if err := st.DeleteHostGroup(g.ID); err != nil {
		t.Fatalf("DeleteHostGroup failed: %v", err)
	}
	for _, id := range []string{h.ID, ghost.ID} {
		got, ok := st.GetHost(id)
		if !ok {
			t.Fatalf("host %s should survive group deletion", id)
		}
		if got.GroupID != "" {
			t.Fatalf("host %s should be ungrouped after delete, got %q", id, got.GroupID)
		}
	}
	if n := len(st.ListHostGroups()); n != 0 {
		t.Fatalf("expected 0 groups, got %d", n)
	}
}

func TestRecentItems(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	var hostIDs []string
	for i := 0; i < MaxRecentItems+2; i++ {
		h, err := st.SaveHost(HostMeta{Alias: "r" + string(rune('a'+i)), Name: "r", Host: "10.0.0.1", Username: "root"})
		if err != nil {
			t.Fatal(err)
		}
		hostIDs = append(hostIDs, h.ID)
		if _, err := st.TouchRecent("host", h.ID, int64(100+i)); err != nil {
			t.Fatalf("TouchRecent failed: %v", err)
		}
	}
	got := st.ListRecent()
	if len(got) != MaxRecentItems {
		t.Fatalf("expected %d recent items, got %d", MaxRecentItems, len(got))
	}
	if got[0].ID != hostIDs[len(hostIDs)-1] {
		t.Fatalf("newest entry should be first, got %+v", got[0])
	}

	// Touching an existing entry moves it to the front without duplicating it.
	again, err := st.TouchRecent("host", hostIDs[len(hostIDs)-3], 999)
	if err != nil {
		t.Fatal(err)
	}
	if again[0].ID != hostIDs[len(hostIDs)-3] || len(again) != MaxRecentItems {
		t.Fatalf("re-touch should move to front, got %+v", again)
	}
	seen := map[string]bool{}
	for _, r := range again {
		if seen[r.ID] {
			t.Fatalf("duplicate recent entry %s", r.ID)
		}
		seen[r.ID] = true
	}

	if _, err := st.TouchRecent("host", "host-missing", 1); err == nil {
		t.Fatal("expected unknown host to be rejected")
	}
	if _, err := st.TouchRecent("bogus", hostIDs[0], 1); err == nil {
		t.Fatal("expected unknown kind to be rejected")
	}

	// Deleting a host drops it from the list without an explicit cascade.
	if err := st.DeleteHost(again[0].ID); err != nil {
		t.Fatal(err)
	}
	for _, r := range st.ListRecent() {
		if r.ID == again[0].ID {
			t.Fatal("deleted host should disappear from recent list")
		}
	}
}
