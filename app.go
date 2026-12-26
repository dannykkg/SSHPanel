package main

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshpanel/internal/agentvault"
	"sshpanel/internal/apperr"
	"sshpanel/internal/biometric"
	"sshpanel/internal/dbclient"
	"sshpanel/internal/i18n"
	"sshpanel/internal/localmon"
	"sshpanel/internal/netdial"
	relayClient "sshpanel/internal/relay/client"
	relayNode "sshpanel/internal/relay/node"
	"sshpanel/internal/services"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

type HostSecretInput struct {
	Password      string `json:"password,omitempty"`
	PrivateKeyPEM string `json:"privateKeyPem,omitempty"`
	Passphrase    string `json:"passphrase,omitempty"`
}

type GitCredSecretInput struct {
	PrivateKeyPEM string `json:"privateKeyPem,omitempty"`
	Passphrase    string `json:"passphrase,omitempty"`
	Token         string `json:"token,omitempty"`
}

type StreamBufferSnapshot struct {
	Lines  []string `json:"lines"`
	Done   bool     `json:"done"`
	ErrMsg string   `json:"errMsg,omitempty"`
}

type TerminalBufferSnapshot struct {
	Chunks []string `json:"chunks"`
	Exited bool     `json:"exited"`
}

type streamEventBuf struct {
	subscribed bool
	lines      []string
	done       bool
	errMsg     string
}

type termEventBuf struct {
	subscribed bool
	chunks     []string
	exited     bool
}

type App struct {
	ctx                context.Context
	store              *store.Store
	vault              *vault.Vault
	pool               *sshpool.Pool
	relayMgr           *relayClient.Manager
	nodeAgent          *relayNode.Agent
	dbMgr              *dbclient.Manager
	localMon           *localmon.Collector
	agentSrv           *agentvault.Server
	tray               *sysTray
	forceQuit          atomic.Bool
	trayNotified       atomic.Bool
	refreshing         atomic.Bool
	refreshPending     atomic.Bool
	skipConfirmMu      sync.Mutex
	skipConfirmUntil   map[string]time.Time
	transfersMu        sync.Mutex
	transfers          map[string]context.CancelFunc
	eventBufMu         sync.Mutex
	streamBufs         map[string]*streamEventBuf
	termBufs           map[string]*termEventBuf
	onTerminalEmit     func(id, b64 string)
	onTerminalExitEmit func(id string)
	onStreamEmit       func(id string, lines []string)
	onStreamDoneEmit   func(id, errMsg string)
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	st, err := store.NewStore("")
	if err != nil {
		panic(err)
	}
	a.store = st
	settings := st.GetSettings()
	if settings.Language != "" {
		i18n.SetLang(settings.Language)
	}

	v := vault.NewVault(st.DataDir(), settings.AutoLockMinutes)
	st.BindSecureBackend(v)
	a.vault = v
	a.pool = sshpool.NewPool(st, v)
	a.relayMgr = relayClient.NewManager(st, v, netdial.DialContext)
	a.relayMgr.SetOnStateChange(func(state relayClient.RelayRuntimeState) {
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "relay:state", state)
		}
	})
	a.pool.SetRelayDialer(a.relayMgr)

	a.tray = startSysTray(appIcon, trayHooks{
		OnShow: a.showMainWindow,
		OnQuit: a.requestQuit,
	})

	a.nodeAgent = relayNode.NewAgentWithLock(netdial.DialContext, relayNode.LockPathForConfig(a.nodeConfigPath()))
	a.nodeAgent.SetOnStatusChange(func(st relayNode.AgentStatus) {
		a.updateTrayStatus(st)
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "relay:node:status", st)
		}
	})
	if ncfg, nerr := relayNode.LoadConfig(a.nodeConfigPath(), "desktop"); nerr == nil && ncfg.Enabled && ncfg.AutoStart && ncfg.NodeToken != "" {
		_ = a.nodeAgent.Start(ncfg)
	}
	a.updateTrayStatus(a.nodeAgent.Status())

	a.dbMgr = dbclient.NewManager(st, v, a.pool)
	a.localMon = localmon.NewCollector()

	v.OnLock(func(reason string) {
		a.cancelAllTransfers()
		st.ClearSensitiveInMemory()
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "vault:locked", reason)
		}
	})

	srv, err := agentvault.NewServer("", st, v, a.pool)
	if err == nil {
		srv.SetOnLog(func(entry agentvault.AgentLog) {
			if a.ctx != nil {
				wailsRuntime.EventsEmit(a.ctx, "agent:log", entry)
			}
		})
		srv.SetApprovalHandlers(
			func(req agentvault.ApprovalRequest) {
				if a.ctx != nil {
					wailsRuntime.EventsEmit(a.ctx, "agent:approval:request", req)
					wailsRuntime.WindowUnminimise(a.ctx)
					wailsRuntime.WindowShow(a.ctx)
				}
			},
			func(id string) {
				if a.ctx != nil {
					wailsRuntime.EventsEmit(a.ctx, "agent:approval:resolved", id)
				}
			},
			func(hostIDs []string) {
				if a.ctx != nil {
					wailsRuntime.EventsEmit(a.ctx, "agent:approvals:changed", hostIDs)
				}
			},
		)
		_ = srv.Start()
		a.agentSrv = srv
	}
}

func (a *App) netDialFunc() func(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error) {
	return netdial.DialContext
}

func (a *App) showMainWindow() {
	if a.ctx == nil {
		return
	}
	if runtime.GOOS == "darwin" {
		wailsRuntime.Show(a.ctx) // undo NSApp hide from beforeClose
	}
	wailsRuntime.WindowUnminimise(a.ctx)
	wailsRuntime.WindowShow(a.ctx)
}

func (a *App) requestQuit() {
	a.forceQuit.Store(true)
	if a.ctx != nil {
		wailsRuntime.Quit(a.ctx)
	}
}

func (a *App) updateTrayStatus(st relayNode.AgentStatus) {
	if a.tray == nil {
		return
	}
	tooltip, menuLabel := trayStatusText(st)
	a.tray.UpdateStatus(tooltip, menuLabel)
}

func (a *App) shouldHideOnClose(goos string, trayActive bool, nodeRunning bool, nodeState string) bool {
	return a.shouldHideOnCloseWith(goos, trayActive, nodeRunning, nodeState, false)
}

// shouldHideOnCloseWith decides whether closing the window hides the app instead
// of quitting: when the user enabled "close to tray", or while the local Relay
// node runs in-process.
func (a *App) shouldHideOnCloseWith(goos string, trayActive bool, nodeRunning bool, nodeState string, closeToTray bool) bool {
	if a.forceQuit.Load() {
		return false
	}
	keepRunning := closeToTray || (nodeRunning && nodeState != "external")
	if !keepRunning {
		return false
	}
	// macOS hides the whole app (NSApp hide), which the Dock icon restores, and the
	// app menu's Quit (Cmd+Q) sets forceQuit. Elsewhere the only way back to a hidden
	// window is the tray, so without a working tray we must not leave a ghost process.
	if goos == "darwin" {
		return true
	}
	return trayActive
}

func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	a.saveWindowGeometry()
	var st relayNode.AgentStatus
	if a.nodeAgent != nil {
		st = a.nodeAgent.Status()
	}
	trayActive := a.tray != nil && a.tray.Active()
	closeToTray := a.store != nil && a.store.GetSettings().CloseToTray
	if a.shouldHideOnCloseWith(runtime.GOOS, trayActive, st.Running, st.State, closeToTray) {
		if runtime.GOOS == "darwin" {
			// Dock "Quit" also lands here. If the app is already hidden, the user
			// is asking for the second time: really quit.
			if macAppIsHidden() {
				return false
			}
			wailsRuntime.Hide(ctx)
			return true
		}
		wailsRuntime.WindowHide(ctx)
		if a.tray != nil && a.trayNotified.CompareAndSwap(false, true) {
			a.tray.Notify(
				i18n.T("app.tray.minimized_title"),
				i18n.T("app.tray.minimized_body"),
			)
		}
		return true
	}
	return false
}

func (a *App) shutdown(ctx context.Context) {
	if a.tray != nil {
		a.tray.Stop()
	}
	a.cancelAllTransfers()
	if a.nodeAgent != nil {
		a.nodeAgent.Stop()
	}
	if a.relayMgr != nil {
		a.relayMgr.StopAll()
	}
	if a.agentSrv != nil {
		a.agentSrv.Stop()
	}
	if a.dbMgr != nil {
		a.dbMgr.Shutdown()
	}
	if a.pool != nil {
		a.pool.CloseAll()
	}
	if a.vault != nil {
		a.vault.Close()
	}
}

// --- Vault & Local Net ---

func (a *App) GetVaultState() string {
	return a.vault.State()
}

func (a *App) InitVault(masterPwd string) error {
	b := []byte(masterPwd)
	defer clear(b)
	if err := a.vault.Init(b); err != nil {
		return err
	}
	if err := a.store.SyncOnUnlock(); err != nil {
		a.vault.Lock("sync_error")
		return err
	}
	_, _ = a.store.EnsureLocalHost()
	a.vault.SetAutoLockMinutes(a.store.GetSettings().AutoLockMinutes)
	if a.relayMgr != nil {
		a.relayMgr.SyncSubscriptions()
	}
	return nil
}

func (a *App) UnlockVault(masterPwd string) error {
	b := []byte(masterPwd)
	defer clear(b)
	if err := a.vault.Unlock(b); err != nil {
		return err
	}
	if err := a.store.SyncOnUnlock(); err != nil {
		a.vault.Lock("sync_error")
		return err
	}
	_, _ = a.store.EnsureLocalHost()
	a.vault.SetAutoLockMinutes(a.store.GetSettings().AutoLockMinutes)
	if a.relayMgr != nil {
		a.relayMgr.SyncSubscriptions()
	}
	return nil
}

func (a *App) LockVault() {
	a.vault.Lock("manual")
}

func (a *App) ChangeMasterPassword(oldPwd, newPwd string) error {
	ob, nb := []byte(oldPwd), []byte(newPwd)
	defer clear(ob)
	defer clear(nb)
	if err := a.vault.ChangeMasterPassword(ob, nb); err != nil {
		return err
	}
	// Keep Touch ID in sync with the new password, or drop it if that fails.
	if biometric.GetStatus(a.store.DataDir()).Enrolled {
		if biometric.Enroll(a.store.DataDir(), nb) != nil {
			biometric.Remove(a.store.DataDir())
		}
	}
	return nil
}

func (a *App) TouchActivity() {
	a.vault.TouchActivity()
}

func (a *App) GetLocalNetStatus() netdial.LocalNetStatus {
	return netdial.DetectLocalNetStatus()
}

func (a *App) GetSettings() store.Settings {
	return a.store.GetSettings()
}

func (a *App) SaveSettings(cfg store.Settings) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	if err := a.store.SaveSettings(cfg); err != nil {
		return err
	}
	a.vault.SetAutoLockMinutes(cfg.AutoLockMinutes)
	return nil
}

// SetLanguage stores the UI language preference ("" = follow system, "zh-CN", "en").
// It is allowed while the vault is locked so the lock screen can switch language.
func (a *App) SetLanguage(pref string) error {
	switch pref {
	case "", i18n.ZH, i18n.EN:
	default:
		return apperr.New("settings.invalid_language", "unsupported language: {lang}", "lang", pref)
	}
	return a.store.SetLanguage(pref, a.vault.State() == vault.StateUnlocked)
}

// SetUILanguage tells the backend which language the frontend is showing, so tray
// menus, native dialogs and notifications match. It is not persisted.
func (a *App) SetUILanguage(lang string) {
	i18n.SetLang(lang)
	if a.nodeAgent != nil {
		a.updateTrayStatus(a.nodeAgent.Status())
	}
}

// --- Git Credentials ---

func (a *App) ListGitCreds() []store.GitCredMeta {
	return a.store.ListGitCredMetas()
}

func (a *App) SaveGitCred(meta store.GitCredMeta, secInput GitCredSecretInput) (store.GitCredMeta, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.GitCredMeta{}, err
	}
	saved, err := a.store.SaveGitCredMeta(meta)
	if err != nil {
		return store.GitCredMeta{}, err
	}
	if secInput.PrivateKeyPEM != "" || secInput.Token != "" {
		gs := &vault.GitSecret{
			ID:            saved.ID,
			Kind:          saved.Kind,
			PrivateKeyPEM: []byte(secInput.PrivateKeyPEM),
			Passphrase:    []byte(secInput.Passphrase),
			Token:         []byte(secInput.Token),
			Username:      saved.Username,
		}
		defer gs.Zero()
		if err := a.vault.SetGitSecret(gs); err != nil {
			return store.GitCredMeta{}, err
		}
	}
	return saved, nil
}

func (a *App) DeleteGitCred(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	_ = a.vault.DeleteGitSecret(id)
	return a.store.DeleteGitCredMeta(id)
}

// --- Hosts, Groups, Workbench ---

func (a *App) ListHosts() []store.HostMeta {
	hosts := a.store.ListHosts()
	// The built-in local host keeps whatever default name it was created with; show it
	// in the current UI language unless the user renamed it.
	for i := range hosts {
		if hosts[i].IsLocal && (hosts[i].Name == i18n.TL(i18n.ZH, "store.local_host_name") || hosts[i].Name == i18n.TL(i18n.EN, "store.local_host_name")) {
			hosts[i].Name = i18n.T("store.local_host_name")
		}
	}
	return hosts
}

func (a *App) TestAndFetchHostKey(meta store.HostMeta, secInput HostSecretInput) (sshpool.TestConnectResult, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return sshpool.TestConnectResult{}, err
	}
	if meta.IsLocal || store.IsLocalHostID(meta.ID) {
		return sshpool.TestConnectResult{
			OSName:    meta.OSName,
			LatencyMs: 0,
		}, nil
	}
	var sec *vault.HostSecret
	if secInput.Password == "" && secInput.PrivateKeyPEM == "" && meta.ID != "" {
		var err error
		sec, err = a.vault.GetHostSecretCopy(meta.ID)
		if err != nil {
			return sshpool.TestConnectResult{}, err
		}
	} else {
		sec = &vault.HostSecret{
			Password:      []byte(secInput.Password),
			PrivateKeyPEM: []byte(secInput.PrivateKeyPEM),
			Passphrase:    []byte(secInput.Passphrase),
		}
	}
	defer sec.Zero()

	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	return a.pool.TestAndFetchHostKey(ctx, meta, sec)
}

func (a *App) SaveHost(meta store.HostMeta, secInput HostSecretInput) (store.HostMeta, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.HostMeta{}, err
	}
	if err := a.validateHostSecretInput(meta, secInput); err != nil {
		return store.HostMeta{}, err
	}
	saved, err := a.store.SaveHost(meta)
	if err != nil {
		return store.HostMeta{}, err
	}
	if secInput.Password != "" || secInput.PrivateKeyPEM != "" {
		hs := &vault.HostSecret{
			Password:      []byte(secInput.Password),
			PrivateKeyPEM: []byte(secInput.PrivateKeyPEM),
			Passphrase:    []byte(secInput.Passphrase),
		}
		defer hs.Zero()
		if err := a.vault.SetHostSecret(saved.ID, hs); err != nil {
			return store.HostMeta{}, err
		}
	}
	// Reset existing pooled connection so updated host config/TUN/auth takes effect immediately
	a.pool.CloseHost(saved.ID)
	return saved, nil
}

// validateHostSecretInput makes sure a remote host has the credential its auth type
// needs: a new password/key in the form, or one already stored in the Vault.
func (a *App) validateHostSecretInput(meta store.HostMeta, in HostSecretInput) error {
	if meta.IsLocal || store.IsLocalHostID(meta.ID) {
		return nil
	}
	if in.PrivateKeyPEM != "" {
		if _, _, err := sshpool.ParsePrivateKey([]byte(in.PrivateKeyPEM), []byte(in.Passphrase)); err != nil {
			return apperr.Wrap(err, "app.private_key_invalid", "the private key cannot be read (wrong format or passphrase)")
		}
	}
	needKey := meta.AuthType != "password"
	if needKey && in.PrivateKeyPEM != "" || !needKey && in.Password != "" {
		return nil
	}
	if meta.ID != "" {
		if sec, err := a.vault.GetHostSecretCopy(meta.ID); err == nil && sec != nil {
			ok := needKey && len(sec.PrivateKeyPEM) > 0 || !needKey && len(sec.Password) > 0
			sec.Zero()
			if ok {
				return nil
			}
		}
	}
	if needKey {
		return apperr.New("app.private_key_required", "a private key is required for key authentication")
	}
	return apperr.New("app.password_required", "a password is required for password authentication")
}

// ResetHostKey forgets the stored SSH host key of a host (after a reinstall or an
// address change) so the next connection trusts the server again on first use.
func (a *App) ResetHostKey(id string) (store.HostMeta, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.HostMeta{}, err
	}
	if store.IsLocalHostID(id) {
		return store.HostMeta{}, apperr.New("app.local_host_no_host_key", "the local node has no SSH host key")
	}
	if err := a.store.UpdateHostKeyPub(id, ""); err != nil {
		return store.HostMeta{}, apperr.New("app.host_not_found", "host not found")
	}
	a.pool.CloseHost(id)
	meta, _ := a.store.GetHost(id)
	return meta, nil
}

func (a *App) DeleteHost(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	if store.IsLocalHostID(id) {
		return apperr.New("app.local_host_undeletable", "the built-in local node cannot be deleted")
	}
	for _, c := range a.store.ListDBConns(id) {
		a.dbMgr.CloseConn(c.ID)
		_ = a.vault.DeleteDBSecret(c.ID)
	}
	a.pool.CloseHost(id)
	_ = a.vault.DeleteHostSecret(id)
	return a.store.DeleteHost(id)
}

func (a *App) ToggleHostBypassTun(id string) (store.HostMeta, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.HostMeta{}, err
	}
	if store.IsLocalHostID(id) {
		return store.HostMeta{}, apperr.New("app.local_host_no_bypass_tun", "the local node does not need to bypass TUN")
	}
	meta, ok := a.store.GetHost(id)
	if !ok {
		return store.HostMeta{}, apperr.New("app.host_not_found", "host not found")
	}
	meta.BypassTun = !meta.BypassTun
	saved, err := a.store.SaveHost(meta)
	if err != nil {
		return store.HostMeta{}, err
	}
	a.pool.CloseHost(id)
	return saved, nil
}

func (a *App) UpdateHostBookmarks(hostID string, bookmarks []string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	return a.store.UpdateHostBookmarks(hostID, bookmarks)
}

func (a *App) UpdateHostNginxDir(hostID, nginxDir string) (store.HostMeta, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.HostMeta{}, err
	}
	return a.store.UpdateHostNginxDir(hostID, strings.TrimSpace(nginxDir))
}

func (a *App) OpenExternalURL(rawURL string) error {
	u := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return apperr.New("app.url_scheme_unsupported", "only http:// or https:// URLs are supported")
	}
	if a.ctx != nil {
		wailsRuntime.BrowserOpenURL(a.ctx, u)
	}
	return nil
}

func (a *App) CollectHostMetrics(hostID string) sshpool.HostMetrics {
	if err := a.vault.RequireUnlocked(); err != nil {
		return sshpool.HostMetrics{HostID: hostID, Error: err.Error(), ErrorInfo: apperr.ToPayload(err)}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	m := a.pool.CollectMetrics(ctx, hostID)
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "host:metrics", m)
	}
	return m
}

func (a *App) ListGroups() []store.ServiceGroup {
	return a.store.ListGroups()
}

func (a *App) SaveGroup(g store.ServiceGroup) (store.ServiceGroup, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.ServiceGroup{}, err
	}
	return a.store.SaveGroup(g)
}

func (a *App) DeleteGroup(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	return a.store.DeleteGroup(id)
}

func (a *App) ListHostGroups() []store.HostGroup {
	return a.store.ListHostGroups()
}

func (a *App) SaveHostGroup(g store.HostGroup) (store.HostGroup, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.HostGroup{}, err
	}
	return a.store.SaveHostGroup(g)
}

func (a *App) DeleteHostGroup(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	return a.store.DeleteHostGroup(id)
}

func (a *App) ListRecent() []store.RecentItem {
	if a.vault.RequireUnlocked() != nil {
		return []store.RecentItem{}
	}
	return a.store.ListRecent()
}

// TouchRecent records that the user opened a host or used a service card.
func (a *App) TouchRecent(kind, id string) ([]store.RecentItem, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	return a.store.TouchRecent(kind, id, time.Now().Unix())
}

// SetHostGroup only changes sidebar grouping, so the pooled SSH connection is kept.
func (a *App) SetHostGroup(hostID, groupID string) (store.HostMeta, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.HostMeta{}, err
	}
	return a.store.SetHostGroup(hostID, groupID)
}

func (a *App) ListWorkbench() []store.WorkbenchItem {
	return a.store.ListWorkbench()
}

func (a *App) SaveWorkbenchItem(item store.WorkbenchItem) (store.WorkbenchItem, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.WorkbenchItem{}, err
	}
	return a.store.SaveWorkbenchItem(item)
}

func (a *App) RemoveWorkbenchItem(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	return a.store.RemoveWorkbenchItem(id)
}

func (a *App) markSkipConfirm(itemID string) {
	a.skipConfirmMu.Lock()
	defer a.skipConfirmMu.Unlock()
	if a.skipConfirmUntil == nil {
		a.skipConfirmUntil = make(map[string]time.Time)
	}
	a.skipConfirmUntil[itemID] = time.Now().Add(15 * time.Second)
}

func (a *App) activeSkipConfirmIDs() map[string]bool {
	a.skipConfirmMu.Lock()
	defer a.skipConfirmMu.Unlock()
	if len(a.skipConfirmUntil) == 0 {
		return nil
	}
	now := time.Now()
	out := make(map[string]bool)
	for id, exp := range a.skipConfirmUntil {
		if now.Before(exp) {
			out[id] = true
		} else {
			delete(a.skipConfirmUntil, id)
		}
	}
	return out
}

func (a *App) RefreshAllStatus() {
	if a.vault.RequireUnlocked() != nil {
		return
	}
	if !a.refreshing.CompareAndSwap(false, true) {
		a.refreshPending.Store(true)
		return
	}
	go func() {
		defer func() {
			a.refreshing.Store(false)
			if a.refreshPending.Swap(false) {
				a.RefreshAllStatus()
			}
		}()
		ctx, cancel := context.WithTimeout(sshpool.WithBackgroundProbe(a.ctx), 60*time.Second)
		defer cancel()
		opts := services.RefreshOptions{
			Confirm:            services.DefaultProbeConfirm,
			SkipConfirmItemIDs: a.activeSkipConfirmIDs(),
		}
		services.RefreshAllStatusWithOptions(ctx, a.store, a.pool, opts,
			func(m sshpool.HostMetrics) {
				if a.ctx != nil {
					wailsRuntime.EventsEmit(a.ctx, "host:metrics", m)
				}
			},
			func(st services.WorkbenchLiveStatus) {
				if a.ctx != nil {
					wailsRuntime.EventsEmit(a.ctx, "workbench:status", st)
				}
			},
		)
	}()
}

// TailWorkbenchLog returns the latest log lines of a workspace service card. Each
// kind reads its own source; kinds without logs return an error instead of "".
func (a *App) TailWorkbenchLog(itemID string, lines int) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	var item *store.WorkbenchItem
	for _, w := range a.store.ListWorkbench() {
		if w.ID == itemID {
			cp := w
			item = &cp
			break
		}
	}
	if item == nil {
		return "", apperr.New("app.workbench_item_not_found", "workspace item not found")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	switch item.Kind {
	case "systemd":
		return services.TailSystemdLog(ctx, a.pool, item.HostID, item.Target, lines)
	case "pm2":
		return services.TailPm2Log(ctx, a.pool, item.HostID, item.Target, lines)
	case "docker":
		return services.TailDockerLogs(ctx, a.pool, item.HostID, item.Target, sshpool.ClampLogLines(lines))
	case "compose":
		cfg, projName := "", ""
		if strings.HasSuffix(item.Target, ".yml") || strings.HasSuffix(item.Target, ".yaml") {
			cfg = item.Target
		} else {
			projName = item.Target
		}
		return services.TailComposeLogs(ctx, a.pool, item.HostID, item.Workdir, cfg, projName, lines)
	case "supervisor":
		return services.TailSupervisorLog(ctx, a.pool, item.HostID, item.Target, false)
	case "nginx":
		return services.TailNginxLog(ctx, a.pool, item.HostID, lines)
	case "caddy":
		return services.TailCaddyLog(ctx, a.pool, item.HostID, lines)
	case "custom":
		if item.CustomCmds == nil || item.CustomCmds.LogPath == "" {
			return "", apperr.New("app.log_path_missing", "no log file path configured")
		}
		return a.pool.TailFile(ctx, item.HostID, item.CustomCmds.LogPath, sshpool.ClampLogLines(lines))
	}
	return "", apperr.New("app.action_unsupported", "unsupported action: {action}", "action", "log")
}

func (a *App) RunWorkbenchAction(itemID, action string) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	var item *store.WorkbenchItem
	for _, w := range a.store.ListWorkbench() {
		if w.ID == itemID {
			cp := w
			item = &cp
			break
		}
	}
	if item == nil {
		return "", apperr.New("app.workbench_item_not_found", "workspace item not found")
	}

	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()

	switch item.Kind {
	case "systemd":
		out, err := services.ControlSystemd(ctx, a.pool, item.HostID, item.Target, action)
		if err == nil && action == "stop" {
			a.markSkipConfirm(item.ID)
		}
		return out, err
	case "pm2":
		out, err := services.ControlPm2(ctx, a.pool, item.HostID, item.Target, action)
		if err == nil && action == "stop" {
			a.markSkipConfirm(item.ID)
		}
		return out, err
	case "nginx":
		if action == "reload" {
			ok, out := services.TestNginx(ctx, a.pool, item.HostID)
			if !ok {
				return out, apperr.New("app.nginx_test_failed", "nginx -t syntax check failed: {output}", "output", out)
			}
			return services.ReloadNginx(ctx, a.pool, item.HostID)
		}
		if action == "log" {
			return services.TailNginxLog(ctx, a.pool, item.HostID, sshpool.DefaultLogFetchLines)
		}
		return "", nil
	case "docker":
		if action == "log" {
			return services.TailDockerLogs(ctx, a.pool, item.HostID, item.Target, 200)
		}
		out, err := services.ControlDockerContainer(ctx, a.pool, item.HostID, item.Target, action)
		if err == nil && action == "stop" {
			a.markSkipConfirm(item.ID)
		}
		return out, err
	case "compose":
		if action == "log" {
			return a.TailWorkbenchLog(itemID, sshpool.DefaultLogFetchLines)
		}
		mapped := action
		if action == "start" {
			mapped = "up"
		} else if action == "stop" {
			mapped = "down"
		}
		cfg := ""
		projName := ""
		if strings.HasSuffix(item.Target, ".yml") || strings.HasSuffix(item.Target, ".yaml") {
			cfg = item.Target
		} else {
			projName = item.Target
		}
		out, err := services.RunComposeActionWithProject(ctx, a.pool, item.HostID, item.Workdir, cfg, projName, mapped)
		if err == nil && mapped == "down" {
			a.markSkipConfirm(item.ID)
		}
		return out, err
	case "supervisor":
		if action == "log" {
			return services.TailSupervisorLog(ctx, a.pool, item.HostID, item.Target, false)
		}
		out, err := services.ControlSupervisorProc(ctx, a.pool, item.HostID, item.Target, action)
		if err == nil && action == "stop" {
			a.markSkipConfirm(item.ID)
		}
		return out, err
	case "caddy":
		if action == "reload" {
			return services.ReloadCaddy(ctx, a.pool, item.HostID, item.Target)
		}
		if action == "log" {
			return services.TailCaddyLog(ctx, a.pool, item.HostID, sshpool.DefaultLogFetchLines)
		}
		return "", nil
	case "custom":
		if item.CustomCmds == nil {
			return "", apperr.New("app.custom_cmds_missing", "no custom commands configured")
		}
		var cmd string
		switch action {
		case "start":
			cmd = item.CustomCmds.StartCmd
		case "stop":
			cmd = item.CustomCmds.StopCmd
		case "restart":
			cmd = strings.TrimSpace(item.CustomCmds.RestartCmd)
			if cmd == "" {
				stopC := strings.TrimSpace(item.CustomCmds.StopCmd)
				startC := strings.TrimSpace(item.CustomCmds.StartCmd)
				if stopC != "" && startC != "" {
					cmd = stopC + "; " + startC
				} else if startC != "" {
					cmd = startC
				} else {
					cmd = stopC
				}
			}
		case "log":
			if item.CustomCmds.LogPath == "" {
				return "", apperr.New("app.log_path_missing", "no log file path configured")
			}
			return a.pool.TailFile(ctx, item.HostID, item.CustomCmds.LogPath, sshpool.DefaultLogFetchLines)
		}
		if strings.TrimSpace(cmd) == "" {
			return "", apperr.New("app.command_empty", "the command for this action is empty")
		}
		var out string
		var err error
		if a.pool.IsWindowsHost(item.HostID) && item.CustomCmds.ExecEnv == "wsl" {
			out, err = a.pool.ExecWSL(ctx, item.HostID, item.CustomCmds.WSLDistro, item.Workdir, cmd+" 2>&1")
		} else {
			out, err = a.pool.Exec(ctx, item.HostID, item.Workdir, cmd+" 2>&1")
		}
		if err == nil && action == "stop" {
			a.markSkipConfirm(item.ID)
		}
		return out, err
	}
	return "", apperr.New("app.action_unsupported", "unsupported action: {action}", "action", action)
}

func (a *App) RunWorkbenchQuickAction(itemID, actionID string) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	for _, w := range a.store.ListWorkbench() {
		if w.ID == itemID {
			for _, qa := range w.QuickActions {
				if qa.ID == actionID {
					ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
					defer cancel()
					if a.pool.IsWindowsHost(w.HostID) && w.CustomCmds != nil && w.CustomCmds.ExecEnv == "wsl" {
						return a.pool.ExecWSL(ctx, w.HostID, w.CustomCmds.WSLDistro, w.Workdir, qa.Cmd+" 2>&1")
					}
					return a.pool.Exec(ctx, w.HostID, w.Workdir, qa.Cmd+" 2>&1")
				}
			}
			return "", apperr.New("app.quick_action_not_found", "quick action not found")
		}
	}
	return "", apperr.New("app.workbench_card_not_found", "workspace card not found")
}

// --- SFTP ---

func (a *App) ListDir(hostID, dirPath string) ([]sshpool.FileEntry, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.pool.ListDir(ctx, hostID, dirPath)
}

func (a *App) ReadTextFile(hostID, remotePath string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.pool.ReadTextFile(ctx, hostID, remotePath)
}

func (a *App) TailFile(hostID, remotePath string, lines int) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.pool.TailFile(ctx, hostID, remotePath, lines)
}

func (a *App) ReadFileLineRange(hostID, remotePath string, startLine, endLine int) (sshpool.FileLogChunk, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.pool.ReadFileLineRange(ctx, hostID, remotePath, startLine, endLine)
}

func (a *App) WriteTextFile(hostID, remotePath, content string) error {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.pool.WriteTextFile(ctx, hostID, remotePath, content)
}

func (a *App) Mkdir(hostID, remotePath string) error {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.pool.Mkdir(ctx, hostID, remotePath)
}

func (a *App) DeletePath(hostID, remotePath string) error {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return a.pool.DeletePath(ctx, hostID, remotePath)
}

func defaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	dl := filepath.Join(home, "Downloads")
	if st, err := os.Stat(dl); err == nil && st.IsDir() {
		return dl
	}
	return home
}

func (a *App) registerTransfer(taskID string) (context.Context, func()) {
	base := a.ctx
	if base == nil {
		base = context.Background()
	}
	txCtx, cancel := context.WithCancel(base)
	a.transfersMu.Lock()
	if a.transfers == nil {
		a.transfers = make(map[string]context.CancelFunc)
	}
	a.transfers[taskID] = cancel
	a.transfersMu.Unlock()
	return txCtx, func() {
		cancel()
		a.transfersMu.Lock()
		delete(a.transfers, taskID)
		a.transfersMu.Unlock()
	}
}

func (a *App) cancelAllTransfers() {
	a.transfersMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(a.transfers))
	for id, fn := range a.transfers {
		cancels = append(cancels, fn)
		delete(a.transfers, id)
	}
	a.transfersMu.Unlock()
	for _, fn := range cancels {
		fn()
	}
}

// CancelTransfer cancels an active SFTP upload or download by taskId.
func (a *App) CancelTransfer(taskID string) bool {
	a.transfersMu.Lock()
	cancel, ok := a.transfers[taskID]
	a.transfersMu.Unlock()
	if ok && cancel != nil {
		cancel()
		return true
	}
	return false
}

func (a *App) UploadFilesDialog(hostID, remoteDir string) (int, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return 0, err
	}
	sanitizeMacWindowAppearance()
	home, _ := os.UserHomeDir()
	files, err := wailsRuntime.OpenMultipleFilesDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:            i18n.T("app.dialog.upload_files", "dir", remoteDir),
		DefaultDirectory: home,
	})
	if err != nil || len(files) == 0 {
		return 0, err
	}
	taskID := store.NewID("up")
	txCtx, cleanup := a.registerTransfer(taskID)
	defer cleanup()

	totalFiles := len(files)
	lastName := filepath.Base(files[0])
	wailsRuntime.EventsEmit(a.ctx, "sftp:progress", sshpool.TransferProgress{
		TaskID:    taskID,
		Filename:  lastName,
		Direction: "upload",
		FileIndex: 1,
		FileTotal: totalFiles,
		Pct:       0,
		Done:      false,
	})

	for idx, localPath := range files {
		lastName = filepath.Base(localPath)
		emittedTerminal := false
		err := a.pool.UploadFile(txCtx, hostID, taskID, localPath, remoteDir, func(p sshpool.TransferProgress) {
			p.FileIndex = idx + 1
			p.FileTotal = totalFiles
			if totalFiles > 1 {
				p.Done = false
				p.Err = ""
				p.Canceled = false
			} else if p.Done {
				emittedTerminal = true
			}
			wailsRuntime.EventsEmit(a.ctx, "sftp:progress", p)
		})
		if err != nil {
			if totalFiles > 1 || !emittedTerminal {
				tp := sshpool.TransferProgress{
					TaskID:    taskID,
					Filename:  lastName,
					Direction: "upload",
					FileIndex: idx + 1,
					FileTotal: totalFiles,
					Done:      true,
				}
				if errors.Is(err, context.Canceled) {
					tp.Canceled = true
				} else {
					tp.Err, tp.ErrInfo = err.Error(), apperr.ToPayload(err)
				}
				wailsRuntime.EventsEmit(a.ctx, "sftp:progress", tp)
			}
			if errors.Is(err, context.Canceled) {
				return idx, errors.New("TRANSFER_CANCELED")
			}
			return idx, err
		}
	}
	if totalFiles > 1 {
		wailsRuntime.EventsEmit(a.ctx, "sftp:progress", sshpool.TransferProgress{
			TaskID:    taskID,
			Filename:  lastName,
			Direction: "upload",
			FileIndex: totalFiles,
			FileTotal: totalFiles,
			Pct:       100,
			Done:      true,
		})
	}
	return totalFiles, nil
}

func (a *App) DownloadFileDialog(hostID, remotePath string) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	sanitizeMacWindowAppearance()
	baseName := path.Base(strings.TrimSuffix(strings.ReplaceAll(remotePath, `\`, "/"), "/"))
	localPath, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:                i18n.T("app.dialog.save_remote_file"),
		DefaultDirectory:     defaultDownloadDir(),
		DefaultFilename:      baseName,
		CanCreateDirectories: true,
	})
	if err != nil || localPath == "" {
		return "", err
	}
	taskID := store.NewID("dl")
	txCtx, cleanup := a.registerTransfer(taskID)
	defer cleanup()

	wailsRuntime.EventsEmit(a.ctx, "sftp:progress", sshpool.TransferProgress{
		TaskID:    taskID,
		Filename:  baseName,
		Direction: "download",
		Pct:       0,
		Done:      false,
	})

	emittedTerminal := false
	if err := a.pool.DownloadFile(txCtx, hostID, taskID, remotePath, localPath, func(p sshpool.TransferProgress) {
		if p.Done {
			emittedTerminal = true
		}
		wailsRuntime.EventsEmit(a.ctx, "sftp:progress", p)
	}); err != nil {
		if !emittedTerminal {
			tp := sshpool.TransferProgress{
				TaskID:    taskID,
				Filename:  baseName,
				Direction: "download",
				Done:      true,
			}
			if errors.Is(err, context.Canceled) {
				tp.Canceled = true
			} else {
				tp.Err, tp.ErrInfo = err.Error(), apperr.ToPayload(err)
			}
			wailsRuntime.EventsEmit(a.ctx, "sftp:progress", tp)
		}
		if errors.Is(err, context.Canceled) {
			return "", errors.New("TRANSFER_CANCELED")
		}
		return "", err
	}
	return localPath, nil
}

func (a *App) DownloadPathsDialog(hostID string, remotePaths []string) (sshpool.DownloadBatchResult, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return sshpool.DownloadBatchResult{}, err
	}
	if len(remotePaths) == 0 {
		return sshpool.DownloadBatchResult{}, apperr.New("app.download_nothing_selected", "select files or folders to download first")
	}
	sanitizeMacWindowAppearance()
	title := i18n.T("app.dialog.save_items", "count", len(remotePaths))
	displayName := i18n.T("app.dialog.items_count", "count", len(remotePaths))
	if len(remotePaths) == 1 {
		displayName = path.Base(strings.TrimSuffix(strings.ReplaceAll(remotePaths[0], `\`, "/"), "/"))
		title = i18n.T("app.dialog.save_item", "name", displayName)
	}
	localDir, err := wailsRuntime.OpenDirectoryDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:                title,
		DefaultDirectory:     defaultDownloadDir(),
		CanCreateDirectories: true,
	})
	if err != nil || localDir == "" {
		return sshpool.DownloadBatchResult{}, err
	}
	taskID := store.NewID("dlb")
	txCtx, cleanup := a.registerTransfer(taskID)
	defer cleanup()

	wailsRuntime.EventsEmit(a.ctx, "sftp:progress", sshpool.TransferProgress{
		TaskID:    taskID,
		Filename:  displayName,
		Direction: "download",
		Pct:       0,
		Done:      false,
	})

	res, derr := a.pool.DownloadPaths(txCtx, hostID, taskID, remotePaths, localDir, func(p sshpool.TransferProgress) {
		wailsRuntime.EventsEmit(a.ctx, "sftp:progress", p)
	})
	if derr != nil {
		if errors.Is(derr, context.Canceled) {
			return res, errors.New("TRANSFER_CANCELED")
		}
		return res, derr
	}
	return res, nil
}

// --- Systemd / PM2 / Nginx / Git / Discover ---

func (a *App) ListSystemd(hostID string) ([]services.SystemdUnit, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListSystemd(ctx, a.pool, hostID)
}

func (a *App) ControlSystemd(hostID, unit, action string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return services.ControlSystemd(ctx, a.pool, hostID, unit, action)
}

func (a *App) GetSystemdUnitBlocks(hostID, unit string) ([]services.SystemdUnitBlock, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	return services.GetSystemdUnitBlocks(ctx, a.pool, hostID, unit)
}

func (a *App) InspectSystemdContext(hostID, unit string) services.SystemdContext {
	meta, _ := a.store.GetHost(hostID)
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	return services.InspectSystemdContext(ctx, a.pool, hostID, meta.Host, unit)
}

func (a *App) ParseINIConfig(hostID, filePath string) ([]services.SystemdUnitBlock, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	raw, err := a.pool.ReadTextFile(ctx, hostID, filePath)
	if err != nil {
		return nil, err
	}
	return services.ParseINISections(raw), nil
}

func (a *App) SaveINIConfig(hostID, filePath string, blocks []services.SystemdUnitBlock) error {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	compiled := services.CompileINISections(blocks)
	return a.pool.WriteTextFile(ctx, hostID, filePath, compiled)
}

// --- Structured Config Inspect / Patch / Atomic Command Apply ---

func (a *App) InspectConfigFile(hostID, filePath, itemID string) (services.ConfigInspectResult, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return services.ConfigInspectResult{}, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.InspectConfigFile(ctx, a.store, a.pool, hostID, filePath, itemID)
}

func (a *App) PreviewConfigPatches(filePath, origRaw, format string, patches []services.ConfigPatch) (string, error) {
	return services.ApplyConfigPatches(filePath, origRaw, format, patches)
}

func (a *App) ApplyConfigUpdate(req services.ConfigApplyRequest) (services.ConfigApplyResult, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return services.ConfigApplyResult{}, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 35*time.Second)
	defer cancel()
	return services.ApplyConfigWithCommand(ctx, a.store, a.pool, req)
}

func (a *App) RollbackConfigBackup(hostID, remotePath, bakPath string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.RollbackConfigBackup(ctx, a.pool, hostID, remotePath, bakPath)
}

func (a *App) TailSystemdLog(hostID, unit string, lines int) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.TailSystemdLog(ctx, a.pool, hostID, unit, lines)
}

func (a *App) ListPm2(hostID string) ([]services.Pm2Process, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListPm2(ctx, a.pool, hostID)
}

func (a *App) ControlPm2(hostID, name, action string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return services.ControlPm2(ctx, a.pool, hostID, name, action)
}

func (a *App) TailPm2Log(hostID, name string, lines int) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.TailPm2Log(ctx, a.pool, hostID, name, lines)
}

func (a *App) ListNginxConfs(hostID, dir string) ([]services.NginxConfSummary, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListNginxConfs(ctx, a.pool, hostID, dir)
}

func (a *App) DetectNginxDirs(hostID string) []string {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	return services.DetectNginxDirs(ctx, a.pool, hostID)
}

func (a *App) ParseNginxConf(hostID, filePath string) (services.NginxDoc, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ParseRemoteNginxConf(ctx, a.pool, hostID, filePath)
}

func (a *App) CompileNginxPreview(doc services.NginxDoc) string {
	return services.CompileNginxDoc(doc)
}

func (a *App) TestNginx(hostID string) services.NginxSaveResult {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	ok, out := services.TestNginx(ctx, a.pool, hostID)
	return services.NginxSaveResult{OK: ok, Output: out}
}

func (a *App) ParseNginxSource(filePath, content string) services.NginxDoc {
	return services.ParseNginxSource(filePath, content)
}

func (a *App) SaveAndReloadNginx(hostID string, doc services.NginxDoc, doReload bool) (services.NginxSaveResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return services.SaveAndReloadNginx(ctx, a.pool, hostID, doc, doReload)
}

func (a *App) ListGitRepos(hostID string) []store.GitRepoBinding {
	return a.store.ListGitRepos(hostID)
}

func (a *App) BindGitRepo(binding store.GitRepoBinding) (store.GitRepoBinding, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.GitRepoBinding{}, err
	}
	return a.store.SaveGitRepo(binding)
}

func (a *App) DeleteGitRepo(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	return a.store.DeleteGitRepo(id)
}

func (a *App) InspectGitRepo(repoID string) (services.GitRepoStatus, error) {
	binding, ok := a.store.GetGitRepo(repoID)
	if !ok {
		return services.GitRepoStatus{}, apperr.New("app.git_repo_not_found", "repository not found")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.InspectGitRepo(ctx, a.pool, binding), nil
}

func (a *App) PullGitRepo(repoID string, opts services.GitPullOptions) ([]services.GitPullStep, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancel()
	return services.PullGitRepo(ctx, a.store, a.vault, a.pool, repoID, opts, func(step services.GitPullStep) {
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "git:pull:step", step)
		}
	})
}

func (a *App) DiscoverHostServices(hostID string) ([]services.DiscoveredItem, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return services.DiscoverHostServices(ctx, a.store, a.pool, hostID)
}

func (a *App) ListCandidateDirs(hostID string) ([]services.CandidateDir, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListCandidateDirs(ctx, a.store, a.pool, hostID)
}

func (a *App) ScanDirScripts(hostID, dir string) (services.DirScanResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ScanDirScripts(ctx, a.pool, hostID, dir)
}

// --- PTY Terminal ---

func (a *App) emitTerminalOutput(id string, b64 string) {
	if a.onTerminalEmit != nil {
		a.onTerminalEmit(id, b64)
		return
	}
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "terminal:output:"+id, b64)
	}
}

func (a *App) emitTerminalExit(id string) {
	if a.onTerminalExitEmit != nil {
		a.onTerminalExitEmit(id)
		return
	}
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "terminal:exit:"+id, true)
	}
}

func (a *App) registerTerminalBuffer(id string, buf *termEventBuf) {
	a.eventBufMu.Lock()
	if a.termBufs == nil {
		a.termBufs = make(map[string]*termEventBuf)
	}
	a.termBufs[id] = buf
	a.eventBufMu.Unlock()
	time.AfterFunc(30*time.Second, func() {
		a.eventBufMu.Lock()
		if cur, ok := a.termBufs[id]; ok && cur == buf && !cur.subscribed {
			cur.subscribed = true
			cur.chunks = nil
			delete(a.termBufs, id)
		}
		a.eventBufMu.Unlock()
	})
}

func (a *App) AttachTerminal(sessionID string) TerminalBufferSnapshot {
	a.eventBufMu.Lock()
	buf, ok := a.termBufs[sessionID]
	if !ok {
		a.eventBufMu.Unlock()
		return TerminalBufferSnapshot{Chunks: []string{}}
	}
	snap := TerminalBufferSnapshot{
		Chunks: append([]string(nil), buf.chunks...),
		Exited: buf.exited,
	}
	buf.subscribed = true
	buf.chunks = nil
	delete(a.termBufs, sessionID)
	a.eventBufMu.Unlock()
	return snap
}

func (a *App) OpenTerminal(hostID, cwd string, cols, rows int) (string, error) {
	return a.OpenTerminalWithCmd(hostID, cwd, "", cols, rows)
}

func (a *App) OpenTerminalWithCmd(hostID, cwd, initCmd string, cols, rows int) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	buf := &termEventBuf{}
	id, err := a.pool.OpenTerminalWithCmd(ctx, hostID, cwd, initCmd, cols, rows,
		func(id string, chunk []byte) {
			b64 := base64.StdEncoding.EncodeToString(chunk)
			a.eventBufMu.Lock()
			if !buf.subscribed {
				buf.chunks = append(buf.chunks, b64)
				a.eventBufMu.Unlock()
				return
			}
			a.eventBufMu.Unlock()
			a.emitTerminalOutput(id, b64)
		},
		func(id string) {
			a.eventBufMu.Lock()
			if !buf.subscribed {
				buf.exited = true
				a.eventBufMu.Unlock()
				return
			}
			a.eventBufMu.Unlock()
			a.emitTerminalExit(id)
		},
	)
	if err == nil && id != "" {
		a.registerTerminalBuffer(id, buf)
	}
	return id, err
}

func (a *App) WriteTerminal(sessionID, dataBase64 string) error {
	raw, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return err
	}
	return a.pool.WriteTerminal(sessionID, raw)
}

func (a *App) ResizeTerminal(sessionID string, cols, rows int) error {
	return a.pool.ResizeTerminal(sessionID, cols, rows)
}

func (a *App) CloseTerminal(sessionID string) {
	a.eventBufMu.Lock()
	if buf, ok := a.termBufs[sessionID]; ok {
		buf.subscribed = true
		buf.chunks = nil
		delete(a.termBufs, sessionID)
	}
	a.eventBufMu.Unlock()
	a.pool.CloseTerminal(sessionID)
}

// --- AI Agent Vault ---

func (a *App) SetAgentGlobal(enabled bool) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	cfg := a.store.GetSettings()
	cfg.AgentGlobalEnabled = enabled
	if err := a.store.SaveSettings(cfg); err != nil {
		return err
	}
	if !enabled && a.agentSrv != nil {
		a.agentSrv.RevokeAllApprovals("AI approval master switch was turned off")
	}
	return nil
}

func (a *App) SetHostAllowAgent(hostID string, allow bool) (store.HostMeta, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.HostMeta{}, err
	}
	if store.IsLocalHostID(hostID) {
		return store.HostMeta{}, apperr.New("app.local_host_no_agent", "the built-in local node does not support the AI approval proxy")
	}
	meta, ok := a.store.GetHost(hostID)
	if !ok {
		return store.HostMeta{}, apperr.New("app.host_not_found", "host not found")
	}
	meta.AllowAgent = allow
	saved, err := a.store.SaveHost(meta)
	if err != nil {
		return store.HostMeta{}, err
	}
	if !allow && a.agentSrv != nil {
		a.agentSrv.RevokeHostApproval(hostID)
	}
	return saved, nil
}

func (a *App) GetApprovedAgentHostIDs() []string {
	if a.agentSrv == nil {
		return []string{}
	}
	return a.agentSrv.GetApprovedHostIDs()
}

func (a *App) GetPendingAgentApprovals() []agentvault.ApprovalRequest {
	if a.agentSrv == nil {
		return []agentvault.ApprovalRequest{}
	}
	return a.agentSrv.GetPendingApprovals()
}

func (a *App) ResolveAgentApproval(id string, approved bool) bool {
	if a.agentSrv == nil {
		return false
	}
	return a.agentSrv.ResolveApproval(id, approved)
}

func (a *App) RevokeAgentHostApproval(hostID string) {
	if a.agentSrv != nil {
		a.agentSrv.RevokeHostApproval(hostID)
	}
}

func (a *App) GetAgentLogs() []agentvault.AgentLog {
	if a.agentSrv == nil {
		return []agentvault.AgentLog{}
	}
	return a.agentSrv.GetLogs()
}

func (a *App) SimulateAgentCheck(alias string) agentvault.AgentLog {
	if a.agentSrv == nil {
		return agentvault.AgentLog{Host: alias, OK: false, Mech: i18n.T("app.agent.service_not_started")}
	}
	return a.agentSrv.SimulateAgentCheck(alias)
}

func (a *App) InstallSpCliSymlink() (string, error) {
	return agentvault.InstallSpSymlink()
}

// --- Sudo / Local Port Forwarding / Streaming ---

func (a *App) SetHostSudoPassword(hostID, password string, useHostSSHPassword bool) error {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	b := []byte(password)
	defer clear(b)
	return a.pool.SetHostSudoPassword(ctx, hostID, b, useHostSSHPassword)
}

func (a *App) StartLocalForward(hostID, label, remoteAddr string, localPort int) (sshpool.TunnelInfo, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	return a.pool.StartLocalForward(ctx, hostID, label, remoteAddr, localPort)
}

func (a *App) StopLocalForward(tunnelID string) {
	a.pool.StopLocalForward(tunnelID)
}

func (a *App) ListLocalForwards(hostID string) []sshpool.TunnelInfo {
	return a.pool.ListLocalForwards(hostID)
}

func (a *App) AttachStream(streamID string) StreamBufferSnapshot {
	a.eventBufMu.Lock()
	buf, ok := a.streamBufs[streamID]
	if !ok {
		a.eventBufMu.Unlock()
		return StreamBufferSnapshot{Lines: []string{}}
	}
	snap := StreamBufferSnapshot{
		Lines:  append([]string(nil), buf.lines...),
		Done:   buf.done,
		ErrMsg: buf.errMsg,
	}
	buf.subscribed = true
	buf.lines = nil
	delete(a.streamBufs, streamID)
	a.eventBufMu.Unlock()
	return snap
}

func (a *App) emitStreamLines(streamID string, lines []string) {
	if a.onStreamEmit != nil {
		a.onStreamEmit(streamID, lines)
		return
	}
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "stream:log:"+streamID, lines)
	}
}

func (a *App) emitStreamDone(streamID string, errMsg string) {
	if a.onStreamDoneEmit != nil {
		a.onStreamDoneEmit(streamID, errMsg)
		return
	}
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "stream:done:"+streamID, errMsg)
	}
}

func (a *App) startStreamInternal(hostID, cmd string, useSudo bool) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	buf := &streamEventBuf{}
	id, err := a.pool.StartStream(ctx, hostID, cmd, useSudo,
		func(streamID string, lines []string) {
			a.eventBufMu.Lock()
			if !buf.subscribed {
				buf.lines = append(buf.lines, lines...)
				if len(buf.lines) > 2500 {
					buf.lines = buf.lines[len(buf.lines)-2500:]
				}
				a.eventBufMu.Unlock()
				return
			}
			a.eventBufMu.Unlock()
			a.emitStreamLines(streamID, lines)
		},
		func(streamID string, errMsg string) {
			a.eventBufMu.Lock()
			if !buf.subscribed {
				buf.done = true
				buf.errMsg = errMsg
				a.eventBufMu.Unlock()
				return
			}
			a.eventBufMu.Unlock()
			a.emitStreamDone(streamID, errMsg)
		},
	)
	if err == nil && id != "" {
		a.eventBufMu.Lock()
		if a.streamBufs == nil {
			a.streamBufs = make(map[string]*streamEventBuf)
		}
		a.streamBufs[id] = buf
		a.eventBufMu.Unlock()
		time.AfterFunc(30*time.Second, func() {
			a.eventBufMu.Lock()
			if cur, ok := a.streamBufs[id]; ok && cur == buf && !cur.subscribed {
				cur.subscribed = true
				cur.lines = nil
				delete(a.streamBufs, id)
			}
			a.eventBufMu.Unlock()
		})
	}
	return id, err
}

func (a *App) StopStream(streamID string) {
	a.eventBufMu.Lock()
	if buf, ok := a.streamBufs[streamID]; ok {
		buf.subscribed = true
		buf.lines = nil
		delete(a.streamBufs, streamID)
	}
	a.eventBufMu.Unlock()
	a.pool.StopStream(streamID)
}
