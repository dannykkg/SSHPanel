package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	relayClient "sshpanel/internal/relay/client"
	relayDeploy "sshpanel/internal/relay/deploy"
	relayNode "sshpanel/internal/relay/node"
	"sshpanel/internal/relay/proto"
	"sshpanel/internal/relay/wsconn"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

type RelayProfileInput struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	Endpoint        string `json:"endpoint"`
	CertFingerprint string `json:"certFingerprint,omitempty"`
	ManagedHostID   string `json:"managedHostId,omitempty"`
	ListenPort      int    `json:"listenPort,omitempty"`
	BypassTun       bool   `json:"bypassTun"`
	Enabled         bool   `json:"enabled"`
	MasterToken     string `json:"masterToken,omitempty"`
}

type LocalNodeSetupResult struct {
	Config relayNode.NodeConfig  `json:"config"`
	Status relayNode.AgentStatus `json:"status"`
}

type LocalSSHGuide struct {
	OSFamily    string `json:"osFamily"`
	Port        int    `json:"port"`
	Ready       bool   `json:"ready"`
	Title       string `json:"title"`
	Description string `json:"description"`
	CommandHint string `json:"commandHint,omitempty"`
}

func (a *App) nodeConfigPath() string {
	return filepath.Join(a.store.DataDir(), "node_agent.json")
}

// --- Master-side Relay Management ---

func (a *App) ListRelays() ([]store.RelayProfile, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	return a.store.ListRelays(), nil
}

func (a *App) ListRelayRuntimeStates() ([]relayClient.RelayRuntimeState, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	if a.relayMgr == nil {
		return []relayClient.RelayRuntimeState{}, nil
	}
	return a.relayMgr.ListRuntimeStates(), nil
}

func (a *App) TestRelayConnection(endpoint, certFingerprint, masterToken string, bypassTun bool) (proto.ServerStatusResponse, error) {
	return a.TestRelayConnectionByID("", endpoint, certFingerprint, masterToken, bypassTun)
}

func (a *App) TestRelayConnectionByID(relayID, endpoint, certFingerprint, masterToken string, bypassTun bool) (proto.ServerStatusResponse, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return proto.ServerStatusResponse{}, err
	}
	tok := strings.TrimSpace(masterToken)
	if tok == "" && strings.TrimSpace(relayID) != "" {
		sec, err := a.vault.GetRelaySecretCopy(strings.TrimSpace(relayID))
		if err != nil {
			return proto.ServerStatusResponse{}, err
		}
		tok = string(sec.MasterToken)
		sec.Zero()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return a.relayMgr.CheckRelayStatus(ctx, endpoint, certFingerprint, tok, bypassTun)
}

func (a *App) SaveRelayProfile(in RelayProfileInput) (store.RelayProfile, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.RelayProfile{}, err
	}
	normEndpoint, err := wsconn.NormalizeEndpoint(in.Endpoint)
	if err != nil {
		return store.RelayProfile{}, err
	}
	isNew := in.ID == ""
	if isNew && strings.TrimSpace(in.MasterToken) == "" {
		return store.RelayProfile{}, apperr.New("app.relay_master_token_required", "a Master Token is required for a new relay server")
	}

	saved, err := a.store.SaveRelay(store.RelayProfile{
		ID:              in.ID,
		Name:            in.Name,
		Kind:            in.Kind,
		Endpoint:        normEndpoint,
		CertFingerprint: strings.TrimSpace(in.CertFingerprint),
		ManagedHostID:   in.ManagedHostID,
		ListenPort:      in.ListenPort,
		BypassTun:       in.BypassTun,
		Enabled:         in.Enabled,
	})
	if err != nil {
		return store.RelayProfile{}, err
	}

	if tok := strings.TrimSpace(in.MasterToken); tok != "" {
		b := []byte(tok)
		defer clear(b)
		if err := a.vault.SetRelaySecret(saved.ID, &vault.RelaySecret{MasterToken: b}); err != nil {
			return store.RelayProfile{}, err
		}
	}

	if a.relayMgr != nil {
		a.relayMgr.RestartSubscription(saved.ID)
	}
	return saved, nil
}

func (a *App) DeleteRelayProfile(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	if err := a.store.DeleteRelay(id); err != nil {
		return err
	}
	_ = a.vault.DeleteRelaySecret(id)
	if a.relayMgr != nil {
		a.relayMgr.SyncSubscriptions()
	}
	return nil
}

func (a *App) RefreshRelayNodes(relayID string) ([]proto.NodeInfo, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return a.relayMgr.FetchNodes(ctx, relayID)
}

func (a *App) CreateRelayJoinBundle(relayID, label string, ttlMinutes, maxUses int) (relayClient.JoinBundleResult, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return relayClient.JoinBundleResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return a.relayMgr.CreateJoinBundle(ctx, relayID, label, ttlMinutes, maxUses)
}

// ExportRelayMasterBundle exports a single-string spm1... bundle so another SSHPanel Desktop can connect as Master.
func (a *App) ExportRelayMasterBundle(relayID string) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	rp, ok := a.store.GetRelay(relayID)
	if !ok {
		return "", apperr.New("app.relay_not_found", "relay configuration not found")
	}
	sec, err := a.vault.GetRelaySecretCopy(relayID)
	if err != nil {
		return "", err
	}
	defer sec.Zero()
	return proto.EncodeMasterBundle(proto.MasterBundle{
		Name:            rp.Name,
		Endpoint:        rp.Endpoint,
		CertFingerprint: rp.CertFingerprint,
		MasterToken:     string(sec.MasterToken),
		Kind:            rp.Kind,
	})
}

// DecodeRelayMasterBundle decodes a pasted spm1... bundle to prefill the Add Relay form.
func (a *App) DecodeRelayMasterBundle(bundle string) (RelayProfileInput, error) {
	b, err := proto.DecodeMasterBundle(bundle)
	if err != nil {
		return RelayProfileInput{}, err
	}
	kind := b.Kind
	if kind != "official" && kind != "self_hosted" {
		kind = "self_hosted"
	}
	name := b.Name
	if name == "" {
		name = i18n.T("app.relay.imported_name")
	}
	return RelayProfileInput{
		Name:            name,
		Kind:            kind,
		Endpoint:        b.Endpoint,
		CertFingerprint: b.CertFingerprint,
		MasterToken:     b.MasterToken,
		Enabled:         true,
	}, nil
}

func (a *App) RevokeRelayNode(relayID, nodeID string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return a.relayMgr.RevokeNode(ctx, relayID, nodeID)
}

// DeploySelfHostedRelay deploys sp-relay onto an existing managed Linux host and automatically saves the RelayProfile.
func (a *App) DeploySelfHostedRelay(req relayDeploy.DeployRequest) (store.RelayProfile, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.RelayProfile{}, err
	}
	meta, ok := a.store.GetHost(req.HostID)
	if !ok {
		return store.RelayProfile{}, apperr.New("app.host_id_not_found", "host {id} not found", "id", req.HostID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	res, err := relayDeploy.DeploySelfHostedRelay(ctx, a.pool, meta, req)
	if err != nil {
		return store.RelayProfile{}, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = meta.Name + " · Relay"
	}
	return a.SaveRelayProfile(RelayProfileInput{
		Name:            name,
		Kind:            "self_hosted",
		Endpoint:        res.Endpoint,
		CertFingerprint: res.CertFingerprint,
		ManagedHostID:   meta.ID,
		ListenPort:      res.ListenPort,
		BypassTun:       meta.BypassTun,
		Enabled:         true,
		MasterToken:     res.MasterToken,
	})
}

func (a *App) ManageRemoteRelay(relayID, action string) (relayDeploy.RemoteRelayStatus, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return relayDeploy.RemoteRelayStatus{}, err
	}
	rp, ok := a.store.GetRelay(relayID)
	if !ok {
		return relayDeploy.RemoteRelayStatus{}, apperr.New("app.relay_not_found", "relay configuration not found")
	}
	if rp.ManagedHostID == "" {
		return relayDeploy.RemoteRelayStatus{}, apperr.New("app.relay_no_managed_host", "this relay is not linked to a managed public host, so it cannot be operated remotely")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := relayDeploy.ManageRemoteRelay(ctx, a.pool, rp.ManagedHostID, action)
	if err != nil {
		return relayDeploy.RemoteRelayStatus{}, err
	}
	if action == "uninstall" {
		_ = a.DeleteRelayProfile(relayID)
	} else if action == "restart" && a.relayMgr != nil {
		a.relayMgr.RestartSubscription(relayID)
	}
	return st, nil
}

// --- Desktop Controlled Node Mode (Independent of Master Vault) ---

func (a *App) GetLocalNodeState() (LocalNodeSetupResult, error) {
	cfg, err := relayNode.LoadConfig(a.nodeConfigPath(), "desktop")
	if err != nil {
		return LocalNodeSetupResult{}, err
	}
	// Never expose raw NodeToken to frontend JS
	safeCfg := cfg
	if safeCfg.NodeToken != "" {
		safeCfg.NodeToken = "configured"
	}
	st := a.nodeAgent.Status()
	if st.NodeID == "" && cfg.NodeID != "" {
		st.NodeID = cfg.NodeID
		st.NamespaceID = cfg.NamespaceID
		st.NodeName = cfg.NodeName
		st.RelayEndpoint = cfg.RelayEndpoint
		st.LocalSSHPort = cfg.LocalSSHPort
	}
	return LocalNodeSetupResult{
		Config: safeCfg,
		Status: st,
	}, nil
}

func (a *App) PairLocalNodeWithBundle(bundleStr, nodeName string, localSSHPort int, bypassTun bool) (LocalNodeSetupResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cfg, err := relayNode.RegisterWithBundle(ctx, bundleStr, nodeName, "desktop", localSSHPort, bypassTun, a.netDialFunc())
	if err != nil {
		return LocalNodeSetupResult{}, err
	}
	if err := relayNode.SaveConfig(a.nodeConfigPath(), cfg); err != nil {
		return LocalNodeSetupResult{}, err
	}
	if err := a.nodeAgent.Start(cfg); err != nil && !errors.Is(err, relayNode.ErrAlreadyRunning) {
		return LocalNodeSetupResult{}, err
	}
	return a.GetLocalNodeState()
}

// PairLocalNodeWithRelay lets a Desktop user join one of their own configured Relays in a single click without copying a bundle.
func (a *App) PairLocalNodeWithRelay(relayID, nodeName string, localSSHPort int) (LocalNodeSetupResult, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return LocalNodeSetupResult{}, err
	}
	rp, ok := a.store.GetRelay(relayID)
	if !ok {
		return LocalNodeSetupResult{}, apperr.New("app.selected_relay_not_found", "the selected relay was not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	jb, err := a.relayMgr.CreateJoinBundle(ctx, relayID, nodeName, 10, 1)
	if err != nil {
		return LocalNodeSetupResult{}, err
	}
	return a.PairLocalNodeWithBundle(jb.Bundle, nodeName, localSSHPort, rp.BypassTun)
}

func (a *App) SetLocalNodeEnabled(enabled bool) (LocalNodeSetupResult, error) {
	cfg, err := relayNode.LoadConfig(a.nodeConfigPath(), "desktop")
	if err != nil {
		return LocalNodeSetupResult{}, err
	}
	cfg.Enabled = enabled
	if enabled {
		if cfg.RelayEndpoint == "" || cfg.NodeToken == "" {
			return LocalNodeSetupResult{}, apperr.New("app.local_node_not_paired", "this machine is not paired with a relay yet; paste a pairing string or choose a relay to pair first")
		}
		if err := relayNode.SaveConfig(a.nodeConfigPath(), cfg); err != nil {
			return LocalNodeSetupResult{}, err
		}
		if err := a.nodeAgent.Start(cfg); err != nil && !errors.Is(err, relayNode.ErrAlreadyRunning) {
			return LocalNodeSetupResult{}, err
		}
	} else {
		a.nodeAgent.Stop()
		if err := relayNode.SaveConfig(a.nodeConfigPath(), cfg); err != nil {
			return LocalNodeSetupResult{}, err
		}
	}
	return a.GetLocalNodeState()
}

func (a *App) UpdateLocalNodeSettings(nodeName string, localSSHPort int, autoStart, bypassTun bool) (LocalNodeSetupResult, error) {
	cfg, err := relayNode.LoadConfig(a.nodeConfigPath(), "desktop")
	if err != nil {
		return LocalNodeSetupResult{}, err
	}
	if strings.TrimSpace(nodeName) != "" {
		cfg.NodeName = strings.TrimSpace(nodeName)
	}
	if localSSHPort > 0 {
		cfg.LocalSSHPort = localSSHPort
	}
	cfg.AutoStart = autoStart
	cfg.BypassTun = bypassTun
	if err := relayNode.SaveConfig(a.nodeConfigPath(), cfg); err != nil {
		return LocalNodeSetupResult{}, err
	}
	if cfg.Enabled && cfg.NodeToken != "" {
		_ = a.nodeAgent.Start(cfg)
	}
	return a.GetLocalNodeState()
}

func (a *App) UnpairLocalNode() (LocalNodeSetupResult, error) {
	a.nodeAgent.Stop()
	cfg := relayNode.DefaultNodeConfig("desktop")
	if err := relayNode.SaveConfig(a.nodeConfigPath(), cfg); err != nil {
		return LocalNodeSetupResult{}, err
	}
	return a.GetLocalNodeState()
}

func (a *App) GetLocalSSHGuide(port int) LocalSSHGuide {
	if port <= 0 {
		port = proto.DefaultSSHPort
	}
	ready := relayNode.ProbeLocalSSH(port)
	guide := LocalSSHGuide{
		OSFamily: runtime.GOOS,
		Port:     port,
		Ready:    ready,
	}
	switch runtime.GOOS {
	case "darwin":
		guide.Title = i18n.T("app.ssh_guide.darwin_title")
		if ready {
			guide.Description = i18n.T("app.ssh_guide.darwin_ready", "port", port)
		} else {
			guide.Description = i18n.T("app.ssh_guide.darwin_setup")
			guide.CommandHint = "open x-apple.systempreferences:com.apple.Sharing-Settings.extension"
		}
	case "windows":
		guide.Title = "Windows OpenSSH Server"
		if ready {
			guide.Description = i18n.T("app.ssh_guide.windows_ready", "port", port)
		} else {
			guide.Description = i18n.T("app.ssh_guide.windows_setup")
			guide.CommandHint = "Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0; Start-Service sshd; Set-Service -Name sshd -StartupType Automatic"
		}
	default:
		guide.Title = "Linux OpenSSH Server"
		if ready {
			guide.Description = i18n.T("app.ssh_guide.linux_ready", "port", port)
		} else {
			guide.Description = i18n.T("app.ssh_guide.linux_setup")
			guide.CommandHint = "sudo systemctl enable --now ssh || sudo systemctl enable --now sshd"
		}
	}
	return guide
}

func (a *App) OpenLocalSSHSettings() error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "x-apple.systempreferences:com.apple.Sharing-Settings.extension").Start()
	case "windows":
		cmd := exec.Command("cmd", "/c", "start", "", "ms-settings:optionalfeatures")
		hideConsoleWindow(cmd)
		return cmd.Start()
	default:
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "relay:toast", i18n.T("app.ssh_guide.linux_toast"))
		}
		return nil
	}
}
