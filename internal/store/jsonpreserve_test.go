package store

import (
	"encoding/json"
	"reflect"
	"testing"
)

type memSecure struct{ raw []byte }

func (m *memSecure) GetEncryptedState() ([]byte, error) { return append([]byte(nil), m.raw...), nil }
func (m *memSecure) SetEncryptedState(raw []byte) error {
	m.raw = append([]byte(nil), raw...)
	return nil
}

func decodeMap(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("decode: %v\n%s", err, b)
	}
	return m
}

func TestPreserveUnknownJSONRules(t *testing.T) {
	prev := []byte(`{
		"hosts":[
			{"id":"a","name":"A","cloudBinding":{"accountId":"acc1"}},
			{"id":"gone","name":"Gone","cloudBinding":{"accountId":"acc2"}}
		],
		"hostGroups":[{"id":"g1","name":"G"}],
		"recent":[{"kind":"host","id":"a","at":1,"pinned":true}],
		"cloudAccounts":[{"id":"acc1","provider":"aliyun","bigNum":12345678901234567890}],
		"settings":{"theme":"dark","futureFlag":true}
	}`)
	// This build renamed A, deleted host "gone", cleared all host groups (omitempty).
	next := []byte(`{
		"hosts":[{"id":"a","name":"A2"}],
		"recent":[{"kind":"host","id":"a","at":2}],
		"settings":{"theme":"light"}
	}`)
	out, err := PreserveUnknownJSON(prev, next, reflect.TypeOf(AppState{}))
	if err != nil {
		t.Fatal(err)
	}
	m := decodeMap(t, out)

	if _, ok := m["cloudAccounts"]; !ok {
		t.Fatalf("unknown top-level field dropped: %s", out)
	}
	if _, ok := m["hostGroups"]; ok {
		t.Fatalf("known field that was cleared came back: %s", out)
	}
	hosts := m["hosts"].([]any)
	if len(hosts) != 1 {
		t.Fatalf("deleted host revived: %s", out)
	}
	h := hosts[0].(map[string]any)
	if h["name"] != "A2" {
		t.Fatalf("known field not taken from next: %v", h)
	}
	if _, ok := h["cloudBinding"]; !ok {
		t.Fatalf("unknown nested host field dropped: %v", h)
	}
	r := m["recent"].([]any)[0].(map[string]any)
	if r["at"].(float64) != 2 || r["pinned"] != true {
		t.Fatalf("recent merge wrong: %v", r)
	}
	st := m["settings"].(map[string]any)
	if st["theme"] != "light" || st["futureFlag"] != true {
		t.Fatalf("settings merge wrong: %v", st)
	}
	// Large numbers must survive byte-for-byte.
	if !json.Valid(out) || !containsBytes(out, `12345678901234567890`) {
		t.Fatalf("number precision lost: %s", out)
	}
}

func containsBytes(b []byte, s string) bool {
	return len(s) == 0 || (len(b) >= len(s) && string(b) != "" && indexOf(string(b), s) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestPreserveUnknownJSONNoChangeReturnsNext(t *testing.T) {
	next := []byte(`{"hosts":[{"id":"a","name":"A"}]}`)
	out, err := PreserveUnknownJSON([]byte(`{"hosts":[{"id":"a","name":"old"}]}`), next, reflect.TypeOf(AppState{}))
	if err != nil {
		t.Fatal(err)
	}
	if &out[0] != &next[0] {
		t.Fatalf("expected next to be returned untouched")
	}
}

// A store from this build must not delete data written by a newer build when it saves.
func TestStoreSaveKeepsFieldsFromNewerBuild(t *testing.T) {
	sec := &memSecure{raw: []byte(`{
		"hosts":[{"id":"h1","alias":"web","name":"web","host":"1.2.3.4","port":22,"username":"root","authType":"password","cloudBinding":{"accountId":"acc1","instanceId":"i-1"}}],
		"groups":[],"workbench":[],"gitRepos":[],"gitCredMetas":[],
		"cloudAccounts":[{"id":"acc1","name":"prod","provider":"tencent"}],
		"settings":{"autoLockMinutes":15,"theme":"system"}
	}`)}
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.BindSecureBackend(sec)
	if err := st.SyncOnUnlock(); err != nil {
		t.Fatal(err)
	}
	h, ok := st.GetHost("h1")
	if !ok {
		t.Fatal("host not loaded")
	}
	h.Name = "web-renamed"
	if _, err := st.SaveHost(h); err != nil {
		t.Fatal(err)
	}
	cfg := st.GetSettings()
	cfg.Theme = "dark"
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}

	m := decodeMap(t, sec.raw)
	if _, ok := m["cloudAccounts"]; !ok {
		t.Fatalf("cloudAccounts lost after save:\n%s", sec.raw)
	}
	host := m["hosts"].([]any)[0].(map[string]any)
	if host["name"] != "web-renamed" {
		t.Fatalf("host edit not saved: %v", host)
	}
	if _, ok := host["cloudBinding"]; !ok {
		t.Fatalf("host cloudBinding lost after save: %v", host)
	}
	if m["settings"].(map[string]any)["theme"] != "dark" {
		t.Fatalf("settings edit not saved")
	}

	if err := st.DeleteHost("h1"); err != nil {
		t.Fatal(err)
	}
	m = decodeMap(t, sec.raw)
	if hs, _ := m["hosts"].([]any); len(hs) != 0 {
		t.Fatalf("deleted host came back: %v", hs)
	}
	if _, ok := m["cloudAccounts"]; !ok {
		t.Fatalf("cloudAccounts lost after delete")
	}
}
