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

	"sshpanel/internal/netdial"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

type HostMetrics struct {
	HostID    string `json:"hostId"`
	Online    bool   `json:"online"`
	CPU       int    `json:"cpu"`
	MemUsed   string `json:"memUsed"`
	MemTotal  string `json:"memTotal"`
	MemPct    int    `json:"memPct"`
	DiskPct   int    `json:"diskPct"`
	DiskTotal string `json:"diskTotal"`
	LatencyMs int64  `json:"latencyMs"`
	OSName    string `json:"osName,omitempty"`
	Error     string `json:"error,omitempty"`
}

type TestConnectResult struct {
	HostKeyPub string `json:"hostKeyPub"`
	OSName     string `json:"osName"`
	LatencyMs  int64  `json:"latencyMs"`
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
	sudoMode    int    // 0=unknown, 1=root, 2=nopasswd, 3=needs_password
	sudoPwd     []byte // session-only memory, zeroed on close/lock
}

type Pool struct {
	mu       sync.Mutex
	store    *store.Store
	vault    *vault.Vault
	conns    map[string]*pooledConn
	dialFunc func(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error)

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

// SetDialFunc allows overriding the underlying dialer in tests.
func (p *Pool) SetDialFunc(fn func(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dialFunc = fn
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
		return nil, nil, errors.New("私钥内容为空")
	}
	var rawKey any
	var err error
	if len(passphrase) > 0 {
		rawKey, err = ssh.ParseRawPrivateKeyWithPassphrase(pemBytes, passphrase)
	} else {
		rawKey, err = ssh.ParseRawPrivateKey(pemBytes)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("解析 SSH 私钥失败: %w", err)
	}
	signer, err := ssh.NewSignerFromKey(rawKey)
	if err != nil {
		return nil, nil, fmt.Errorf("创建签名器失败: %w", err)
	}
	return rawKey, signer, nil
}

func buildAuthMethods(authType string, sec *vault.HostSecret) ([]ssh.AuthMethod, error) {
	if authType == "password" {
		if len(sec.Password) == 0 {
			return nil, errors.New("未设置登录密码")
		}
		pwd := string(sec.Password)
		return []ssh.AuthMethod{
			ssh.Password(pwd),
			ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
				ans := make([]string, len(questions))
				for i := range questions {
					ans[i] = pwd
				}
				return ans, nil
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
				return fmt.Errorf("服务器公钥指纹发生变化（可能存在中间人风险），旧值与新值不匹配")
			}
			return nil
		},
	}

	start := time.Now()
	p.mu.Lock()
	dial := p.dialFunc
	p.mu.Unlock()

	rawConn, err := dial(ctx, meta.Host, meta.Port, meta.BypassTun)
	if err != nil {
		return TestConnectResult{}, err
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, net.JoinHostPort(meta.Host, strconv.Itoa(meta.Port)), cfg)
	if err != nil {
		_ = rawConn.Close()
		return TestConnectResult{}, fmt.Errorf("SSH 认证失败: %w", err)
	}
	client := ssh.NewClient(c, chans, reqs)
	defer client.Close()
	latency := time.Since(start).Milliseconds()

	osName := "Linux"
	if sess, err := client.NewSession(); err == nil {
		if out, err := sess.CombinedOutput(`grep -m1 '^PRETTY_NAME=' /etc/os-release 2>/dev/null | cut -d= -f2 | tr -d '"' || uname -s`); err == nil {
			if s := strings.TrimSpace(string(out)); s != "" {
				osName = s
			}
		}
		_ = sess.Close()
	}

	return TestConnectResult{
		HostKeyPub: capturedPub,
		OSName:     osName,
		LatencyMs:  latency,
	}, nil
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
		return nil, fmt.Errorf("未找到主机 %s", hostID)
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
				return fmt.Errorf("主机 %s 公钥指纹校验失败（已记录指纹与当前远端不一致）", meta.Name)
			}
			return nil
		},
	}

	p.mu.Lock()
	dial := p.dialFunc
	p.mu.Unlock()

	start := time.Now()
	rawConn, err := dial(ctx, meta.Host, meta.Port, meta.BypassTun)
	if err != nil {
		return nil, err
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, net.JoinHostPort(meta.Host, strconv.Itoa(meta.Port)), cfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("连接 %s 认证失败: %w", meta.Name, err)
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
			_, _, err := pc.client.SendRequest("keepalive@openssh.com", true, nil)
			if err != nil {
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
	return nil, errors.New("SSH 会话创建失败")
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
	fullCmd := wrapLoginPathCmd(workdir, cmd)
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
	return "", errors.New("SSH 会话创建失败")
}

// ExecWithGitAgent mounts privKeyPEM into the host's ScopedAgentRouter for a single session only,
// requests SSH agent forwarding, executes cmd, and immediately unmounts the key on defer.
func (p *Pool) ExecWithGitAgent(ctx context.Context, hostID, workdir, cmd string, privKeyPEM, passphrase []byte) (string, error) {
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
		return "", fmt.Errorf("挂载临时 Git 私钥失败: %w", err)
	}
	defer unmount()

	sess, err := pc.client.NewSession()
	if err != nil {
		p.CloseHost(hostID)
		return "", err
	}
	defer sess.Close()

	if err := agent.RequestAgentForwarding(sess); err != nil {
		return "", fmt.Errorf("服务器拒绝 SSH Agent 转发（请检查 /etc/ssh/sshd_config 中 AllowAgentForwarding 是否为 yes）: %w", err)
	}

	fullCmd := wrapLoginPathCmd(workdir, cmd)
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

	if len(stdinData) > 0 {
		stdin, err := sess.StdinPipe()
		if err != nil {
			return "", err
		}
		if err := sess.Start(cmd); err != nil {
			_ = stdin.Close()
			return "", err
		}
		_, _ = io.Copy(stdin, bytes.NewReader(stdinData))
		_ = stdin.Close()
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
			return HostMetrics{HostID: hostID, Error: err.Error()}
		}
		return p.collectLocalMetrics(ctx, hostID)
	}
	res := HostMetrics{HostID: hostID}
	pc, err := p.getOrConnect(ctx, hostID)
	if err != nil {
		res.Error = err.Error()
		return res
	}

	// Measure live RTT on existing connection
	t0 := time.Now()
	if _, _, kerr := pc.client.SendRequest("keepalive@openssh.com", true, nil); kerr == nil {
		lat := time.Since(t0).Milliseconds()
		pc.mu.Lock()
		pc.latencyMs = lat
		pc.mu.Unlock()
		res.LatencyMs = lat
	} else {
		p.CloseHost(hostID)
		res.Error = kerr.Error()
		return res
	}

	pc.mu.Lock()
	hasPrev := pc.lastCPU != nil
	pc.mu.Unlock()

	var script string
	if hasPrev {
		script = `echo "===STAT1==="; head -n1 /proc/stat 2>/dev/null; echo "===MEM==="; grep -E '^(MemTotal|MemAvailable):' /proc/meminfo 2>/dev/null; echo "===DISK==="; df -Pk / 2>/dev/null | tail -n1; echo "===OS==="; grep -m1 '^PRETTY_NAME=' /etc/os-release 2>/dev/null | cut -d= -f2 | tr -d '"'`
	} else {
		// First sample: 250ms dual-sample inside one command for immediate accurate CPU%
		script = `echo "===STAT0==="; head -n1 /proc/stat 2>/dev/null; sleep 0.25; echo "===STAT1==="; head -n1 /proc/stat 2>/dev/null; echo "===MEM==="; grep -E '^(MemTotal|MemAvailable):' /proc/meminfo 2>/dev/null; echo "===DISK==="; df -Pk / 2>/dev/null | tail -n1; echo "===OS==="; grep -m1 '^PRETTY_NAME=' /etc/os-release 2>/dev/null | cut -d= -f2 | tr -d '"'`
	}

	out, err := p.Exec(ctx, hostID, "", script)
	if err != nil && out == "" {
		res.Error = err.Error()
		return res
	}

	res.Online = true
	sections := parseSections(out)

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
