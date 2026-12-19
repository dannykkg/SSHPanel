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

func legacySPNodeConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "sp-node", "config.json")
}

func LoadConfig(path string, defaultMode string) (NodeConfig, error) {
	cfg := DefaultNodeConfig(defaultMode)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		// One-time lossless adoption from legacy ~/.config/sp-node/config.json when sharing config with Desktop
		if leg := legacySPNodeConfigPath(); leg != "" && leg != path {
			if legRaw, lerr := os.ReadFile(leg); lerr == nil && len(legRaw) > 0 {
				var legCfg NodeConfig
				if json.Unmarshal(legRaw, &legCfg) == nil && legCfg.NodeToken != "" {
					if legCfg.LocalSSHPort <= 0 {
						legCfg.LocalSSHPort = proto.DefaultSSHPort
					}
					if legCfg.Mode == "" {
						legCfg.Mode = defaultMode
					}
					_ = SaveConfig(path, legCfg)
					return legCfg, nil
				}
			}
		}
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if len(raw) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("解析节点配置文件失败: %w", err)
	}
	// If target config exists but is unpaired, adopt an already-paired legacy sp-node config if available
	if cfg.NodeToken == "" {
		if leg := legacySPNodeConfigPath(); leg != "" && leg != path {
			if legRaw, lerr := os.ReadFile(leg); lerr == nil && len(legRaw) > 0 {
				var legCfg NodeConfig
				if json.Unmarshal(legRaw, &legCfg) == nil && legCfg.NodeToken != "" {
					if legCfg.LocalSSHPort <= 0 {
						legCfg.LocalSSHPort = proto.DefaultSSHPort
					}
					if legCfg.Mode == "" {
						legCfg.Mode = defaultMode
					}
					_ = SaveConfig(path, legCfg)
					return legCfg, nil
				}
			}
		}
	}
	if cfg.LocalSSHPort <= 0 {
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

// ProbeLocalSSH checks whether the local SSH server is accepting TCP connections on 127.0.0.1:<port>.
func ProbeLocalSSH(port int) bool {
	if port <= 0 {
		port = proto.DefaultSSHPort
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, 800*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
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
		JoinToken:  strings.TrimSpace(joinToken),
		Name:       name,
		Hostname:   hostname,
		OSFamily:   runtime.GOOS,
		Arch:       runtime.GOARCH,
		SSHPort:    sshPort,
		Mode:       mode,
		AppVersion: proto.Version,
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
		return NodeConfig{}, fmt.Errorf("连接 Relay 注册失败: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		var errObj struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &errObj) == nil && errObj.Error != "" {
			return NodeConfig{}, fmt.Errorf("注册被拒绝: %s", errObj.Error)
		}
		return NodeConfig{}, fmt.Errorf("注册失败（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var res proto.RegisterNodeResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return NodeConfig{}, fmt.Errorf("解析注册响应失败: %w", err)
	}
	if res.NodeID == "" || res.NodeToken == "" {
		return NodeConfig{}, errors.New("Relay 返回的节点凭证不完整")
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
