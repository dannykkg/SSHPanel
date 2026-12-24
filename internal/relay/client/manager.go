package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"sshpanel/internal/apperr"
	"sshpanel/internal/relay/proto"
	"sshpanel/internal/relay/wsconn"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

type RelayRuntimeState struct {
	RelayID       string           `json:"relayId"`
	Connected     bool             `json:"connected"`
	NamespaceID   string           `json:"namespaceId,omitempty"`
	Version       string           `json:"version,omitempty"`
	LastError     string           `json:"lastError,omitempty"`
	LastErrorInfo *apperr.Payload  `json:"lastErrorInfo,omitempty"`
	Nodes         []proto.NodeInfo `json:"nodes"`
}

type JoinBundleResult struct {
	RelayID         string `json:"relayId"`
	Bundle          string `json:"bundle"`
	JoinToken       string `json:"joinToken"`
	ExpiresAtUnix   int64  `json:"expiresAtUnix"`
	InstallCommand  string `json:"installCommand"`
	CertFingerprint string `json:"certFingerprint,omitempty"`
}

type relaySub struct {
	relayID string
	cancel  context.CancelFunc
}

// Manager maintains master-side Relay control subscriptions, REST management calls, and on-demand node dialing.
type Manager struct {
	store    *store.Store
	vault    *vault.Vault
	dialFunc wsconn.DialFunc

	mu      sync.Mutex
	subs    map[string]*relaySub
	states  map[string]*RelayRuntimeState
	onEvent func(RelayRuntimeState)
}

func NewManager(st *store.Store, v *vault.Vault, dialFunc wsconn.DialFunc) *Manager {
	m := &Manager{
		store:    st,
		vault:    v,
		dialFunc: dialFunc,
		subs:     make(map[string]*relaySub),
		states:   make(map[string]*RelayRuntimeState),
	}
	v.OnLock(func(_ string) {
		m.StopAll()
	})
	return m
}

func (m *Manager) SetOnStateChange(fn func(RelayRuntimeState)) {
	m.mu.Lock()
	m.onEvent = fn
	m.mu.Unlock()
}

// SyncSubscriptions starts control subscriptions for enabled RelayProfiles and stops removed/disabled ones.
func (m *Manager) SyncSubscriptions() {
	if err := m.vault.RequireUnlocked(); err != nil {
		m.StopAll()
		return
	}
	profiles := m.store.ListRelays()
	wanted := make(map[string]store.RelayProfile, len(profiles))
	for _, rp := range profiles {
		if rp.Enabled {
			wanted[rp.ID] = rp
		}
	}

	m.mu.Lock()
	for id, sub := range m.subs {
		if _, ok := wanted[id]; !ok {
			sub.cancel()
			delete(m.subs, id)
			delete(m.states, id)
		}
	}
	for id, rp := range wanted {
		if _, ok := m.subs[id]; ok {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		sub := &relaySub{relayID: id, cancel: cancel}
		m.subs[id] = sub
		if _, exists := m.states[id]; !exists {
			m.states[id] = &RelayRuntimeState{RelayID: id, Nodes: []proto.NodeInfo{}}
		}
		go m.watchRelayLoop(ctx, sub, rp)
	}
	m.mu.Unlock()
}

// RestartSubscription forces a control reconnect for a specific Relay (e.g. after editing endpoint/token).
func (m *Manager) RestartSubscription(relayID string) {
	m.mu.Lock()
	if sub, ok := m.subs[relayID]; ok {
		sub.cancel()
		delete(m.subs, relayID)
	}
	m.mu.Unlock()
	m.SyncSubscriptions()
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	for id, sub := range m.subs {
		sub.cancel()
		delete(m.subs, id)
	}
	m.states = make(map[string]*RelayRuntimeState)
	m.mu.Unlock()
}

func (m *Manager) ListRuntimeStates() []RelayRuntimeState {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]RelayRuntimeState, 0, len(m.states))
	for _, st := range m.states {
		cp := *st
		cp.Nodes = append([]proto.NodeInfo(nil), st.Nodes...)
		out = append(out, cp)
	}
	return out
}

func (m *Manager) resolveDialConfig(relayID string) (store.RelayProfile, wsconn.DialConfig, error) {
	if err := m.vault.RequireUnlocked(); err != nil {
		return store.RelayProfile{}, wsconn.DialConfig{}, err
	}
	rp, ok := m.store.GetRelay(relayID)
	if !ok {
		return store.RelayProfile{}, wsconn.DialConfig{}, apperr.New("relay.profile_not_found", "relay server config {id} not found", "id", relayID)
	}
	sec, err := m.vault.GetRelaySecretCopy(relayID)
	if err != nil {
		return store.RelayProfile{}, wsconn.DialConfig{}, err
	}
	token := string(sec.MasterToken)
	sec.Zero()
	if token == "" {
		return store.RelayProfile{}, wsconn.DialConfig{}, apperr.New("relay.master_token_missing", "relay server \"{name}\" has no Master Token", "name", rp.Name)
	}
	return rp, wsconn.DialConfig{
		Endpoint:        rp.Endpoint,
		CertFingerprint: rp.CertFingerprint,
		BearerToken:     token,
		BypassTun:       rp.BypassTun,
		DialFunc:        m.dialFunc,
	}, nil
}

// DialNode opens an end-to-end encrypted data stream to target nodeID through relayID,
// returning a standard net.Conn ready for ssh.NewClientConn.
func (m *Manager) DialNode(ctx context.Context, relayID, nodeID string) (net.Conn, error) {
	if relayID == "" || nodeID == "" {
		return nil, apperr.New("relay.dial_ids_missing", "missing relay ID or node ID")
	}
	rp, cfg, err := m.resolveDialConfig(relayID)
	if err != nil {
		return nil, err
	}
	if !rp.Enabled {
		return nil, apperr.New("relay.profile_disabled", "relay server \"{name}\" is disabled", "name", rp.Name)
	}

	ws, resp, err := wsconn.DialWebSocket(ctx, cfg, "/ws/dial?nodeId="+url.QueryEscape(nodeID))
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return nil, apperr.New("relay.dial_unauthorized", "authentication with relay server \"{name}\" failed (invalid Master Token)", "name", rp.Name)
		}
		return nil, apperr.Wrap(err, "relay.dial_failed", "failed to connect to relay server \"{name}\"", "name", rp.Name)
	}

	// Read single DialHandshake JSON frame before switching into raw SSH binary piping
	_ = ws.SetReadDeadline(time.Now().Add(18 * time.Second))
	var hs proto.DialHandshake
	if err := ws.ReadJSON(&hs); err != nil {
		_ = ws.Close()
		return nil, apperr.Wrap(err, "relay.handshake_failed", "relay channel handshake failed")
	}
	_ = ws.SetReadDeadline(time.Time{})

	if !hs.OK {
		_ = ws.Close()
		if hs.Error == "" {
			return nil, apperr.New("relay.channel_failed", "failed to establish relay channel")
		}
		return nil, errors.New(hs.Error)
	}

	return wsconn.NewWSConn(ws), nil
}

func (m *Manager) emitState(relayID string, mutate func(st *RelayRuntimeState)) {
	m.mu.Lock()
	if _, active := m.subs[relayID]; !active {
		m.mu.Unlock()
		return
	}
	st := m.states[relayID]
	if st == nil {
		st = &RelayRuntimeState{RelayID: relayID, Nodes: []proto.NodeInfo{}}
		m.states[relayID] = st
	}
	mutate(st)
	snap := *st
	snap.Nodes = append([]proto.NodeInfo(nil), st.Nodes...)
	cb := m.onEvent
	m.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

func (m *Manager) emitStateForSub(sub *relaySub, mutate func(st *RelayRuntimeState)) {
	m.mu.Lock()
	if m.subs[sub.relayID] != sub {
		m.mu.Unlock()
		return
	}
	st := m.states[sub.relayID]
	if st == nil {
		st = &RelayRuntimeState{RelayID: sub.relayID, Nodes: []proto.NodeInfo{}}
		m.states[sub.relayID] = st
	}
	mutate(st)
	snap := *st
	snap.Nodes = append([]proto.NodeInfo(nil), st.Nodes...)
	cb := m.onEvent
	m.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

func (m *Manager) watchRelayLoop(ctx context.Context, sub *relaySub, rp store.RelayProfile) {
	backoff := 1 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := m.watchRelayOnce(ctx, sub, rp.ID)
		if ctx.Err() != nil {
			return
		}
		errMsg := ""
		var errInfo *apperr.Payload
		if err != nil {
			errMsg, errInfo = err.Error(), apperr.ToPayload(err)
		}
		m.emitStateForSub(sub, func(st *RelayRuntimeState) {
			st.Connected = false
			st.LastError = errMsg
			st.LastErrorInfo = errInfo
		})

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 20*time.Second {
			backoff = 20 * time.Second
		}
	}
}

func (m *Manager) watchRelayOnce(ctx context.Context, sub *relaySub, relayID string) error {
	_, cfg, err := m.resolveDialConfig(relayID)
	if err != nil {
		return err
	}
	ws, resp, err := wsconn.DialWebSocket(ctx, cfg, "/ws/control")
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return apperr.New("relay.master_token_unauthorized", "Master Token authentication failed")
		}
		return err
	}
	defer ws.Close()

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

	m.emitStateForSub(sub, func(st *RelayRuntimeState) {
		st.Connected = true
		st.LastError = ""
		st.LastErrorInfo = nil
	})

	hbDone := make(chan struct{})
	defer close(hbDone)
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-hbDone:
				return
			case <-ticker.C:
				if err := sendJSON(proto.ControlMsg{Type: proto.MsgPing}); err != nil {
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
			return err
		}
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))

		switch msg.Type {
		case proto.MsgNodeSnapshot:
			m.emitStateForSub(sub, func(st *RelayRuntimeState) {
				st.Connected = true
				st.NamespaceID = msg.NamespaceID
				st.Version = msg.ServerVersion
				st.Nodes = append([]proto.NodeInfo(nil), msg.Nodes...)
			})
		case proto.MsgNodeUp, proto.MsgNodeUpdate:
			if msg.Node != nil {
				nodeCopy := *msg.Node
				m.emitStateForSub(sub, func(st *RelayRuntimeState) {
					upsertNode(&st.Nodes, nodeCopy)
				})
			}
		case proto.MsgNodeDown:
			m.emitStateForSub(sub, func(st *RelayRuntimeState) {
				if msg.Reason == "revoked" {
					removeNode(&st.Nodes, msg.NodeID)
					return
				}
				if msg.Node != nil {
					nodeCopy := *msg.Node
					nodeCopy.Online = false
					upsertNode(&st.Nodes, nodeCopy)
				} else {
					for i := range st.Nodes {
						if st.Nodes[i].NodeID == msg.NodeID {
							st.Nodes[i].Online = false
						}
					}
				}
			})
		}
	}
}

func upsertNode(list *[]proto.NodeInfo, item proto.NodeInfo) {
	for i := range *list {
		if (*list)[i].NodeID == item.NodeID {
			(*list)[i] = item
			return
		}
	}
	*list = append(*list, item)
}

func removeNode(list *[]proto.NodeInfo, nodeID string) {
	out := (*list)[:0]
	for _, n := range *list {
		if n.NodeID != nodeID {
			out = append(out, n)
		}
	}
	*list = out
}

// CheckRelayStatus tests connectivity and MasterToken validity against an arbitrary endpoint before saving.
func (m *Manager) CheckRelayStatus(ctx context.Context, endpoint, certFingerprint, masterToken string, bypassTun bool) (proto.ServerStatusResponse, error) {
	normWS, err := wsconn.NormalizeEndpoint(endpoint)
	if err != nil {
		return proto.ServerStatusResponse{}, err
	}
	httpBase, err := wsconn.HTTPBaseURL(normWS)
	if err != nil {
		return proto.ServerStatusResponse{}, err
	}
	httpClient, err := wsconn.NewHTTPClient(wsconn.DialConfig{
		Endpoint:        normWS,
		CertFingerprint: certFingerprint,
		BypassTun:       bypassTun,
		DialFunc:        m.dialFunc,
	})
	if err != nil {
		return proto.ServerStatusResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, httpBase+"/api/v1/status", nil)
	if err != nil {
		return proto.ServerStatusResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(masterToken))

	resp, err := httpClient.Do(req)
	if err != nil {
		return proto.ServerStatusResponse{}, apperr.Wrap(err, "relay.connect_failed", "failed to connect to Relay")
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		var errObj struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &errObj) == nil && errObj.Error != "" {
			return proto.ServerStatusResponse{}, errors.New(errObj.Error)
		}
		return proto.ServerStatusResponse{}, apperr.New("relay.status_failed", "Relay status check failed (HTTP {status})", "status", resp.StatusCode)
	}
	var out proto.ServerStatusResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return proto.ServerStatusResponse{}, err
	}
	return out, nil
}

func (m *Manager) FetchNodes(ctx context.Context, relayID string) ([]proto.NodeInfo, error) {
	_, cfg, err := m.resolveDialConfig(relayID)
	if err != nil {
		return nil, err
	}
	httpBase, err := wsconn.HTTPBaseURL(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	httpClient, err := wsconn.NewHTTPClient(cfg)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, httpBase+"/api/v1/nodes", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.BearerToken)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if resp.StatusCode != http.StatusOK {
		return nil, apperr.New("relay.list_nodes_failed", "failed to fetch node list (HTTP {status})", "status", resp.StatusCode)
	}
	var nodes []proto.NodeInfo
	if err := json.Unmarshal(body, &nodes); err != nil {
		return nil, err
	}
	m.emitState(relayID, func(st *RelayRuntimeState) {
		st.Nodes = append([]proto.NodeInfo(nil), nodes...)
	})
	return nodes, nil
}

func (m *Manager) CreateJoinBundle(ctx context.Context, relayID, label string, ttlMinutes, maxUses int) (JoinBundleResult, error) {
	rp, cfg, err := m.resolveDialConfig(relayID)
	if err != nil {
		return JoinBundleResult{}, err
	}
	httpBase, err := wsconn.HTTPBaseURL(cfg.Endpoint)
	if err != nil {
		return JoinBundleResult{}, err
	}
	httpClient, err := wsconn.NewHTTPClient(cfg)
	if err != nil {
		return JoinBundleResult{}, err
	}

	payload, _ := json.Marshal(proto.CreateJoinTokenRequest{
		Label:      strings.TrimSpace(label),
		TTLMinutes: ttlMinutes,
		MaxUses:    maxUses,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, httpBase+"/api/v1/join-tokens", bytes.NewReader(payload))
	if err != nil {
		return JoinBundleResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.BearerToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return JoinBundleResult{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		return JoinBundleResult{}, apperr.New("relay.join_token_failed", "failed to create pairing code (HTTP {status}): {detail}", "status", resp.StatusCode, "detail", strings.TrimSpace(string(body)))
	}

	var res proto.CreateJoinTokenResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return JoinBundleResult{}, err
	}
	fp := rp.CertFingerprint
	if fp == "" {
		fp = res.CertFingerprint
	}
	pubKeyPin := res.CertPubKeyPin
	if pubKeyPin == "" && fp != "" && resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		pubKeyPin = wsconn.CertPubKeyPinFromCert(resp.TLS.PeerCertificates[0])
	}
	normWS, _ := wsconn.NormalizeEndpoint(rp.Endpoint)
	bundle, err := proto.EncodeJoinBundle(proto.JoinBundle{
		RelayName:       rp.Name,
		Endpoint:        normWS,
		CertFingerprint: fp,
		JoinToken:       res.JoinToken,
		Namespace:       res.NamespaceID,
	})
	if err != nil {
		return JoinBundleResult{}, err
	}

	var installCmd string
	if strings.HasPrefix(httpBase, "https://") && pubKeyPin != "" {
		installCmd = fmt.Sprintf("curl -fsSLk --pinnedpubkey %q %s/install-node.sh | sh -s -- --join %q --pinned-pubkey %q", pubKeyPin, httpBase, bundle, pubKeyPin)
	} else {
		installCmd = fmt.Sprintf("curl -fsSL %s/install-node.sh | sh -s -- --join %q", httpBase, bundle)
	}
	if strings.TrimSpace(label) != "" {
		installCmd += fmt.Sprintf(" --name %q", strings.TrimSpace(label))
	}

	return JoinBundleResult{
		RelayID:         relayID,
		Bundle:          bundle,
		JoinToken:       res.JoinToken,
		ExpiresAtUnix:   res.ExpiresAtUnix,
		InstallCommand:  installCmd,
		CertFingerprint: fp,
	}, nil
}

func (m *Manager) RevokeNode(ctx context.Context, relayID, nodeID string) error {
	_, cfg, err := m.resolveDialConfig(relayID)
	if err != nil {
		return err
	}
	httpBase, err := wsconn.HTTPBaseURL(cfg.Endpoint)
	if err != nil {
		return err
	}
	httpClient, err := wsconn.NewHTTPClient(cfg)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, httpBase+"/api/v1/nodes/"+url.PathEscape(nodeID), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.BearerToken)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		return apperr.New("relay.revoke_node_failed", "failed to revoke device (HTTP {status}): {detail}", "status", resp.StatusCode, "detail", strings.TrimSpace(string(body)))
	}
	m.emitState(relayID, func(st *RelayRuntimeState) {
		removeNode(&st.Nodes, nodeID)
	})
	return nil
}
