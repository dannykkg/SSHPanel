package sshpool

import (
	"context"
	"io"
	"os"
	"os/exec"
	"sync"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/apperr"
	"sshpanel/internal/store"
)

type ptySession struct {
	mu          sync.Mutex
	closed      bool
	id          string
	hostID      string
	session     *ssh.Session
	stdin       io.WriteCloser
	localMaster *os.File
	localCmd    *exec.Cmd
	once        sync.Once
}

func (s *ptySession) close() {
	s.once.Do(func() {
		s.mu.Lock()
		s.closed = true
		lm := s.localMaster
		if lm != nil {
			_ = lm.Close()
		}
		s.mu.Unlock()
		if s.localCmd != nil {
			killProcessGroup(s.localCmd)
		}
		if s.stdin != nil && lm == nil {
			_ = s.stdin.Close()
		}
		if s.session != nil {
			_ = s.session.Close()
		}
	})
}

func (p *Pool) OpenTerminal(ctx context.Context, hostID, cwd string, cols, rows int, onOutput func(string, []byte), onExit func(string)) (string, error) {
	return p.OpenTerminalWithCmd(ctx, hostID, cwd, "", cols, rows, onOutput, onExit)
}

func (p *Pool) OpenTerminalWithCmd(ctx context.Context, hostID, cwd, initCmd string, cols, rows int, onOutput func(string, []byte), onExit func(string)) (string, error) {
	if cols <= 0 {
		cols = 100
	}
	if rows <= 0 {
		rows = 24
	}
	if p.IsLocalHost(hostID) {
		return p.openLocalTerminal(ctx, hostID, cwd, initCmd, cols, rows, onOutput, onExit)
	}
	pc, err := p.getOrConnect(ctx, hostID)
	if err != nil {
		return "", err
	}
	sess, err := pc.client.NewSession()
	if err != nil {
		p.CloseHost(hostID)
		pc, err = p.getOrConnect(ctx, hostID)
		if err != nil {
			return "", err
		}
		sess, err = pc.client.NewSession()
		if err != nil {
			return "", err
		}
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := sess.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		_ = sess.Close()
		return "", err
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		_ = sess.Close()
		return "", err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		_ = sess.Close()
		return "", err
	}
	stderr, err := sess.StderrPipe()
	if err != nil {
		_ = sess.Close()
		return "", err
	}
	if err := sess.Shell(); err != nil {
		_ = sess.Close()
		return "", err
	}

	id := store.NewID("term")
	ps := &ptySession{
		id:      id,
		hostID:  hostID,
		session: sess,
		stdin:   stdin,
	}

	p.ptyMu.Lock()
	p.ptyConns[id] = ps
	p.ptyMu.Unlock()

	p.vault.TouchActivity()

	if seq := BuildTerminalInitSequence(p.HostOSFamily(hostID), p.HostShellType(hostID), cwd, initCmd); seq != "" {
		_, _ = io.WriteString(stdin, seq)
	}

	readPipe := func(r io.Reader) {
		buf := make([]byte, 4096)
		for {
			n, rerr := r.Read(buf)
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
	}

	go readPipe(stdout)
	go readPipe(stderr)
	go func() {
		_ = sess.Wait()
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

func (p *Pool) WriteTerminal(sessionID string, data []byte) error {
	if err := p.vault.RequireUnlocked(); err != nil {
		return err
	}
	p.vault.TouchActivity()
	p.ptyMu.Lock()
	ps := p.ptyConns[sessionID]
	p.ptyMu.Unlock()
	if ps == nil {
		return apperr.New("sshpool.terminal_closed", "terminal session is closed")
	}
	_, err := ps.stdin.Write(data)
	return err
}

func (p *Pool) ResizeTerminal(sessionID string, cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	p.ptyMu.Lock()
	ps := p.ptyConns[sessionID]
	p.ptyMu.Unlock()
	if ps == nil {
		return nil
	}
	if ps.localMaster != nil {
		ps.mu.Lock()
		defer ps.mu.Unlock()
		if ps.closed {
			return nil
		}
		return resizeLocalPTY(ps.localMaster, cols, rows)
	}
	return ps.session.WindowChange(rows, cols)
}

func (p *Pool) CloseTerminal(sessionID string) {
	p.ptyMu.Lock()
	ps := p.ptyConns[sessionID]
	delete(p.ptyConns, sessionID)
	p.ptyMu.Unlock()
	if ps != nil {
		ps.close()
	}
}
