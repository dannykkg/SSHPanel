package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshpanel/internal/store"
)

// windowGeometry is the last window size/position, kept in plaintext
// window.json (it holds no secrets) so it applies before the vault is unlocked.
type windowGeometry struct {
	X, Y, W, H int
}

func windowGeometryPath(dataDir string) string { return filepath.Join(dataDir, "window.json") }

func loadWindowGeometry(dataDir string) (windowGeometry, bool) {
	raw, err := os.ReadFile(windowGeometryPath(dataDir))
	if err != nil {
		return windowGeometry{}, false
	}
	var g windowGeometry
	if json.Unmarshal(raw, &g) != nil || g.W < minWindowWidth || g.H < minWindowHeight {
		return windowGeometry{}, false
	}
	return g, true
}

// geometryFits reports whether a saved window still fits the screen (monitors change).
func geometryFits(g windowGeometry, screenW, screenH int) bool {
	return g.W <= screenW && g.H <= screenH && g.X >= -g.W/2 && g.Y >= 0 && g.X+g.W/2 <= screenW && g.Y < screenH-40
}

// saveWindowGeometry records the current size and position (on close/quit).
func (a *App) saveWindowGeometry() {
	if a.ctx == nil || a.store == nil {
		return
	}
	if wailsRuntime.WindowIsMinimised(a.ctx) || wailsRuntime.WindowIsFullscreen(a.ctx) {
		return
	}
	w, h := wailsRuntime.WindowGetSize(a.ctx)
	x, y := wailsRuntime.WindowGetPosition(a.ctx)
	if w < minWindowWidth || h < minWindowHeight {
		return
	}
	raw, _ := json.Marshal(windowGeometry{X: x, Y: y, W: w, H: h})
	_ = store.WriteFileAtomic(windowGeometryPath(a.store.DataDir()), raw, 0o600)
}

const (
	defaultWindowWidth  = 1520
	defaultWindowHeight = 960
	minWindowWidth      = 1040
	minWindowHeight     = 680
	maxFitWindowWidth   = 1920
	maxFitWindowHeight  = 1200
)

var fitWindowOnce sync.Once

// fitWindowSize picks a launch size of about 88% x 90% of the screen, never
// smaller than the default size (screen permitting) and never larger than the
// cap, so the workbench opens large on big monitors without filling 5K panels.
func fitWindowSize(screenW, screenH int) (int, int) {
	if screenW <= 0 || screenH <= 0 {
		return defaultWindowWidth, defaultWindowHeight
	}
	w := screenW * 88 / 100
	h := screenH * 90 / 100
	w = max(w, min(defaultWindowWidth, screenW))
	h = max(h, min(defaultWindowHeight, screenH))
	w = max(min(w, maxFitWindowWidth), minWindowWidth)
	h = max(min(h, maxFitWindowHeight), minWindowHeight)
	return w, h
}

// fitWindowToScreen resizes and centers the main window once per launch.
// OnDomReady can fire again on frontend reloads; the Once keeps the user's
// own resizing intact after that.
func (a *App) fitWindowToScreen(ctx context.Context) {
	fitWindowOnce.Do(func() {
		screens, err := wailsRuntime.ScreenGetAll(ctx)
		if err != nil || len(screens) == 0 {
			return
		}
		target := screens[0]
		for _, s := range screens {
			if s.IsCurrent {
				target = s
				break
			}
			if s.IsPrimary {
				target = s
			}
		}
		if a.store != nil {
			if g, ok := loadWindowGeometry(a.store.DataDir()); ok && geometryFits(g, target.Size.Width, target.Size.Height) {
				wailsRuntime.WindowSetSize(ctx, g.W, g.H)
				wailsRuntime.WindowSetPosition(ctx, g.X, g.Y)
				return
			}
		}
		w, h := fitWindowSize(target.Size.Width, target.Size.Height)
		wailsRuntime.WindowSetSize(ctx, w, h)
		wailsRuntime.WindowCenter(ctx)
	})
}
