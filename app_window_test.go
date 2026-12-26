package main

import (
	"os"
	"testing"
)

func TestFitWindowSize(t *testing.T) {
	cases := []struct {
		name         string
		sw, sh       int
		wantW, wantH int
	}{
		{"unknown screen", 0, 0, defaultWindowWidth, defaultWindowHeight},
		{"13in MacBook", 1440, 900, 1440, 900},
		{"16in MacBook", 1728, 1117, 1520, 1005},
		{"27in 1440p", 2560, 1440, maxFitWindowWidth, maxFitWindowHeight},
		{"5K", 5120, 2880, maxFitWindowWidth, maxFitWindowHeight},
	}
	for _, c := range cases {
		w, h := fitWindowSize(c.sw, c.sh)
		if w != c.wantW || h != c.wantH {
			t.Errorf("%s: fitWindowSize(%d,%d) = %dx%d, want %dx%d", c.name, c.sw, c.sh, w, h, c.wantW, c.wantH)
		}
	}
}

func TestWindowGeometryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if _, ok := loadWindowGeometry(dir); ok {
		t.Fatal("no file yet")
	}
	_ = os.WriteFile(windowGeometryPath(dir), []byte(`{"X":40,"Y":30,"W":1300,"H":800}`), 0o600)
	g, ok := loadWindowGeometry(dir)
	if !ok || g.W != 1300 || g.X != 40 {
		t.Fatalf("got %+v %v", g, ok)
	}
	if !geometryFits(g, 1920, 1080) {
		t.Fatal("should fit a 1080p screen")
	}
	if geometryFits(g, 1280, 720) {
		t.Fatal("should not fit a smaller screen")
	}
	if geometryFits(windowGeometry{X: 3000, Y: 10, W: 1300, H: 800}, 1920, 1080) {
		t.Fatal("off-screen position must not be restored")
	}
}
