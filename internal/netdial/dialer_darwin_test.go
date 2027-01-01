//go:build darwin

package netdial

import (
	"fmt"
	"net"
	"syscall"
	"testing"
)

func TestDetectLocalNetStatus(t *testing.T) {
	st := DetectLocalNetStatus()
	t.Logf("Detected LocalNetStatus: %+v", st)
	if st.PhysIface == "" || st.PhysIndex == 0 {
		t.Fatalf("expected a valid physical interface on macOS, got %+v", st)
	}
	if isVirtualIface(st.PhysIface) {
		t.Fatalf("detected virtual interface %q as physical interface!", st.PhysIface)
	}
}

func TestIsLocalNetworkPermissionError(t *testing.T) {
	lanIP := net.ParseIP("192.168.124.16")
	pubIP := net.ParseIP("8.8.8.8")
	unreach := fmt.Errorf("dial tcp4: %w", syscall.EHOSTUNREACH)
	if !isLocalNetworkPermissionError(unreach, lanIP) {
		t.Fatal("expected EHOSTUNREACH on private LAN IP to match")
	}
	if isLocalNetworkPermissionError(unreach, pubIP) {
		t.Fatal("public IP should not be classified as Local Network permission error")
	}
	if isLocalNetworkPermissionError(syscall.ECONNREFUSED, lanIP) {
		t.Fatal("ECONNREFUSED should not be classified as Local Network permission error")
	}
}
