package sshpool

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"

	"sshpanel/internal/apperr"
)

const (
	sudoUnknown = iota
	sudoRoot
	sudoNoPasswd
	sudoNeedsPasswd
)

var ErrSudoPasswordRequired = apperr.New("sshpool.sudo_password_required", "SUDO_PASSWORD_REQUIRED: sudo password required for this operation")

// SetHostSudoPassword verifies and caches a session-only sudo password for hostID in memory.
// If useHostSSHPassword is true, uses the host's saved SSH login password from Vault.
func (p *Pool) SetHostSudoPassword(ctx context.Context, hostID string, password []byte, useHostSSHPassword bool) error {
	if err := p.vault.RequireUnlocked(); err != nil {
		return err
	}
	if p.IsLocalHost(hostID) {
		if useHostSSHPassword {
			return apperr.New("sshpool.local_sudo_no_saved_password", "the local machine has no saved login password; enter the local sudo password manually")
		}
		if len(password) == 0 {
			return apperr.New("sshpool.sudo_password_empty", "sudo password is required")
		}
		pwd := append([]byte(nil), password...)
		defer clear(pwd)

		in := make([]byte, 0, len(pwd)+1)
		in = append(in, pwd...)
		in = append(in, '\n')
		defer clear(in)

		out, err := p.ExecWithStdin(ctx, hostID, "", sudoPrefix + "-k -S -p '' -- true 2>&1", in)
		if err != nil {
			msg := strings.TrimSpace(out)
			if msg == "" {
				msg = err.Error()
			}
			return apperr.New("sshpool.sudo_verify_failed", "sudo password verification failed: {detail}", "detail", msg)
		}

		p.localMu.Lock()
		clear(p.localSudoPwd)
		p.localSudoPwd = append([]byte(nil), pwd...)
		p.localSudoMode = sudoNeedsPasswd
		p.localMu.Unlock()
		return nil
	}

	var pwd []byte
	if useHostSSHPassword {
		sec, err := p.vault.GetHostSecretCopy(hostID)
		if err != nil {
			return err
		}
		defer sec.Zero()
		if len(sec.Password) == 0 {
			return apperr.New("sshpool.sudo_no_saved_password", "this host has no saved SSH login password; enter the sudo password manually")
		}
		pwd = append([]byte(nil), sec.Password...)
	} else {
		if len(password) == 0 {
			return apperr.New("sshpool.sudo_password_empty", "sudo password is required")
		}
		pwd = append([]byte(nil), password...)
	}
	defer clear(pwd)

	if p.IsWindowsHost(hostID) {
		return apperr.New("sshpool.sudo_windows_unsupported", "Windows hosts do not use a sudo password")
	}

	if _, err := p.getOrConnect(ctx, hostID); err != nil {
		return err
	}

	// Verify password once with sudo -S -p '' -- true
	in := make([]byte, 0, len(pwd)+1)
	in = append(in, pwd...)
	in = append(in, '\n')
	defer clear(in)

	out, err := p.ExecWithStdin(ctx, hostID, "", sudoPrefix + "-k -S -p '' -- true 2>&1", in)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		return apperr.New("sshpool.sudo_verify_failed", "sudo password verification failed: {detail}", "detail", msg)
	}

	// Re-fetch current pooledConn after ExecWithStdin in case a transparent reconnect replaced it.
	pc, err := p.getOrConnect(ctx, hostID)
	if err != nil {
		return err
	}
	pc.mu.Lock()
	clear(pc.sudoPwd)
	pc.sudoPwd = append([]byte(nil), pwd...)
	pc.sudoMode = sudoNeedsPasswd
	pc.mu.Unlock()
	return nil
}

func (p *Pool) resolveSudoMode(ctx context.Context, hostID string) (int, []byte, error) {
	if p.IsLocalHost(hostID) {
		p.localMu.Lock()
		mode := p.localSudoMode
		var pwdCopy []byte
		if len(p.localSudoPwd) > 0 {
			pwdCopy = append([]byte(nil), p.localSudoPwd...)
		}
		p.localMu.Unlock()

		if mode != sudoUnknown {
			return mode, pwdCopy, nil
		}

		if os.Geteuid() == 0 {
			p.localMu.Lock()
			p.localSudoMode = sudoRoot
			p.localMu.Unlock()
			return sudoRoot, nil, nil
		}

		out, err := p.Exec(ctx, hostID, "", `if sudo -n true 2>/dev/null; then echo NOPASSWD; else echo NEEDPASS; fi`)
		if err != nil && strings.TrimSpace(out) == "" {
			return sudoUnknown, nil, err
		}
		if strings.TrimSpace(out) == "NOPASSWD" {
			mode = sudoNoPasswd
		} else {
			mode = sudoNeedsPasswd
		}

		p.localMu.Lock()
		p.localSudoMode = mode
		if len(p.localSudoPwd) > 0 {
			pwdCopy = append([]byte(nil), p.localSudoPwd...)
		}
		p.localMu.Unlock()
		return mode, pwdCopy, nil
	}

	if p.IsWindowsHost(hostID) {
		return sudoRoot, nil, nil
	}

	pc, err := p.getOrConnect(ctx, hostID)
	if err != nil {
		return sudoUnknown, nil, err
	}

	pc.mu.Lock()
	mode := pc.sudoMode
	var pwdCopy []byte
	if len(pc.sudoPwd) > 0 {
		pwdCopy = append([]byte(nil), pc.sudoPwd...)
	}
	pc.mu.Unlock()

	if mode != sudoUnknown {
		return mode, pwdCopy, nil
	}

	if meta, ok := p.store.GetHost(hostID); ok && meta.Username == "root" {
		pc.mu.Lock()
		pc.sudoMode = sudoRoot
		pc.mu.Unlock()
		return sudoRoot, nil, nil
	}

	out, err := p.Exec(ctx, hostID, "", `if [ "$(id -u)" = "0" ]; then echo ROOT; elif sudo -n true 2>/dev/null; then echo NOPASSWD; else echo NEEDPASS; fi`)
	if err != nil && strings.TrimSpace(out) == "" {
		return sudoUnknown, nil, err
	}
	switch strings.TrimSpace(out) {
	case "ROOT":
		mode = sudoRoot
	case "NOPASSWD":
		mode = sudoNoPasswd
	default:
		mode = sudoNeedsPasswd
	}

	pc.mu.Lock()
	pc.sudoMode = mode
	if len(pc.sudoPwd) > 0 {
		pwdCopy = append([]byte(nil), pc.sudoPwd...)
	}
	pc.mu.Unlock()
	return mode, pwdCopy, nil
}

// ExecSudo runs cmd with root privilege when needed (root -> direct, nopasswd -> sudo -n, else sudo -S with cached password).
func (p *Pool) ExecSudo(ctx context.Context, hostID, workdir, cmd string) (string, error) {
	return p.ExecSudoWithStdin(ctx, hostID, workdir, cmd, nil)
}

// ExecSudoWithStdin runs cmd with root privilege while cleanly separating optional stdinData from the sudo password.
func (p *Pool) ExecSudoWithStdin(ctx context.Context, hostID, workdir, cmd string, stdinData []byte) (string, error) {
	mode, pwd, err := p.resolveSudoMode(ctx, hostID)
	if err != nil {
		return "", err
	}
	defer clear(pwd)

	if mode == sudoRoot {
		return p.ExecWithStdin(ctx, hostID, workdir, cmd, stdinData)
	}

	inner := sudoInnerCmd(workdir, cmd)

	if mode == sudoNoPasswd {
		return p.ExecWithStdin(ctx, hostID, "", sudoPrefix+"-n -- "+sudoEnvPrefix+"sh -c "+ShellQuote(inner), stdinData)
	}

	if len(pwd) == 0 {
		return "", ErrSudoPasswordRequired
	}

	var wrapped string
	var payload bytes.Buffer
	payload.Write(pwd)
	payload.WriteByte('\n')

	if len(stdinData) == 0 {
		wrapped = fmt.Sprintf(
			`IFS= read -r _SP_PW && printf '%%s\n' "$_SP_PW" | { _SP_PW=""; unset _SP_PW; `+sudoPrefix+`-S -p '' -- `+sudoEnvPrefix+`sh -c %s; }`,
			ShellQuote(inner),
		)
	} else {
		payload.Write(stdinData)
		wrapped = fmt.Sprintf(
			`IFS= read -r _SP_PW; umask 077; _SP_STG="$(mktemp /tmp/.sshpanel_stg_XXXXXX)"; chmod 600 "$_SP_STG"; trap 'rm -f "$_SP_STG"' EXIT; cat > "$_SP_STG"; printf '%%s\n' "$_SP_PW" | { _SP_PW=""; unset _SP_PW; `+sudoPrefix+`-S -p '' -- `+sudoEnvPrefix+`sh -c %s _ "$_SP_STG"; }`,
			ShellQuote(`exec 0<"$1"; `+inner),
		)
	}

	buf := payload.Bytes()
	defer clear(buf)

	out, runErr := p.ExecWithStdin(ctx, hostID, "", wrapped, buf)
	if runErr != nil && isSudoAuthFailure(out) {
		p.clearHostSudoPassword(hostID)
		return out, ErrSudoPasswordRequired
	}
	return out, runErr
}

func (p *Pool) clearHostSudoPassword(hostID string) {
	if p.IsLocalHost(hostID) {
		p.localMu.Lock()
		clear(p.localSudoPwd)
		p.localSudoPwd = nil
		p.localMu.Unlock()
		return
	}
	p.mu.Lock()
	pc := p.conns[hostID]
	p.mu.Unlock()
	if pc != nil {
		pc.mu.Lock()
		clear(pc.sudoPwd)
		pc.sudoPwd = nil
		pc.mu.Unlock()
	}
}

// sudoPrefix runs sudo with the C locale so its own messages ("Sorry, try again")
// are English on any server language; isSudoAuthFailure depends on that.
const sudoPrefix = "LC_ALL=C sudo "

// sudoEnvPrefix carries the caller's PATH (already extended by wrapLoginPathCmd)
// into the root shell; sudo's secure_path would otherwise hide tools in
// /usr/local/nginx/sbin, nvm, etc. It runs as root through env(1), so it does not
// need sudo's env_keep / SETENV.
const sudoEnvPrefix = `env PATH="$PATH" `

// sudoInnerCmd is the command sudo runs. Output stays in the C locale so the
// parsers that read it (ufw, systemctl, ss, ...) see English text.
func sudoInnerCmd(workdir, cmd string) string {
	inner := "export LC_ALL=C; " + cmd
	if workdir != "" {
		inner = "export LC_ALL=C; cd " + ShellQuote(workdir) + " && " + cmd
	}
	return inner
}

func isSudoAuthFailure(out string) bool {
	low := strings.ToLower(out)
	return strings.Contains(low, "sorry, try again") ||
		strings.Contains(low, "incorrect password") ||
		strings.Contains(low, "a password is required")
}
