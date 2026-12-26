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
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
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
	Action    string `json:"action"` // "prepare" | "known_hosts" | "dial" | "list_allowed" | "status" | "exec" | "sftp_pipe"
	Alias     string `json:"alias,omitempty"`
	Command   string `json:"command,omitempty"`
	Ticket    string `json:"ticket,omitempty"`
	Subsystem string `json:"subsystem,omitempty"`
	TTY       bool   `json:"tty,omitempty"`
	Cols      int    `json:"cols,omitempty"`
	Rows      int    `json:"rows,omitempty"`
	// ClientOS is runtime.GOOS of sp. Windows OpenSSH cannot use a Unix-socket
	// IdentityAgent, so Windows clients always get the built-in channel.
	ClientOS string `json:"clientOs,omitempty"`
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
	Status        *ServerStatus `json:"status,omitempty"`
}

// ServerStatus answers "sp status": enough for a user or an AI agent to know
// why requests would fail, without revealing hosts while the vault is locked.
type ServerStatus struct {
	Vault         string `json:"vault"` // "unlocked" | "locked" | "uninitialized"
	MasterSwitch  bool   `json:"masterSwitch"`
	AllowedHosts  int    `json:"allowedHosts"`
	ApprovedHosts int    `json:"approvedHosts"`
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
	reason   error
}

var errApprovalDenied = apperr.New("agentvault.approval_denied", "the user denied this AI access request")

// approvalLogText 把授权失败原因转换为界面日志中显示的当前语言文案。
func approvalLogText(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		switch ae.Code {
		case "agentvault.approval_denied", "agentvault.approval_revoked", "agentvault.approvals_reset",
			"agentvault.approval_timeout", "agentvault.approval_canceled_locked":
			return i18n.T("agentvault.log." + strings.TrimPrefix(ae.Code, "agentvault."))
		}
	}
	return err.Error()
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

	approvalTimeout time.Duration
	approvedHosts   map[string]bool
	// pendingByID holds one entry per waiting request. Requests are never merged:
	// each one is shown to the user with its own command, so a concurrent request
	// cannot ride along on an approval the user gave for a different command.
	pendingByID        map[string]*pendingApproval
	onApprovalRequest  func(ApprovalRequest)
	onApprovalResolved func(id string)
	onApprovalsChanged func(hostIDs []string)
	onLockedRequest    func(alias string)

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

// SetOnLockedRequest is called when an AI request arrives while the vault is
// locked, so the lock screen can tell the user why the agent is waiting.
func (s *Server) SetOnLockedRequest(fn func(alias string)) {
	s.mu.Lock()
	s.onLockedRequest = fn
	s.mu.Unlock()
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
	return s.resolveApprovalInternal(id, approved, nil)
}

// ResolveApprovalOnce lets this one request through without remembering the
// host, so the next AI request to it asks again.
func (s *Server) ResolveApprovalOnce(id string) bool {
	return s.resolveApproval(id, true, false, nil)
}

func (s *Server) resolveApprovalInternal(id string, approved bool, reason error) bool {
	return s.resolveApproval(id, approved, true, reason)
}

func (s *Server) resolveApproval(id string, approved, remember bool, reason error) bool {
	s.mu.Lock()
	p, ok := s.pendingByID[id]
	if !ok {
		s.mu.Unlock()
		return false
	}
	delete(s.pendingByID, id)
	p.approved = approved
	if !approved {
		if reason == nil {
			reason = errApprovalDenied
		}
		p.reason = reason
	} else if remember {
		s.approvedHosts[p.req.HostID] = true
	}
	close(p.done)
	resolvedCb := s.onApprovalResolved
	changedCb := s.onApprovalsChanged
	var approvedIDs []string
	if approved && remember {
		approvedIDs = s.approvedHostIDsLocked()
	}
	s.mu.Unlock()

	if resolvedCb != nil {
		resolvedCb(id)
	}
	if approved && remember && changedCb != nil {
		changedCb(approvedIDs)
	}
	return true
}

func (s *Server) RevokeHostApproval(hostID string) {
	s.mu.Lock()
	_, hadApproved := s.approvedHosts[hostID]
	delete(s.approvedHosts, hostID)
	var cancelledIDs []string
	for id, p := range s.pendingByID {
		if p.req.HostID != hostID {
			continue
		}
		delete(s.pendingByID, id)
		p.approved = false
		p.reason = apperr.New("agentvault.approval_revoked", "AI access to this host was revoked")
		close(p.done)
		cancelledIDs = append(cancelledIDs, id)
	}
	resolvedCb := s.onApprovalResolved
	changedCb := s.onApprovalsChanged
	approvedIDs := s.approvedHostIDsLocked()
	s.mu.Unlock()

	if resolvedCb != nil {
		for _, id := range cancelledIDs {
			resolvedCb(id)
		}
	}
	if hadApproved && changedCb != nil {
		changedCb(approvedIDs)
	}
}

func (s *Server) RevokeAllApprovals(reason string) {
	reasonErr := error(apperr.New("agentvault.approvals_reset", "AI approvals were reset"))
	if reason != "" {
		reasonErr = errors.New(reason)
	}
	s.mu.Lock()
	hadApproved := len(s.approvedHosts) > 0
	for k := range s.approvedHosts {
		delete(s.approvedHosts, k)
	}
	cancelledIDs := make([]string, 0, len(s.pendingByID))
	for id, p := range s.pendingByID {
		delete(s.pendingByID, id)
		p.approved = false
		p.reason = reasonErr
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
	timeout := s.approvalTimeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	p := &pendingApproval{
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
	s.pendingByID[p.req.ID] = p
	s.mu.Unlock()

	req := p.req
	go reqCb(req)
	time.AfterFunc(timeout, func() {
		s.resolveApprovalInternal(req.ID, false, apperr.New("agentvault.approval_timeout", "timed out waiting for approval in SSHPanel"))
	})

	s.vault.BeginActiveOp()
	defer s.vault.EndActiveOp()

	<-p.done
	if !p.approved {
		if p.reason != nil {
			return p.reason
		}
		return errApprovalDenied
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
		p.approved = false
		p.reason = apperr.New("agentvault.approval_canceled_locked", "Vault was locked; the approval request was canceled")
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
	case "status":
		writeResp(conn, s.handleStatus())
	case "prepare":
		writeResp(conn, s.handlePrepare(req))
	case "known_hosts":
		writeResp(conn, s.handleKnownHosts(req.Ticket))
	case "dial":
		s.handleDial(conn, reader, req.Ticket)
	case "exec":
		s.handleExec(conn, reader, req)
	case "sftp_pipe":
		s.handleSFTPPipe(conn, reader, req)
	default:
		writeResp(conn, RPCResponse{OK: false, Error: "unknown action"})
	}
}

func (s *Server) handleStatus() RPCResponse {
	st := &ServerStatus{Vault: s.vault.State(), MasterSwitch: s.store.GetSettings().AgentGlobalEnabled}
	if st.Vault == vault.StateUnlocked {
		for _, h := range s.store.ListHosts() {
			if !h.IsLocal && h.AllowAgent {
				st.AllowedHosts++
			}
		}
		st.ApprovedHosts = len(s.GetApprovedHostIDs())
	}
	return RPCResponse{OK: true, Status: st}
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
		return RPCResponse{OK: false, Error: "AI access master switch is off in SSHPanel"}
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
		s.recordLog(cmdLog, req.Alias, i18n.T("agentvault.log.vault_locked"), false)
		s.mu.Lock()
		cb := s.onLockedRequest
		s.mu.Unlock()
		if cb != nil {
			go cb(req.Alias)
		}
		return RPCResponse{OK: false, Error: err.Error()}
	}
	if !s.store.GetSettings().AgentGlobalEnabled {
		s.recordLog(cmdLog, req.Alias, i18n.T("agentvault.log.master_switch_off"), false)
		return RPCResponse{OK: false, Error: "AI access master switch is off in SSHPanel"}
	}
	meta, ok := s.store.GetHostByAlias(req.Alias)
	if !ok {
		s.recordLog(cmdLog, req.Alias, i18n.T("agentvault.log.unknown_alias"), false)
		return RPCResponse{OK: false, Error: fmt.Sprintf("host alias %q not found", req.Alias)}
	}
	if meta.IsLocal || !meta.AllowAgent {
		s.recordLog(cmdLog, meta.Alias, i18n.T("agentvault.log.host_not_allowed"), false)
		return RPCResponse{OK: false, Error: fmt.Sprintf("host %q does not have \"Allow AI access\" enabled", meta.Alias)}
	}
	if strings.TrimSpace(meta.HostKeyPub) == "" {
		s.recordLog(cmdLog, meta.Alias, i18n.T("agentvault.log.host_key_pending"), false)
		return RPCResponse{OK: false, Error: fmt.Sprintf("host %q has not had its fingerprint confirmed in SSHPanel yet; connect to it once in the panel first", meta.Alias)}
	}

	if err := s.ensureHostApproved(meta, cmdLog); err != nil {
		s.recordLog(cmdLog, meta.Alias, approvalLogText(err), false)
		return RPCResponse{OK: false, Error: err.Error()}
	}
	// Re-check Vault & policy after waiting for interactive confirmation
	if err := s.vault.RequireUnlocked(); err != nil {
		s.recordLog(cmdLog, meta.Alias, i18n.T("agentvault.log.vault_locked"), false)
		return RPCResponse{OK: false, Error: err.Error()}
	}
	if !s.store.GetSettings().AgentGlobalEnabled {
		s.recordLog(cmdLog, meta.Alias, i18n.T("agentvault.log.master_switch_off"), false)
		return RPCResponse{OK: false, Error: "AI access master switch is off in SSHPanel"}
	}

	sec, err := s.vault.GetHostSecretCopy(meta.ID)
	if err != nil {
		s.recordLog(cmdLog, meta.Alias, i18n.T("agentvault.log.secret_missing"), false)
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
	if meta.AuthType == "password" || req.ClientOS == "windows" {
		if meta.AuthType == "password" && len(sec.Password) == 0 {
			return RPCResponse{OK: false, Error: "this host has no saved login password"}
		}
		// Never export plaintext password, IP, port, or username for password hosts;
		// execution & file transfer run inside SSHPanel's own sshpool process.
		resp.ExecMode = "builtin"
		mech = i18n.T("agentvault.mech.builtin")
	} else {
		agSock, err := s.spawnEphemeralAgent(sec.PrivateKeyPEM, sec.Passphrase, meta.Alias)
		if err != nil {
			s.recordLog(cmdLog, meta.Alias, i18n.T("agentvault.log.key_parse_failed"), false)
			return RPCResponse{OK: false, Error: err.Error()}
		}
		resp.ExecMode = "native"
		resp.Host = meta.Host
		resp.Port = meta.Port
		resp.Username = meta.Username
		resp.AgentSock = agSock
		mech = i18n.T("agentvault.mech.agent_sign")
	}

	if meta.ConnMode == "relay" {
		mech += i18n.T("agentvault.mech.via_relay")
	} else if meta.ConnMode == "jump" {
		mech += i18n.T("agentvault.mech.via_jump")
	} else if meta.BypassTun {
		mech += i18n.T("agentvault.mech.bypass_tun")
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
		writeResp(conn, RPCResponse{OK: false, Error: "session ticket is invalid or expired"})
		return
	}
	if err := s.vault.RequireUnlocked(); err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	if pool == nil {
		writeResp(conn, RPCResponse{OK: false, Error: "SSH connection pool is not initialized"})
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
			writeResp(conn, RPCResponse{OK: false, Error: fmt.Sprintf("failed to allocate PTY: %v", err)})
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
		return RPCResponse{OK: false, Error: "session ticket is invalid or expired"}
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
		writeResp(conn, RPCResponse{OK: false, Error: "dial ticket is invalid or expired"})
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
		writeResp(conn, RPCResponse{OK: false, Error: "session ticket is invalid or expired"})
		return
	}
	if err := s.vault.RequireUnlocked(); err != nil {
		writeResp(conn, RPCResponse{OK: false, Error: err.Error()})
		return
	}
	if pool == nil {
		writeResp(conn, RPCResponse{OK: false, Error: "SSH connection pool is not initialized"})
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
		writeResp(conn, RPCResponse{OK: false, Error: fmt.Sprintf("failed to start remote SFTP subsystem: %v", err)})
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
// spBinaryName is "sp" or "sp.exe".
func spBinaryName() string {
	if runtime.GOOS == "windows" {
		return "sp.exe"
	}
	return "sp"
}

// findSpBinary locates the sp binary shipped next to SSHPanel (or a dev build).
func findSpBinary() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exeDir := filepath.Dir(exe)
	name := spBinaryName()
	candidates := []string{
		filepath.Join(exeDir, name),
		filepath.Join(exeDir, "..", "Resources", name), // macOS .app bundle
		filepath.Join(exeDir, "..", "..", "..", "bin", name),
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "bin", name))
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			abs, _ := filepath.Abs(c)
			return abs, nil
		}
	}
	return "", apperr.New("agentvault.sp_binary_missing", "compiled sp binary not found (build bin/sp first)")
}

// InstallSpSymlink makes sp callable from a terminal. macOS/Linux: a symlink in
// /usr/local/bin or ~/.local/bin. Windows: a copy in %LOCALAPPDATA%\SSHPanel\bin,
// which is added to the user PATH (new terminals pick it up).
func InstallSpSymlink() (string, error) {
	spSrc, err := findSpBinary()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return installSpWindows(spSrc)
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
	return "", apperr.Wrap(lastErr, "agentvault.symlink_failed", "failed to create symlink")
}

// SpStatus reports whether sp can be found from a shell.
type SpStatus struct {
	Bundled     string `json:"bundled,omitempty"`     // sp shipped with SSHPanel
	OnPath      string `json:"onPath,omitempty"`      // what "sp" resolves to
	Installed   bool   `json:"installed"`             // OnPath points at our binary
	SocketPath  string `json:"socketPath"`            // where sp connects
	PathPending bool   `json:"pathPending,omitempty"` // Windows: added to PATH, new terminals needed
}

func GetSpStatus(sockPath string) SpStatus {
	st := SpStatus{SocketPath: sockPath}
	st.Bundled, _ = findSpBinary()
	if p, err := exec.LookPath("sp"); err == nil {
		st.OnPath = p
		if real, err := filepath.EvalSymlinks(p); err == nil && st.Bundled != "" {
			b, _ := filepath.EvalSymlinks(st.Bundled)
			st.Installed = real == b || sameFileContent(real, b)
		}
	}
	if !st.Installed && runtime.GOOS == "windows" {
		if dir := windowsSpDir(); dir != "" {
			if _, err := os.Stat(filepath.Join(dir, "sp.exe")); err == nil {
				st.Installed, st.PathPending = true, st.OnPath == ""
				if st.OnPath == "" {
					st.OnPath = filepath.Join(dir, "sp.exe")
				}
			}
		}
	}
	return st
}

func sameFileContent(a, b string) bool {
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && fa.Size() == fb.Size() && fa.ModTime().Equal(fb.ModTime())
}

func windowsSpDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return ""
	}
	return filepath.Join(base, "SSHPanel", "bin")
}

func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
