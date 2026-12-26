package sshpool

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshpanel/internal/apperr"
	"sshpanel/internal/store"
)

// IsLocalHost returns true if hostID refers to the built-in local machine.
func (p *Pool) IsLocalHost(hostID string) bool {
	if store.IsLocalHostID(hostID) {
		return true
	}
	if meta, ok := p.store.GetHost(hostID); ok && meta.IsLocal {
		return true
	}
	return false
}

func wrapLocalPathCmd(workdir, cmd string) string {
	prelude := `export PATH="/opt/homebrew/bin:/opt/homebrew/sbin:/usr/local/bin:/usr/local/sbin:$HOME/.docker/bin:/Applications/Docker.app/Contents/Resources/bin:$HOME/.orbstack/bin:$HOME/.rd/bin:$HOME/.local/bin:$HOME/.volta/bin:$PATH"; if [ -d "$HOME/.nvm/versions/node" ]; then _NVM_BIN="$(ls -d "$HOME/.nvm/versions/node"/*/bin 2>/dev/null | tail -n 1)"; [ -n "$_NVM_BIN" ] && export PATH="$_NVM_BIN:$PATH"; fi; `
	if workdir != "" {
		return prelude + "cd " + ShellQuote(workdir) + " && " + cmd
	}
	return prelude + cmd
}

func buildLocalWindowsPowerShellCmd(workdir, cmdStr string) *exec.Cmd {
	var script strings.Builder
	if strings.TrimSpace(workdir) != "" {
		script.WriteString("Set-Location -LiteralPath ")
		script.WriteString(PSQuote(workdir))
		script.WriteString("\n")
	}
	script.WriteString(cmdStr)
	b64 := encodePowerShellBase64(script.String())
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", b64)
	setProcessGroup(cmd)
	return cmd
}

func (p *Pool) execLocalWithStdin(ctx context.Context, workdir, cmdStr string, stdinData []byte) (string, error) {
	if err := p.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	if !isBackgroundProbe(ctx) {
		p.vault.TouchActivity()
	}

	var c *exec.Cmd
	if runtime.GOOS == "windows" {
		c = buildLocalWindowsPowerShellCmd(workdir, cmdStr)
	} else {
		fullCmd := wrapLocalPathCmd(workdir, cmdStr)
		c = exec.Command("/bin/sh", "-c", fullCmd)
	}
	setProcessGroup(c)
	c.Env = os.Environ()

	var buf syncBuffer
	c.Stdout = &buf
	c.Stderr = &buf
	if len(stdinData) > 0 {
		c.Stdin = bytes.NewReader(stdinData)
	}

	if err := c.Start(); err != nil {
		return "", err
	}

	done := make(chan error, 1)
	go func() {
		done <- c.Wait()
	}()

	select {
	case <-ctx.Done():
		killProcessGroup(c)
		<-done
		return buf.String(), ctx.Err()
	case err := <-done:
		return buf.String(), err
	}
}

// execLocalWithGitAgent runs a local git command using an ephemeral Unix-domain SSH agent socket
// loaded with only the provided private key, ensuring no key material touches disk.
func (p *Pool) execLocalWithGitAgent(ctx context.Context, workdir, cmdStr string, privKeyPEM, passphrase []byte) (string, error) {
	if err := p.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	p.vault.TouchActivity()

	rawKey, _, err := ParsePrivateKey(privKeyPEM, passphrase)
	if err != nil {
		return "", err
	}

	kr := agent.NewKeyring()
	if err := kr.Add(agent.AddedKey{
		PrivateKey: rawKey,
		Comment:    "sshpanel-git-temp",
	}); err != nil {
		return "", apperr.Wrap(err, "sshpool.git_key_load_failed", "failed to load temporary Git private key")
	}

	tmpDir, err := os.MkdirTemp("", "sp-git-agent-*")
	if err != nil {
		return "", apperr.Wrap(err, "sshpool.temp_dir_failed", "failed to create temporary directory")
	}
	defer os.RemoveAll(tmpDir)
	_ = os.Chmod(tmpDir, 0o700)

	sockPath := filepath.Join(tmpDir, "agent.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return "", apperr.Wrap(err, "sshpool.temp_agent_failed", "failed to start temporary SSH agent")
	}
	_ = os.Chmod(sockPath, 0o600)

	stopSrv := make(chan struct{})
	var srvWg sync.WaitGroup
	srvWg.Add(1)
	go func() {
		defer srvWg.Done()
		for {
			conn, aerr := ln.Accept()
			if aerr != nil {
				select {
				case <-stopSrv:
					return
				default:
					return
				}
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = agent.ServeAgent(kr, c)
			}(conn)
		}
	}()
	defer func() {
		close(stopSrv)
		_ = ln.Close()
		srvWg.Wait()
	}()

	var c *exec.Cmd
	if runtime.GOOS == "windows" {
		c = buildLocalWindowsPowerShellCmd(workdir, cmdStr)
	} else {
		fullCmd := wrapLocalPathCmd(workdir, cmdStr)
		c = exec.Command("/bin/sh", "-c", fullCmd)
	}
	setProcessGroup(c)
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SSH_AUTH_SOCK=") {
			env = append(env, kv)
		}
	}
	env = append(env, "SSH_AUTH_SOCK="+sockPath)
	c.Env = env

	var buf syncBuffer
	c.Stdout = &buf
	c.Stderr = &buf

	if err := c.Start(); err != nil {
		return "", err
	}

	done := make(chan error, 1)
	go func() {
		done <- c.Wait()
	}()

	select {
	case <-ctx.Done():
		killProcessGroup(c)
		<-done
		return buf.String(), ctx.Err()
	case err := <-done:
		return buf.String(), err
	}
}

// PipeCommand wraps either a remote SSH session or a local /bin/sh process with separate
// stdin, stdout, and stderr streams (used by database backup streaming).
type PipeCommand struct {
	Stdin  io.WriteCloser
	Stdout io.Reader
	Stderr *syncBuffer

	waitFn  func() error
	closeFn func()
	once    sync.Once
}

func (pc *PipeCommand) Wait() error {
	if pc.waitFn == nil {
		return nil
	}
	return pc.waitFn()
}

func (pc *PipeCommand) Close() {
	pc.once.Do(func() {
		if pc.closeFn != nil {
			pc.closeFn()
		}
	})
}

// StartPipeCommand starts cmd on either the local machine or a remote SSH host,
// returning live stdin/stdout pipes and a combined stderr buffer.
func (p *Pool) StartPipeCommand(ctx context.Context, hostID, cmd string) (*PipeCommand, error) {
	if err := p.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	p.vault.TouchActivity()

	if p.IsLocalHost(hostID) {
		var c *exec.Cmd
		if runtime.GOOS == "windows" {
			c = buildLocalWindowsPowerShellCmd("", cmd)
		} else {
			c = exec.Command("/bin/sh", "-c", wrapLocalPathCmd("", cmd))
		}
		setProcessGroup(c)
		c.Env = os.Environ()

		stdin, err := c.StdinPipe()
		if err != nil {
			return nil, err
		}
		stdout, err := c.StdoutPipe()
		if err != nil {
			_ = stdin.Close()
			return nil, err
		}
		stderrBuf := &syncBuffer{}
		c.Stderr = stderrBuf

		if err := c.Start(); err != nil {
			_ = stdin.Close()
			return nil, err
		}

		stopWatch := make(chan struct{})
		var stopOnce sync.Once
		closeStop := func() { stopOnce.Do(func() { close(stopWatch) }) }
		go func() {
			select {
			case <-ctx.Done():
				killProcessGroup(c)
			case <-stopWatch:
			}
		}()

		return &PipeCommand{
			Stdin:  stdin,
			Stdout: stdout,
			Stderr: stderrBuf,
			waitFn: func() error {
				err := c.Wait()
				closeStop()
				return err
			},
			closeFn: func() {
				closeStop()
				_ = stdin.Close()
				killProcessGroup(c)
			},
		}, nil
	}

	sess, err := p.OpenSession(ctx, hostID)
	if err != nil {
		return nil, err
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		_ = sess.Close()
		return nil, err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		_ = sess.Close()
		return nil, err
	}
	stderrBuf := &syncBuffer{}
	sess.Stderr = stderrBuf

	startCmd := cmd
	if p.IsWindowsHost(hostID) {
		startCmd = WrapWindowsPowerShellCmd("", cmd)
	} else {
		startCmd = wrapLoginPathCmd("", cmd)
	}
	if err := sess.Start(startCmd); err != nil {
		_ = sess.Close()
		return nil, err
	}

	stopWatch := make(chan struct{})
	var stopOnce sync.Once
	closeStop := func() { stopOnce.Do(func() { close(stopWatch) }) }
	go func() {
		select {
		case <-ctx.Done():
			_ = sess.Signal(ssh.SIGKILL)
			_ = sess.Close()
		case <-stopWatch:
		}
	}()

	return &PipeCommand{
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderrBuf,
		waitFn: func() error {
			err := sess.Wait()
			closeStop()
			return err
		},
		closeFn: func() {
			closeStop()
			_ = stdin.Close()
			_ = sess.Close()
		},
	}, nil
}

// --- Local Filesystem Operations (used by Nginx / Config / Compose / Picker on local host) ---

func listLocalDir(dirPath string) ([]FileEntry, error) {
	if dirPath == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			dirPath = home
		} else {
			dirPath = "/"
		}
	}
	dirEntries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, apperr.Wrap(err, "sshpool.read_dir_failed", "failed to read directory {path}", "path", dirPath)
	}
	entries := make([]FileEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		info, ierr := de.Info()
		if ierr != nil {
			continue
		}
		full := filepath.Join(dirPath, de.Name())
		isSymlink := info.Mode()&os.ModeSymlink != 0
		isDir := info.IsDir()
		if isSymlink {
			if targetInfo, serr := os.Stat(full); serr == nil {
				isDir = targetInfo.IsDir()
			}
		}
		sizeHuman := "—"
		if !isDir {
			sizeHuman = humanBytes(info.Size())
		}
		entries = append(entries, FileEntry{
			Name:      de.Name(),
			Path:      full,
			IsDir:     isDir,
			Size:      info.Size(),
			SizeHuman: sizeHuman,
			Modified:  info.ModTime().Format("2006-01-02 15:04"),
			Perms:     info.Mode().String(),
			IsSymlink: isSymlink,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries, nil
}

func readLocalTextFile(targetPath string) (string, error) {
	info, err := os.Stat(targetPath)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", apperr.New("sshpool.edit_target_is_dir", "target is a directory and cannot be edited as text")
	}
	if info.Size() > MaxEditableFileBytes {
		return "", apperr.Wrap(ErrFileTooLarge, "sshpool.local_file_too_large", "file size {size} exceeds the 2 MB edit limit; view the end of the log instead", "size", humanBytes(info.Size()))
	}
	f, err := os.Open(targetPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, MaxEditableFileBytes+1))
	if err != nil {
		return "", err
	}
	sampleLen := len(data)
	if sampleLen > 512 {
		sampleLen = 512
	}
	if bytes.IndexByte(data[:sampleLen], 0) != -1 {
		return "", apperr.Wrap(ErrBinaryFile, "sshpool.local_binary_file", "binary file detected")
	}
	return string(data), nil
}

func writeLocalTextFile(targetPath, content string) error {
	f, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return apperr.Wrap(err, "sshpool.write_file_failed", "failed to write file {path}", "path", targetPath)
	}
	defer f.Close()
	if _, err := io.WriteString(f, content); err != nil {
		return err
	}
	return nil
}

func mkdirLocal(targetPath string) error {
	return os.MkdirAll(targetPath, 0o755)
}

func deleteLocalPath(targetPath string) error {
	cleaned := strings.TrimSpace(targetPath)
	if cleaned == "" || IsProtectedRootPath(runtime.GOOS, cleaned) {
		return apperr.New("sshpool.delete_root_forbidden", "deleting the root directory or a drive root is not allowed")
	}
	return os.RemoveAll(cleaned)
}

func copyLocalFileWithProgress(ctx context.Context, srcPath, dstPath, taskID, direction string, onProgress func(TransferProgress)) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return err
	}
	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer dst.Close()
	return copyWithProgress(ctx, dst, src, st.Size(), taskID, filepath.Base(srcPath), direction, onProgress)
}

// replaceLocalTextFile writes via a temp file + rename (os.Rename replaces the
// target on Windows too), keeping the original file mode.
func replaceLocalTextFile(targetPath, content string) error {
	if real, err := filepath.EvalSymlinks(targetPath); err == nil {
		targetPath = real
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(targetPath); err == nil {
		mode = fi.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(targetPath), ".sshpanel_tmp_*")
	if err != nil {
		return writeLocalTextFile(targetPath, content)
	}
	tmp := f.Name()
	_, werr := io.WriteString(f, content)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp)
		return apperr.Wrap(errors.Join(werr, cerr), "sshpool.write_file_failed", "failed to write file {path}", "path", targetPath)
	}
	_ = os.Chmod(tmp, mode)
	if err := os.Rename(tmp, targetPath); err != nil {
		_ = os.Remove(tmp)
		return apperr.Wrap(err, "sshpool.write_file_failed", "failed to write file {path}", "path", targetPath)
	}
	return nil
}
