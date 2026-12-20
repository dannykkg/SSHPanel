package proto

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	Version            = "1.0.0"
	JoinBundlePrefix   = "spr1."
	MasterBundlePrefix = "spm1."
	DefaultNamespace   = "default"
	DefaultRelayPort   = 7443
	DefaultSSHPort     = 22
	HeartbeatInterval  = 25 // seconds
)

// Control message types over /ws/node and /ws/control.
const (
	MsgHello        = "hello"
	MsgWelcome      = "welcome"
	MsgHeartbeat    = "heartbeat"
	MsgPing         = "ping"
	MsgPong         = "pong"
	MsgOpenStream   = "open_stream"
	MsgStreamError  = "stream_error"
	MsgKick         = "kick"
	MsgNodeSnapshot = "nodes_snapshot"
	MsgNodeUp       = "node_up"
	MsgNodeDown     = "node_down"
	MsgNodeUpdate   = "node_update"
)

// JoinBundle is a compact single-string pairing payload pasted into Desktop or passed to sp-node.
type JoinBundle struct {
	RelayName       string `json:"rn,omitempty"`
	Endpoint        string `json:"e"`
	CertFingerprint string `json:"f,omitempty"`
	JoinToken       string `json:"t"`
	Namespace       string `json:"ns,omitempty"`
}

func EncodeJoinBundle(b JoinBundle) (string, error) {
	b.Endpoint = strings.TrimSpace(b.Endpoint)
	b.JoinToken = strings.TrimSpace(b.JoinToken)
	if b.Endpoint == "" || b.JoinToken == "" {
		return "", errors.New("join bundle 缺少 endpoint 或 token")
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	return JoinBundlePrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

func DecodeJoinBundle(s string) (JoinBundle, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, JoinBundlePrefix) {
		return JoinBundle{}, errors.New("无效的配对串格式（应以 spr1. 开头）")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, JoinBundlePrefix))
	if err != nil {
		return JoinBundle{}, fmt.Errorf("配对串解码失败: %w", err)
	}
	var b JoinBundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return JoinBundle{}, fmt.Errorf("配对串解析失败: %w", err)
	}
	b.Endpoint = strings.TrimSpace(b.Endpoint)
	b.JoinToken = strings.TrimSpace(b.JoinToken)
	if b.Endpoint == "" || b.JoinToken == "" {
		return JoinBundle{}, errors.New("配对串缺少 Relay 地址或配对令牌")
	}
	return b, nil
}

// MasterBundle is a single-string master connection payload (spm1....) for importing a Relay into another SSHPanel Desktop.
type MasterBundle struct {
	Name            string `json:"n,omitempty"`
	Endpoint        string `json:"e"`
	CertFingerprint string `json:"f,omitempty"`
	MasterToken     string `json:"m"`
	Kind            string `json:"k,omitempty"` // "official" | "self_hosted"
}

func EncodeMasterBundle(b MasterBundle) (string, error) {
	b.Endpoint = strings.TrimSpace(b.Endpoint)
	b.MasterToken = strings.TrimSpace(b.MasterToken)
	if b.Endpoint == "" || b.MasterToken == "" {
		return "", errors.New("主控连接串缺少 Relay 地址或 Master Token")
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	return MasterBundlePrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

func DecodeMasterBundle(s string) (MasterBundle, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, MasterBundlePrefix) {
		return MasterBundle{}, errors.New("无效的主控连接串格式（应以 spm1. 开头）")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, MasterBundlePrefix))
	if err != nil {
		return MasterBundle{}, fmt.Errorf("主控连接串解码失败: %w", err)
	}
	var b MasterBundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return MasterBundle{}, fmt.Errorf("主控连接串解析失败: %w", err)
	}
	b.Endpoint = strings.TrimSpace(b.Endpoint)
	b.MasterToken = strings.TrimSpace(b.MasterToken)
	if b.Endpoint == "" || b.MasterToken == "" {
		return MasterBundle{}, errors.New("主控连接串缺少 Relay 地址或 Master Token")
	}
	return b, nil
}

// NodeInfo represents a registered node visible to controllers in the same namespace.
type NodeInfo struct {
	NodeID        string `json:"nodeId"`
	NamespaceID   string `json:"namespaceId"`
	Name          string `json:"name"`
	Hostname      string `json:"hostname"`
	OSFamily      string `json:"osFamily"` // "linux" | "darwin" | "windows"
	Arch          string `json:"arch"`
	SSHPort       int    `json:"sshPort"`
	SSHReady      bool   `json:"sshReady"`
	SSHHostKeyPub string `json:"sshHostKeyPub,omitempty"`
	AppVersion    string `json:"appVersion"`
	Mode          string `json:"mode"` // "desktop" | "cli"
	Online        bool   `json:"online"`
	RemoteIP      string `json:"remoteIp,omitempty"`
	LastSeenUnix  int64  `json:"lastSeenUnix"`
	ConnectedUnix int64  `json:"connectedUnix,omitempty"`
	ActiveStreams int    `json:"activeStreams"`
}

// ControlMsg is the JSON envelope exchanged on /ws/node and /ws/control.
type ControlMsg struct {
	Type string `json:"type"`

	// Registration / welcome / heartbeat
	NodeID        string `json:"nodeId,omitempty"`
	NamespaceID   string `json:"namespaceId,omitempty"`
	Name          string `json:"name,omitempty"`
	Hostname      string `json:"hostname,omitempty"`
	OSFamily      string `json:"osFamily,omitempty"`
	Arch          string `json:"arch,omitempty"`
	SSHPort       int    `json:"sshPort,omitempty"`
	SSHReady      bool   `json:"sshReady,omitempty"`
	SSHHostKeyPub string `json:"sshHostKeyPub,omitempty"`
	AppVersion    string `json:"appVersion,omitempty"`
	Mode          string `json:"mode,omitempty"`
	ServerVersion string `json:"serverVersion,omitempty"`
	ActiveStreams int    `json:"activeStreams,omitempty"`

	// Stream open / error
	StreamID   string `json:"streamId,omitempty"`
	TargetPort int    `json:"targetPort,omitempty"`
	Code       string `json:"code,omitempty"`
	Message    string `json:"message,omitempty"`
	Reason     string `json:"reason,omitempty"`

	// Master control push payloads
	Node  *NodeInfo  `json:"node,omitempty"`
	Nodes []NodeInfo `json:"nodes,omitempty"`
}

// DialHandshake is the single JSON text frame sent on /ws/dial before binary SSH piping begins.
type DialHandshake struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// RegisterNodeRequest is sent by a new node to exchange a JoinToken for a permanent NodeToken.
type RegisterNodeRequest struct {
	JoinToken  string `json:"joinToken"`
	Name       string `json:"name"`
	Hostname   string `json:"hostname"`
	OSFamily   string `json:"osFamily"`
	Arch       string `json:"arch"`
	SSHPort       int    `json:"sshPort"`
	SSHHostKeyPub string `json:"sshHostKeyPub,omitempty"`
	Mode          string `json:"mode"` // "desktop" | "cli"
	AppVersion string `json:"appVersion"`
}

type RegisterNodeResponse struct {
	NodeID      string `json:"nodeId"`
	NamespaceID string `json:"namespaceId"`
	NodeToken   string `json:"nodeToken"`
	Name        string `json:"name"`
}

type CreateJoinTokenRequest struct {
	Label      string `json:"label,omitempty"`
	TTLMinutes int    `json:"ttlMinutes,omitempty"`
	MaxUses    int    `json:"maxUses,omitempty"`
}

type CreateJoinTokenResponse struct {
	JoinToken       string `json:"joinToken"`
	ExpiresAtUnix   int64  `json:"expiresAtUnix"`
	MaxUses         int    `json:"maxUses"`
	NamespaceID     string `json:"namespaceId"`
	CertFingerprint string `json:"certFingerprint,omitempty"`
	CertPubKeyPin   string `json:"certPubKeyPin,omitempty"`
}

type ServerStatusResponse struct {
	OK              bool   `json:"ok"`
	Version         string `json:"version"`
	NamespaceID     string `json:"namespaceId"`
	OnlineNodes     int    `json:"onlineNodes"`
	TotalNodes      int    `json:"totalNodes"`
	ActiveStreams   int    `json:"activeStreams"`
	UptimeSeconds   int64  `json:"uptimeSeconds"`
	CertFingerprint string `json:"certFingerprint,omitempty"`
	CertPubKeyPin   string `json:"certPubKeyPin,omitempty"`
}

func RandomToken(prefix string, numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
