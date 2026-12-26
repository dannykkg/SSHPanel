package sshpool

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshpanel/internal/apperr"
	"sshpanel/internal/netdial"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

type GPUMetric struct {
	Index      int    `json:"index"`
	Name       string `json:"name"`
	UtilPct    int    `json:"utilPct"`
	MemUsedMB  int    `json:"memUsedMb"`
	MemTotalMB int    `json:"memTotalMb"`
	MemPct     int    `json:"memPct"`
	TempC      int    `json:"tempC"`
}

type HostMetrics struct {
	HostID    string      `json:"hostId"`
	Online    bool        `json:"online"`
	CPU       int         `json:"cpu"`
	MemUsed   string      `json:"memUsed"`
	MemTotal  string      `json:"memTotal"`
	MemPct    int         `json:"memPct"`
	DiskPct   int         `json:"diskPct"`
	DiskTotal string      `json:"diskTotal"`
	LatencyMs int64       `json:"latencyMs"`
	OSName    string      `json:"osName,omitempty"`
	OSFamily  string      `json:"osFamily,omitempty"`
	GPUs      []GPUMetric `json:"gpus,omitempty"`
	// Load is the 1/5/15 minute load average (Linux / macOS).
	Load      []float64 `json:"load,omitempty"`
	UptimeSec int64     `json:"uptimeSec,omitempty"`
	// NetRxBps / NetTxBps are bytes per second over physical interfaces since the
	// previous sample; NetSampled is false until two samples exist.
	NetRxBps   int64 `json:"netRxBps"`
	NetTxBps   int64 `json:"netTxBps"`
	NetSampled bool  `json:"netSampled,omitempty"`
	// Month traffic from vnstat when the server has it (no agent of our own).
	MonthRx    uint64          `json:"monthRx,omitempty"`
	MonthTx    uint64          `json:"monthTx,omitempty"`
	MonthLabel string          `json:"monthLabel,omitempty"`
	Error      string          `json:"error,omitempty"`
	ErrorInfo  *apperr.Payload `json:"errorInfo,omitempty"`
}

type TestConnectResult struct {
	HostKeyPub string   `json:"hostKeyPub"`
	OSName     string   `json:"osName"`
	OSFamily   string   `json:"osFamily"`
	ShellType  string   `json:"shellType"`
	WSLDistros []string `json:"wslDistros,omitempty"`
	LatencyMs  int64    `json:"latencyMs"`
}

type cpuSample struct {
	total uint64
	idle  uint64
}

type pooledConn struct {
	mu          sync.Mutex
	hostID      string
	client      *ssh.Client
	sftpClient  *sftp.Client
	agentRouter *ScopedAgentRouter
	stopKeep    chan struct{}
	latencyMs   int64
	lastCPU     *cpuSample
	lastNet     *netSample
	vnstat      vnstatCache
	sudoMode    int    // 0=unknown, 1=root, 2=nopasswd, 3=needs_password
	sudoPwd     []byte // session-only memory, zeroed on close/lock
}

// RelayDialer abstracts dialing an end-to-end encrypted stream to a controlled node through a Relay.
type RelayDialer interface {
	DialNode(ctx context.Context, relayID, nodeID string) (net.Conn, error)
}

type Pool struct {
	mu          sync.Mutex
	store       *store.Store
	vault       *vault.Vault
	conns       map[string]*pooledConn
	dialFunc    func(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error)
	relayDialer RelayDialer

	ptyMu    sync.Mutex
	ptyConns map[string]*ptySession

	tunMu   sync.Mutex
	tunnels map[string]*localTunnel

	streamMu sync.Mutex
	streams  map[string]*streamSession

	localMu       sync.Mutex
	localLastCPU  *cpuSample
	localOSName   string
	localSudoMode int
	localSudoPwd  []byte

	hookMu      sync.Mutex
	onHostClose []func(hostID string)
}

func NewPool(st *store.Store, v *vault.Vault) *Pool {
	p := &Pool{
		store:    st,
		vault:    v,
		conns:    make(map[string]*pooledConn),
		dialFunc: netdial.DialContext,
		ptyConns: make(map[string]*ptySession),
		tunnels:  make(map[string]*localTunnel),
		streams:  make(map[string]*streamSession),
	}
	v.OnLock(func(_ string) {
		p.CloseAll()
	})
	return p
}

// OnHostClose registers a callback invoked whenever a host connection is closed or Vault locks.
func (p *Pool) OnHostClose(fn func(hostID string)) {
	p.hookMu.Lock()
	defer p.hookMu.Unlock()
	p.onHostClose = append(p.onHostClose, fn)
}

// HostOSFamily returns the effective OS family ("linux" | "windows" | "darwin") for hostID.
func (p *Pool) HostOSFamily(hostID string) string {
	if meta, ok := p.store.GetHost(hostID); ok {
		return meta.EffectiveOSFamily()
	}
	return "linux"
}

// IsWindowsHost reports whether hostID is a Windows remote host.
func (p *Pool) IsWindowsHost(hostID string) bool {
	return p.HostOSFamily(hostID) == "windows"
}

// HostShellType returns the configured or default shell type for hostID.
func (p *Pool) HostShellType(hostID string) string {
	if meta, ok := p.store.GetHost(hostID); ok {
		if meta.ShellType != "" {
			return meta.ShellType
		}
		if meta.IsWindows() {
			return "powershell"
		}
	}
	return "sh"
}

// SetDialFunc allows overriding the underlying dialer in tests.
func (p *Pool) SetDialFunc(fn func(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dialFunc = fn
}

// SetRelayDialer attaches the Relay client manager used for hosts with ConnMode == "relay".
func (p *Pool) SetRelayDialer(d RelayDialer) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.relayDialer = d
}

// DialHostTransport resolves the underlying net.Conn to the target host's SSH port
// according to meta.ConnMode ("direct" | "relay" | "jump"), returning the conn and canonical addr string.
func (p *Pool) DialHostTransport(ctx context.Context, meta store.HostMeta) (net.Conn, string, error) {
	switch meta.ConnMode {
	case "relay":
		p.mu.Lock()
		rd := p.relayDialer
		p.mu.Unlock()
		if rd == nil {
			return nil, "", apperr.New("sshpool.relay_dialer_missing", "relay dialer is not initialized")
		}
		if meta.RelayID == "" || meta.RelayNodeID == "" {
			return nil, "", apperr.New("sshpool.relay_host_incomplete", "relay host is missing its relay ID or target node ID")
		}
		conn, err := rd.DialNode(ctx, meta.RelayID, meta.RelayNodeID)
		if err != nil {
			return nil, "", err
		}
		hostLabel := meta.Host
		if hostLabel == "" {
			hostLabel = "relay-" + meta.RelayNodeID + ".local"
		}
		port := meta.Port
		if port <= 0 {
			port = 22
		}
		return conn, net.JoinHostPort(hostLabel, strconv.Itoa(port)), nil

	case "jump":
		if meta.JumpHostID == "" {
			return nil, "", apperr.New("sshpool.jump_host_missing", "jump mode is set but no jump host is selected")
		}
		if err := p.checkJumpCycle(meta.ID, meta.JumpHostID); err != nil {
			return nil, "", err
		}
		port := meta.Port
		if port <= 0 {
			port = 22
		}
		addr := net.JoinHostPort(meta.Host, strconv.Itoa(port))
		conn, err := p.DialRemote(ctx, meta.JumpHostID, addr)
		if err != nil {
			return nil, "", apperr.Wrap(err, "sshpool.jump_dial_failed", "failed to connect to {addr} through the jump host", "addr", addr)
		}
		return conn, addr, nil

	default:
		p.mu.Lock()
		dial := p.dialFunc
		p.mu.Unlock()
		port := meta.Port
		if port <= 0 {
			port = 22
		}
		conn, err := dial(ctx, meta.Host, port, meta.BypassTun)
		if err != nil {
			return nil, "", err
		}
		return conn, net.JoinHostPort(meta.Host, strconv.Itoa(port)), nil
	}
}

func (p *Pool) checkJumpCycle(startID, nextJumpID string) error {
	visited := map[string]bool{}
	if startID != "" {
		visited[startID] = true
	}
	cur := nextJumpID
	for depth := 0; depth < 8 && cur != ""; depth++ {
		if visited[cur] {
			return apperr.New("sshpool.jump_cycle", "jump host loop detected; check the hosts' jump settings")
		}
		visited[cur] = true
		jm, ok := p.store.GetHost(cur)
		if !ok {
			return apperr.New("sshpool.jump_host_not_found", "jump host {id} not found", "id", cur)
		}
		if jm.ConnMode != "jump" {
			return nil
		}
		cur = jm.JumpHostID
	}
	if cur != "" {
		return apperr.New("sshpool.jump_too_deep", "jump chain is too deep (more than 8 hops)")
	}
	return nil
}

func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func wrapLoginPathCmd(workdir, cmd string) string {
	prelude := `export PATH="$PATH:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/local/nginx/sbin:/usr/local/openresty/nginx/sbin:$HOME/.local/bin:$HOME/.volta/bin"; if [ -d "$HOME/.nvm/versions/node" ]; then _NVM_BIN="$(ls -d "$HOME/.nvm/versions/node"/*/bin 2>/dev/null | tail -n 1)"; [ -n "$_NVM_BIN" ] && export PATH="$_NVM_BIN:$PATH"; fi; `
	if workdir != "" {
		return prelude + "cd " + ShellQuote(workdir) + " && " + cmd
	}
	return prelude + cmd
}

func ParsePrivateKey(pemBytes, passphrase []byte) (any, ssh.Signer, error) {
	if len(bytes.TrimSpace(pemBytes)) == 0 {
		return nil, nil, apperr.New("sshpool.private_key_empty", "private key is empty")
	}
	var rawKey any
	var err error
	if len(passphrase) > 0 {
		rawKey, err = ssh.ParseRawPrivateKeyWithPassphrase(pemBytes, passphrase)
	} else {
		rawKey, err = ssh.ParseRawPrivateKey(pemBytes)
	}
	if err != nil {
		return nil, nil, apperr.Wrap(err, "sshpool.private_key_parse_failed", "failed to parse SSH private key")
	}
	signer, err := ssh.NewSignerFromKey(rawKey)
	if err != nil {
		return nil, nil, apperr.Wrap(err, "sshpool.signer_failed", "failed to create signer")
	}
	return rawKey, signer, nil
}

func buildAuthMethods(authType string, sec *vault.HostSecret) ([]ssh.AuthMethod, error) {
	if authType == "password" {
		if len(sec.Password) == 0 {
			return nil, apperr.New("sshpool.password_not_set", "login password is not set")
		}
		pwd := string(sec.Password)
		return []ssh.AuthMethod{
			ssh.Password(pwd),
			ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
				if len(questions) == 0 {
					return []string{}, nil
				}
				// Only respond to a single masked password prompt (not arbitrary echoed or multi-step challenges).
				if len(questions) != 1 || len(echos) != 1 || echos[0] {
					return nil, errors.New("unsupported keyboard-interactive prompt")
				}
				return []string{pwd}, nil
			}),
		}, nil
	}
	_, signer, err := ParsePrivateKey(sec.PrivateKeyPEM, sec.Passphrase)
	if err != nil {
		return nil, err
	}
	return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
}

func formatPubKey(k ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
}

// handshakeSSH enforces both ctx cancellation and an upper-bound deadline on ssh.NewClientConn,
// preventing permanent hangs when dialing non-SSH ports or stalled half-open sockets.
func handshakeSSH(ctx context.Context, rawConn net.Conn, addrStr string, cfg *ssh.ClientConfig) (ssh.Conn, <-chan ssh.NewChannel, <-chan *ssh.Request, error) {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = rawConn.SetDeadline(deadline)

	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-ctx.Done():
			_ = rawConn.SetDeadline(time.Now())
			_ = rawConn.Close()
		case <-stopWatch:
		}
	}()

	c, chans, reqs, err := ssh.NewClientConn(rawConn, addrStr, cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	_ = rawConn.SetDeadline(time.Time{})
	return c, chans, reqs, nil
}

// TestAndFetchHostKey verifies credentials and retrieves the server's public key & OS name.
func (p *Pool) TestAndFetchHostKey(ctx context.Context, meta store.HostMeta, sec *vault.HostSecret) (TestConnectResult, error) {
	if err := p.vault.RequireUnlocked(); err != nil {
		return TestConnectResult{}, err
	}
	auths, err := buildAuthMethods(meta.AuthType, sec)
	if err != nil {
		return TestConnectResult{}, err
	}

	var capturedPub string
	cfg := &ssh.ClientConfig{
		User:    meta.Username,
		Auth:    auths,
		Timeout: 8 * time.Second,
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			capturedPub = formatPubKey(key)
			if meta.HostKeyPub != "" && meta.HostKeyPub != capturedPub {
				return apperr.New("sshpool.host_key_changed", "server host key fingerprint changed (possible man-in-the-middle); the stored and current keys do not match")
			}
			return nil
		},
	}

	start := time.Now()
	rawConn, addrStr, err := p.DialHostTransport(ctx, meta)
	if err != nil {
		return TestConnectResult{}, err
	}
	c, chans, reqs, err := handshakeSSH(ctx, rawConn, addrStr, cfg)
	if err != nil {
		_ = rawConn.Close()
		return TestConnectResult{}, apperr.Wrap(err, "sshpool.auth_failed", "SSH authentication failed")
	}
	client := ssh.NewClient(c, chans, reqs)
	defer client.Close()
	latency := time.Since(start).Milliseconds()

	osName, osFamily, shellType, wslDistros := detectRemotePlatform(client, meta.OSFamily)

	return TestConnectResult{
		HostKeyPub: capturedPub,
		OSName:     osName,
		OSFamily:   osFamily,
		ShellType:  shellType,
		WSLDistros: wslDistros,
		LatencyMs:  latency,
	}, nil
}

func isWindowsServerBanner(banner string) bool {
	return strings.Contains(strings.ToLower(banner), "windows")
}

func parsePOSIXPlatformProbe(raw string) (osName, osFamily string, ok bool) {
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		// Reject echoed command lines
		if strings.Contains(t, "$(") || strings.Contains(t, "echo ") {
			continue
		}
		if v, found := strings.CutPrefix(t, "OSFAMILY="); found {
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			if v == "" {
				continue
			}
			low := strings.ToLower(v)
			switch {
			case strings.Contains(low, "darwin"):
				osFamily = "darwin"
				ok = true
			case strings.Contains(low, "mingw"), strings.Contains(low, "msys"), strings.Contains(low, "cygwin"), strings.Contains(low, "windows"):
				osFamily = "windows"
				ok = true
			case strings.Contains(low, "linux"), strings.Contains(low, "freebsd"), strings.Contains(low, "openbsd"), strings.Contains(low, "netbsd"):
				osFamily = "linux"
				ok = true
			}
		} else if v, found := strings.CutPrefix(t, "OSNAME="); found {
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			if v != "" {
				osName = v
			}
		}
	}
	if ok && osName == "" {
		if osFamily == "darwin" {
			osName = "macOS"
		} else if osFamily == "windows" {
			osName = "Windows"
		} else {
			osName = "Linux"
		}
	}
	if osFamily == "darwin" && strings.EqualFold(osName, "Darwin") {
		osName = "macOS"
	}
	return osName, osFamily, ok
}

func parseWindowsPlatformProbe(raw string) (osName, shellType string, wslDistros []string, ok bool) {
	clean := CleanUTF16Output(raw)
	inWSL := false
	for _, line := range strings.Split(strings.ReplaceAll(clean, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "===WSL===" {
			inWSL = true
			continue
		}
		if inWSL {
			low := strings.ToLower(t)
			if t != "" && !strings.HasPrefix(low, "windows subsystem for linux") && !strings.HasPrefix(low, "wsl ") && !strings.Contains(low, "not recognized") {
				wslDistros = append(wslDistros, t)
			}
			continue
		}
		if t == "OSFAMILY=windows" {
			ok = true
			if osName == "" {
				osName = "Windows"
			}
			if shellType == "" {
				shellType = "powershell"
			}
		} else if v, found := strings.CutPrefix(t, "OSNAME="); found && strings.TrimSpace(v) != "" {
			osName = strings.TrimSpace(v)
		} else if v, found := strings.CutPrefix(t, "SHELL="); found && strings.TrimSpace(v) != "" {
			shellType = strings.TrimSpace(v)
		}
	}
	return osName, shellType, wslDistros, ok
}

func parseWindowsVerOutput(raw string) (string, bool) {
	clean := strings.TrimSpace(CleanUTF16Output(raw))
	for _, line := range strings.Split(strings.ReplaceAll(clean, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.Contains(strings.ToLower(t), "microsoft windows") {
			return t, true
		}
	}
	return "", false
}

func detectRemotePlatform(client *ssh.Client, hintOSFamily string) (osName, osFamily, shellType string, wslDistros []string) {
	isWinBanner := isWindowsServerBanner(string(client.ServerVersion()))

	// 1. Fast POSIX probe (skipped immediately when SSH server banner already announces Windows)
	if !isWinBanner {
		if sess, err := client.NewSession(); err == nil {
			posixProbe := `if [ -f /etc/os-release ]; then printf 'OSFAMILY=linux\n'; printf 'OSNAME=%s\n' "$(grep -m1 '^PRETTY_NAME=' /etc/os-release 2>/dev/null | cut -d= -f2 | tr -d '"')"; elif uname -s >/dev/null 2>&1; then _U="$(uname -s)"; printf 'OSFAMILY=%s\nOSNAME=%s\n' "$_U" "$_U"; fi`
			out, err := sess.CombinedOutput(posixProbe)
			_ = sess.Close()
			if err == nil {
				if name, fam, ok := parsePOSIXPlatformProbe(string(out)); ok && fam != "windows" {
					return name, fam, "sh", nil
				}
			}
		}
	}

	// 2. Windows probe via PowerShell EncodedCommand (works under both cmd.exe & powershell.exe DefaultShell).
	// Explicitly ends with `exit 0` so a missing WSL installation never causes a non-zero exit status,
	// and parses stdout even if PowerShell returned a non-zero status.
	if sess, err := client.NewSession(); err == nil {
		psProbe := `
$os = (Get-CimInstance Win32_OperatingSystem -ErrorAction SilentlyContinue).Caption
if (-not $os) { $os = [System.Environment]::OSVersion.VersionString }
Write-Output "OSFAMILY=windows"
Write-Output ("OSNAME=" + $os)
$defShell = (Get-ItemProperty -Path 'HKLM:\SOFTWARE\OpenSSH' -Name DefaultShell -ErrorAction SilentlyContinue).DefaultShell
if ($defShell -match 'pwsh|powershell') { Write-Output "SHELL=powershell" }
elseif ($defShell -match 'wsl|bash') { Write-Output "SHELL=wsl" }
else { Write-Output "SHELL=cmd" }
Write-Output "===WSL==="
try {
  if (Get-Command wsl.exe -ErrorAction SilentlyContinue) {
    $w = & wsl.exe -l -q 2>$null
    if ($LASTEXITCODE -eq 0 -and $w) { $w | ForEach-Object { Write-Output $_ } }
  }
} catch {}
exit 0
`
		out, _ := sess.CombinedOutput(EncodePowerShellCommand(psProbe))
		_ = sess.Close()
		if name, sh, distros, ok := parseWindowsPlatformProbe(string(out)); ok {
			return name, "windows", sh, distros
		}
	}

	// 3. Fallback cmd.exe probe in case PowerShell is restricted or unavailable
	if sess, err := client.NewSession(); err == nil {
		out, _ := sess.CombinedOutput("cmd /c ver")
		_ = sess.Close()
		if name, ok := parseWindowsVerOutput(string(out)); ok {
			return name, "windows", "cmd", nil
		}
	}

	// 4. Authoritative SSH banner fallback or preserve caller's hint instead of misclassifying as Linux
	if isWinBanner || strings.EqualFold(strings.TrimSpace(hintOSFamily), "windows") {
		return "Windows", "windows", "powershell", nil
	}
	if strings.EqualFold(strings.TrimSpace(hintOSFamily), "darwin") {
		return "macOS", "darwin", "sh", nil
	}
	return "Linux", "linux", "sh", nil
}

func (p *Pool) getOrConnect(ctx context.Context, hostID string) (*pooledConn, error) {
	if err := p.vault.RequireUnlocked(); err != nil {
		return nil, err
	}

	p.mu.Lock()
	existing := p.conns[hostID]
	p.mu.Unlock()

	if existing != nil {
		// Quick health probe only if needed; check if client still alive via zero-cost channel open?
		// Keepalive loop handles dead connections; return existing directly.
		return existing, nil
	}

	meta, ok := p.store.GetHost(hostID)
	if !ok {
		return nil, apperr.New("sshpool.host_not_found", "host {id} not found", "id", hostID)
	}
	sec, err := p.vault.GetHostSecretCopy(hostID)
	if err != nil {
		return nil, err
	}
	defer sec.Zero()

	auths, err := buildAuthMethods(meta.AuthType, sec)
	if err != nil {
		return nil, err
	}

	var tofuPub string
	cfg := &ssh.ClientConfig{
		User:    meta.Username,
		Auth:    auths,
		Timeout: 8 * time.Second,
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			got := formatPubKey(key)
			if meta.HostKeyPub == "" {
				tofuPub = got
				return nil
			}
			if meta.HostKeyPub != got {
				return apperr.New("sshpool.host_key_mismatch", "host key verification failed for {name} (the stored fingerprint does not match the remote host)", "name", meta.Name)
			}
			return nil
		},
	}

	start := time.Now()
	rawConn, addrStr, err := p.DialHostTransport(ctx, meta)
	if err != nil {
		return nil, err
	}
	c, chans, reqs, err := handshakeSSH(ctx, rawConn, addrStr, cfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, apperr.Wrap(err, "sshpool.connect_auth_failed", "authentication failed when connecting to {name}", "name", meta.Name)
	}
	client := ssh.NewClient(c, chans, reqs)
	latency := time.Since(start).Milliseconds()

	if tofuPub != "" {
		_ = p.store.UpdateHostKeyPub(hostID, tofuPub)
	}

	router := NewScopedAgentRouter()
	router.Attach(client)

	pc := &pooledConn{
		hostID:      hostID,
		client:      client,
		agentRouter: router,
		stopKeep:    make(chan struct{}),
		latencyMs:   latency,
	}

	p.mu.Lock()
	if prev, ok := p.conns[hostID]; ok {
		// Another goroutine raced and connected first; keep the existing one
		p.mu.Unlock()
		_ = client.Close()
		return prev, nil
	}
	p.conns[hostID] = pc
	p.mu.Unlock()

	go p.keepaliveLoop(pc)
	return pc, nil
}

func (p *Pool) keepaliveLoop(pc *pooledConn) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-pc.stopKeep:
			return
		case <-ticker.C:
			t0 := time.Now()
			if err := sendKeepalive(context.Background(), pc.client, keepaliveTimeout); err != nil {
				p.CloseHost(pc.hostID)
				return
			}
			pc.mu.Lock()
			pc.latencyMs = time.Since(t0).Milliseconds()
			pc.mu.Unlock()
		}
	}
}

func (p *Pool) CloseHost(hostID string) {
	if p.IsLocalHost(hostID) {
		p.localMu.Lock()
		if len(p.localSudoPwd) > 0 {
			clear(p.localSudoPwd)
			p.localSudoPwd = nil
		}
		p.localSudoMode = sudoUnknown
		p.localMu.Unlock()
	}

	p.mu.Lock()
	pc := p.conns[hostID]
	delete(p.conns, hostID)
	p.mu.Unlock()

	if pc != nil {
		select {
		case <-pc.stopKeep:
		default:
			close(pc.stopKeep)
		}
		pc.mu.Lock()
		if len(pc.sudoPwd) > 0 {
			clear(pc.sudoPwd)
			pc.sudoPwd = nil
		}
		if pc.sftpClient != nil {
			_ = pc.sftpClient.Close()
			pc.sftpClient = nil
		}
		_ = pc.client.Close()
		pc.mu.Unlock()
	}

	// Close PTYs on this host
	p.ptyMu.Lock()
	var toClose []*ptySession
	for id, sess := range p.ptyConns {
		if sess.hostID == hostID {
			toClose = append(toClose, sess)
			delete(p.ptyConns, id)
		}
	}
	p.ptyMu.Unlock()
	for _, s := range toClose {
		s.close()
	}

	// Close local port forwards on this host
	p.closeHostTunnels(hostID)

	// Close active log streams on this host
	p.closeHostStreams(hostID)

	p.hookMu.Lock()
	hooks := make([]func(string), len(p.onHostClose))
	copy(hooks, p.onHostClose)
	p.hookMu.Unlock()
	for _, fn := range hooks {
		fn(hostID)
	}
}

func (p *Pool) CloseAll() {
	p.mu.Lock()
	ids := make([]string, 0, len(p.conns)+1)
	seenLocal := false
	for id := range p.conns {
		ids = append(ids, id)
		if store.IsLocalHostID(id) {
			seenLocal = true
		}
	}
	p.mu.Unlock()
	if !seenLocal {
		ids = append(ids, store.LocalHostID)
	}
	for _, id := range ids {
		p.CloseHost(id)
	}
}

// Exec runs cmd in workdir with login-like PATH prelude. Automatically retries once if a pooled connection went stale.
func (p *Pool) Exec(ctx context.Context, hostID, workdir, cmd string) (string, error) {
	return p.ExecWithStdin(ctx, hostID, workdir, cmd, nil)
}

// OpenSession opens a raw SSH session on the pooled connection for hostID, retrying once if stale.
func (p *Pool) OpenSession(ctx context.Context, hostID string) (*ssh.Session, error) {
	p.vault.TouchActivity()
	for attempt := 0; attempt < 2; attempt++ {
		pc, err := p.getOrConnect(ctx, hostID)
		if err != nil {
			return nil, err
		}
		sess, err := pc.client.NewSession()
		if err != nil {
			p.CloseHost(hostID)
			if attempt == 0 {
				continue
			}
			return nil, err
		}
		return sess, nil
	}
	return nil, apperr.New("sshpool.session_failed", "failed to create SSH session")
}

type backgroundProbeKey struct{}

// WithBackgroundProbe marks a context as passive status polling so it does not reset Vault idle auto-lock.
func WithBackgroundProbe(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundProbeKey{}, true)
}

func isBackgroundProbe(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(backgroundProbeKey{}).(bool)
	return v
}

func (p *Pool) ExecWithStdin(ctx context.Context, hostID, workdir, cmd string, stdinData []byte) (string, error) {
	if p.IsLocalHost(hostID) {
		return p.execLocalWithStdin(ctx, workdir, cmd, stdinData)
	}
	if !isBackgroundProbe(ctx) {
		p.vault.TouchActivity()
	}
	var fullCmd string
	if p.IsWindowsHost(hostID) {
		fullCmd = WrapWindowsPowerShellCmd(workdir, cmd)
	} else {
		fullCmd = wrapLoginPathCmd(workdir, cmd)
	}
	return p.execRawWithStdin(ctx, hostID, fullCmd, stdinData)
}

// ExecWSL executes a POSIX shell command inside WSL 2 on a Windows host (or directly on Linux).
func (p *Pool) ExecWSL(ctx context.Context, hostID, distro, workdir, cmd string) (string, error) {
	return p.ExecWSLWithStdin(ctx, hostID, distro, workdir, cmd, nil)
}

// ExecWSLWithStdin executes a POSIX shell command with stdin inside WSL 2 on a Windows host.
func (p *Pool) ExecWSLWithStdin(ctx context.Context, hostID, distro, workdir, cmd string, stdinData []byte) (string, error) {
	if !p.IsWindowsHost(hostID) {
		return p.ExecWithStdin(ctx, hostID, workdir, cmd, stdinData)
	}
	if !isBackgroundProbe(ctx) {
		p.vault.TouchActivity()
	}
	fullCmd := WrapWSLCommand(distro, workdir, cmd)
	return p.execRawWithStdin(ctx, hostID, fullCmd, stdinData)
}

func (p *Pool) execRawWithStdin(ctx context.Context, hostID, fullCmd string, stdinData []byte) (string, error) {
	for attempt := 0; attempt < 2; attempt++ {
		pc, err := p.getOrConnect(ctx, hostID)
		if err != nil {
			return "", err
		}
		sess, err := pc.client.NewSession()
		if err != nil {
			p.CloseHost(hostID)
			if attempt == 0 {
				continue
			}
			return "", err
		}
		out, runErr := runSessionWithContext(ctx, sess, fullCmd, stdinData)
		_ = sess.Close()
		return out, runErr
	}
	return "", apperr.New("sshpool.session_failed", "failed to create SSH session")
}

// ExecWithGitAgent mounts privKeyPEM into the host's ScopedAgentRouter for a single session only,
// requests SSH agent forwarding, executes cmd, and immediately unmounts the key on defer.
func (p *Pool) ExecWithGitAgent(ctx context.Context, hostID, workdir, cmd string, privKeyPEM, passphrase []byte) (string, error) {
	return p.execWithGitAgentMode(ctx, hostID, "", workdir, cmd, privKeyPEM, passphrase, false)
}

// ExecWSLWithGitAgent mounts privKeyPEM into ScopedAgentRouter and runs a git command inside WSL 2.
func (p *Pool) ExecWSLWithGitAgent(ctx context.Context, hostID, distro, workdir, cmd string, privKeyPEM, passphrase []byte) (string, error) {
	return p.execWithGitAgentMode(ctx, hostID, distro, workdir, cmd, privKeyPEM, passphrase, true)
}

func (p *Pool) execWithGitAgentMode(ctx context.Context, hostID, wslDistro, workdir, cmd string, privKeyPEM, passphrase []byte, inWSL bool) (string, error) {
	if p.IsLocalHost(hostID) {
		return p.execLocalWithGitAgent(ctx, workdir, cmd, privKeyPEM, passphrase)
	}
	p.vault.TouchActivity()
	rawKey, _, err := ParsePrivateKey(privKeyPEM, passphrase)
	if err != nil {
		return "", err
	}

	pc, err := p.getOrConnect(ctx, hostID)
	if err != nil {
		return "", err
	}
	unmount, err := pc.agentRouter.MountTemporary(rawKey, "sshpanel-git-temp")
	if err != nil {
		return "", apperr.Wrap(err, "sshpool.git_key_mount_failed", "failed to mount temporary Git private key")
	}
	defer unmount()

	sess, err := pc.client.NewSession()
	if err != nil {
		p.CloseHost(hostID)
		return "", err
	}
	defer sess.Close()

	if err := agent.RequestAgentForwarding(sess); err != nil {
		return "", apperr.Wrap(err, "sshpool.agent_forward_refused", "server refused SSH agent forwarding (check that AllowAgentForwarding is yes in sshd_config)")
	}

	var fullCmd string
	if p.IsWindowsHost(hostID) {
		if inWSL {
			fullCmd = WrapWSLCommand(wslDistro, workdir, cmd)
		} else {
			fullCmd = WrapWindowsPowerShellCmd(workdir, cmd)
		}
	} else {
		fullCmd = wrapLoginPathCmd(workdir, cmd)
	}
	return runSessionWithContext(ctx, sess, fullCmd, nil)
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func runSessionWithContext(ctx context.Context, sess *ssh.Session, cmd string, stdinData []byte) (string, error) {
	var buf syncBuffer
	sess.Stdout = &buf
	sess.Stderr = &buf

	var stdinPipe io.WriteCloser
	if len(stdinData) > 0 {
		var err error
		stdinPipe, err = sess.StdinPipe()
		if err != nil {
			return "", err
		}
		if err := sess.Start(cmd); err != nil {
			_ = stdinPipe.Close()
			return "", err
		}
		dataCopy := stdinData
		go func() {
			_, _ = io.Copy(stdinPipe, bytes.NewReader(dataCopy))
			_ = stdinPipe.Close()
		}()
	} else {
		if err := sess.Start(cmd); err != nil {
			return "", err
		}
	}

	done := make(chan error, 1)
	go func() {
		done <- sess.Wait()
	}()

	select {
	case <-ctx.Done():
		if stdinPipe != nil {
			_ = stdinPipe.Close()
		}
		_ = sess.Signal(ssh.SIGKILL)
		_ = sess.Close()
		return buf.String(), ctx.Err()
	case err := <-done:
		return buf.String(), err
	}
}

// CollectMetrics gathers accurate differential CPU %, memory, disk, OS, and live RTT latency.
func (p *Pool) CollectMetrics(ctx context.Context, hostID string) HostMetrics {
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return HostMetrics{HostID: hostID, Error: err.Error(), ErrorInfo: apperr.ToPayload(err)}
		}
		return p.collectLocalMetrics(ctx, hostID)
	}
	res := HostMetrics{HostID: hostID}
	pc, err := p.getOrConnect(ctx, hostID)
	if err != nil {
		res.Error, res.ErrorInfo = err.Error(), apperr.ToPayload(err)
		return res
	}

	// Measure live RTT on existing connection
	t0 := time.Now()
	if kerr := sendKeepalive(ctx, pc.client, keepaliveTimeout); kerr == nil {
		lat := time.Since(t0).Milliseconds()
		pc.mu.Lock()
		pc.latencyMs = lat
		pc.mu.Unlock()
		res.LatencyMs = lat
	} else {
		if ctx.Err() == nil {
			p.CloseHost(hostID)
		}
		res.Error, res.ErrorInfo = kerr.Error(), apperr.ToPayload(kerr)
		return res
	}

	res.OSFamily = p.HostOSFamily(hostID)
	if res.OSFamily == "windows" {
		return p.collectWindowsMetrics(ctx, hostID, res)
	}
	if res.OSFamily == "darwin" {
		return p.collectDarwinMetrics(ctx, pc, hostID, res)
	}

	pc.mu.Lock()
	hasPrev := pc.lastCPU != nil
	wantVnstat := time.Since(pc.vnstat.at) > vnstatTTL
	pc.mu.Unlock()

	gpuProbe := `; echo "===GPU==="; command -v nvidia-smi >/dev/null 2>&1 && nvidia-smi --query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu --format=csv,noheader,nounits 2>/dev/null || true`
	common := `echo "===MEM==="; grep -E '^(MemTotal|MemAvailable):' /proc/meminfo 2>/dev/null; echo "===DISK==="; df -Pk / 2>/dev/null | tail -n1; echo "===OS==="; grep -m1 '^PRETTY_NAME=' /etc/os-release 2>/dev/null | cut -d= -f2 | tr -d '"'; ` +
		`echo "===LOAD==="; cat /proc/loadavg 2>/dev/null; echo "===UP==="; cat /proc/uptime 2>/dev/null; echo "===UNAME==="; uname -s 2>/dev/null`
	if wantVnstat {
		common += `; echo "===VNSTAT==="; if command -v vnstat >/dev/null 2>&1; then vnstat --json m 2>/dev/null || vnstat --json 2>/dev/null; fi`
	}
	var script string
	if hasPrev {
		script = `echo "===STAT1==="; head -n1 /proc/stat 2>/dev/null; echo "===NET1==="; cat /proc/net/dev 2>/dev/null; ` + common + gpuProbe
	} else {
		// First sample: 250ms dual-sample inside one command for immediate accurate CPU% and speed
		script = `echo "===STAT0==="; head -n1 /proc/stat 2>/dev/null; echo "===NET0==="; cat /proc/net/dev 2>/dev/null; sleep 0.25; echo "===STAT1==="; head -n1 /proc/stat 2>/dev/null; echo "===NET1==="; cat /proc/net/dev 2>/dev/null; ` + common + gpuProbe
	}

	out, err := p.Exec(ctx, hostID, "", script)
	if err != nil && out == "" {
		res.Error, res.ErrorInfo = err.Error(), apperr.ToPayload(err)
		return res
	}

	res.Online = true
	sections := parseSections(out)

	// A host recorded as Linux that is really macOS has no /proc: switch it to the
	// Darwin collector instead of reporting 0% CPU and no memory.
	if strings.TrimSpace(sections["UNAME"]) == "Darwin" && strings.TrimSpace(sections["STAT1"]) == "" {
		_ = p.store.UpdateHostPlatform(hostID, "", "darwin", "")
		res.OSFamily = "darwin"
		return p.collectDarwinMetrics(ctx, pc, hostID, HostMetrics{HostID: hostID, LatencyMs: res.LatencyMs, OSFamily: "darwin"})
	}

	p.applyLoadNetVnstat(pc, &res, sections, time.Now())

	var s0, s1 *cpuSample
	if line, ok := sections["STAT0"]; ok {
		s0 = parseProcStat(line)
	}
	if line, ok := sections["STAT1"]; ok {
		s1 = parseProcStat(line)
	}

	pc.mu.Lock()
	if s0 != nil && s1 != nil {
		res.CPU = calcCPUPct(s0, s1)
		pc.lastCPU = s1
	} else if pc.lastCPU != nil && s1 != nil {
		res.CPU = calcCPUPct(pc.lastCPU, s1)
		pc.lastCPU = s1
	}
	pc.mu.Unlock()

	if memOut, ok := sections["MEM"]; ok {
		var totalKB, availKB uint64
		for _, line := range strings.Split(memOut, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			val, _ := strconv.ParseUint(fields[1], 10, 64)
			if strings.HasPrefix(fields[0], "MemTotal:") {
				totalKB = val
			} else if strings.HasPrefix(fields[0], "MemAvailable:") {
				availKB = val
			}
		}
		if totalKB > 0 {
			usedKB := totalKB - availKB
			res.MemPct = int((usedKB * 100) / totalKB)
			res.MemUsed = fmt.Sprintf("%.1fG", float64(usedKB)/1024/1024)
			res.MemTotal = fmt.Sprintf("%.1fG", float64(totalKB)/1024/1024)
		}
	}

	if diskLine, ok := sections["DISK"]; ok {
		fields := strings.Fields(diskLine)
		if len(fields) >= 5 {
			totalKB, _ := strconv.ParseUint(fields[1], 10, 64)
			pctStr := strings.TrimSuffix(fields[4], "%")
			res.DiskPct, _ = strconv.Atoi(pctStr)
			if totalKB > 0 {
				res.DiskTotal = fmt.Sprintf("%.0f GB", float64(totalKB)/1024/1024)
			}
		}
	}

	if osLine, ok := sections["OS"]; ok {
		if s := strings.TrimSpace(osLine); s != "" {
			res.OSName = s
			_ = p.store.UpdateHostOS(hostID, s)
		}
	}

	if gpuOut, ok := sections["GPU"]; ok && strings.TrimSpace(gpuOut) != "" {
		res.GPUs = ParseNvidiaSMICSV(gpuOut)
	}

	return res
}

// applyLoadNetVnstat fills load, uptime, network speed and vnstat month traffic
// from parsed sections (NET0/NET1 from /proc/net/dev; NET1 alone uses the
// previous sample kept on the connection).
func (p *Pool) applyLoadNetVnstat(pc *pooledConn, res *HostMetrics, sections map[string]string, now time.Time) {
	if l, ok := parseLoadavg(sections["LOAD"]); ok {
		res.Load = l[:]
	}
	if up := parseUptime(sections["UP"]); up > 0 {
		res.UptimeSec = up
	}
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if rx1, tx1, ok := parseProcNetDev(sections["NET1"]); ok {
		cur := netSample{rx: rx1, tx: tx1, at: now}
		if rx0, tx0, ok0 := parseProcNetDev(sections["NET0"]); ok0 {
			// The in-command pair is 250ms apart.
			res.NetRxBps, res.NetTxBps = netRate(netSample{rx: rx0, tx: tx0, at: now.Add(-250 * time.Millisecond)}, cur)
			res.NetSampled = true
		} else if pc.lastNet != nil {
			res.NetRxBps, res.NetTxBps = netRate(*pc.lastNet, cur)
			res.NetSampled = true
		}
		pc.lastNet = &cur
	}
	if raw, asked := sections["VNSTAT"]; asked {
		rx, tx, month, ok := parseVnstatJSON(raw)
		pc.vnstat = vnstatCache{rx: rx, tx: tx, month: month, ok: ok, at: now}
	}
	if pc.vnstat.ok {
		res.MonthRx, res.MonthTx, res.MonthLabel = pc.vnstat.rx, pc.vnstat.tx, pc.vnstat.month
	}
}

// collectDarwinMetrics samples a remote macOS host with stock tools (no /proc).
func (p *Pool) collectDarwinMetrics(ctx context.Context, pc *pooledConn, hostID string, res HostMetrics) HostMetrics {
	script := `export LC_ALL=C; echo "===CPU==="; ps -A -o %cpu= 2>/dev/null; echo "===NCPU==="; sysctl -n hw.ncpu 2>/dev/null; ` +
		`echo "===MEMSIZE==="; sysctl -n hw.memsize 2>/dev/null; echo "===VMSTAT==="; vm_stat 2>/dev/null; ` +
		`echo "===DISK==="; df -Pk / 2>/dev/null | tail -n1; echo "===LOAD==="; sysctl -n vm.loadavg 2>/dev/null; ` +
		`echo "===BOOT==="; sysctl -n kern.boottime 2>/dev/null; echo "===NET1==="; netstat -ibn 2>/dev/null; ` +
		`echo "===OS==="; echo "$(sw_vers -productName 2>/dev/null) $(sw_vers -productVersion 2>/dev/null)"`
	out, err := p.Exec(ctx, hostID, "", script)
	if err != nil && out == "" {
		res.Error, res.ErrorInfo = err.Error(), apperr.ToPayload(err)
		return res
	}
	res.Online = true
	sec := parseSections(out)
	now := time.Now()
	if cpu, ok := parseDarwinCPU(sec["CPU"], sec["NCPU"]); ok {
		res.CPU = cpu
	}
	if used, total, ok := parseDarwinMem(sec["MEMSIZE"], sec["VMSTAT"]); ok {
		res.MemPct = int(used * 100 / total)
		res.MemUsed = fmt.Sprintf("%.1fG", float64(used)/1024/1024/1024)
		res.MemTotal = fmt.Sprintf("%.1fG", float64(total)/1024/1024/1024)
	}
	if f := strings.Fields(sec["DISK"]); len(f) >= 5 {
		totalKB, _ := strconv.ParseUint(f[1], 10, 64)
		res.DiskPct, _ = strconv.Atoi(strings.TrimSuffix(f[4], "%"))
		if totalKB > 0 {
			res.DiskTotal = fmt.Sprintf("%.0f GB", float64(totalKB)/1024/1024)
		}
	}
	if l, ok := parseLoadavg(sec["LOAD"]); ok {
		res.Load = l[:]
	}
	res.UptimeSec = parseBoottime(sec["BOOT"], now)
	if rx, tx, ok := parseNetstatIbn(sec["NET1"]); ok {
		cur := netSample{rx: rx, tx: tx, at: now}
		pc.mu.Lock()
		if pc.lastNet != nil {
			res.NetRxBps, res.NetTxBps = netRate(*pc.lastNet, cur)
			res.NetSampled = true
		}
		pc.lastNet = &cur
		pc.mu.Unlock()
	}
	if osName := strings.TrimSpace(sec["OS"]); osName != "" {
		res.OSName = osName
		_ = p.store.UpdateHostOS(hostID, osName)
	}
	return res
}

func (p *Pool) collectWindowsMetrics(ctx context.Context, hostID string, res HostMetrics) HostMetrics {
	ps := `
$os = Get-CimInstance Win32_OperatingSystem -ErrorAction SilentlyContinue
$cpu = (Get-CimInstance Win32_Processor -ErrorAction SilentlyContinue | Measure-Object -Property LoadPercentage -Average).Average
if ($null -eq $cpu) { $cpu = 0 }
$disk = Get-CimInstance Win32_LogicalDisk -Filter "DeviceID='C:'" -ErrorAction SilentlyContinue
Write-Output "===CPU==="
Write-Output ([int][math]::Round([double]$cpu))
Write-Output "===MEM==="
if ($os) {
  Write-Output ("$($os.TotalVisibleMemorySize) $($os.FreePhysicalMemory)")
}
Write-Output "===DISK==="
if ($disk -and $disk.Size -gt 0) {
  $used = $disk.Size - $disk.FreeSpace
  $pct = [int][math]::Round(($used * 100.0) / $disk.Size)
  $totGB = [int][math]::Round($disk.Size / 1GB)
  Write-Output "$pct $totGB"
}
Write-Output "===OS==="
if ($os -and $os.Caption) { Write-Output $os.Caption.Trim() }
Write-Output "===GPU==="
$nvsmi = Get-Command nvidia-smi.exe -ErrorAction SilentlyContinue
if (-not $nvsmi -and (Test-Path 'C:\Windows\System32\nvidia-smi.exe')) { $nvsmi = 'C:\Windows\System32\nvidia-smi.exe' }
if ($nvsmi) {
  & $nvsmi --query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu --format=csv,noheader,nounits 2>$null
}
`
	out, err := p.Exec(ctx, hostID, "", ps)
	if err != nil && out == "" {
		res.Error, res.ErrorInfo = err.Error(), apperr.ToPayload(err)
		return res
	}
	res.Online = true
	return parseWindowsMetricsOutput(out, res, func(osName string) {
		_ = p.store.UpdateHostPlatform(hostID, osName, "windows", "")
	})
}

func parseWindowsMetricsOutput(out string, res HostMetrics, onOS func(string)) HostMetrics {
	sections := parseSections(strings.ReplaceAll(out, "\r\n", "\n"))
	if cpuStr, ok := sections["CPU"]; ok {
		if v, err := strconv.Atoi(strings.TrimSpace(cpuStr)); err == nil {
			if v < 0 {
				v = 0
			} else if v > 100 {
				v = 100
			}
			res.CPU = v
		}
	}
	if memStr, ok := sections["MEM"]; ok {
		fields := strings.Fields(memStr)
		if len(fields) >= 2 {
			totalKB, _ := strconv.ParseUint(fields[0], 10, 64)
			freeKB, _ := strconv.ParseUint(fields[1], 10, 64)
			if totalKB > 0 {
				usedKB := uint64(0)
				if totalKB > freeKB {
					usedKB = totalKB - freeKB
				}
				res.MemPct = int((usedKB * 100) / totalKB)
				res.MemUsed = fmt.Sprintf("%.1fG", float64(usedKB)/1024/1024)
				res.MemTotal = fmt.Sprintf("%.1fG", float64(totalKB)/1024/1024)
			}
		}
	}
	if diskStr, ok := sections["DISK"]; ok {
		fields := strings.Fields(diskStr)
		if len(fields) >= 2 {
			res.DiskPct, _ = strconv.Atoi(fields[0])
			res.DiskTotal = fmt.Sprintf("C: %s GB", fields[1])
		}
	}
	if osLine, ok := sections["OS"]; ok {
		if s := strings.TrimSpace(osLine); s != "" {
			res.OSName = s
			if onOS != nil {
				onOS(s)
			}
		}
	}
	if gpuOut, ok := sections["GPU"]; ok && strings.TrimSpace(gpuOut) != "" {
		res.GPUs = ParseNvidiaSMICSV(gpuOut)
	}
	return res
}

func parseSections(out string) map[string]string {
	res := make(map[string]string)
	var cur string
	var buf []string
	flush := func() {
		if cur != "" {
			res[cur] = strings.TrimSpace(strings.Join(buf, "\n"))
		}
		buf = nil
	}
	for _, line := range strings.Split(out, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "===") && strings.HasSuffix(trim, "===") && len(trim) > 6 {
			flush()
			cur = strings.TrimSuffix(strings.TrimPrefix(trim, "==="), "===")
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return res
}

func parseProcStat(line string) *cpuSample {
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return nil
	}
	var total, idle uint64
	for i := 1; i < len(fields); i++ {
		v, _ := strconv.ParseUint(fields[i], 10, 64)
		total += v
		if i == 4 || i == 5 { // idle + iowait
			idle += v
		}
	}
	return &cpuSample{total: total, idle: idle}
}

func calcCPUPct(prev, cur *cpuSample) int {
	if cur.total <= prev.total {
		return 0
	}
	dt := cur.total - prev.total
	di := uint64(0)
	if cur.idle > prev.idle {
		di = cur.idle - prev.idle
	}
	if di >= dt {
		return 0
	}
	pct := int(((dt - di) * 100) / dt)
	if pct > 100 {
		pct = 100
	}
	return pct
}
