package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"sshpanel/internal/i18n"
	relayNode "sshpanel/internal/relay/node"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func TestTerminalAndStreamAttachContinuesEmittingLiveOutput(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the local terminal is implemented on macOS only")
	}
	dir := t.TempDir()
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	v := vault.NewVault(dir, 0)
	defer v.Close()
	st.BindSecureBackend(v)
	if err := v.Init([]byte("test-pass-123")); err != nil {
		t.Fatalf("vault Init: %v", err)
	}
	pool := sshpool.NewPool(st, v)
	defer pool.CloseAll()

	var mu sync.Mutex
	var liveTermOut strings.Builder
	termExited := make(chan struct{}, 1)
	var liveStreamLines []string
	streamDone := make(chan struct{}, 1)

	app := &App{
		ctx:   context.Background(),
		store: st,
		vault: v,
		pool:  pool,
		onTerminalEmit: func(id, b64 string) {
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err == nil {
				mu.Lock()
				liveTermOut.Write(raw)
				mu.Unlock()
			}
		},
		onTerminalExitEmit: func(id string) {
			select {
			case termExited <- struct{}{}:
			default:
			}
		},
		onStreamEmit: func(id string, lines []string) {
			mu.Lock()
			liveStreamLines = append(liveStreamLines, lines...)
			mu.Unlock()
		},
		onStreamDoneEmit: func(id, errMsg string) {
			select {
			case streamDone <- struct{}{}:
			default:
			}
		},
	}

	// 1. Local PTY: Open -> Attach -> Write command AFTER attach -> must receive live output & exit!
	sid, err := app.OpenTerminal(store.LocalHostID, "", 80, 24)
	if err != nil {
		t.Fatalf("OpenTerminal: %v", err)
	}
	snap := app.AttachTerminal(sid)
	var totalTerm strings.Builder
	for _, c := range snap.Chunks {
		if raw, err := base64.StdEncoding.DecodeString(c); err == nil {
			totalTerm.Write(raw)
		}
	}

	// Now send a command AFTER AttachTerminal — previously this output was swallowed forever!
	cmd := "echo __TERM_LIVE_OK__ && exit\n"
	if err := app.WriteTerminal(sid, base64.StdEncoding.EncodeToString([]byte(cmd))); err != nil {
		t.Fatalf("WriteTerminal: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := totalTerm.String() + liveTermOut.String()
		mu.Unlock()
		if strings.Contains(got, "__TERM_LIVE_OK__") {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	mu.Lock()
	gotTerm := totalTerm.String() + liveTermOut.String()
	mu.Unlock()
	if !strings.Contains(gotTerm, "__TERM_LIVE_OK__") {
		t.Fatalf("terminal did not emit live output after AttachTerminal; got: %q", gotTerm)
	}
	select {
	case <-termExited:
	case <-time.After(5 * time.Second):
		t.Fatalf("terminal did not emit exit event after AttachTerminal")
	}

	// 2. Local Stream: Start -> Attach -> subsequent delayed lines must emit live & done!
	streamID, err := app.startStreamInternal(store.LocalHostID, "echo line1; sleep 0.15; echo line2_after_attach", false)
	if err != nil {
		t.Fatalf("startStreamInternal: %v", err)
	}
	sSnap := app.AttachStream(streamID)
	select {
	case <-streamDone:
	case <-time.After(5 * time.Second):
		if !sSnap.Done {
			t.Fatalf("stream did not emit done event after AttachStream")
		}
	}
	mu.Lock()
	allLines := strings.Join(append(sSnap.Lines, liveStreamLines...), "\n")
	mu.Unlock()
	if !strings.Contains(allLines, "line1") || !strings.Contains(allLines, "line2_after_attach") {
		t.Fatalf("stream missed lines across AttachStream; got: %q", allLines)
	}
}

func TestShouldHideOnCloseAndForceQuit(t *testing.T) {
	app := NewApp()

	if app.shouldHideOnClose("windows", true, false, "stopped") {
		t.Fatalf("expected close to exit when local Relay node is stopped")
	}
	if app.shouldHideOnClose("windows", true, true, "external") {
		t.Fatalf("expected close to exit when Relay node is owned by external sp-node")
	}
	if app.shouldHideOnClose("windows", false, true, "connected") {
		t.Fatalf("expected Windows close to exit when system tray is unavailable")
	}
	if !app.shouldHideOnClose("windows", true, true, "connected") {
		t.Fatalf("expected Windows close to hide to tray when tray is active and Relay node is running")
	}
	if !app.shouldHideOnClose("darwin", false, true, "connected") {
		t.Fatalf("expected macOS close to hide when Relay node is running")
	}
	if app.shouldHideOnClose("linux", false, true, "connected") {
		t.Fatalf("expected Linux close to exit when there is no tray to bring the window back")
	}

	if !app.shouldHideOnCloseWith("windows", true, false, "stopped", true) {
		t.Fatalf("expected close-to-tray setting to hide when the tray is active")
	}
	if app.shouldHideOnCloseWith("linux", false, false, "stopped", true) {
		t.Fatalf("close-to-tray must not hide without a tray on Linux")
	}

	// Explicit tray quit must bypass hide interception on all platforms.
	app.forceQuit.Store(true)
	if app.shouldHideOnClose("windows", true, true, "connected") {
		t.Fatalf("expected forceQuit to bypass hide on Windows")
	}
	if app.shouldHideOnClose("darwin", false, true, "connected") {
		t.Fatalf("expected forceQuit to bypass hide on macOS")
	}
}

func TestTrayStatusTextAndIconResize(t *testing.T) {
	prevLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(prevLang) })
	i18n.SetLang(i18n.ZH)
	tip, label := trayStatusText(relayNode.AgentStatus{Running: false, State: "stopped"})
	if tip != "SSHPanel" || !strings.Contains(label, "未运行") {
		t.Fatalf("unexpected stopped tray text: tip=%q label=%q", tip, label)
	}
	tip, label = trayStatusText(relayNode.AgentStatus{Running: true, State: "connected"})
	if !strings.Contains(tip, "在线") || !strings.Contains(label, "在线") {
		t.Fatalf("unexpected connected tray text: tip=%q label=%q", tip, label)
	}
	tip, label = trayStatusText(relayNode.AgentStatus{Running: true, State: "external", ExternalPID: 4321})
	if !strings.Contains(tip, "sp-node") || !strings.Contains(label, "4321") {
		t.Fatalf("unexpected external tray text: tip=%q label=%q", tip, label)
	}
	i18n.SetLang(i18n.EN)
	tip, label = trayStatusText(relayNode.AgentStatus{Running: true, State: "connected"})
	if !strings.Contains(tip, "online") || !strings.Contains(label, "online") {
		t.Fatalf("unexpected English connected tray text: tip=%q label=%q", tip, label)
	}

	resized, err := resizePNGForTray(appIcon, 32)
	if err != nil {
		t.Fatalf("resizePNGForTray: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(resized))
	if err != nil {
		t.Fatalf("png.Decode resized icon: %v", err)
	}
	if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
		t.Fatalf("expected 32x32 resized icon, got %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}
