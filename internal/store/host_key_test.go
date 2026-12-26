package store

import "testing"

func TestSaveHostDropsStaleHostKeyOnAddressChange(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := st.SaveHost(HostMeta{Alias: "web", Host: "10.0.0.1", Port: 22, Username: "root", AuthType: "password", HostKeyPub: "ssh-ed25519 OLD"})
	if err != nil {
		t.Fatal(err)
	}

	// Same address, key omitted -> keep.
	h.HostKeyPub = ""
	h, _ = st.SaveHost(h)
	if h.HostKeyPub != "ssh-ed25519 OLD" {
		t.Fatalf("expected key kept for same address, got %q", h.HostKeyPub)
	}

	// New IP, old key echoed back by the UI -> drop.
	h.Host = "10.0.0.2"
	h, _ = st.SaveHost(h)
	if h.HostKeyPub != "" {
		t.Fatalf("expected stale key dropped after IP change, got %q", h.HostKeyPub)
	}

	// New port with a freshly fetched key -> keep the new one.
	h.Port = 2222
	h.HostKeyPub = "ssh-ed25519 NEW"
	h, _ = st.SaveHost(h)
	if h.HostKeyPub != "ssh-ed25519 NEW" {
		t.Fatalf("expected fresh key kept, got %q", h.HostKeyPub)
	}
	h.Port = 22
	h, _ = st.SaveHost(h)
	if h.HostKeyPub != "" {
		t.Fatalf("expected key dropped after port change, got %q", h.HostKeyPub)
	}
}

func TestDeleteHostClearsDanglingReferences(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bastion, err := st.SaveHost(HostMeta{Alias: "bastion", Host: "1.1.1.1", Username: "root"})
	if err != nil {
		t.Fatal(err)
	}
	inner, err := st.SaveHost(HostMeta{Alias: "inner", Host: "10.0.0.9", Username: "root", ConnMode: "jump", JumpHostID: bastion.ID})
	if err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	st.state.Relays = append(st.state.Relays, RelayProfile{ID: "r1", Name: "r", ManagedHostID: bastion.ID})
	st.mu.Unlock()

	if err := st.DeleteHost(bastion.ID); err != nil {
		t.Fatal(err)
	}
	got, ok := st.GetHost(inner.ID)
	if !ok || got.JumpHostID != "" || got.ConnMode != "jump" {
		t.Fatalf("expected jump reference cleared but mode kept, got %+v", got)
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	if st.state.Relays[0].ManagedHostID != "" {
		t.Fatalf("expected relay ManagedHostID cleared")
	}
}
