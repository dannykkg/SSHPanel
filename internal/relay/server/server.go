package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"sshpanel/internal/relay/proto"
)

const (
	controlWSReadLimit = 1 << 20  // 1 MiB for control JSON frames
	streamWSReadLimit  = 16 << 20 // 16 MiB for binary SSH stream frames
)

type Config struct {
	ListenAddr      string
	StatePath       string
	DownloadDir     string
	CertFingerprint string
	CertPubKeyPin   string
	PublicEndpoint  string
	NoTLS           bool
}

type onlineNode struct {
	mu            sync.Mutex
	record        NodeRecord
	ws            *websocket.Conn
	sshReady      bool
	remoteIP      string
	connectedUnix int64
	activeStreams atomic.Int32
}

func (n *onlineNode) sendJSON(v any) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	_ = n.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return n.ws.WriteJSON(v)
}

func (n *onlineNode) toNodeInfo() proto.NodeInfo {
	n.mu.Lock()
	defer n.mu.Unlock()
	return proto.NodeInfo{
		NodeID:        n.record.NodeID,
		NamespaceID:   n.record.NamespaceID,
		Name:          n.record.Name,
		Hostname:      n.record.Hostname,
		OSFamily:      n.record.OSFamily,
		Arch:          n.record.Arch,
		SSHPort:       n.record.SSHPort,
		SSHReady:      n.sshReady,
		SSHHostKeyPub: n.record.SSHHostKeyPub,
		AppVersion:    n.record.AppVersion,
		Mode:          n.record.Mode,
		Online:        true,
		RemoteIP:      n.remoteIP,
		LastSeenUnix:  time.Now().Unix(),
		ConnectedUnix: n.connectedUnix,
		ActiveStreams: int(n.activeStreams.Load()),
	}
}

type controlSubscriber struct {
	mu          sync.Mutex
	namespaceID string
	ws          *websocket.Conn
}

func (c *controlSubscriber) sendJSON(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.ws.WriteJSON(v)
}

type pendingStream struct {
	streamID    string
	namespaceID string
	nodeID      string
	masterWS    *websocket.Conn
	nodeReady   chan *websocket.Conn
	errCh       chan string
}

type authRateLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	lastGC   time.Time
}

func newAuthRateLimiter() *authRateLimiter {
	return &authRateLimiter{
		failures: make(map[string][]time.Time),
		lastGC:   time.Now(),
	}
}

func (l *authRateLimiter) isLimited(ip string) bool {
	if ip == "" {
		return false
	}
	now := time.Now()
	cutoff := now.Add(-time.Minute)

	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastGC) > 5*time.Minute {
		for k, ts := range l.failures {
			kept := ts[:0]
			for _, t := range ts {
				if t.After(cutoff) {
					kept = append(kept, t)
				}
			}
			if len(kept) == 0 {
				delete(l.failures, k)
			} else {
				l.failures[k] = kept
			}
		}
		l.lastGC = now
	}
	ts := l.failures[ip]
	kept := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, ip)
		return false
	}
	l.failures[ip] = kept
	return len(kept) >= 20
}

func (l *authRateLimiter) recordFailure(ip string) {
	if ip == "" {
		return
	}
	now := time.Now()
	cutoff := now.Add(-time.Minute)

	l.mu.Lock()
	defer l.mu.Unlock()
	ts := l.failures[ip]
	kept := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	l.failures[ip] = append(kept, now)
}

type RelayServer struct {
	cfg       Config
	store     *StateStore
	startedAt time.Time
	upgrader  websocket.Upgrader
	authLimit *authRateLimiter

	mu            sync.RWMutex
	onlineNodes   map[string]*onlineNode                     // nodeID -> onlineNode
	controllers   map[string]map[*controlSubscriber]struct{} // namespaceID -> subscribers
	pending       map[string]*pendingStream                  // streamID -> pendingStream
	nsStreams     map[string]int                             // namespaceID -> active stream count
	activeStreams atomic.Int32
}

func NewRelayServer(cfg Config, st *StateStore) *RelayServer {
	return &RelayServer{
		cfg:       cfg,
		store:     st,
		startedAt: time.Now(),
		authLimit: newAuthRateLimiter(),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  32 * 1024,
			WriteBufferSize: 32 * 1024,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
		onlineNodes: make(map[string]*onlineNode),
		controllers: make(map[string]map[*controlSubscriber]struct{}),
		pending:     make(map[string]*pendingStream),
		nsStreams:   make(map[string]int),
	}
}

func (s *RelayServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/v1/status", s.handleStatus)
	mux.HandleFunc("/api/v1/nodes", s.handleNodes)
	mux.HandleFunc("/api/v1/nodes/register", s.handleRegisterNode)
	mux.HandleFunc("/api/v1/nodes/", s.handleNodeByID)
	mux.HandleFunc("/api/v1/join-tokens", s.handleCreateJoinToken)
	mux.HandleFunc("/ws/node", s.handleNodeWS)
	mux.HandleFunc("/ws/control", s.handleControlWS)
	mux.HandleFunc("/ws/dial", s.handleDialWS)
	mux.HandleFunc("/ws/stream", s.handleStreamWS)
	mux.HandleFunc("/install-node.sh", s.handleInstallScript)
	mux.HandleFunc("/dl/", s.handleDownload)
	return mux
}

func bearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func clientIP(r *http.Request) string {
	if isLoopbackRemote(r.RemoteAddr) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[0]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func (s *RelayServer) checkAuthRateLimit(w http.ResponseWriter, r *http.Request) bool {
	if s.authLimit != nil && s.authLimit.isLimited(clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "认证失败次数过多，请稍后再试")
		return false
	}
	return true
}

func (s *RelayServer) noteAuthFailure(r *http.Request) {
	if s.authLimit != nil {
		s.authLimit.recordFailure(clientIP(r))
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}

func (s *RelayServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"version":       proto.Version,
		"uptimeSeconds": int64(time.Since(s.startedAt).Seconds()),
	})
}

func (s *RelayServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	if !s.checkAuthRateLimit(w, r) {
		return
	}
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
		s.noteAuthFailure(r)
		writeError(w, http.StatusUnauthorized, "Master Token 无效")
		return
	}
	nodes := s.snapshotNodes(ns.ID)
	online := 0
	for _, n := range nodes {
		if n.Online {
			online++
		}
	}
	s.mu.RLock()
	nsActive := s.nsStreams[ns.ID]
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, proto.ServerStatusResponse{
		OK:              true,
		Version:         proto.Version,
		NamespaceID:     ns.ID,
		OnlineNodes:     online,
		TotalNodes:      len(nodes),
		ActiveStreams:   nsActive,
		UptimeSeconds:   int64(time.Since(s.startedAt).Seconds()),
		CertFingerprint: s.cfg.CertFingerprint,
		CertPubKeyPin:   s.cfg.CertPubKeyPin,
	})
}

func (s *RelayServer) handleNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.checkAuthRateLimit(w, r) {
		return
	}
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
		s.noteAuthFailure(r)
		writeError(w, http.StatusUnauthorized, "Master Token 无效")
		return
	}
	writeJSON(w, http.StatusOK, s.snapshotNodes(ns.ID))
}

func (s *RelayServer) handleNodeByID(w http.ResponseWriter, r *http.Request) {
	if !s.checkAuthRateLimit(w, r) {
		return
	}
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
		s.noteAuthFailure(r)
		writeError(w, http.StatusUnauthorized, "Master Token 无效")
		return
	}
	nodeID := strings.TrimPrefix(r.URL.Path, "/api/v1/nodes/")
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" || strings.Contains(nodeID, "/") {
		writeError(w, http.StatusBadRequest, "无效的 nodeId")
		return
	}
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.store.RevokeNode(ns.ID, nodeID) {
		writeError(w, http.StatusNotFound, "节点不存在或已吊销")
		return
	}
	s.kickOnlineNode(nodeID, "revoked_by_master")
	s.broadcastToNamespace(ns.ID, proto.ControlMsg{
		Type:   proto.MsgNodeDown,
		NodeID: nodeID,
		Reason: "revoked",
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *RelayServer) handleCreateJoinToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.checkAuthRateLimit(w, r) {
		return
	}
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
		s.noteAuthFailure(r)
		writeError(w, http.StatusUnauthorized, "Master Token 无效")
		return
	}
	var req proto.CreateJoinTokenRequest
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req)
	}
	ttl := time.Duration(req.TTLMinutes) * time.Minute
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	if ttl > 24*time.Hour {
		ttl = 24 * time.Hour
	}
	maxUses := req.MaxUses
	if maxUses <= 0 {
		maxUses = 1
	}
	tok, exp, err := s.store.CreateJoinToken(ns.ID, strings.TrimSpace(req.Label), ttl, maxUses)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, proto.CreateJoinTokenResponse{
		JoinToken:       tok,
		ExpiresAtUnix:   exp,
		MaxUses:         maxUses,
		NamespaceID:     ns.ID,
		CertFingerprint: s.cfg.CertFingerprint,
		CertPubKeyPin:   s.cfg.CertPubKeyPin,
	})
}

func (s *RelayServer) handleRegisterNode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.checkAuthRateLimit(w, r) {
		return
	}
	var req proto.RegisterNodeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	rec, nodeToken, err := s.store.ConsumeJoinAndRegister(req)
	if err != nil {
		s.noteAuthFailure(r)
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, proto.RegisterNodeResponse{
		NodeID:      rec.NodeID,
		NamespaceID: rec.NamespaceID,
		NodeToken:   nodeToken,
		Name:        rec.Name,
	})
}

func (s *RelayServer) handleNodeWS(w http.ResponseWriter, r *http.Request) {
	if !s.checkAuthRateLimit(w, r) {
		return
	}
	rec, ok := s.store.AuthNode(bearerToken(r))
	if !ok {
		s.noteAuthFailure(r)
		writeError(w, http.StatusUnauthorized, "Node Token 无效或已被吊销")
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(controlWSReadLimit)

	node := &onlineNode{
		record:        rec,
		ws:            ws,
		remoteIP:      clientIP(r),
		connectedUnix: time.Now().Unix(),
	}

	// Replace any stale connection for the same nodeID
	s.mu.Lock()
	prev := s.onlineNodes[rec.NodeID]
	s.onlineNodes[rec.NodeID] = node
	s.mu.Unlock()
	if prev != nil {
		_ = prev.ws.Close()
	}

	defer func() {
		s.mu.Lock()
		if s.onlineNodes[rec.NodeID] == node {
			delete(s.onlineNodes, rec.NodeID)
		}
		s.mu.Unlock()
		_ = ws.Close()
		s.store.TouchNodeSeen(rec.NodeID)
		info := node.toNodeInfo()
		info.Online = false
		s.broadcastToNamespace(rec.NamespaceID, proto.ControlMsg{
			Type:   proto.MsgNodeDown,
			NodeID: rec.NodeID,
			Node:   &info,
		})
	}()

	_ = node.sendJSON(proto.ControlMsg{
		Type:          proto.MsgWelcome,
		NodeID:        rec.NodeID,
		NamespaceID:   rec.NamespaceID,
		ServerVersion: proto.Version,
	})

	info := node.toNodeInfo()
	s.broadcastToNamespace(rec.NamespaceID, proto.ControlMsg{
		Type: proto.MsgNodeUp,
		Node: &info,
	})

	_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
	ws.SetPongHandler(func(string) error {
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})

	for {
		var msg proto.ControlMsg
		if err := ws.ReadJSON(&msg); err != nil {
			return
		}
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))

		switch msg.Type {
		case proto.MsgHello:
			node.mu.Lock()
			if msg.Name != "" {
				node.record.Name = msg.Name
			}
			if msg.Hostname != "" {
				node.record.Hostname = msg.Hostname
			}
			if msg.OSFamily != "" {
				node.record.OSFamily = msg.OSFamily
			}
			if msg.Arch != "" {
				node.record.Arch = msg.Arch
			}
			if msg.SSHPort > 0 {
				node.record.SSHPort = msg.SSHPort
			}
			if msg.Mode != "" {
				node.record.Mode = msg.Mode
			}
			if msg.AppVersion != "" {
				node.record.AppVersion = msg.AppVersion
			}
			if msg.SSHHostKeyPub != "" {
				node.record.SSHHostKeyPub = msg.SSHHostKeyPub
			}
			node.sshReady = msg.SSHReady
			node.mu.Unlock()

			s.store.UpdateNodeMeta(
				rec.NodeID,
				msg.Name, msg.Hostname, msg.OSFamily, msg.Arch, msg.Mode, msg.AppVersion, msg.SSHPort, msg.SSHHostKeyPub,
			)
			updated := node.toNodeInfo()
			s.broadcastToNamespace(rec.NamespaceID, proto.ControlMsg{
				Type: proto.MsgNodeUpdate,
				Node: &updated,
			})

		case proto.MsgHeartbeat, proto.MsgPing:
			changed := false
			hostKeyUpdated := false
			node.mu.Lock()
			if node.sshReady != msg.SSHReady {
				node.sshReady = msg.SSHReady
				changed = true
			}
			if msg.SSHPort > 0 && node.record.SSHPort != msg.SSHPort {
				node.record.SSHPort = msg.SSHPort
				changed = true
			}
			if msg.SSHHostKeyPub != "" && node.record.SSHHostKeyPub != msg.SSHHostKeyPub {
				node.record.SSHHostKeyPub = msg.SSHHostKeyPub
				changed = true
				hostKeyUpdated = true
			}
			node.mu.Unlock()
			if hostKeyUpdated {
				s.store.UpdateNodeMeta(rec.NodeID, "", "", "", "", "", "", 0, msg.SSHHostKeyPub)
			} else {
				s.store.TouchNodeSeen(rec.NodeID)
			}
			_ = node.sendJSON(proto.ControlMsg{Type: proto.MsgPong})
			if changed {
				updated := node.toNodeInfo()
				s.broadcastToNamespace(rec.NamespaceID, proto.ControlMsg{
					Type: proto.MsgNodeUpdate,
					Node: &updated,
				})
			}

		case proto.MsgStreamError:
			s.mu.RLock()
			ps := s.pending[msg.StreamID]
			s.mu.RUnlock()
			if ps != nil && ps.nodeID == rec.NodeID {
				errText := msg.Message
				if errText == "" {
					errText = "被控端建立本地 SSH 通道失败"
				}
				select {
				case ps.errCh <- errText:
				default:
				}
			}
		}
	}
}

func (s *RelayServer) handleControlWS(w http.ResponseWriter, r *http.Request) {
	if !s.checkAuthRateLimit(w, r) {
		return
	}
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
		s.noteAuthFailure(r)
		writeError(w, http.StatusUnauthorized, "Master Token 无效")
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(controlWSReadLimit)
	sub := &controlSubscriber{
		namespaceID: ns.ID,
		ws:          ws,
	}

	s.mu.Lock()
	if s.controllers[ns.ID] == nil {
		s.controllers[ns.ID] = make(map[*controlSubscriber]struct{})
	}
	s.controllers[ns.ID][sub] = struct{}{}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.controllers[ns.ID], sub)
		if len(s.controllers[ns.ID]) == 0 {
			delete(s.controllers, ns.ID)
		}
		s.mu.Unlock()
		_ = ws.Close()
	}()

	_ = sub.sendJSON(proto.ControlMsg{
		Type:          proto.MsgNodeSnapshot,
		NamespaceID:   ns.ID,
		ServerVersion: proto.Version,
		Nodes:         s.snapshotNodes(ns.ID),
	})

	_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
	for {
		var msg proto.ControlMsg
		if err := ws.ReadJSON(&msg); err != nil {
			return
		}
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
		if msg.Type == proto.MsgPing {
			_ = sub.sendJSON(proto.ControlMsg{Type: proto.MsgPong})
		}
	}
}

func (s *RelayServer) handleDialWS(w http.ResponseWriter, r *http.Request) {
	if !s.checkAuthRateLimit(w, r) {
		return
	}
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
		s.noteAuthFailure(r)
		writeError(w, http.StatusUnauthorized, "Master Token 无效")
		return
	}
	nodeID := strings.TrimSpace(r.URL.Query().Get("nodeId"))
	if nodeID == "" {
		writeError(w, http.StatusBadRequest, "缺少 nodeId")
		return
	}

	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(streamWSReadLimit)
	defer ws.Close()

	sendDialErr := func(msg string) {
		_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = ws.WriteJSON(proto.DialHandshake{OK: false, Error: msg})
	}

	s.mu.Lock()
	if ns.MaxStreams > 0 && s.nsStreams[ns.ID] >= ns.MaxStreams {
		s.mu.Unlock()
		sendDialErr(fmt.Sprintf("已达到空间最大并发连接数限制（%d）", ns.MaxStreams))
		return
	}
	node := s.onlineNodes[nodeID]
	var nodeNS string
	var nodeSSHPort int
	if node != nil {
		node.mu.Lock()
		nodeNS = node.record.NamespaceID
		nodeSSHPort = node.record.SSHPort
		node.mu.Unlock()
	}
	if node == nil || nodeNS != ns.ID {
		s.mu.Unlock()
		sendDialErr("目标被控机当前不在线或不属于当前空间")
		return
	}
	s.nsStreams[ns.ID]++
	s.activeStreams.Add(1)
	streamID := proto.RandomToken("stm_", 16)
	ps := &pendingStream{
		streamID:    streamID,
		namespaceID: ns.ID,
		nodeID:      nodeID,
		masterWS:    ws,
		nodeReady:   make(chan *websocket.Conn, 1),
		errCh:       make(chan string, 1),
	}
	s.pending[streamID] = ps
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		if s.nsStreams[ns.ID] > 0 {
			s.nsStreams[ns.ID]--
		}
		if s.nsStreams[ns.ID] == 0 {
			delete(s.nsStreams, ns.ID)
		}
		s.mu.Unlock()
		s.activeStreams.Add(-1)
	}()

	cleanupPending := func() {
		s.mu.Lock()
		delete(s.pending, streamID)
		s.mu.Unlock()
	}

	if err := node.sendJSON(proto.ControlMsg{
		Type:       proto.MsgOpenStream,
		StreamID:   streamID,
		TargetPort: nodeSSHPort,
	}); err != nil {
		cleanupPending()
		sendDialErr("向被控机发送建连指令失败: " + err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	var nodeWS *websocket.Conn
	select {
	case nodeWS = <-ps.nodeReady:
		cleanupPending()
	case errMsg := <-ps.errCh:
		cleanupPending()
		sendDialErr(errMsg)
		return
	case <-ctx.Done():
		cleanupPending()
		sendDialErr("等待被控机响应数据通道超时")
		return
	}
	defer nodeWS.Close()

	_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := ws.WriteJSON(proto.DialHandshake{OK: true}); err != nil {
		return
	}
	_ = ws.SetWriteDeadline(time.Time{})
	_ = nodeWS.SetWriteDeadline(time.Time{})

	node.activeStreams.Add(1)
	defer node.activeStreams.Add(-1)

	bridgeWebSockets(ws, nodeWS)
}

func (s *RelayServer) handleStreamWS(w http.ResponseWriter, r *http.Request) {
	if !s.checkAuthRateLimit(w, r) {
		return
	}
	rec, ok := s.store.AuthNode(bearerToken(r))
	if !ok {
		s.noteAuthFailure(r)
		writeError(w, http.StatusUnauthorized, "Node Token 无效")
		return
	}
	streamID := strings.TrimSpace(r.URL.Query().Get("streamId"))
	if streamID == "" {
		writeError(w, http.StatusBadRequest, "缺少 streamId")
		return
	}

	s.mu.RLock()
	ps := s.pending[streamID]
	s.mu.RUnlock()
	if ps == nil || ps.nodeID != rec.NodeID || ps.namespaceID != rec.NamespaceID {
		writeError(w, http.StatusNotFound, "数据通道已失效或无权限")
		return
	}

	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(streamWSReadLimit)

	select {
	case ps.nodeReady <- ws:
		// Ownership transferred to handleDialWS which closes ws when piping ends.
	default:
		_ = ws.Close()
	}
}

func bridgeWebSockets(a, b *websocket.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)

	pipe := func(dst, src *websocket.Conn) {
		defer wg.Done()
		for {
			msgType, data, err := src.ReadMessage()
			if err != nil {
				_ = dst.WriteControl(
					websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
					time.Now().Add(time.Second),
				)
				_ = dst.Close()
				return
			}
			if msgType != websocket.BinaryMessage {
				continue
			}
			if err := dst.WriteMessage(websocket.BinaryMessage, data); err != nil {
				_ = src.Close()
				return
			}
		}
	}

	go pipe(a, b)
	go pipe(b, a)
	wg.Wait()
}

func (s *RelayServer) snapshotNodes(namespaceID string) []proto.NodeInfo {
	records := s.store.ListNodes(namespaceID)
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]proto.NodeInfo, 0, len(records))
	for _, rec := range records {
		if online, ok := s.onlineNodes[rec.NodeID]; ok {
			out = append(out, online.toNodeInfo())
			continue
		}
		out = append(out, proto.NodeInfo{
			NodeID:       rec.NodeID,
			NamespaceID:  rec.NamespaceID,
			Name:         rec.Name,
			Hostname:     rec.Hostname,
			OSFamily:     rec.OSFamily,
			Arch:         rec.Arch,
			SSHPort:       rec.SSHPort,
			SSHReady:      false,
			SSHHostKeyPub: rec.SSHHostKeyPub,
			AppVersion:    rec.AppVersion,
			Mode:         rec.Mode,
			Online:       false,
			LastSeenUnix: rec.LastSeenUnix,
		})
	}
	return out
}

func (s *RelayServer) broadcastToNamespace(namespaceID string, msg proto.ControlMsg) {
	s.mu.RLock()
	subs := make([]*controlSubscriber, 0, len(s.controllers[namespaceID]))
	for sub := range s.controllers[namespaceID] {
		subs = append(subs, sub)
	}
	s.mu.RUnlock()

	for _, sub := range subs {
		_ = sub.sendJSON(msg)
	}
}

func (s *RelayServer) kickOnlineNode(nodeID, reason string) {
	s.mu.RLock()
	node := s.onlineNodes[nodeID]
	s.mu.RUnlock()
	if node == nil {
		return
	}
	_ = node.sendJSON(proto.ControlMsg{Type: proto.MsgKick, Reason: reason})
	_ = node.ws.Close()
}

func (s *RelayServer) handleDownload(w http.ResponseWriter, r *http.Request) {
	if s.cfg.DownloadDir == "" {
		writeError(w, http.StatusNotFound, "未配置二进制分发目录")
		return
	}
	name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/dl/"))
	if name == "" || name == "." || name == "/" || !strings.HasPrefix(name, "sp-node-") {
		writeError(w, http.StatusNotFound, "文件不存在")
		return
	}
	full := filepath.Join(s.cfg.DownloadDir, name)
	if _, err := os.Stat(full); err != nil {
		writeError(w, http.StatusNotFound, "未找到对应架构的安装包")
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeFile(w, r, full)
}

func isSafeHTTPHost(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '-' || c == ':' || c == '[' || c == ']' {
			continue
		}
		return false
	}
	if h, p, err := net.SplitHostPort(host); err == nil {
		return h != "" && p != ""
	}
	return !strings.Contains(host, ":")
}

func fileSHA256Hex(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *RelayServer) handleInstallScript(w http.ResponseWriter, r *http.Request) {
	baseURL := strings.TrimRight(strings.TrimSpace(s.cfg.PublicEndpoint), "/")
	if baseURL == "" {
		host := strings.TrimSpace(r.Host)
		if !isSafeHTTPHost(host) {
			writeError(w, http.StatusBadRequest, "无效的 Host 请求头")
			return
		}
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		} else if isLoopbackRemote(r.RemoteAddr) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		baseURL = fmt.Sprintf("%s://%s", scheme, host)
	}
	var shaAmd64, shaArm64 string
	if s.cfg.DownloadDir != "" {
		shaAmd64 = fileSHA256Hex(filepath.Join(s.cfg.DownloadDir, "sp-node-linux-amd64.gz"))
		shaArm64 = fileSHA256Hex(filepath.Join(s.cfg.DownloadDir, "sp-node-linux-arm64.gz"))
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	_, _ = io.WriteString(w, renderInstallNodeScript(baseURL, s.cfg.CertPubKeyPin, shaAmd64, shaArm64))
}

func renderInstallNodeScript(baseURL, pinnedPubKey, shaAmd64, shaArm64 string) string {
	return fmt.Sprintf(`#!/usr/bin/env sh
set -eu

BASE_URL=%q
PINNED_PUBKEY=%q
EXPECTED_SHA256_AMD64=%q
EXPECTED_SHA256_ARM64=%q
JOIN_BUNDLE=""
NODE_NAME=""
SSH_PORT="22"

while [ "$#" -gt 0 ]; do
  case "$1" in
    --join) JOIN_BUNDLE="$2"; shift 2 ;;
    --name) NODE_NAME="$2"; shift 2 ;;
    --ssh-port) SSH_PORT="$2"; shift 2 ;;
    --pinned-pubkey) PINNED_PUBKEY="$2"; shift 2 ;;
    *) shift ;;
  esac
done

if [ -z "$JOIN_BUNDLE" ]; then
  echo "ERROR: 缺少 --join <配对串> 参数" >&2
  exit 1
fi

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64) ARCH="amd64"; EXPECTED_SHA256="$EXPECTED_SHA256_AMD64" ;;
  aarch64|arm64) ARCH="arm64"; EXPECTED_SHA256="$EXPECTED_SHA256_ARM64" ;;
  *) echo "不支持的 CPU 架构: $ARCH_RAW" >&2; exit 1 ;;
esac

if [ "$OS" != "linux" ]; then
  echo "此一键脚本面向 Linux 无界面主机，桌面系统请直接使用 SSHPanel Desktop。" >&2
  exit 1
fi

SUDO=""
if [ "$(id -u)" -ne 0 ]; then
  SUDO="sudo"
fi

BIN_URL="${BASE_URL}/dl/sp-node-linux-${ARCH}.gz"
umask 077
TMP_DIR="$(mktemp -d /tmp/sp-node-install.XXXXXX)"
trap 'rm -rf "$TMP_DIR"' EXIT
TMP_GZ="${TMP_DIR}/sp-node.gz"
TMP_BIN="${TMP_DIR}/sp-node"

echo "==> 正在从 Relay 下载 sp-node (linux/${ARCH})..."
if [ -n "$PINNED_PUBKEY" ]; then
  curl -fsSLk --pinnedpubkey "${PINNED_PUBKEY}" "${BIN_URL}" -o "${TMP_GZ}"
else
  curl -fsSL "${BIN_URL}" -o "${TMP_GZ}"
fi

if [ -n "$EXPECTED_SHA256" ]; then
  ACTUAL_SHA256=""
  if command -v sha256sum >/dev/null 2>&1; then
    ACTUAL_SHA256="$(sha256sum "${TMP_GZ}" | awk '{print $1}')"
  elif command -v shasum >/dev/null 2>&1; then
    ACTUAL_SHA256="$(shasum -a 256 "${TMP_GZ}" | awk '{print $1}')"
  elif command -v openssl >/dev/null 2>&1; then
    ACTUAL_SHA256="$(openssl dgst -sha256 "${TMP_GZ}" | awk '{print $NF}')"
  fi
  if [ -z "$ACTUAL_SHA256" ] || [ "$ACTUAL_SHA256" != "$EXPECTED_SHA256" ]; then
    echo "ERROR: sp-node 安装包 SHA-256 完整性校验失败（期望 ${EXPECTED_SHA256}，实际 ${ACTUAL_SHA256}）" >&2
    exit 1
  fi
  echo "==> 安装包 SHA-256 校验通过。"
fi

gzip -dc "${TMP_GZ}" > "${TMP_BIN}"
chmod 0755 "${TMP_BIN}"
${SUDO} mv "${TMP_BIN}" /usr/local/bin/sp-node

echo "==> 正在注册被控节点..."
if [ -n "$NODE_NAME" ]; then
  ${SUDO} /usr/local/bin/sp-node join --bundle "${JOIN_BUNDLE}" --name "${NODE_NAME}" --ssh-port "${SSH_PORT}" --config /etc/sp-node/config.json
else
  ${SUDO} /usr/local/bin/sp-node join --bundle "${JOIN_BUNDLE}" --ssh-port "${SSH_PORT}" --config /etc/sp-node/config.json
fi

if command -v systemctl >/dev/null 2>&1; then
  echo "==> 正在安装并启动 systemd 服务 sp-node..."
  SERVICE_USER_LINE=""
  if id -u sp-node >/dev/null 2>&1 || ${SUDO} useradd --system --no-create-home --shell /usr/sbin/nologin sp-node 2>/dev/null || ${SUDO} adduser --system --no-create-home --disabled-login sp-node 2>/dev/null; then
    ${SUDO} chown -R sp-node:sp-node /etc/sp-node 2>/dev/null || ${SUDO} chown -R sp-node /etc/sp-node 2>/dev/null || true
    SERVICE_USER_LINE="User=sp-node"
  fi
  ${SUDO} sh -c "cat > /etc/systemd/system/sp-node.service <<EOF
[Unit]
Description=SSHPanel Relay Node Agent
After=network-online.target sshd.service ssh.service
Wants=network-online.target

[Service]
Type=simple
${SERVICE_USER_LINE}
ExecStart=/usr/local/bin/sp-node run --config /etc/sp-node/config.json
Restart=always
RestartSec=3
LimitNOFILE=65536
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=/etc/sp-node

[Install]
WantedBy=multi-user.target
EOF"
  ${SUDO} systemctl daemon-reload
  ${SUDO} systemctl enable --now sp-node
  echo "==> sp-node 已启动并设为开机自启！"
else
  echo "==> 未检测到 systemd，请手动后台运行：/usr/local/bin/sp-node run --config /etc/sp-node/config.json"
fi
`, baseURL, pinnedPubKey, shaAmd64, shaArm64)
}

var ErrServerClosed = errors.New("relay server closed")
