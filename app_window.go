package main

import (
	"context"
	"sync"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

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
		w, h := fitWindowSize(target.Size.Width, target.Size.Height)
		wailsRuntime.WindowSetSize(ctx, w, h)
		wailsRuntime.WindowCenter(ctx)
	})
}
