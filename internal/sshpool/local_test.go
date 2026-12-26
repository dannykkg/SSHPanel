package sshpool

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func setupLocalPool(t *testing.T) (*store.Store, *vault.Vault, *Pool) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	v := vault.NewVault(dir, 15)
	t.Cleanup(func() { v.Close() })
	st.BindSecureBackend(v)
	if err := v.Init([]byte("LocalTest#2026")); err != nil {
		t.Fatalf("vault.Init: %v", err)
	}
	if err := st.SyncOnUnlock(); err != nil {
		t.Fatalf("SyncOnUnlock: %v", err)
	}
	if _, err := st.EnsureLocalHost(); err != nil {
		t.Fatalf("EnsureLocalHost: %v", err)
	}
	p := NewPool(st, v)
	t.Cleanup(func() { p.CloseAll() })
	return st, v, p
}

func TestEnsureLocalHostAndGuards(t *testing.T) {
	st, _, _ := setupLocalPool(t)

	hosts := st.ListHosts()
	if len(hosts) != 1 || hosts[0].ID != store.LocalHostID || !hosts[0].IsLocal || hosts[0].Alias != "local" {
		t.Fatalf("unexpected local host: %+v", hosts)
	}

	// Cannot delete built-in local host
	if err := st.DeleteHost(store.LocalHostID); err == nil {
		t.Fatalf("expected error deleting built-in local host")
	}

	// Cannot use reserved "local" alias for another host
	if _, err := st.SaveHost(store.HostMeta{
		Alias:    "local",
		Name:     "Fake Local",
		Host:     "1.2.3.4",
		Port:     22,
		Username: "root",
	}); err == nil {
		t.Fatalf("expected error saving remote host with reserved local alias")
	}

	// Updating nginxDir on local host persists across EnsureLocalHost
	if _, err := st.UpdateHostNginxDir(store.LocalHostID, "/tmp/custom-nginx"); err != nil {
		t.Fatalf("UpdateHostNginxDir: %v", err)
	}
	h, err := st.EnsureLocalHost()
	if err != nil {
		t.Fatalf("EnsureLocalHost: %v", err)
	}
	if h.NginxDir != "/tmp/custom-nginx" || !h.IsLocal || h.AllowAgent {
		t.Fatalf("EnsureLocalHost did not preserve nginxDir or local invariants: %+v", h)
	}
}

func TestLocalExecAndDialAndFSAndMetrics(t *testing.T) {
	_, _, p := setupLocalPool(t)
	ctx := context.Background()

	// 1. Exec & ExecWithStdin
	out, err := p.Exec(ctx, store.LocalHostID, "", "echo hello-local")
	if err != nil || strings.TrimSpace(out) != "hello-local" {
		t.Fatalf("Exec got (%q, %v)", out, err)
	}

	// The local node runs PowerShell on Windows and sh elsewhere.
	catCmd, upperCmd := "cat", "tr a-z A-Z"
	if runtime.GOOS == "windows" {
		catCmd = "[Console]::Out.Write([Console]::In.ReadToEnd())"
		upperCmd = "[Console]::Out.Write([Console]::In.ReadToEnd().ToUpper())"
	}
	out, err = p.ExecWithStdin(ctx, store.LocalHostID, "", catCmd, []byte("stdin-data-123"))
	if err != nil || out != "stdin-data-123" {
		t.Fatalf("ExecWithStdin got (%q, %v)", out, err)
	}

	// 2. DialRemote to a local TCP listener
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	defer ln.Close()
	go func() {
		conn, aerr := ln.Accept()
		if aerr != nil {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "PONG\n")
	}()

	conn, err := p.DialRemote(ctx, store.LocalHostID, ln.Addr().String())
	if err != nil {
		t.Fatalf("DialRemote local: %v", err)
	}
	data, _ := io.ReadAll(conn)
	_ = conn.Close()
	if string(data) != "PONG\n" {
		t.Fatalf("DialRemote data = %q, want PONG\\n", string(data))
	}

	// 3. Local filesystem helpers
	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "sub")
	if err := p.Mkdir(ctx, store.LocalHostID, subDir); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	filePath := filepath.Join(subDir, "test.conf")
	if err := p.WriteTextFile(ctx, store.LocalHostID, filePath, "server { listen 8080; }\n"); err != nil {
		t.Fatalf("WriteTextFile: %v", err)
	}
	gotText, err := p.ReadTextFile(ctx, store.LocalHostID, filePath)
	if err != nil || !strings.Contains(gotText, "listen 8080") {
		t.Fatalf("ReadTextFile got (%q, %v)", gotText, err)
	}
	entries, err := p.ListDir(ctx, store.LocalHostID, subDir)
	if err != nil || len(entries) != 1 || entries[0].Name != "test.conf" {
		t.Fatalf("ListDir got (%+v, %v)", entries, err)
	}

	// 4. StartPipeCommand
	pcmd, err := p.StartPipeCommand(ctx, store.LocalHostID, upperCmd)
	if err != nil {
		t.Fatalf("StartPipeCommand: %v", err)
	}
	_, _ = io.WriteString(pcmd.Stdin, "local-pipe")
	_ = pcmd.Stdin.Close()
	pipeOut, _ := io.ReadAll(pcmd.Stdout)
	if err := pcmd.Wait(); err != nil {
		t.Fatalf("PipeCommand.Wait: %v", err)
	}
	pcmd.Close()
	if string(pipeOut) != "LOCAL-PIPE" {
		t.Fatalf("PipeCommand stdout = %q, want LOCAL-PIPE", string(pipeOut))
	}

	// 5. CollectMetrics
	m := p.CollectMetrics(ctx, store.LocalHostID)
	if !m.Online || m.LatencyMs != 0 {
		t.Fatalf("CollectMetrics unexpected: %+v", m)
	}
	if runtime.GOOS == "darwin" {
		if m.MemTotal == "" || m.DiskTotal == "" || !strings.Contains(m.OSName, "macOS") {
			t.Fatalf("CollectMetrics darwin missing fields: %+v", m)
		}
	}
}

func TestLocalStreamAndPTY(t *testing.T) {
	_, _, p := setupLocalPool(t)
	ctx := context.Background()

	// 1. StartStream
	var mu sync.Mutex
	var gotLines []string
	doneCh := make(chan string, 1)
	sid, err := p.StartStream(ctx, store.LocalHostID, "echo line-one; echo line-two", false,
		func(_ string, lines []string) {
			mu.Lock()
			gotLines = append(gotLines, lines...)
			mu.Unlock()
		},
		func(_ string, errMsg string) {
			doneCh <- errMsg
		},
	)
	if err != nil {
		t.Fatalf("StartStream local: %v", err)
	}
	select {
	case <-doneCh:
	case <-time.After(5 * time.Second):
		p.StopStream(sid)
		t.Fatalf("StartStream timed out")
	}
	mu.Lock()
	joined := strings.Join(gotLines, "\n")
	mu.Unlock()
	if !strings.Contains(joined, "line-one") || !strings.Contains(joined, "line-two") {
		t.Fatalf("StartStream output unexpected: %q", joined)
	}

	// 2. Local PTY on Darwin
	if runtime.GOOS != "darwin" {
		return
	}
	var outBuf bytes.Buffer
	var outMu sync.Mutex
	exitCh := make(chan struct{}, 1)
	termID, err := p.OpenTerminalWithCmd(ctx, store.LocalHostID, t.TempDir(), "echo PTY_MARKER_OK && exit", 80, 24,
		func(_ string, chunk []byte) {
			outMu.Lock()
			outBuf.Write(chunk)
			outMu.Unlock()
		},
		func(_ string) {
			select {
			case exitCh <- struct{}{}:
			default:
			}
		},
	)
	if err != nil {
		t.Fatalf("OpenTerminalWithCmd local: %v", err)
	}
	if err := p.ResizeTerminal(termID, 120, 32); err != nil {
		t.Fatalf("ResizeTerminal local: %v", err)
	}
	select {
	case <-exitCh:
	case <-time.After(6 * time.Second):
		p.CloseTerminal(termID)
		t.Fatalf("local PTY did not exit in time; output=%q", outBuf.String())
	}
	outMu.Lock()
	ptyOut := outBuf.String()
	outMu.Unlock()
	if !strings.Contains(ptyOut, "PTY_MARKER_OK") {
		t.Fatalf("local PTY missing marker; got %q", ptyOut)
	}
}

func TestDownloadPathsBatchAndFolder(t *testing.T) {
	_, _, p := setupLocalPool(t)
	ctx := context.Background()

	srcRoot := t.TempDir()
	dstRoot := t.TempDir()

	fileA := filepath.Join(srcRoot, "a.txt")
	if err := os.WriteFile(fileA, []byte("hello-a"), 0o644); err != nil {
		t.Fatalf("write a.txt: %v", err)
	}
	subDir := filepath.Join(srcRoot, "configs", "nested")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	fileB := filepath.Join(subDir, "app.conf")
	if err := os.WriteFile(fileB, []byte("port=8080"), 0o644); err != nil {
		t.Fatalf("write app.conf: %v", err)
	}

	res, err := p.DownloadPaths(ctx, store.LocalHostID, "dlb-test", []string{
		fileA,
		filepath.Join(srcRoot, "configs"),
	}, dstRoot, nil)
	if err != nil {
		t.Fatalf("DownloadPaths: %v", err)
	}
	if res.DestDir != dstRoot || res.FileCount != 2 || res.DirCount != 2 {
		t.Fatalf("unexpected DownloadBatchResult: %+v", res)
	}
	gotA, err := os.ReadFile(filepath.Join(dstRoot, "a.txt"))
	if err != nil || string(gotA) != "hello-a" {
		t.Fatalf("a.txt got (%q, %v)", string(gotA), err)
	}
	gotB, err := os.ReadFile(filepath.Join(dstRoot, "configs", "nested", "app.conf"))
	if err != nil || string(gotB) != "port=8080" {
		t.Fatalf("app.conf got (%q, %v)", string(gotB), err)
	}
}
