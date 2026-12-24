//go:build windows

package main

import (
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"sshpanel/internal/i18n"
)

const (
	wmNull              = 0x0000
	wmDestroy           = 0x0002
	wmClose             = 0x0010
	wmContextMenu       = 0x007B
	wmLButtonUp         = 0x0202
	wmLButtonDblClk     = 0x0203
	wmRButtonUp         = 0x0205
	ninBalloonUserClick = 0x0405
	wmApp               = 0x8000
	wmTrayCallback      = wmApp + 1
	wmTrayUpdateTip     = wmApp + 2
	wmTrayBalloon       = wmApp + 3

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	niifInfo    = 0x00000001
	niifNosound = 0x00000010

	imageIcon      = 1
	lrDefaultColor = 0x00000000
	smCxSmIcon     = 49
	smCySmIcon     = 50
	idiApplication = 32512

	// wailsAppIconResID matches winc.AppIconID compiled into the executable by Wails v2.
	wailsAppIconResID = 3

	mfString    = 0x00000000
	mfGrayed    = 0x00000001
	mfSeparator = 0x00000800

	tpmLeftAlign   = 0x0000
	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmReturnCmd   = 0x0100

	trayIconID    = 1
	cmdShowWindow = 1001
	cmdQuitApp    = 1002
	cmdStatusInfo = 1003
)

var (
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")

	procGetModuleHandleW         = modKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW         = modUser32.NewProc("RegisterClassExW")
	procUnregisterClassW         = modUser32.NewProc("UnregisterClassW")
	procCreateWindowExW          = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow            = modUser32.NewProc("DestroyWindow")
	procDefWindowProcW           = modUser32.NewProc("DefWindowProcW")
	procGetMessageW              = modUser32.NewProc("GetMessageW")
	procTranslateMessage         = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW         = modUser32.NewProc("DispatchMessageW")
	procPostMessageW             = modUser32.NewProc("PostMessageW")
	procPostQuitMessage          = modUser32.NewProc("PostQuitMessage")
	procRegisterWindowMessageW   = modUser32.NewProc("RegisterWindowMessageW")
	procLoadImageW               = modUser32.NewProc("LoadImageW")
	procLoadIconW                = modUser32.NewProc("LoadIconW")
	procCreateIconFromResourceEx = modUser32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon              = modUser32.NewProc("DestroyIcon")
	procGetSystemMetrics         = modUser32.NewProc("GetSystemMetrics")
	procCreatePopupMenu          = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW              = modUser32.NewProc("AppendMenuW")
	procSetMenuDefaultItem       = modUser32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenuEx         = modUser32.NewProc("TrackPopupMenuEx")
	procDestroyMenu              = modUser32.NewProc("DestroyMenu")
	procGetCursorPos             = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow      = modUser32.NewProc("SetForegroundWindow")
	procShellNotifyIconW         = modShell32.NewProc("Shell_NotifyIconW")
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winPoint struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPoint
}

type notifyIconData struct {
	cbSize            uint32
	hWnd              uintptr
	uID               uint32
	uFlags            uint32
	uCallbackMessage  uint32
	hIcon             uintptr
	szTip             [128]uint16
	dwState           uint32
	dwStateMask       uint32
	szInfo            [256]uint16
	uVersionOrTimeout uint32
	szInfoTitle       [64]uint16
	dwInfoFlags       uint32
	guidItem          windows.GUID
	hBalloonIcon      uintptr
}

var (
	trayWndProcOnce  sync.Once
	trayWndProcPtr   uintptr
	trayInstancesMu  sync.RWMutex
	trayInstances    = map[uintptr]*sysTray{}
	trayClassSeq     atomic.Uint64
	wmTaskbarCreated uint32
)

type sysTray struct {
	hooks   trayHooks
	iconPNG []byte

	mu           sync.Mutex
	hwnd         uintptr
	hIcon        uintptr
	ownsIcon     bool
	tooltip      string
	menuLabel    string
	balloonTitle string
	balloonMsg   string

	active   atomic.Bool
	stopOnce sync.Once
	done     chan struct{}
}

func startSysTray(iconPNG []byte, hooks trayHooks) *sysTray {
	t := &sysTray{
		hooks:     hooks,
		iconPNG:   iconPNG,
		tooltip:   "SSHPanel",
		menuLabel: i18n.T("app.tray.menu_stopped"),
		done:      make(chan struct{}),
	}
	ready := make(chan bool, 1)
	go t.runLoop(ready)

	select {
	case <-ready:
	case <-time.After(2 * time.Second):
	}
	return t
}

func (t *sysTray) Active() bool {
	return t != nil && t.active.Load()
}

func (t *sysTray) UpdateStatus(tooltip, menuLabel string) {
	if t == nil {
		return
	}
	if tooltip == "" {
		tooltip = "SSHPanel"
	}
	t.mu.Lock()
	t.tooltip = tooltip
	if menuLabel != "" {
		t.menuLabel = menuLabel
	}
	hwnd := t.hwnd
	t.mu.Unlock()

	if hwnd != 0 && t.active.Load() {
		procPostMessageW.Call(hwnd, wmTrayUpdateTip, 0, 0)
	}
}

func (t *sysTray) Notify(title, message string) {
	if t == nil || (title == "" && message == "") {
		return
	}
	t.mu.Lock()
	t.balloonTitle = title
	t.balloonMsg = message
	hwnd := t.hwnd
	t.mu.Unlock()

	if hwnd != 0 && t.active.Load() {
		procPostMessageW.Call(hwnd, wmTrayBalloon, 0, 0)
	}
}

func (t *sysTray) Stop() {
	if t == nil {
		return
	}
	t.stopOnce.Do(func() {
		t.active.Store(false)
		t.mu.Lock()
		hwnd := t.hwnd
		t.mu.Unlock()
		if hwnd != 0 {
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
		}
		select {
		case <-t.done:
		case <-time.After(2 * time.Second):
		}
	})
}

func (t *sysTray) runLoop(ready chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)

	trayWndProcOnce.Do(func() {
		trayWndProcPtr = syscall.NewCallback(trayWndProc)
		if ptr, err := windows.UTF16PtrFromString("TaskbarCreated"); err == nil {
			r, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(ptr)))
			wmTaskbarCreated = uint32(r)
		}
	})

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	seq := trayClassSeq.Add(1)
	classNameStr := "SSHPanelTrayWindow_" + uint64ToStr(seq)
	className, err := windows.UTF16PtrFromString(classNameStr)
	if err != nil {
		ready <- false
		return
	}
	windowTitle, _ := windows.UTF16PtrFromString("SSHPanelTray")

	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   trayWndProcPtr,
		hInstance:     hInstance,
		lpszClassName: className,
	}
	atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		ready <- false
		return
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), hInstance)

	// Hidden top-level window (never shown, no WS_VISIBLE) so it remains invisible
	// in taskbar/Alt-Tab while still receiving TaskbarCreated broadcast messages.
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowTitle)),
		0,
		0, 0, 0, 0,
		0,
		0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		ready <- false
		return
	}

	hIcon, ownsIcon := loadTrayIcon(hInstance, t.iconPNG)
	t.mu.Lock()
	t.hwnd = hwnd
	t.hIcon = hIcon
	t.ownsIcon = ownsIcon
	t.mu.Unlock()

	trayInstancesMu.Lock()
	trayInstances[hwnd] = t
	trayInstancesMu.Unlock()

	defer func() {
		trayInstancesMu.Lock()
		delete(trayInstances, hwnd)
		trayInstancesMu.Unlock()
		if ownsIcon && hIcon != 0 {
			procDestroyIcon.Call(hIcon)
		}
	}()

	if !t.addIconLocked() {
		procDestroyWindow.Call(hwnd)
		ready <- false
		return
	}

	t.active.Store(true)
	ready <- true

	var msg winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	t.active.Store(false)
	t.deleteIconLocked()
}

func (t *sysTray) addIconLocked() bool {
	t.mu.Lock()
	hwnd := t.hwnd
	hIcon := t.hIcon
	tip := t.tooltip
	t.mu.Unlock()

	if hwnd == 0 {
		return false
	}
	var nid notifyIconData
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayIconID
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayCallback
	nid.hIcon = hIcon
	copyUTF16(nid.szTip[:], tip)

	ret, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	return ret != 0
}

func (t *sysTray) updateTipLocked() {
	t.mu.Lock()
	hwnd := t.hwnd
	tip := t.tooltip
	t.mu.Unlock()

	if hwnd == 0 {
		return
	}
	var nid notifyIconData
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayIconID
	nid.uFlags = nifTip
	copyUTF16(nid.szTip[:], tip)

	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (t *sysTray) showBalloonLocked() {
	t.mu.Lock()
	hwnd := t.hwnd
	title := t.balloonTitle
	msg := t.balloonMsg
	t.mu.Unlock()

	if hwnd == 0 || (title == "" && msg == "") {
		return
	}
	var nid notifyIconData
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayIconID
	nid.uFlags = nifInfo
	nid.dwInfoFlags = niifInfo | niifNosound
	copyUTF16(nid.szInfoTitle[:], title)
	copyUTF16(nid.szInfo[:], msg)

	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (t *sysTray) deleteIconLocked() {
	t.mu.Lock()
	hwnd := t.hwnd
	t.mu.Unlock()

	if hwnd == 0 {
		return
	}
	var nid notifyIconData
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayIconID
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (t *sysTray) showContextMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	t.mu.Lock()
	statusLabel := t.menuLabel
	t.mu.Unlock()

	appendMenuText(hMenu, mfString, cmdShowWindow, i18n.T("app.tray.open"))
	procSetMenuDefaultItem.Call(hMenu, cmdShowWindow, 0)
	if statusLabel != "" {
		appendMenuText(hMenu, mfString|mfGrayed, cmdStatusInfo, statusLabel)
	}
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuText(hMenu, mfString, cmdQuitApp, i18n.T("app.tray.quit"))

	var pt winPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	// Required by Win32 so clicking outside dismisses the popup menu cleanly.
	procSetForegroundWindow.Call(hwnd)

	cmd, _, _ := procTrackPopupMenuEx.Call(
		hMenu,
		tpmLeftAlign|tpmBottomAlign|tpmRightButton|tpmReturnCmd,
		uintptr(pt.x),
		uintptr(pt.y),
		hwnd,
		0,
	)
	// Required by MSDN after TrackPopupMenu on a notification icon window.
	procPostMessageW.Call(hwnd, wmNull, 0, 0)

	switch cmd {
	case cmdShowWindow:
		if t.hooks.OnShow != nil {
			go t.hooks.OnShow()
		}
	case cmdQuitApp:
		if t.hooks.OnQuit != nil {
			go t.hooks.OnQuit()
		}
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	trayInstancesMu.RLock()
	t := trayInstances[hwnd]
	trayInstancesMu.RUnlock()

	if t == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	}

	if wmTaskbarCreated != 0 && msg == wmTaskbarCreated {
		t.addIconLocked()
		return 0
	}

	switch msg {
	case wmTrayCallback:
		ev := uint32(lParam & 0xFFFF)
		switch ev {
		case wmLButtonUp, wmLButtonDblClk, ninBalloonUserClick:
			if t.hooks.OnShow != nil {
				go t.hooks.OnShow()
			}
		case wmRButtonUp, wmContextMenu:
			t.showContextMenu(hwnd)
		}
		return 0

	case wmTrayUpdateTip:
		t.updateTipLocked()
		return 0

	case wmTrayBalloon:
		t.showBalloonLocked()
		return 0

	case wmClose:
		t.active.Store(false)
		t.deleteIconLocked()
		procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		t.active.Store(false)
		t.deleteIconLocked()
		procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func loadTrayIcon(hInstance uintptr, iconPNG []byte) (hIcon uintptr, owned bool) {
	cx, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	cy, _, _ := procGetSystemMetrics.Call(smCySmIcon)
	if cx == 0 {
		cx = 16
	}
	if cy == 0 {
		cy = 16
	}

	// 1. Prefer the multi-size ICO resource embedded by `wails build` (resource ID 3).
	if hInstance != 0 {
		if ico, _, _ := procLoadImageW.Call(hInstance, uintptr(wailsAppIconResID), imageIcon, cx, cy, lrDefaultColor); ico != 0 {
			return ico, true
		}
	}

	// 2. Fallback for `wails dev` / `go run`: build a 32x32 PNG icon from embedded appicon.png.
	if len(iconPNG) > 0 {
		targetSize := int(cx)
		if int(cy) > targetSize {
			targetSize = int(cy)
		}
		if targetSize < 32 {
			targetSize = 32
		}
		if smallPNG, err := resizePNGForTray(iconPNG, targetSize); err == nil && len(smallPNG) > 0 {
			ico, _, _ := procCreateIconFromResourceEx.Call(
				uintptr(unsafe.Pointer(&smallPNG[0])),
				uintptr(len(smallPNG)),
				1,          // fIcon = TRUE
				0x00030000, // dwVer
				cx,
				cy,
				lrDefaultColor,
			)
			if ico != 0 {
				return ico, true
			}
		}
	}

	// 3. Final fallback: standard Windows application icon (shared, do not destroy).
	ico, _, _ := procLoadIconW.Call(0, uintptr(idiApplication))
	return ico, false
}

func appendMenuText(hMenu uintptr, flags uint32, id uintptr, text string) {
	ptr, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	procAppendMenuW.Call(hMenu, uintptr(flags), id, uintptr(unsafe.Pointer(ptr)))
}

func copyUTF16(dst []uint16, s string) {
	if len(dst) == 0 {
		return
	}
	for i := range dst {
		dst[i] = 0
	}
	if s == "" {
		return
	}
	encoded := utf16.Encode([]rune(s))
	limit := len(dst) - 1
	if len(encoded) > limit {
		if limit > 0 && encoded[limit-1] >= 0xD800 && encoded[limit-1] <= 0xDBFF {
			limit--
		}
		encoded = encoded[:limit]
	}
	for i, u := range encoded {
		if u == 0 {
			dst[i] = ' '
			continue
		}
		dst[i] = u
	}
}

func hideConsoleWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}

func uint64ToStr(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
