package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"sshpanel/internal/relay/proto"
)

type NamespaceRecord struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	MasterTokenHash string `json:"masterTokenHash"`
	MaxNodes        int    `json:"maxNodes"`
	MaxStreams      int    `json:"maxStreams"`
	CreatedAtUnix   int64  `json:"createdAtUnix"`
}

type NodeRecord struct {
	NodeID        string `json:"nodeId"`
	NamespaceID   string `json:"namespaceId"`
	Name          string `json:"name"`
	Hostname      string `json:"hostname"`
	OSFamily      string `json:"osFamily"`
	Arch          string `json:"arch"`
	SSHPort       int    `json:"sshPort"`
	SSHHostKeyPub string `json:"sshHostKeyPub,omitempty"`
	Mode          string `json:"mode"`
	AppVersion    string `json:"appVersion"`
	TokenHash     string `json:"tokenHash"`
	Revoked       bool   `json:"revoked"`
	CreatedAtUnix int64  `json:"createdAtUnix"`
	LastSeenUnix  int64  `json:"lastSeenUnix"`
}

type JoinTokenRecord struct {
	TokenHash     string `json:"tokenHash"`
	NamespaceID   string `json:"namespaceId"`
	Label         string `json:"label,omitempty"`
	MaxUses       int    `json:"maxUses"`
	UsedCount     int    `json:"usedCount"`
	ExpiresAtUnix int64  `json:"expiresAtUnix"`
	CreatedAtUnix int64  `json:"createdAtUnix"`
}

type persistedState struct {
	Namespaces []NamespaceRecord `json:"namespaces"`
	Nodes      []NodeRecord      `json:"nodes"`
	JoinTokens []JoinTokenRecord `json:"joinTokens"`
}

type StateStore struct {
	mu    sync.RWMutex
	path  string
	state persistedState
}

func hashToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

func NewStateStore(path string) (*StateStore, error) {
	st := &StateStore{
		path: path,
		state: persistedState{
			Namespaces: []NamespaceRecord{},
			Nodes:      []NodeRecord{},
			JoinTokens: []JoinTokenRecord{},
		},
	}
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		if raw, err := os.ReadFile(path); err == nil && len(raw) > 0 {
			if err := json.Unmarshal(raw, &st.state); err != nil {
				return nil, fmt.Errorf("parse relay state: %w", err)
			}
		}
	}
	return st, nil
}

func (s *StateStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// EnsureNamespace ensures a namespace with the given master token exists (updates token hash if configured explicitly).
func (s *StateStore) EnsureNamespace(id, name, masterToken string, maxNodes, maxStreams int) error {
	if id == "" {
		id = proto.DefaultNamespace
	}
	if masterToken == "" {
		return errors.New("master token cannot be empty")
	}
	h := hashToken(masterToken)

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Namespaces {
		if s.state.Namespaces[i].ID == id {
			s.state.Namespaces[i].MasterTokenHash = h
			if name != "" {
				s.state.Namespaces[i].Name = name
			}
			if maxNodes > 0 {
				s.state.Namespaces[i].MaxNodes = maxNodes
			}
			if maxStreams > 0 {
				s.state.Namespaces[i].MaxStreams = maxStreams
			}
			return s.saveLocked()
		}
	}
	s.state.Namespaces = append(s.state.Namespaces, NamespaceRecord{
		ID:              id,
		Name:            name,
		MasterTokenHash: h,
		MaxNodes:        maxNodes,
		MaxStreams:      maxStreams,
		CreatedAtUnix:   time.Now().Unix(),
	})
	return s.saveLocked()
}

func (s *StateStore) AuthMaster(token string) (NamespaceRecord, bool) {
	if token == "" {
		return NamespaceRecord{}, false
	}
	want := []byte(hashToken(token))
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, ns := range s.state.Namespaces {
		if subtle.ConstantTimeCompare([]byte(ns.MasterTokenHash), want) == 1 {
			return ns, true
		}
	}
	return NamespaceRecord{}, false
}

func (s *StateStore) AuthNode(token string) (NodeRecord, bool) {
	if token == "" {
		return NodeRecord{}, false
	}
	want := []byte(hashToken(token))
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, n := range s.state.Nodes {
		if !n.Revoked && subtle.ConstantTimeCompare([]byte(n.TokenHash), want) == 1 {
			return n, true
		}
	}
	return NodeRecord{}, false
}

func (s *StateStore) CreateJoinToken(namespaceID, label string, ttl time.Duration, maxUses int) (string, int64, error) {
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	if maxUses <= 0 {
		maxUses = 1
	}
	rawTok := proto.RandomToken("spj_", 24)
	exp := time.Now().Add(ttl).Unix()

	s.mu.Lock()
	defer s.mu.Unlock()
	// Prune expired tokens
	now := time.Now().Unix()
	kept := s.state.JoinTokens[:0]
	for _, jt := range s.state.JoinTokens {
		if jt.ExpiresAtUnix > now && jt.UsedCount < jt.MaxUses {
			kept = append(kept, jt)
		}
	}
	s.state.JoinTokens = append(kept, JoinTokenRecord{
		TokenHash:     hashToken(rawTok),
		NamespaceID:   namespaceID,
		Label:         label,
		MaxUses:       maxUses,
		UsedCount:     0,
		ExpiresAtUnix: exp,
		CreatedAtUnix: now,
	})
	if err := s.saveLocked(); err != nil {
		return "", 0, err
	}
	return rawTok, exp, nil
}

// ConsumeJoinAndRegister validates a JoinToken and mints a dedicated NodeRecord + NodeToken.
func (s *StateStore) ConsumeJoinAndRegister(req proto.RegisterNodeRequest) (NodeRecord, string, error) {
	if req.JoinToken == "" {
		return NodeRecord{}, "", errors.New("缺少配对令牌")
	}
	want := []byte(hashToken(req.JoinToken))
	now := time.Now().Unix()

	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, jt := range s.state.JoinTokens {
		if subtle.ConstantTimeCompare([]byte(jt.TokenHash), want) == 1 {
			idx = i
			break
		}
	}
	if idx == -1 {
		return NodeRecord{}, "", errors.New("配对令牌无效或不存在")
	}
	jt := s.state.JoinTokens[idx]
	if jt.ExpiresAtUnix <= now {
		return NodeRecord{}, "", errors.New("配对令牌已过期，请在主控端重新生成")
	}
	if jt.UsedCount >= jt.MaxUses {
		return NodeRecord{}, "", errors.New("配对令牌已达到最大使用次数")
	}

	// Enforce optional namespace node quota
	for _, ns := range s.state.Namespaces {
		if ns.ID == jt.NamespaceID && ns.MaxNodes > 0 {
			activeCount := 0
			for _, n := range s.state.Nodes {
				if n.NamespaceID == jt.NamespaceID && !n.Revoked {
					activeCount++
				}
			}
			if activeCount >= ns.MaxNodes {
				return NodeRecord{}, "", fmt.Errorf("当前空间已达到最大节点数限制（%d）", ns.MaxNodes)
			}
		}
	}

	s.state.JoinTokens[idx].UsedCount++

	name := req.Name
	if name == "" {
		name = jt.Label
	}
	if name == "" {
		name = req.Hostname
	}
	if name == "" {
		name = "unnamed-node"
	}
	sshPort := req.SSHPort
	if sshPort <= 0 {
		sshPort = proto.DefaultSSHPort
	}
	mode := req.Mode
	if mode == "" {
		mode = "cli"
	}

	nodeTok := proto.RandomToken("spn_", 24)
	rec := NodeRecord{
		NodeID:        proto.RandomToken("node-", 6),
		NamespaceID:   jt.NamespaceID,
		Name:          name,
		Hostname:      req.Hostname,
		OSFamily:      req.OSFamily,
		Arch:          req.Arch,
		SSHPort:       sshPort,
		SSHHostKeyPub: req.SSHHostKeyPub,
		Mode:          mode,
		AppVersion:    req.AppVersion,
		TokenHash:     hashToken(nodeTok),
		Revoked:       false,
		CreatedAtUnix: now,
		LastSeenUnix:  now,
	}
	s.state.Nodes = append(s.state.Nodes, rec)
	if err := s.saveLocked(); err != nil {
		return NodeRecord{}, "", err
	}
	return rec, nodeTok, nil
}

func (s *StateStore) UpdateNodeMeta(nodeID, name, hostname, osFamily, arch, mode, appVersion string, sshPort int, sshHostKeyPub string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Nodes {
		if s.state.Nodes[i].NodeID == nodeID {
			if name != "" {
				s.state.Nodes[i].Name = name
			}
			if hostname != "" {
				s.state.Nodes[i].Hostname = hostname
			}
			if osFamily != "" {
				s.state.Nodes[i].OSFamily = osFamily
			}
			if arch != "" {
				s.state.Nodes[i].Arch = arch
			}
			if mode != "" {
				s.state.Nodes[i].Mode = mode
			}
			if appVersion != "" {
				s.state.Nodes[i].AppVersion = appVersion
			}
			if sshPort > 0 {
				s.state.Nodes[i].SSHPort = sshPort
			}
			if sshHostKeyPub != "" {
				s.state.Nodes[i].SSHHostKeyPub = sshHostKeyPub
			}
			s.state.Nodes[i].LastSeenUnix = time.Now().Unix()
			_ = s.saveLocked()
			return
		}
	}
}

func (s *StateStore) TouchNodeSeen(nodeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Nodes {
		if s.state.Nodes[i].NodeID == nodeID {
			s.state.Nodes[i].LastSeenUnix = time.Now().Unix()
			return
		}
	}
}

func (s *StateStore) ListNodes(namespaceID string) []NodeRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]NodeRecord, 0)
	for _, n := range s.state.Nodes {
		if n.NamespaceID == namespaceID && !n.Revoked {
			out = append(out, n)
		}
	}
	return out
}

func (s *StateStore) GetNode(namespaceID, nodeID string) (NodeRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, n := range s.state.Nodes {
		if n.NamespaceID == namespaceID && n.NodeID == nodeID && !n.Revoked {
			return n, true
		}
	}
	return NodeRecord{}, false
}

func (s *StateStore) RevokeNode(namespaceID, nodeID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Nodes {
		if s.state.Nodes[i].NamespaceID == namespaceID && s.state.Nodes[i].NodeID == nodeID && !s.state.Nodes[i].Revoked {
			s.state.Nodes[i].Revoked = true
			_ = s.saveLocked()
			return true
		}
	}
	return false
}
