package node

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"sshpanel/internal/apperr"
	"sshpanel/internal/relay/proto"
	"sshpanel/internal/relay/wsconn"
)

var errNodeRevoked = apperr.New("relay.node_revoked", "this device was revoked by the controller; pair it again")

type AgentStatus struct {
	Running        bool            `json:"running"`
	State          string          `json:"state"` // "stopped" | "connecting" | "connected" | "reconnecting" | "revoked" | "external" | "error"
	NodeID         string          `json:"nodeId"`
	NamespaceID    string          `json:"namespaceId"`
	NodeName       string          `json:"nodeName"`
	RelayEndpoint  string          `json:"relayEndpoint"`
	LocalSSHPort   int             `json:"localSshPort"`
	LocalSSHReady  bool            `json:"localSshReady"`
	ActiveStreams  int             `json:"activeStreams"`
	LastError      string          `json:"lastError,omitempty"`
	LastErrorInfo  *apperr.Payload `json:"lastErrorInfo,omitempty"`
	ConnectedSince int64           `json:"connectedSince,omitempty"`
	ExternalOwner  string          `json:"externalOwner,omitempty"`
	ExternalPID    int             `json:"externalPid,omitempty"`
	OSFamily       string          `json:"osFamily"`
}

// Agent runs the controlled-node lifecycle (shared identically by SSHPanel Desktop and sp-node CLI).
type Agent struct {
	lifecycleMu   sync.Mutex
	mu            sync.Mutex
	cfg           NodeConfig
	dialFunc      wsconn.DialFunc
	lockPath      string
	lock          *InstanceLock
	onStatus      func(AgentStatus)
	cancel        context.CancelFunc
	done          chan struct{}
	status        AgentStatus
	activeStreams atomic.Int32
}

func NewAgent(dialFunc wsconn.DialFunc) *Agent {
	return NewAgentWithLock(dialFunc, "")
}

func NewAgentWithLock(dialFunc wsconn.DialFunc, lockPath string) *Agent {
	return &Agent{
		dialFunc: dialFunc,
		lockPath: lockPath,
		status: AgentStatus{
			State:        "stopped",
			LocalSSHPort: proto.DefaultSSHPort,
			OSFamily:     runtime.GOOS,
		},
	}
}

func (a *Agent) SetOnStatusChange(fn func(AgentStatus)) {
	a.mu.Lock()
	a.onStatus = fn
	a.mu.Unlock()
}

func (a *Agent) Status() AgentStatus {
	a.mu.Lock()
	st := a.status
	port := st.LocalSSHPort
	hasLock := a.lock != nil
	lockPath := a.lockPath
	a.mu.Unlock()
	if port <= 0 {
		port = proto.DefaultSSHPort
	}
	if !hasLock && lockPath != "" {
		if held, holder := ProbeInstanceLock(lockPath); held {
			st.Running = true
			st.State = "external"
			st.ExternalOwner = holder.Owner
			st.ExternalPID = holder.PID
			st.LastError = ""
			st.LastErrorInfo = nil
		} else if st.State == "external" {
			st.Running = false
			st.State = "stopped"
			st.ExternalOwner = ""
			st.ExternalPID = 0
		}
	}
	st.LocalSSHReady = ProbeLocalSSH(port)
	st.ActiveStreams = int(a.activeStreams.Load())
	st.OSFamily = runtime.GOOS
	return st
}

func (a *Agent) updateStatus(fn func(*AgentStatus)) {
	a.mu.Lock()
	fn(&a.status)
	a.status.ActiveStreams = int(a.activeStreams.Load())
	a.status.OSFamily = runtime.GOOS
	snap := a.status
	cb := a.onStatus
	a.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

// Start begins maintaining the outbound encrypted control channel to the configured Relay.
// Safe to call repeatedly; any previous session is cleanly stopped first.
func (a *Agent) Start(cfg NodeConfig) error {
	if cfg.RelayEndpoint == "" || cfg.NodeToken == "" {
		return apperr.New("relay.node_not_paired", "node is not paired with a Relay (missing address or NodeToken)")
	}
	if cfg.LocalSSHPort <= 0 || cfg.LocalSSHPort > 65535 {
		cfg.LocalSSHPort = proto.DefaultSSHPort
	}
	if cfg.Mode == "" {
		cfg.Mode = "desktop"
	}

	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()

	a.stopLocked()

	var instLock *InstanceLock
	if a.lockPath != "" {
		lk, holder, lerr := AcquireInstanceLock(a.lockPath, cfg.Mode)
		if errors.Is(lerr, ErrAlreadyRunning) {
			a.updateStatus(func(s *AgentStatus) {
				s.Running = true
				s.State = "external"
				s.NodeID = cfg.NodeID
				s.NamespaceID = cfg.NamespaceID
				s.NodeName = cfg.NodeName
				s.RelayEndpoint = cfg.RelayEndpoint
				s.LocalSSHPort = cfg.LocalSSHPort
				s.LocalSSHReady = ProbeLocalSSH(cfg.LocalSSHPort)
				s.ExternalOwner = holder.Owner
				s.ExternalPID = holder.PID
				s.LastError = ""
				s.LastErrorInfo = nil
			})
			return ErrAlreadyRunning
		}
		if lerr != nil {
			return apperr.Wrap(lerr, "relay.node_lock_failed", "failed to acquire node single-instance lock")
		}
		instLock = lk
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	a.mu.Lock()
	a.cfg = cfg
	a.lock = instLock
	a.cancel = cancel
	a.done = done
	a.status = AgentStatus{
		Running:       true,
		State:         "connecting",
		NodeID:        cfg.NodeID,
		NamespaceID:   cfg.NamespaceID,
		NodeName:      cfg.NodeName,
		RelayEndpoint: cfg.RelayEndpoint,
		LocalSSHPort:  cfg.LocalSSHPort,
		LocalSSHReady: ProbeLocalSSH(cfg.LocalSSHPort),
		OSFamily:      runtime.GOOS,
	}
	snap := a.status
	cb := a.onStatus
	a.mu.Unlock()
	if cb != nil {
		cb(snap)
	}

	go func() {
		defer close(done)
		defer func() {
			a.mu.Lock()
			if a.lock == instLock && instLock != nil {
				instLock.Release()
				a.lock = nil
			}
			a.mu.Unlock()
		}()
		a.runLoop(ctx, cfg)
	}()
	return nil
}

func (a *Agent) Stop() {
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	a.stopLocked()
}

func (a *Agent) stopLocked() {
	a.mu.Lock()
	cancel := a.cancel
	done := a.done
	lk := a.lock
	a.cancel = nil
	a.done = nil
	a.lock = nil
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	if lk != nil {
		lk.Release()
	}

	a.updateStatus(func(s *AgentStatus) {
		s.Running = false
		s.State = "stopped"
		s.ConnectedSince = 0
		s.ExternalOwner = ""
		s.ExternalPID = 0
		s.LastError = ""
		s.LastErrorInfo = nil
	})
}

func (a *Agent) runLoop(ctx context.Context, cfg NodeConfig) {
	backoff := 1 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}

		revoked, err := a.connectAndServeOnce(ctx, cfg)
		if ctx.Err() != nil {
			return
		}
		if revoked {
			a.updateStatus(func(s *AgentStatus) {
				s.Running = false
				s.State = "revoked"
				s.ConnectedSince = 0
				s.LastError, s.LastErrorInfo = errNodeRevoked.Error(), apperr.ToPayload(errNodeRevoked)
			})
			return
		}

		errMsg := ""
		var errInfo *apperr.Payload
		if err != nil {
			errMsg, errInfo = err.Error(), apperr.ToPayload(err)
		}
		a.updateStatus(func(s *AgentStatus) {
			s.State = "reconnecting"
			s.ConnectedSince = 0
			s.LastError = errMsg
			s.LastErrorInfo = errInfo
			s.LocalSSHReady = ProbeLocalSSH(cfg.LocalSSHPort)
		})

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 15*time.Second {
			backoff = 15 * time.Second
		}
	}
}

func (a *Agent) connectAndServeOnce(ctx context.Context, cfg NodeConfig) (revoked bool, err error) {
	dialCfg := wsconn.DialConfig{
		Endpoint:        cfg.RelayEndpoint,
		CertFingerprint: cfg.CertFingerprint,
		BearerToken:     cfg.NodeToken,
		BypassTun:       cfg.BypassTun,
		DialFunc:        a.dialFunc,
	}

	ws, resp, err := wsconn.DialWebSocket(ctx, dialCfg, "/ws/node")
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return true, apperr.New("relay.node_token_invalid", "node credentials are invalid or have been revoked")
		}
		return false, err
	}
	defer ws.Close()

	// Cancel websocket reads immediately when ctx is canceled.
	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-ctx.Done():
			_ = ws.Close()
		case <-stopWatch:
		}
	}()

	var writeMu sync.Mutex
	sendJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return ws.WriteJSON(v)
	}

	hostname, _ := os.Hostname()
	sshReady := ProbeLocalSSH(cfg.LocalSSHPort)
	hostKeyPub := ""
	if sshReady {
		hostKeyPub = ProbeLocalSSHHostKey(cfg.LocalSSHPort)
	}
	if err := sendJSON(proto.ControlMsg{
		Type:          proto.MsgHello,
		NodeID:        cfg.NodeID,
		Name:          cfg.NodeName,
		Hostname:      hostname,
		OSFamily:      runtime.GOOS,
		Arch:          runtime.GOARCH,
		SSHPort:       cfg.LocalSSHPort,
		SSHReady:      sshReady,
		SSHHostKeyPub: hostKeyPub,
		Mode:          cfg.Mode,
		AppVersion:    proto.Version,
	}); err != nil {
		return false, err
	}

	a.updateStatus(func(s *AgentStatus) {
		s.State = "connected"
		s.LastError = ""
		s.LastErrorInfo = nil
		s.LocalSSHReady = sshReady
		s.ConnectedSince = time.Now().Unix()
	})

	// Heartbeat loop
	hbDone := make(chan struct{})
	defer close(hbDone)
	go func() {
		ticker := time.NewTicker(time.Duration(proto.HeartbeatInterval) * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-hbDone:
				return
			case <-ticker.C:
				ready := ProbeLocalSSH(cfg.LocalSSHPort)
				if ready && hostKeyPub == "" {
					hostKeyPub = ProbeLocalSSHHostKey(cfg.LocalSSHPort)
				}
				a.updateStatus(func(s *AgentStatus) {
					s.LocalSSHReady = ready
				})
				if err := sendJSON(proto.ControlMsg{
					Type:          proto.MsgHeartbeat,
					SSHPort:       cfg.LocalSSHPort,
					SSHReady:      ready,
					SSHHostKeyPub: hostKeyPub,
					ActiveStreams: int(a.activeStreams.Load()),
				}); err != nil {
					_ = ws.Close()
					return
				}
			}
		}
	}()

	_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
	for {
		var msg proto.ControlMsg
		if err := ws.ReadJSON(&msg); err != nil {
			return false, err
		}
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))

		switch msg.Type {
		case proto.MsgWelcome:
			if msg.NamespaceID != "" {
				a.updateStatus(func(s *AgentStatus) {
					s.NamespaceID = msg.NamespaceID
				})
			}
		case proto.MsgKick:
			return true, errors.New("kicked by relay")
		case proto.MsgOpenStream:
			streamID := msg.StreamID
			go a.handleOpenStream(ctx, cfg, dialCfg, streamID, sendJSON)
		case proto.MsgPong:
			// keepalive acknowledged
		}
	}
}

func (a *Agent) handleOpenStream(
	ctx context.Context,
	cfg NodeConfig,
	dialCfg wsconn.DialConfig,
	streamID string,
	sendControl func(any) error,
) {
	// Security invariant: ONLY ever dial loopback 127.0.0.1:<configured SSH port>
	// and verify the target speaks SSH ("SSH-") before forwarding any bytes.
	localAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.LocalSSHPort))
	localConn, err := net.DialTimeout("tcp", localAddr, 5*time.Second)
	if err != nil {
		_ = sendControl(proto.ControlMsg{
			Type:     proto.MsgStreamError,
			StreamID: streamID,
			Code:     "local_ssh_unreachable",
			Message:  fmt.Sprintf("local SSH port %s on the node is closed or refused the connection (%v)", localAddr, err),
		})
		return
	}
	defer localConn.Close()

	// Verify SSH protocol banner before establishing the relay data stream
	_ = localConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	bannerBuf := make([]byte, 256)
	bannerLen := 0
	for bannerLen < 4 {
		n, rerr := localConn.Read(bannerBuf[bannerLen:])
		if n > 0 {
			bannerLen += n
		}
		if rerr != nil {
			break
		}
	}
	_ = localConn.SetReadDeadline(time.Time{})
	banner := bannerBuf[:bannerLen]
	if !bytes.HasPrefix(banner, []byte("SSH-")) {
		_ = sendControl(proto.ControlMsg{
			Type:     proto.MsgStreamError,
			StreamID: streamID,
			Code:     "local_not_ssh",
			Message:  fmt.Sprintf("local port %s on the node did not return a valid SSH banner; forwarding refused", localAddr),
		})
		return
	}

	streamPath := "/ws/stream?streamId=" + url.QueryEscape(streamID)
	streamCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	ws, _, err := wsconn.DialWebSocket(streamCtx, dialCfg, streamPath)
	cancel()
	if err != nil {
		_ = sendControl(proto.ControlMsg{
			Type:     proto.MsgStreamError,
			StreamID: streamID,
			Code:     "stream_dial_failed",
			Message:  fmt.Sprintf("node failed to open the Relay data stream: %v", err),
		})
		return
	}

	relayConn := wsconn.NewWSConn(ws)
	defer relayConn.Close()

	a.activeStreams.Add(1)
	defer a.activeStreams.Add(-1)

	// Close both ends if agent context is stopped
	stopBridge := make(chan struct{})
	defer close(stopBridge)
	go func() {
		select {
		case <-ctx.Done():
			_ = localConn.Close()
			_ = relayConn.Close()
		case <-stopBridge:
		}
	}()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(localConn, relayConn)
		if tc, ok := localConn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		} else {
			_ = localConn.Close()
		}
	}()
	go func() {
		defer wg.Done()
		if len(banner) > 0 {
			if _, werr := relayConn.Write(banner); werr != nil {
				_ = relayConn.Close()
				return
			}
		}
		_, _ = io.Copy(relayConn, localConn)
		_ = relayConn.Close()
	}()
	wg.Wait()
}
