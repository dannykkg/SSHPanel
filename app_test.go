package main

import (
	"context"
	"encoding/base64"
	"strings"
	"sync"
	"testing"
	"time"

	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func TestTerminalAndStreamAttachContinuesEmittingLiveOutput(t *testing.T) {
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
