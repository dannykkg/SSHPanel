package agentvault

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshpanel/internal/netdial"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

type AgentLog struct {
	ID   string `json:"id"`
	Time string `json:"time"`
	Cmd  string `json:"cmd"`
	Host string `json:"host"`
	Mech string `json:"mech"`
	OK   bool   `json:"ok"`
}

type RPCRequest struct {
	Action      string   `json:"action"` // "prepare" | "known_hosts" | "dial" | "list_allowed" | "exec" | "sftp_transfer" | "sftp_pipe"
	Alias       string   `json:"alias,omitempty"`
	Command     string   `json:"command,omitempty"`
	Ticket      string   `json:"ticket,omitempty"`
	Subsystem   string   `json:"subsystem,omitempty"`
	TTY         bool     `json:"tty,omitempty"`
	Cols        int      `json:"cols,omitempty"`
	Rows        int      `json:"rows,omitempty"`
	Direction   string   `json:"direction,omitempty"` // "upload" | "download"
	LocalPaths  []string `json:"localPaths,omitempty"`
	LocalIsDir  bool     `json:"localIsDir,omitempty"`
	RemotePath  string   `json:"remotePath,omitempty"`
	RemotePaths []string `json:"remotePaths,omitempty"`
	Recursive   bool     `json:"recursive,omitempty"`
}

type RPCResponse struct {
	OK            bool          `json:"ok"`
	Error         string        `json:"error,omitempty"`
	Host          string        `json:"host,omitempty"`
	Port          int           `json:"port,omitempty"`
	Username      string        `json:"username,omitempty"`
	AuthType      string        `json:"authType,omitempty"`
	ExecMode      string        `json:"execMode,omitempty"` // "native" | "builtin"
	BypassTun     bool          `json:"bypassTun,omitempty"`
	SessionTicket string        `json:"sessionTicket,omitempty"`
	AgentSock     string        `json:"agentSock,omitempty"`
	KnownHostLine string        `json:"knownHostLine,omitempty"`
	AllowedHosts  []AllowedHost `json:"allowedHosts,omitempty"`
}

type AllowedHost struct {
	Alias            string `json:"alias"`
	Name             string `json:"name"`
	AuthType         string `json:"authType"`
	BypassTun        bool   `json:"bypassTun"`
	OSName           string `json:"osName,omitempty"`
	OSFamily         string `json:"osFamily,omitempty"`
	ShellType        string `json:"shellType,omitempty"`
	DefaultWSLDistro string `json:"defaultWslDistro,omitempty"`
	HostKeyReady     bool   `json:"hostKeyReady"`
}

type ApprovalRequest struct {
	ID        string `json:"id"`
	HostID    string `json:"hostId"`
	Alias     string `json:"alias"`
	HostName  string `json:"hostName"`
	AuthType  string `json:"authType"`
	BypassTun bool   `json:"bypassTun"`
	Command   string `json:"command"`
	ExpiresAt int64  `json:"expiresAt"`
}

type pendingApproval struct {
	req      ApprovalRequest
	done     chan struct{}
	approved bool
	reason   string
}

type sessionEntry struct {
	hostID     string
	host       string
	port       int
	bypassTun  bool
	hostKeyPub string
	expiresAt  time.Time
}

type ephemeralAgent struct {
	path     string
	listener net.Listener
	keyring  agent.Agent
	cancel   func()
}

type Server struct {
	mu       sync.Mutex
	baseDir  string
	sockPath string
	runDir   string
	store    *store.Store
	vault    *vault.Vault
	pool     *sshpool.Pool
	listener net.Listener
	dialFunc func(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error)

	sessions map[string]*sessionEntry
	agents   map[string]*ephemeralAgent

	approvalTimeout    time.Duration
	approvedHosts      map[string]bool
	pendingByHost      map[string]*pendingApproval
	pendingByID        map[string]*pendingApproval
	onApprovalRequest  func(ApprovalRequest)
	onApprovalResolved func(id string)
	onApprovalsChanged func(hostIDs []string)

	logsMu sync.RWMutex
	logs   []AgentLog
	onLog  func(AgentLog)
}

func DefaultBaseDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".sshpanel"), nil
}

func NewServer(baseDir string, st *store.Store, v *vault.Vault, pool *sshpool.Pool) (*Server, error) {
	if baseDir == "" {
		var err error
		baseDir, err = DefaultBaseDir()
		if err != nil {
			return nil, err
		}
	}
	runDir := filepath.Join(baseDir, "run")
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		return nil, err
	}
	s := &Server{
		baseDir:         baseDir,
		sockPath:        filepath.Join(baseDir, "vault.sock"),
		runDir:          runDir,
		store:           st,
		vault:           v,
		pool:            pool,
		dialFunc:        netdial.DialContext,
		sessions:        make(map[string]*sessionEntry),
		agents:          make(map[string]*ephemeralAgent),
		approvalTimeout: 60 * time.Second,
		approvedHosts:   make(map[string]bool),
		pendingByHost:   make(map[string]*pendingApproval),
		pendingByID:     make(map[string]*pendingApproval),
		logs:            []AgentLog{},
	}
	v.OnLock(func(_ string) {
		s.RevokeAllEphemeral()
	})
	return s, nil
}

func (s *Server) SocketPath() string {
	return s.sockPath
}

func (s *Server) SetOnLog(fn func(AgentLog)) {
	s.logsMu.Lock()
	defer s.logsMu.Unlock()
	s.onLog = fn
}

func (s *Server) SetApprovalHandlers(
	onRequest func(ApprovalRequest),
	onResolved func(id string),
	onChanged func(hostIDs []string),
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onApprovalRequest = onRequest
	s.onApprovalResolved = onResolved
	s.onApprovalsChanged = onChanged
}

func (s *Server) SetApprovalTimeout(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d > 0 {
		s.approvalTimeout = d
	}
}

func (s *Server) GetApprovedHostIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.approvedHostIDsLocked()
}

func (s *Server) approvedHostIDsLocked() []string {
	out := make([]string, 0, len(s.approvedHosts))
	for id := range s.approvedHosts {
		out = append(out, id)
	}
	return out
}

func (s *Server) GetPendingApprovals() []ApprovalRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ApprovalRequest, 0, len(s.pendingByID))
	for _, p := range s.pendingByID {
		out = append(out, p.req)
	}
	return out
}

func (s *Server) ResolveApproval(id string, approved bool) bool {
	return s.resolveApprovalInternal(id, approved, "")
}

func (s *Server) resolveApprovalInternal(id string, approved bool, reason string) bool {
	s.mu.Lock()
	p, ok := s.pendingByID[id]
	if !ok {
		s.mu.Unlock()
		return false
	}
	delete(s.pendingByID, id)
	if cur, exists := s.pendingByHost[p.req.HostID]; exists && cur == p {
		delete(s.pendingByHost, p.req.HostID)
	}
	p.approved = approved
	if !approved {
		if reason == "" {
			reason = "用户拒绝了本次 AI 授权请求"
		}
		p.reason = reason
	} else {
		s.approvedHosts[p.req.HostID] = true
	}
	close(p.done)
	resolvedCb := s.onApprovalResolved
	changedCb := s.onApprovalsChanged
	var approvedIDs []string
	if approved {
		approvedIDs = s.approvedHostIDsLocked()
	}
	s.mu.Unlock()

	if resolvedCb != nil {
		resolvedCb(id)
	}
	if approved && changedCb != nil {
		changedCb(approvedIDs)
	}
	return true
}

func (s *Server) RevokeHostApproval(hostID string) {
	s.mu.Lock()
	_, hadApproved := s.approvedHosts[hostID]
	delete(s.approvedHosts, hostID)
	var cancelledID string
	if p, ok := s.pendingByHost[hostID]; ok {
		delete(s.pendingByHost, hostID)
		delete(s.pendingByID, p.req.ID)
		p.approved = false
		p.reason = "已撤销该主机的 AI 授权"
		close(p.done)
		cancelledID = p.req.ID
	}
	resolvedCb := s.onApprovalResolved
	changedCb := s.onApprovalsChanged
	approvedIDs := s.approvedHostIDsLocked()
	s.mu.Unlock()

	if cancelledID != "" && resolvedCb != nil {
		resolvedCb(cancelledID)
	}
	if hadApproved && changedCb != nil {
		changedCb(approvedIDs)
	}
}

func (s *Server) RevokeAllApprovals(reason string) {
	if reason == "" {
		reason = "AI 授权已重置"
	}
	s.mu.Lock()
	hadApproved := len(s.approvedHosts) > 0
	for k := range s.approvedHosts {
		delete(s.approvedHosts, k)
	}
	cancelledIDs := make([]string, 0, len(s.pendingByID))
	for id, p := range s.pendingByID {
		delete(s.pendingByID, id)
		delete(s.pendingByHost, p.req.HostID)
		p.approved = false
		p.reason = reason
		close(p.done)
		cancelledIDs = append(cancelledIDs, id)
	}
	resolvedCb := s.onApprovalResolved
	changedCb := s.onApprovalsChanged
	s.mu.Unlock()

	if resolvedCb != nil {
		for _, id := range cancelledIDs {
			resolvedCb(id)
		}
	}
	if hadApproved && changedCb != nil {
		changedCb([]string{})
	}
}

func (s *Server) ensureHostApproved(meta store.HostMeta, cmdLog string) error {
	s.mu.Lock()
	if s.approvedHosts[meta.ID] {
		s.mu.Unlock()
		return nil
	}
	reqCb := s.onApprovalRequest
	if reqCb == nil {
		s.mu.Unlock()
		return nil
	}
	p, exists := s.pendingByHost[meta.ID]
	created := false
	timeout := s.approvalTimeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	if !exists {
		p = &pendingApproval{
			req: ApprovalRequest{
				ID:        store.NewID("apv"),
				HostID:    meta.ID,
				Alias:     meta.Alias,
				HostName:  meta.Name,
				AuthType:  meta.AuthType,
				BypassTun: meta.BypassTun,
				Command:   cmdLog,
				ExpiresAt: time.Now().Add(timeout).UnixMilli(),
			},
			done: make(chan struct{}),
		}
		s.pendingByHost[meta.ID] = p
		s.pendingByID[p.req.ID] = p
		created = true
	}
	s.mu.Unlock()

	if created {
		req := p.req
		go reqCb(req)
		time.AfterFunc(timeout, func() {
			s.resolveApprovalInternal(req.ID, false, "等待 SSHPanel 弹窗授权超时")
		})
	}

	s.vault.BeginActiveOp()
	defer s.vault.EndActiveOp()

	<-p.done
	if !p.approved {
		if p.reason != "" {
			return errors.New(p.reason)
		}
		return errors.New("用户拒绝了本次 AI 授权请求")
	}
	return nil
}

func (s *Server) SetDialFunc(fn func(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dialFunc = fn
}

func (s *Server) GetLogs() []AgentLog {
	s.logsMu.RLock()
	defer s.logsMu.RUnlock()
	out := make([]AgentLog, len(s.logs))
	copy(out, s.logs)
	return out
}

func (s *Server) recordLog(cmd, host, mech string, ok bool) {
	entry := AgentLog{
		ID:   store.NewID("alog"),
		Time: time.Now().Format("15:04:05"),
		Cmd:  cmd,
		Host: host,
		Mech: mech,
		OK:   ok,
	}
	s.logsMu.Lock()
	s.logs = append([]AgentLog{entry}, s.logs...)
	if len(s.logs) > 50 {
		s.logs = s.logs[:50]
	}
	cb := s.onLog
	s.logsMu.Unlock()
	if cb != nil {
		cb(entry)
	}
}

func (s *Server) Start() error {
	_ = os.Remove(s.sockPath)
	// Clean leftover ephemeral agent sockets
	if entries, err := os.ReadDir(s.runDir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "ag-") {
				_ = os.Remove(filepath.Join(s.runDir, e.Name()))
			}
		}
	}

	ln, err := net.Listen("unix", s.sockPath)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.sockPath, err)
	}
	_ = os.Chmod(s.sockPath, 0o600)

	s.mu.Lock()
	s.listener = ln
	s.mu.Unlock()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.handleConn(conn)
		}
	}()
	return nil
}

func (s *Server) Stop() {
	s.RevokeAllEphemeral()
	s.mu.Lock()
	ln := s.listener
	s.listener = nil
	s.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	_ = os.Remove(s.sockPath)
}

func (s *Server) RevokeAllEphemeral() {
	s.mu.Lock()
	for k := range s.sessions {
		delete(s.sessions, k)
	}
	agents := make([]*ephemeralAgent, 0, len(s.agents))
	for k, ag := range s.agents {
		agents = append(agents, ag)
		delete(s.agents, k)
	}
	hadApproved := len(s.approvedHosts) > 0
	for k := range s.approvedHosts {
		delete(s.approvedHosts, k)
	}
	cancelledIDs := make([]string, 0, len(s.pendingByID))
	for id, p := range s.pendingByID {
		delete(s.pendingByID, id)
		delete(s.pendingByHost, p.req.HostID)
		p.approved = false
		p.reason = "Vault 已锁定，授权请求已取消"
		close(p.done)
		cancelledIDs = append(cancelledIDs, id)
	}
	resolvedCb := s.onApprovalResolved
	changedCb := s.onApprovalsChanged
	s.mu.Unlock()

	for _, ag := range agents {
		ag.cancel()
	}
	if resolvedCb != nil {
		for _, id := range cancelledIDs {
			resolvedCb(id)
		}
	}
	if hadApproved && changedCb != nil {
		changedCb([]string{})
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return
	}
	var req RPCRequest
	if err := json.Unmarshal(line, &req); err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: "invalid request"})
		return
	}

	switch req.Action {
	case "list_allowed":
		writeResp(conn, s.handleListAllowed())
	case "prepare":
		writeResp(conn, s.handlePrepare(req))
	case "known_hosts":
		writeResp(conn, s.handleKnownHosts(req.Ticket))
	case "dial":
		s.handleDial(conn, reader, req.Ticket)
	case "exec":
		s.handleExec(conn, reader, req)
	case "sftp_transfer":
		writeResp(conn, s.handleSFTPTransfer(req))
	case "sftp_pipe":
		s.handleSFTPPipe(conn, reader, req)
	default:
		writeResp(conn, RPCResponse{OK: false, Error: "unknown action"})
	}
}

func writeResp(w io.Writer, resp RPCResponse) {
	b, _ := json.Marshal(resp)
	_, _ = w.Write(append(b, '\n'))
}

func (s *Server) handleListAllowed() RPCResponse {
	if err := s.vault.RequireUnlocked(); err != nil {
		return RPCResponse{OK: false, Error: err.Error()}
	}
	if !s.store.GetSettings().AgentGlobalEnabled {
		return RPCResponse{OK: false, Error: "SSHPanel 未开启 AI 鉴权总开关"}
	}
	var allowed []AllowedHost
	for _, h := range s.store.ListHosts() {
		if h.AllowAgent && !h.IsLocal {
			allowed = append(allowed, AllowedHost{
				Alias:            h.Alias,
				Name:             h.Name,
				AuthType:         h.AuthType,
				BypassTun:        h.BypassTun,
				OSName:           h.OSName,
				OSFamily:         h.EffectiveOSFamily(),
				ShellType:        h.ShellType,
				DefaultWSLDistro: h.DefaultWSLDistro,
				HostKeyReady:     strings.TrimSpace(h.HostKeyPub) != "",
			})
		}
	}
	return RPCResponse{OK: true, AllowedHosts: allowed}
}

func (s *Server) handlePrepare(req RPCRequest) RPCResponse {
	cmdLog := req.Command
	if cmdLog == "" {
		cmdLog = "sp ssh " + req.Alias
	}
	if err := s.vault.RequireUnlocked(); err != nil {
		s.recordLog(cmdLog, req.Alias, "Vault 已锁定", false)
		return RPCResponse{OK: false, Error: err.Error()}
	}
	if !s.store.GetSettings().AgentGlobalEnabled {
		s.recordLog(cmdLog, req.Alias, "AI 鉴权总开关已关闭", false)
		return RPCResponse{OK: false, Error: "SSHPanel 的 AI 鉴权总开关已关闭"}
	}
	meta, ok := s.store.GetHostByAlias(req.Alias)
	if !ok {
		s.recordLog(cmdLog, req.Alias, "未知主机别名", false)
		return RPCResponse{OK: false, Error: fmt.Sprintf("未找到主机别名 %q", req.Alias)}
	}
	if meta.IsLocal || !meta.AllowAgent {
		s.recordLog(cmdLog, meta.Alias, "该主机未授权 AI 调用", false)
		return RPCResponse{OK: false, Error: fmt.Sprintf("主机 %q 未开启「允许 AI 调用」", meta.Alias)}
	}
	if strings.TrimSpace(meta.HostKeyPub) == "" {
		s.recordLog(cmdLog, meta.Alias, "尚未确认主机指纹", false)
		return RPCResponse{OK: false, Error: fmt.Sprintf("主机 %q 尚未在 SSHPanel 中完成首次连接指纹确认，请先在面板中连接一次", meta.Alias)}
	}

	if err := s.ensureHostApproved(meta, cmdLog); err != nil {
		s.recordLog(cmdLog, meta.Alias, err.Error(), false)
		return RPCResponse{OK: false, Error: err.Error()}
	}
	// Re-check Vault & policy after waiting for interactive confirmation
	if err := s.vault.RequireUnlocked(); err != nil {
		s.recordLog(cmdLog, meta.Alias, "Vault 已锁定", false)
		return RPCResponse{OK: false, Error: err.Error()}
	}
	if !s.store.GetSettings().AgentGlobalEnabled {
		s.recordLog(cmdLog, meta.Alias, "AI 鉴权总开关已关闭", false)
		return RPCResponse{OK: false, Error: "SSHPanel 的 AI 鉴权总开关已关闭"}
	}

	sec, err := s.vault.GetHostSecretCopy(meta.ID)
	if err != nil {
		s.recordLog(cmdLog, meta.Alias, "缺少加密凭证", false)
		return RPCResponse{OK: false, Error: err.Error()}
	}
	defer sec.Zero()

	s.vault.TouchActivity()
	sessTicket := randomToken()
	s.mu.Lock()
	s.sessions[sessTicket] = &sessionEntry{
		hostID:     meta.ID,
		host:       meta.Host,
		port:       meta.Port,
		bypassTun:  meta.BypassTun,
		hostKeyPub: meta.HostKeyPub,
		expiresAt:  time.Now().Add(25 * time.Second),
	}
	s.mu.Unlock()
	time.AfterFunc(26*time.Second, func() {
		s.mu.Lock()
		delete(s.sessions, sessTicket)
		s.mu.Unlock()
	})

	resp := RPCResponse{
		OK:            true,
		AuthType:      meta.AuthType,
		BypassTun:     meta.BypassTun || meta.ConnMode == "relay" || meta.ConnMode == "jump",
		SessionTicket: sessTicket,
	}

	mech := ""
	if meta.AuthType == "password" {
		if len(sec.Password) == 0 {
			return RPCResponse{OK: false, Error: "该主机未保存登录密码"}
		}
		// Never export plaintext password, IP, port, or username for password hosts;
		// execution & file transfer run inside SSHPanel's own sshpool process.
		resp.ExecMode = "builtin"
		mech = "内置通道直连（密码不出进程）"
	} else {
		agSock, err := s.spawnEphemeralAgent(sec.PrivateKeyPEM, sec.Passphrase, meta.Alias)
		if err != nil {
			s.recordLog(cmdLog, meta.Alias, "私钥解析失败", false)
			return RPCResponse{OK: false, Error: err.Error()}
		}
		resp.ExecMode = "native"
		resp.Host = meta.Host
		resp.Port = meta.Port
		resp.Username = meta.Username
		resp.AgentSock = agSock
		mech = "单次密钥代签"
	}

	if meta.ConnMode == "relay" {
		mech += " · Relay 中转"
	} else if meta.ConnMode == "jump" {
		mech += " · 跳板机中转"
	} else if meta.BypassTun {
		mech += " · 绕过 TUN"
	}
	s.recordLog(cmdLog, meta.Alias, mech, true)
	return resp
}

// spawnEphemeralAgent creates a short-lived Unix socket containing ONLY this single host's key,
// expiring after 15 seconds or 2 Sign operations so shared keys cannot be abused across hosts.
func (s *Server) spawnEphemeralAgent(pemBytes, passphrase []byte, alias string) (string, error) {
	rawKey, _, err := sshpool.ParsePrivateKey(pemBytes, passphrase)
	if err != nil {
		return "", err
	}
	kr := agent.NewKeyring()
	if err := kr.Add(agent.AddedKey{
		PrivateKey: rawKey,
		Comment:    "sshpanel-ephemeral-" + alias,
	}); err != nil {
		return "", err
	}

	id := randomToken()[:12]
	sockPath := filepath.Join(s.runDir, "ag-"+id+".sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return "", err
	}
	_ = os.Chmod(sockPath, 0o600)

	var closeOnce sync.Once
	cancel := func() {
		closeOnce.Do(func() {
			_ = ln.Close()
			_ = os.Remove(sockPath)
			_ = kr.RemoveAll()
			s.mu.Lock()
			delete(s.agents, id)
			s.mu.Unlock()
		})
	}

	limited := &limitedSignAgent{
		inner:    kr,
		maxSigns: 2,
		onExhaust: func() {
			time.AfterFunc(500*time.Millisecond, cancel)
		},
	}

	ea := &ephemeralAgent{
		path:     sockPath,
		listener: ln,
		keyring:  kr,
		cancel:   cancel,
	}
	s.mu.Lock()
	s.agents[id] = ea
	s.mu.Unlock()

	time.AfterFunc(15*time.Second, cancel)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_ = agent.ServeAgent(limited, conn)
			}(c)
		}
	}()

	return sockPath, nil
}

var _ agent.ExtendedAgent = (*limitedSignAgent)(nil)

type limitedSignAgent struct {
	inner     agent.Agent
	maxSigns  int64
	signCount atomic.Int64
	onExhaust func()
}

func (l *limitedSignAgent) List() ([]*agent.Key, error) { return l.inner.List() }
func (l *limitedSignAgent) Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error) {
	return l.SignWithFlags(key, data, 0)
}
func (l *limitedSignAgent) SignWithFlags(key ssh.PublicKey, data []byte, flags agent.SignatureFlags) (*ssh.Signature, error) {
	n := l.signCount.Add(1)
	if n > l.maxSigns {
		return nil, errors.New("ephemeral agent signing quota exceeded")
	}
	var (
		sig *ssh.Signature
		err error
	)
	if ext, ok := l.inner.(agent.ExtendedAgent); ok {
		sig, err = ext.SignWithFlags(key, data, flags)
	} else {
		sig, err = l.inner.Sign(key, data)
	}
	if n >= l.maxSigns && l.onExhaust != nil {
		l.onExhaust()
	}
	return sig, err
}
func (l *limitedSignAgent) Extension(extensionType string, contents []byte) ([]byte, error) {
	return nil, agent.ErrExtensionUnsupported
}
func (l *limitedSignAgent) Add(agent.AddedKey) error       { return errors.New("readonly") }
func (l *limitedSignAgent) Remove(ssh.PublicKey) error     { return errors.New("readonly") }
func (l *limitedSignAgent) RemoveAll() error               { return errors.New("readonly") }
func (l *limitedSignAgent) Lock([]byte) error              { return errors.New("readonly") }
func (l *limitedSignAgent) Unlock([]byte) error            { return errors.New("readonly") }
func (l *limitedSignAgent) Signers() ([]ssh.Signer, error) { return l.inner.Signers() }

// handleExec runs an SSH session inside SSHPanel's own sshpool so password credentials never leave this process.
func (s *Server) handleExec(conn net.Conn, reader *bufio.Reader, req RPCRequest) {
	s.mu.Lock()
	entry, ok := s.sessions[req.Ticket]
	if ok {
		delete(s.sessions, req.Ticket)
	}
	pool := s.pool
	s.mu.Unlock()

	if !ok || time.Now().After(entry.expiresAt) {
		writeResp(conn, RPCResponse{OK: false, Error: "session ticket 无效或已过期"})
		return
	}
	if err := s.vault.RequireUnlocked(); err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	if pool == nil {
		writeResp(conn, RPCResponse{OK: false, Error: "SSH 连接池未初始化"})
		return
	}

	s.vault.BeginActiveOp()
	defer s.vault.EndActiveOp()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	sess, err := pool.OpenSession(ctx, entry.hostID)
	cancel()
	if err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	defer sess.Close()

	if req.TTY {
		cols, rows := req.Cols, req.Rows
		if cols <= 0 {
			cols = 100
		}
		if rows <= 0 {
			rows = 24
		}
		modes := ssh.TerminalModes{
			ssh.ECHO:          1,
			ssh.TTY_OP_ISPEED: 14400,
			ssh.TTY_OP_OSPEED: 14400,
		}
		if err := sess.RequestPty("xterm-256color", rows, cols, modes); err != nil {
			writeResp(conn, RPCResponse{OK: false, Error: fmt.Sprintf("分配 PTY 失败: %v", err)})
			return
		}
	}

	stdinPipe, err := sess.StdinPipe()
	if err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	stdoutPipe, err := sess.StdoutPipe()
	if err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	stderrPipe, err := sess.StderrPipe()
	if err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}

	switch {
	case req.Subsystem != "":
		err = sess.RequestSubsystem(req.Subsystem)
	case req.Command != "":
		err = sess.Start(req.Command)
	default:
		err = sess.Shell()
	}
	if err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}

	writeResp(conn, RPCResponse{OK: true})

	var writeMu sync.Mutex
	sendFrame := func(typ byte, payload []byte) {
		writeMu.Lock()
		_ = WriteFrame(conn, typ, payload)
		writeMu.Unlock()
	}

	// Client -> Remote stdin / resize
	go func() {
		defer stdinPipe.Close()
		for {
			typ, payload, rerr := ReadFrame(reader)
			if rerr != nil {
				_ = sess.Close()
				return
			}
			switch typ {
			case FrameStdin:
				if len(payload) > 0 {
					s.vault.TouchActivity()
					if _, werr := stdinPipe.Write(payload); werr != nil {
						return
					}
				}
			case FrameStdinEOF:
				return
			case FrameResize:
				cols, rows := DecodeResize(payload)
				if cols > 0 && rows > 0 {
					_ = sess.WindowChange(rows, cols)
				}
			}
		}
	}()

	var outWg sync.WaitGroup
	outWg.Add(2)
	pipeOut := func(r io.Reader, typ byte) {
		defer outWg.Done()
		buf := make([]byte, 32*1024)
		for {
			n, rerr := r.Read(buf)
			if n > 0 {
				s.vault.TouchActivity()
				sendFrame(typ, buf[:n])
			}
			if rerr != nil {
				return
			}
		}
	}
	go pipeOut(stdoutPipe, FrameStdout)
	go pipeOut(stderrPipe, FrameStderr)

	waitErr := sess.Wait()
	outWg.Wait()

	exitCode := 0
	if waitErr != nil {
		var ee *ssh.ExitError
		if errors.As(waitErr, &ee) {
			exitCode = ee.ExitStatus()
		} else {
			exitCode = 1
		}
	}
	sendFrame(FrameExit, EncodeExit(exitCode))
}

func (s *Server) handleKnownHosts(ticket string) RPCResponse {
	s.mu.Lock()
	entry, ok := s.sessions[ticket]
	s.mu.Unlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return RPCResponse{OK: false, Error: "session ticket 无效或已过期"}
	}
	hostToken := entry.host
	if entry.port != 22 {
		hostToken = fmt.Sprintf("[%s]:%d", entry.host, entry.port)
	}
	return RPCResponse{
		OK:            true,
		KnownHostLine: fmt.Sprintf("%s %s\n", hostToken, entry.hostKeyPub),
	}
}

func (s *Server) handleDial(conn net.Conn, reader *bufio.Reader, ticket string) {
	s.mu.Lock()
	entry, ok := s.sessions[ticket]
	dial := s.dialFunc
	s.mu.Unlock()
	if !ok || time.Now().After(entry.expiresAt) {
		writeResp(conn, RPCResponse{OK: false, Error: "dial ticket 无效或已过期"})
		return
	}

	s.vault.BeginActiveOp()
	defer s.vault.EndActiveOp()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	var (
		remote net.Conn
		err    error
	)
	if meta, hasMeta := s.store.GetHost(entry.hostID); hasMeta && (meta.ConnMode == "relay" || meta.ConnMode == "jump") && s.pool != nil {
		remote, _, err = s.pool.DialHostTransport(ctx, meta)
	} else {
		remote, err = dial(ctx, entry.host, entry.port, entry.bypassTun)
	}
	cancel()
	if err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	defer remote.Close()

	writeResp(conn, RPCResponse{OK: true})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(remote, reader)
		if cw, ok := remote.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = remote.Close()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(conn, remote)
		if cw, ok := conn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = conn.Close()
		}
	}()
	wg.Wait()
}

// handleSFTPPipe bridges a raw SSH "sftp" subsystem channel over the Unix socket so the sp CLI
// itself opens/writes local files within its own process sandbox rather than the main SSHPanel process.
func (s *Server) handleSFTPPipe(conn net.Conn, reader *bufio.Reader, req RPCRequest) {
	s.mu.Lock()
	entry, ok := s.sessions[req.Ticket]
	if ok {
		delete(s.sessions, req.Ticket)
	}
	pool := s.pool
	s.mu.Unlock()

	if !ok || time.Now().After(entry.expiresAt) {
		writeResp(conn, RPCResponse{OK: false, Error: "session ticket 无效或已过期"})
		return
	}
	if err := s.vault.RequireUnlocked(); err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	if pool == nil {
		writeResp(conn, RPCResponse{OK: false, Error: "SSH 连接池未初始化"})
		return
	}

	s.vault.BeginActiveOp()
	defer s.vault.EndActiveOp()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	sess, err := pool.OpenSession(ctx, entry.hostID)
	cancel()
	if err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	defer sess.Close()

	stdinPipe, err := sess.StdinPipe()
	if err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	stdoutPipe, err := sess.StdoutPipe()
	if err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	if err := sess.RequestSubsystem("sftp"); err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: fmt.Sprintf("启动远端 SFTP 子系统失败: %v", err)})
		return
	}

	writeResp(conn, RPCResponse{OK: true})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(stdinPipe, reader)
		_ = stdinPipe.Close()
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(conn, stdoutPipe)
		if cw, ok := conn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = conn.Close()
		}
	}()
	wg.Wait()
	_ = sess.Wait()
}

// SimulateAgentCheck lets the UI AI Agent page simulate an auth check cleanly using live policy.
func (s *Server) SimulateAgentCheck(alias string) AgentLog {
	resp := s.handlePrepare(RPCRequest{
		Action:  "prepare",
		Alias:   alias,
		Command: fmt.Sprintf(`sp ssh %s "uptime"`, alias),
	})
	if resp.AgentSock != "" {
		// Properly cancel ephemeral agent (closing listener + clearing keyring + removing socket) to prevent FD leak.
		s.mu.Lock()
		var target *ephemeralAgent
		for _, ea := range s.agents {
			if ea.path == resp.AgentSock {
				target = ea
				break
			}
		}
		s.mu.Unlock()
		if target != nil {
			target.cancel()
		} else {
			_ = os.Remove(resp.AgentSock)
		}
	}
	if resp.SessionTicket != "" {
		s.mu.Lock()
		delete(s.sessions, resp.SessionTicket)
		s.mu.Unlock()
	}
	logs := s.GetLogs()
	if len(logs) > 0 {
		return logs[0]
	}
	return AgentLog{Host: alias, OK: resp.OK, Mech: resp.Error}
}

// InstallSpSymlink links the bundled sp binary into /usr/local/bin/sp or ~/.local/bin/sp.
func InstallSpSymlink() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exeDir := filepath.Dir(exe)
	candidates := []string{
		filepath.Join(exeDir, "sp"),
		filepath.Join(exeDir, "..", "..", "..", "bin", "sp"),
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "bin", "sp"))
	}

	var spSrc string
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			spSrc, _ = filepath.Abs(c)
			break
		}
	}
	if spSrc == "" {
		return "", errors.New("未找到已编译的 sp 二进制文件（请先构建 bin/sp）")
	}

	targets := []string{"/usr/local/bin/sp"}
	if home, err := os.UserHomeDir(); err == nil {
		targets = append(targets, filepath.Join(home, ".local", "bin", "sp"))
	}

	var lastErr error
	for _, dst := range targets {
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		_ = os.Remove(dst)
		if err := os.Symlink(spSrc, dst); err == nil {
			return dst, nil
		} else {
			lastErr = err
		}
	}
	return "", fmt.Errorf("创建软链失败: %w", lastErr)
}

func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
