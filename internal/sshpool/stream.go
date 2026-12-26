package sshpool

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/store"
)

type streamSession struct {
	id       string
	hostID   string
	session  *ssh.Session
	localCmd *exec.Cmd
	stdin    io.WriteCloser
	once     sync.Once
}

func (s *streamSession) close() {
	s.once.Do(func() {
		if s.stdin != nil {
			_ = s.stdin.Close()
		}
		if s.localCmd != nil {
			killProcessGroup(s.localCmd)
		}
		if s.session != nil {
			_ = s.session.Close()
		}
	})
}

// StartStream runs a long-running streaming command (e.g., docker logs -f) and emits batched lines.
// Closing the stream closes remote stdin which cleanly terminates the remote child process.
func (p *Pool) StartStream(
	ctx context.Context,
	hostID, cmd string,
	useSudo bool,
	onLines func(streamID string, lines []string),
	onDone func(streamID string, errMsg string),
) (string, error) {
	if err := p.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	p.vault.TouchActivity()

	isWindows := p.IsWindowsHost(hostID)
	if p.IsLocalHost(hostID) && runtime.GOOS == "windows" {
		isWindows = true
	}
	var sudoPwd []byte
	finalCmd := cmd
	// Wrap a POSIX streaming command so:
	// 1. The background stdin-EOF watcher redirects stdout/stderr to /dev/null (never holds pipes open on self-exit).
	// 2. When the main command finishes naturally, the watcher is immediately killed so wait returns cleanly.
	// 3. In sudo mode, the watcher runs inside sudo so it has permission to kill root child processes.
	wrapPOSIXStream := func(c string) string {
		return fmt.Sprintf(
			`(%s) & _P=$!; (cat >/dev/null 2>&1; pkill -P $_P 2>/dev/null; kill $_P 2>/dev/null) >/dev/null 2>&1 & _W=$!; wait $_P; _EC=$?; kill $_W 2>/dev/null; exit $_EC`,
			c,
		)
	}
	if useSudo && !isWindows {
		mode, pwd, err := p.resolveSudoMode(ctx, hostID)
		if err != nil {
			return "", err
		}
		switch mode {
		case sudoRoot:
			finalCmd = wrapPOSIXStream(cmd)
		case sudoNoPasswd:
			finalCmd = sudoPrefix + "-n -- " + sudoEnvPrefix + "sh -c " + ShellQuote(wrapPOSIXStream(cmd))
		case sudoNeedsPasswd:
			if len(pwd) == 0 {
				return "", ErrSudoPasswordRequired
			}
			sudoPwd = pwd
			defer clear(sudoPwd)
			finalCmd = fmt.Sprintf(
				`IFS= read -r _SP_PW; { printf '%%s\n' "$_SP_PW"; _SP_PW=""; unset _SP_PW; cat; } | `+sudoPrefix+`-S -p '' -- `+sudoEnvPrefix+`sh -c %s`,
				ShellQuote(wrapPOSIXStream(cmd)),
			)
		}
	} else if !isWindows {
		finalCmd = wrapPOSIXStream(cmd)
	}

	var (
		sess     *ssh.Session
		localCmd *exec.Cmd
		stdin    io.WriteCloser
		stdout   io.Reader
		stderr   io.Reader
		waitFn   func() error
	)

	if p.IsLocalHost(hostID) {
		var c *exec.Cmd
		if runtime.GOOS == "windows" {
			c = buildLocalWindowsPowerShellCmd("", finalCmd)
		} else {
			c = exec.Command("/bin/sh", "-c", wrapLocalPathCmd("", finalCmd))
		}
		setProcessGroup(c)
		c.Env = os.Environ()
		var err error
		stdin, err = c.StdinPipe()
		if err != nil {
			return "", err
		}
		stdout, err = c.StdoutPipe()
		if err != nil {
			_ = stdin.Close()
			return "", err
		}
		stderr, err = c.StderrPipe()
		if err != nil {
			_ = stdin.Close()
			return "", err
		}
		if err := c.Start(); err != nil {
			_ = stdin.Close()
			return "", err
		}
		localCmd = c
		waitFn = c.Wait
	} else {
		var err error
		sess, err = p.OpenSession(ctx, hostID)
		if err != nil {
			return "", err
		}
		stdin, err = sess.StdinPipe()
		if err != nil {
			_ = sess.Close()
			return "", err
		}
		stdout, err = sess.StdoutPipe()
		if err != nil {
			_ = sess.Close()
			return "", err
		}
		stderr, err = sess.StderrPipe()
		if err != nil {
			_ = sess.Close()
			return "", err
		}
		startCmd := wrapLoginPathCmd("", finalCmd)
		if isWindows {
			startCmd = WrapWindowsPowerShellCmd("", finalCmd)
		}
		if err := sess.Start(startCmd); err != nil {
			_ = sess.Close()
			return "", err
		}
		waitFn = sess.Wait
	}

	if len(sudoPwd) > 0 {
		_, _ = stdin.Write(append(append([]byte(nil), sudoPwd...), '\n'))
	}

	id := store.NewID("str")
	ss := &streamSession{
		id:       id,
		hostID:   hostID,
		session:  sess,
		localCmd: localCmd,
		stdin:    stdin,
	}

	p.streamMu.Lock()
	p.streams[id] = ss
	p.streamMu.Unlock()

	lineCh := make(chan string, 256)
	var readWg sync.WaitGroup
	readWg.Add(2)
	readLines := func(r io.Reader) {
		defer readWg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 16*1024), 512*1024)
		for sc.Scan() {
			lineCh <- sc.Text()
		}
	}
	go readLines(stdout)
	go readLines(stderr)

	go func() {
		readWg.Wait()
		close(lineCh)
	}()

	go func() {
		ticker := time.NewTicker(80 * time.Millisecond)
		defer ticker.Stop()
		batch := make([]string, 0, 64)
		flush := func() {
			if len(batch) > 0 && onLines != nil {
				out := make([]string, len(batch))
				copy(out, batch)
				onLines(id, out)
				batch = batch[:0]
			}
		}
		for {
			select {
			case line, ok := <-lineCh:
				if !ok {
					flush()
					waitErr := waitFn()
					p.streamMu.Lock()
					delete(p.streams, id)
					p.streamMu.Unlock()
					ss.close()
					if onDone != nil {
						msg := ""
						if waitErr != nil {
							msg = waitErr.Error()
						}
						onDone(id, msg)
					}
					return
				}
				batch = append(batch, line)
				if len(batch) >= 64 {
					flush()
				}
			case <-ticker.C:
				flush()
			}
		}
	}()

	return id, nil
}

func (p *Pool) StopStream(streamID string) {
	p.streamMu.Lock()
	ss := p.streams[streamID]
	delete(p.streams, streamID)
	p.streamMu.Unlock()
	if ss != nil {
		ss.close()
	}
}

func (p *Pool) closeHostStreams(hostID string) {
	p.streamMu.Lock()
	var list []*streamSession
	for id, ss := range p.streams {
		if ss.hostID == hostID {
			list = append(list, ss)
			delete(p.streams, id)
		}
	}
	p.streamMu.Unlock()
	for _, ss := range list {
		ss.close()
	}
}
