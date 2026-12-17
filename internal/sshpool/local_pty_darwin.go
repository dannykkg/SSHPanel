//go:build darwin

package sshpool

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"

	"sshpanel/internal/store"
)

func openDarwinPTY(cols, rows int) (master *os.File, slave *os.File, err error) {
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("打开 /dev/ptmx 失败: %w", err)
	}
	defer func() {
		if err != nil {
			_ = ptmx.Close()
		}
	}()

	fd := ptmx.Fd()
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, unix.TIOCPTYGRANT, 0); errno != 0 {
		return nil, nil, fmt.Errorf("TIOCPTYGRANT 失败: %w", errno)
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, unix.TIOCPTYUNLK, 0); errno != 0 {
		return nil, nil, fmt.Errorf("TIOCPTYUNLK 失败: %w", errno)
	}

	var nameBuf [128]byte
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&nameBuf[0]))); errno != 0 {
		return nil, nil, fmt.Errorf("TIOCPTYGNAME 失败: %w", errno)
	}
	end := bytes.IndexByte(nameBuf[:], 0)
	if end <= 0 {
		return nil, nil, fmt.Errorf("获取 PTY 设备路径失败")
	}
	slaveName := string(nameBuf[:end])

	pts, err := os.OpenFile(slaveName, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("打开 PTY 从设备 %s 失败: %w", slaveName, err)
	}

	ws := &unix.Winsize{
		Row: uint16(rows),
		Col: uint16(cols),
	}
	_ = unix.IoctlSetWinsize(int(ptmx.Fd()), unix.TIOCSWINSZ, ws)

	return ptmx, pts, nil
}

func resizeLocalPTY(master *os.File, cols, rows int) error {
	if master == nil {
		return nil
	}
	ws := &unix.Winsize{
		Row: uint16(rows),
		Col: uint16(cols),
	}
	return unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, ws)
}

func (p *Pool) openLocalTerminal(_ context.Context, hostID, cwd, initCmd string, cols, rows int, onOutput func(string, []byte), onExit func(string)) (string, error) {
	if err := p.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	master, slave, err := openDarwinPTY(cols, rows)
	if err != nil {
		return "", err
	}

	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		shell = "/bin/zsh"
	}

	workDir := strings.TrimSpace(cwd)
	if workDir == "" || workDir == "/" {
		if home, herr := os.UserHomeDir(); herr == nil && home != "" {
			workDir = home
		}
	}

	cmd := exec.Command(shell, "-l")
	if workDir != "" {
		if st, serr := os.Stat(workDir); serr == nil && st.IsDir() {
			cmd.Dir = workDir
		}
	}

	env := make([]string, 0, len(os.Environ())+3)
	hasTerm := false
	hasLang := false
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "TERM=") {
			env = append(env, "TERM=xterm-256color")
			hasTerm = true
			continue
		}
		if strings.HasPrefix(kv, "LANG=") {
			hasLang = true
		}
		env = append(env, kv)
	}
	if !hasTerm {
		env = append(env, "TERM=xterm-256color")
	}
	if !hasLang {
		env = append(env, "LANG=en_US.UTF-8")
	}
	cmd.Env = env
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}

	if err := cmd.Start(); err != nil {
		_ = slave.Close()
		_ = master.Close()
		return "", fmt.Errorf("启动本机终端失败: %w", err)
	}
	// Close parent's copy of slave fd so EOF propagates cleanly when shell exits.
	_ = slave.Close()

	id := store.NewID("term")
	ps := &ptySession{
		id:          id,
		hostID:      hostID,
		stdin:       master,
		localMaster: master,
		localCmd:    cmd,
	}

	p.ptyMu.Lock()
	p.ptyConns[id] = ps
	p.ptyMu.Unlock()

	p.vault.TouchActivity()

	if initCmd != "" {
		_, _ = io.WriteString(master, initCmd+"\n")
	}

	go func() {
		buf := make([]byte, 4096)
		for {
			n, rerr := master.Read(buf)
			if n > 0 {
				p.vault.TouchActivity()
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				if onOutput != nil {
					onOutput(id, chunk)
				}
			}
			if rerr != nil {
				return
			}
		}
	}()

	go func() {
		_ = cmd.Wait()
		p.ptyMu.Lock()
		delete(p.ptyConns, id)
		p.ptyMu.Unlock()
		ps.close()
		if onExit != nil {
			onExit(id)
		}
	}()

	return id, nil
}
