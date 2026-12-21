package main

import "testing"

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
