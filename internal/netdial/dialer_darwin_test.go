//go:build darwin

package netdial

import "testing"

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
