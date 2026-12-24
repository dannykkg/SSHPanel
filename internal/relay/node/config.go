package node

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/apperr"
	"sshpanel/internal/relay/proto"
	"sshpanel/internal/relay/wsconn"
	"sshpanel/internal/store"
)

// NodeConfig is persisted independently of the master Vault so controlled mode stays online
// even when the Desktop Vault is locked or the main window is closed.
type NodeConfig struct {
	Enabled         bool   `json:"enabled"`
	AutoStart       bool   `json:"autoStart"`
	NodeID          string `json:"nodeId"`
	NamespaceID     string `json:"namespaceId,omitempty"`
	NodeName        string `json:"nodeName"`
	RelayName       string `json:"relayName,omitempty"`
	RelayEndpoint   string `json:"relayEndpoint"`
	CertFingerprint string `json:"certFingerprint,omitempty"`
	NodeToken       string `json:"nodeToken"`
	LocalSSHPort    int    `json:"localSshPort"`
	Mode            string `json:"mode"` // "desktop" | "cli"
	BypassTun       bool   `json:"bypassTun"`
}

func DefaultNodeConfig(mode string) NodeConfig {
	host, _ := os.Hostname()
	if host == "" {
		host = "my-device"
	}
	if mode == "" {
		mode = "desktop"
	}
	return NodeConfig{
		Enabled:      false,
		AutoStart:    true,
		NodeName:     host,
		LocalSSHPort: proto.DefaultSSHPort,
		Mode:         mode,
	}
}

// DefaultSharedConfigPath returns the unified node config path shared by SSHPanel Desktop and sp-node CLI.
// On Linux when running as root (headless systemd daemon), /etc/sp-node/config.json is used.
// On desktop/non-root platforms (macOS, Windows, Linux user), <SSHPanel DataDir>/node_agent.json is shared.
func DefaultSharedConfigPath() string {
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		return "/etc/sp-node/config.json"
	}
	if dir, err := store.DefaultDataDir(); err == nil && dir != "" {
		return filepath.Join(dir, "node_agent.json")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "sp-node", "config.json")
	}
	return "./node_agent.json"
}

func LoadConfig(path string, defaultMode string) (NodeConfig, error) {
	cfg := DefaultNodeConfig(defaultMode)
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	// Reject group/world-writable node config on Unix to prevent local low-privilege tampering.
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0o022 != 0 {
		return cfg, apperr.New("relay.node_config_perm", "node config file permissions are too open ({mode}) and could be tampered with by other local processes; run chmod 600 {path}", "mode", fmt.Sprintf("%04o", fi.Mode().Perm()), "path", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if len(raw) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, apperr.Wrap(err, "relay.node_config_parse_failed", "failed to parse node config file")
	}
	if cfg.LocalSSHPort <= 0 || cfg.LocalSSHPort > 65535 {
		cfg.LocalSSHPort = proto.DefaultSSHPort
	}
	if cfg.Mode == "" {
		cfg.Mode = defaultMode
	}
	if cfg.NodeName == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			cfg.NodeName = h
		}
	}
	return cfg, nil
}

func SaveConfig(path string, cfg NodeConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if cfg.LocalSSHPort <= 0 {
		cfg.LocalSSHPort = proto.DefaultSSHPort
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ProbeLocalSSH checks whether the local SSH server is accepting connections on 127.0.0.1:<port>
// and responds with a valid SSH protocol banner ("SSH-").
func ProbeLocalSSH(port int) bool {
	if port <= 0 || port > 65535 {
		port = proto.DefaultSSHPort
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, 800*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(800 * time.Millisecond))
	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return false
	}
	return string(hdr[:]) == "SSH-"
}

var errCapturedLocalHostKey = errors.New("captured local ssh host key")

// ProbeLocalSSHHostKey performs a read-only SSH KEX probe against 127.0.0.1:<port>
// to retrieve the local sshd's authorized_keys-formatted public host key without authenticating.
func ProbeLocalSSHHostKey(port int) string {
	if port <= 0 || port > 65535 {
		port = proto.DefaultSSHPort
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	rawConn, err := net.DialTimeout("tcp", addr, 1500*time.Millisecond)
	if err != nil {
		return ""
	}
	defer rawConn.Close()
	_ = rawConn.SetDeadline(time.Now().Add(2 * time.Second))

	var captured string
	cfg := &ssh.ClientConfig{
		User: "probe",
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			captured = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
			return errCapturedLocalHostKey
		},
		Timeout: 2 * time.Second,
	}
	c, _, _, err := ssh.NewClientConn(rawConn, addr, cfg)
	if err == nil && c != nil {
		_ = c.Close()
	}
	return captured
}

// RegisterWithBundle exchanges a single-string JoinBundle (spr1....) for a dedicated per-node credential.
func RegisterWithBundle(
	ctx context.Context,
	bundleStr string,
	nodeName string,
	mode string,
	sshPort int,
	bypassTun bool,
	dialFunc wsconn.DialFunc,
) (NodeConfig, error) {
	b, err := proto.DecodeJoinBundle(bundleStr)
	if err != nil {
		return NodeConfig{}, err
	}
	cfg, err := RegisterWithToken(ctx, b.Endpoint, b.CertFingerprint, b.JoinToken, nodeName, mode, sshPort, bypassTun, dialFunc)
	if err != nil {
		return NodeConfig{}, err
	}
	cfg.RelayName = strings.TrimSpace(b.RelayName)
	return cfg, nil
}

func RegisterWithToken(
	ctx context.Context,
	endpoint string,
	certFingerprint string,
	joinToken string,
	nodeName string,
	mode string,
	sshPort int,
	bypassTun bool,
	dialFunc wsconn.DialFunc,
) (NodeConfig, error) {
	normWS, err := wsconn.NormalizeEndpoint(endpoint)
	if err != nil {
		return NodeConfig{}, err
	}
	httpBase, err := wsconn.HTTPBaseURL(normWS)
	if err != nil {
		return NodeConfig{}, err
	}
	if sshPort <= 0 {
		sshPort = proto.DefaultSSHPort
	}
	if mode == "" {
		mode = "cli"
	}
	hostname, _ := os.Hostname()
	name := strings.TrimSpace(nodeName)
	if name == "" {
		name = hostname
	}
	if name == "" {
		name = "node-" + runtime.GOOS
	}

	reqBody := proto.RegisterNodeRequest{
		JoinToken:     strings.TrimSpace(joinToken),
		Name:          name,
		Hostname:      hostname,
		OSFamily:      runtime.GOOS,
		Arch:          runtime.GOARCH,
		SSHPort:       sshPort,
		SSHHostKeyPub: ProbeLocalSSHHostKey(sshPort),
		Mode:          mode,
		AppVersion:    proto.Version,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return NodeConfig{}, err
	}

	httpClient, err := wsconn.NewHTTPClient(wsconn.DialConfig{
		Endpoint:        normWS,
		CertFingerprint: certFingerprint,
		BypassTun:       bypassTun,
		DialFunc:        dialFunc,
	})
	if err != nil {
		return NodeConfig{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, httpBase+"/api/v1/nodes/register", bytes.NewReader(payload))
	if err != nil {
		return NodeConfig{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return NodeConfig{}, apperr.Wrap(err, "relay.register_connect_failed", "failed to connect to Relay for registration")
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		var errObj struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &errObj) == nil && errObj.Error != "" {
			return NodeConfig{}, apperr.New("relay.register_rejected", "registration rejected: {detail}", "detail", errObj.Error)
		}
		return NodeConfig{}, apperr.New("relay.register_failed", "registration failed (HTTP {status}): {detail}", "status", resp.StatusCode, "detail", strings.TrimSpace(string(body)))
	}

	var res proto.RegisterNodeResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return NodeConfig{}, apperr.Wrap(err, "relay.register_bad_response", "failed to parse registration response")
	}
	if res.NodeID == "" || res.NodeToken == "" {
		return NodeConfig{}, apperr.New("relay.register_incomplete", "Relay returned incomplete node credentials")
	}

	return NodeConfig{
		Enabled:         true,
		AutoStart:       true,
		NodeID:          res.NodeID,
		NamespaceID:     res.NamespaceID,
		NodeName:        res.Name,
		RelayEndpoint:   normWS,
		CertFingerprint: certFingerprint,
		NodeToken:       res.NodeToken,
		LocalSSHPort:    sshPort,
		Mode:            mode,
		BypassTun:       bypassTun,
	}, nil
}
