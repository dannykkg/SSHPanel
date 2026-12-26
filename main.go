package main

import (
	"context"
	"embed"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func main() {
	disableCoreDumps()
	initMacPlatform()
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     "SSHPanel",
		Width:     defaultWindowWidth,
		Height:    defaultWindowHeight,
		MinWidth:  minWindowWidth,
		MinHeight: minWindowHeight,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 13, G: 15, B: 20, A: 1},
		OnStartup: func(ctx context.Context) {
			sanitizeMacWindowAppearance()
			setDockIcon(appIcon)
			app.startup(ctx)
		},
		Menu: appMenu(app),
		// Files dropped on the file manager upload to the current folder; drops
		// elsewhere are ignored instead of navigating the webview.
		DragAndDrop:   &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		OnDomReady:    app.fitWindowToScreen,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		// Bound methods reject with a coded payload the frontend translates (see internal/apperr).
		ErrorFormatter: apperr.Formatter,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.danny.sshpanel.desktop",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				app.showMainWindow()
			},
		},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			About: &mac.AboutInfo{
				Title:   "SSHPanel",
				Message: i18n.T("app.about.message"),
				Icon:    appIcon,
			},
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
