package store

import (
	"encoding/json"
	"testing"
)



func TestAutoLockNeverSurvivesUnlock(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sec := &memSecure{}
	st.BindSecureBackend(sec)
	if err := st.SyncOnUnlock(); err != nil {
		t.Fatal(err)
	}
	cfg := st.GetSettings()
	if cfg.AutoLockMinutes != 15 || cfg.PatrolMinutes != 5 || cfg.TerminalFontSize != 13 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	cfg.AutoLockMinutes = 0
	cfg.PatrolMinutes = 0
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	// Simulate lock + unlock: state is reloaded from the encrypted copy.
	st.ClearSensitiveInMemory()
	if err := st.SyncOnUnlock(); err != nil {
		t.Fatal(err)
	}
	if got := st.GetSettings(); got.AutoLockMinutes != 0 || got.PatrolMinutes != 0 {
		t.Fatalf("never-lock / patrol-off reset on unlock: %+v", got)
	}
}

func TestOldEncryptedStateGetsNewDefaults(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old, _ := json.Marshal(map[string]any{"hosts": []any{}, "settings": map[string]any{"autoLockMinutes": 30, "theme": "dark"}})
	st.BindSecureBackend(&memSecure{raw: old})
	if err := st.SyncOnUnlock(); err != nil {
		t.Fatal(err)
	}
	got := st.GetSettings()
	if got.AutoLockMinutes != 30 || got.PatrolMinutes != 5 || got.TerminalFontSize != 13 || got.Theme != "dark" {
		t.Fatalf("unexpected: %+v", got)
	}
}
