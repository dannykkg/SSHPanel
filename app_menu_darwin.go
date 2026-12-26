//go:build darwin

package main

import (
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshpanel/internal/i18n"
)

// appMenu builds the macOS application menu. Its Quit item (Cmd+Q) goes through
// requestQuit so it is not swallowed by the hide-on-close logic in beforeClose,
// which would otherwise leave the app impossible to quit while the local Relay
// node is running.
func appMenu(a *App) *menu.Menu {
	m := menu.NewMenu()
	sub := m.AddSubmenu("SSHPanel")
	sub.AddText(i18n.T("app.menu.hide"), keys.CmdOrCtrl("h"), func(_ *menu.CallbackData) {
		if a.ctx != nil {
			wailsRuntime.Hide(a.ctx)
		}
	})
	sub.AddSeparator()
	sub.AddText(i18n.T("app.menu.quit"), keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
		a.requestQuit()
	})
	return m
}
