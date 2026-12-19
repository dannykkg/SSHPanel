package server

import (
	"context"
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

type Config struct {
	ListenAddr      string
	StatePath       string
	DownloadDir     string
	CertFingerprint string
	PublicEndpoint  string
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

type RelayServer struct {
	cfg       Config
	store     *StateStore
	startedAt time.Time
	upgrader  websocket.Upgrader

	mu            sync.RWMutex
	onlineNodes   map[string]*onlineNode                  // nodeID -> onlineNode
	controllers   map[string]map[*controlSubscriber]struct{} // namespaceID -> subscribers
	pending       map[string]*pendingStream               // streamID -> pendingStream
	activeStreams atomic.Int32
}

func NewRelayServer(cfg Config, st *StateStore) *RelayServer {
	return &RelayServer{
		cfg:       cfg,
		store:     st,
		startedAt: time.Now(),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  32 * 1024,
			WriteBufferSize: 32 * 1024,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
		onlineNodes: make(map[string]*onlineNode),
		controllers: make(map[string]map[*controlSubscriber]struct{}),
		pending:     make(map[string]*pendingStream),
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
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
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
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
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
	writeJSON(w, http.StatusOK, proto.ServerStatusResponse{
		OK:              true,
		Version:         proto.Version,
		NamespaceID:     ns.ID,
		OnlineNodes:     online,
		TotalNodes:      len(nodes),
		ActiveStreams:   int(s.activeStreams.Load()),
		UptimeSeconds:   int64(time.Since(s.startedAt).Seconds()),
		CertFingerprint: s.cfg.CertFingerprint,
	})
}

func (s *RelayServer) handleNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
		writeError(w, http.StatusUnauthorized, "Master Token 无效")
		return
	}
	writeJSON(w, http.StatusOK, s.snapshotNodes(ns.ID))
}

func (s *RelayServer) handleNodeByID(w http.ResponseWriter, r *http.Request) {
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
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
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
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
	})
}

func (s *RelayServer) handleRegisterNode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req proto.RegisterNodeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	rec, nodeToken, err := s.store.ConsumeJoinAndRegister(req)
	if err != nil {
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
	rec, ok := s.store.AuthNode(bearerToken(r))
	if !ok {
		writeError(w, http.StatusUnauthorized, "Node Token 无效或已被吊销")
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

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
			node.sshReady = msg.SSHReady
			node.mu.Unlock()

			s.store.UpdateNodeMeta(
				rec.NodeID,
				msg.Name, msg.Hostname, msg.OSFamily, msg.Arch, msg.Mode, msg.AppVersion, msg.SSHPort,
			)
			updated := node.toNodeInfo()
			s.broadcastToNamespace(rec.NamespaceID, proto.ControlMsg{
				Type: proto.MsgNodeUpdate,
				Node: &updated,
			})

		case proto.MsgHeartbeat, proto.MsgPing:
			changed := false
			node.mu.Lock()
			if node.sshReady != msg.SSHReady {
				node.sshReady = msg.SSHReady
				changed = true
			}
			if msg.SSHPort > 0 && node.record.SSHPort != msg.SSHPort {
				node.record.SSHPort = msg.SSHPort
				changed = true
			}
			node.mu.Unlock()
			s.store.TouchNodeSeen(rec.NodeID)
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
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
		writeError(w, http.StatusUnauthorized, "Master Token 无效")
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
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
	ns, ok := s.store.AuthMaster(bearerToken(r))
	if !ok {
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
	defer ws.Close()

	sendDialErr := func(msg string) {
		_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = ws.WriteJSON(proto.DialHandshake{OK: false, Error: msg})
	}

	if ns.MaxStreams > 0 && int(s.activeStreams.Load()) >= ns.MaxStreams {
		sendDialErr(fmt.Sprintf("已达到空间最大并发连接数限制（%d）", ns.MaxStreams))
		return
	}

	s.mu.RLock()
	node := s.onlineNodes[nodeID]
	s.mu.RUnlock()
	if node == nil || node.record.NamespaceID != ns.ID {
		sendDialErr("目标被控机当前不在线或不属于当前空间")
		return
	}

	streamID := proto.RandomToken("stm_", 16)
	ps := &pendingStream{
		streamID:    streamID,
		namespaceID: ns.ID,
		nodeID:      nodeID,
		masterWS:    ws,
		nodeReady:   make(chan *websocket.Conn, 1),
		errCh:       make(chan string, 1),
	}

	s.mu.Lock()
	s.pending[streamID] = ps
	s.mu.Unlock()
	cleanupPending := func() {
		s.mu.Lock()
		delete(s.pending, streamID)
		s.mu.Unlock()
	}

	if err := node.sendJSON(proto.ControlMsg{
		Type:       proto.MsgOpenStream,
		StreamID:   streamID,
		TargetPort: node.record.SSHPort,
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

	s.activeStreams.Add(1)
	node.activeStreams.Add(1)
	defer func() {
		s.activeStreams.Add(-1)
		node.activeStreams.Add(-1)
	}()

	bridgeWebSockets(ws, nodeWS)
}

func (s *RelayServer) handleStreamWS(w http.ResponseWriter, r *http.Request) {
	rec, ok := s.store.AuthNode(bearerToken(r))
	if !ok {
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
			SSHPort:      rec.SSHPort,
			SSHReady:     false,
			AppVersion:   rec.AppVersion,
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

func (s *RelayServer) handleInstallScript(w http.ResponseWriter, r *http.Request) {
	scheme := "https"
	if r.TLS == nil && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "http") {
		scheme = "http"
	}
	baseURL := fmt.Sprintf("%s://%s", scheme, r.Host)
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	_, _ = io.WriteString(w, renderInstallNodeScript(baseURL))
}

func renderInstallNodeScript(baseURL string) string {
	return fmt.Sprintf(`#!/usr/bin/env sh
set -eu

BASE_URL=%q
JOIN_BUNDLE=""
NODE_NAME=""
SSH_PORT="22"
INSECURE_CURL="-k"

while [ "$#" -gt 0 ]; do
  case "$1" in
    --join) JOIN_BUNDLE="$2"; shift 2 ;;
    --name) NODE_NAME="$2"; shift 2 ;;
    --ssh-port) SSH_PORT="$2"; shift 2 ;;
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
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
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
TMP_GZ="/tmp/sp-node-$$.gz"
TMP_BIN="/tmp/sp-node-$$"

echo "==> 正在从 Relay 下载 sp-node (linux/${ARCH})..."
curl -fsSL ${INSECURE_CURL} "${BIN_URL}" -o "${TMP_GZ}"
gzip -dc "${TMP_GZ}" > "${TMP_BIN}"
rm -f "${TMP_GZ}"
chmod +x "${TMP_BIN}"
${SUDO} mv "${TMP_BIN}" /usr/local/bin/sp-node

echo "==> 正在注册被控节点..."
if [ -n "$NODE_NAME" ]; then
  ${SUDO} /usr/local/bin/sp-node join --bundle "${JOIN_BUNDLE}" --name "${NODE_NAME}" --ssh-port "${SSH_PORT}" --config /etc/sp-node/config.json
else
  ${SUDO} /usr/local/bin/sp-node join --bundle "${JOIN_BUNDLE}" --ssh-port "${SSH_PORT}" --config /etc/sp-node/config.json
fi

if command -v systemctl >/dev/null 2>&1; then
  echo "==> 正在安装并启动 systemd 服务 sp-node..."
  ${SUDO} sh -c 'cat > /etc/systemd/system/sp-node.service <<EOF
[Unit]
Description=SSHPanel Relay Node Agent
After=network-online.target sshd.service ssh.service
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/sp-node run --config /etc/sp-node/config.json
Restart=always
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
EOF'
  ${SUDO} systemctl daemon-reload
  ${SUDO} systemctl enable --now sp-node
  echo "==> sp-node 已启动并设为开机自启！"
else
  echo "==> 未检测到 systemd，请手动后台运行：/usr/local/bin/sp-node run --config /etc/sp-node/config.json"
fi
`, baseURL)
}

var ErrServerClosed = errors.New("relay server closed")
