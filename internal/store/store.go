package store

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
)

const LocalHostID = "local"

func IsLocalHostID(id string) bool {
	return id == LocalHostID
}

var aliasRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,48}$`)

type HostMeta struct {
	ID               string   `json:"id"`
	Alias            string   `json:"alias"`
	Name             string   `json:"name"`
	Host             string   `json:"host"`
	Port             int      `json:"port"`
	Username         string   `json:"username"`
	AuthType         string   `json:"authType"` // "ssh_key" | "password" | "local"
	IsLocal          bool     `json:"isLocal,omitempty"`
	BypassTun        bool     `json:"bypassTun"`
	AllowAgent       bool     `json:"allowAgent"`
	Hue              string   `json:"hue"`
	Bookmarks        []string `json:"bookmarks"`
	HostKeyPub       string   `json:"hostKeyPub"` // "<key-type> <base64>"
	OSName           string   `json:"osName"`
	OSFamily         string   `json:"osFamily,omitempty"`         // "linux" | "windows" | "darwin"
	ShellType        string   `json:"shellType,omitempty"`        // "sh" | "powershell" | "cmd" | "wsl"
	DefaultWSLDistro string   `json:"defaultWslDistro,omitempty"` // optional default WSL distro
	NginxDir         string   `json:"nginxDir"`
	ConnMode         string   `json:"connMode,omitempty"`      // "" | "direct" | "relay" | "jump"
	RelayID          string   `json:"relayId,omitempty"`       // RelayProfile.ID when ConnMode == "relay"
	RelayNodeID      string   `json:"relayNodeId,omitempty"`   // Target nodeId on Relay when ConnMode == "relay"
	JumpHostID       string   `json:"jumpHostId,omitempty"`    // Optional bastion HostMeta.ID when ConnMode == "jump"
	CloudProvider    string   `json:"cloudProvider,omitempty"` // Optional user-tagged provider key, e.g. "aliyun" | "tencent" | "aws" | "other"
	GroupID          string   `json:"groupId,omitempty"`       // Optional HostGroup.ID for sidebar grouping
}

type RelayProfile struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Kind            string `json:"kind"` // "official" | "self_hosted"
	Endpoint        string `json:"endpoint"`
	CertFingerprint string `json:"certFingerprint,omitempty"`
	ManagedHostID   string `json:"managedHostId,omitempty"`
	ListenPort      int    `json:"listenPort,omitempty"`
	BypassTun       bool   `json:"bypassTun"`
	Enabled         bool   `json:"enabled"`
}

// normalizeCloudProvider trims and lowercases a provider tag and drops values
// that are not a short [a-z0-9_-] key, so the field stays usable as a filter key.
func normalizeCloudProvider(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || len(v) > 32 {
		return ""
	}
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return ""
		}
	}
	return v
}

func (h HostMeta) EffectiveOSFamily() string {
	if h.IsLocal {
		return runtime.GOOS
	}
	switch strings.ToLower(strings.TrimSpace(h.OSFamily)) {
	case "windows":
		return "windows"
	case "darwin", "macos":
		return "darwin"
	case "linux":
		return "linux"
	}
	low := strings.ToLower(h.OSName)
	if strings.Contains(low, "windows") {
		return "windows"
	}
	if strings.Contains(low, "darwin") || strings.Contains(low, "macos") {
		return "darwin"
	}
	return "linux"
}

func (h HostMeta) IsWindows() bool {
	return h.EffectiveOSFamily() == "windows"
}

type ServiceGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RecentItem records the last time the user opened a host or acted on a
// workbench service, for the sidebar's recent list.
type RecentItem struct {
	Kind string `json:"kind"` // "host" | "service"
	ID   string `json:"id"`
	At   int64  `json:"at"` // unix seconds
}

// MaxRecentItems caps the recent list; older entries fall off.
const MaxRecentItems = 8

// HostGroup is a sidebar folder for hosts. It is separate from ServiceGroup,
// which groups workbench service cards.
type HostGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type CustomCmds struct {
	StatusCmd  string `json:"statusCmd"`
	StartCmd   string `json:"startCmd"`
	StopCmd    string `json:"stopCmd"`
	RestartCmd string `json:"restartCmd"`
	LogPath    string `json:"logPath"`
	ExecEnv    string `json:"execEnv,omitempty"`   // "" | "default" | "powershell" | "wsl"
	WSLDistro  string `json:"wslDistro,omitempty"` // optional WSL distro when ExecEnv == "wsl"
}

type QuickAction struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Cmd   string `json:"cmd"`
}

type WorkbenchItem struct {
	ID           string        `json:"id"`
	Title        string        `json:"title"`
	GroupID      string        `json:"groupId"`
	HostID       string        `json:"hostId"`
	Kind         string        `json:"kind"` // "nginx" | "pm2" | "systemd" | "git" | "custom"
	Target       string        `json:"target"`
	Workdir      string        `json:"workdir"`
	Endpoint     string        `json:"endpoint"`
	WebURL       string        `json:"webUrl,omitempty"`
	ConfigPath   string        `json:"configPath,omitempty"`
	Note         string        `json:"note"`
	QuickActions []QuickAction `json:"quickActions,omitempty"`
	CustomCmds   *CustomCmds   `json:"customCmds,omitempty"`
}

type GitRepoBinding struct {
	ID            string `json:"id"`
	HostID        string `json:"hostId"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Remote        string `json:"remote"`
	Branch        string `json:"branch"`
	AuthMode      string `json:"authMode"`     // "server_local" or GitCredMeta.ID
	PullStrategy  string `json:"pullStrategy"` // "ff-only" | "rebase" | "reset"
	LinkedService string `json:"linkedService"`
	PostPullCmd   string `json:"postPullCmd"`
	WSLDistro     string `json:"wslDistro,omitempty"`
}

type GitCredMeta struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Kind     string `json:"kind"` // "ssh_key" | "https_token"
	Username string `json:"username,omitempty"`
}

type DBConnMeta struct {
	ID            string `json:"id"`
	HostID        string `json:"hostId"`
	Engine        string `json:"engine"` // "mysql" | "redis" | "postgres" | "mongo"
	Name          string `json:"name"`
	Addr          string `json:"addr"`
	Port          int    `json:"port"`
	Username      string `json:"username"`
	DefaultDB     string `json:"defaultDb"`
	Source        string `json:"source"` // "host" | "docker"
	ContainerName string `json:"containerName,omitempty"`
	TLSMode       string `json:"tlsMode,omitempty"` // "" | "skip-verify" | "required"
}

type ComposeProjectMeta struct {
	ID         string `json:"id"`
	HostID     string `json:"hostId"`
	Name       string `json:"name"`
	ConfigPath string `json:"configPath"`
	Workdir    string `json:"workdir"`
}

type Settings struct {
	AgentGlobalEnabled bool `json:"agentGlobalEnabled"`
	// AutoLockMinutes is the idle time before the vault locks; 0 = never.
	AutoLockMinutes int `json:"autoLockMinutes"`
	// TerminalFontSize in px (10-24).
	TerminalFontSize int `json:"terminalFontSize,omitempty"`
	// TerminalScrollback is the number of lines each terminal keeps (1000-100000).
	TerminalScrollback int `json:"terminalScrollback,omitempty"`
	// CloseToTray keeps SSHPanel running in the tray / Dock when the window is closed.
	CloseToTray bool `json:"closeToTray,omitempty"`
	// PatrolMinutes is the background status check interval; 0 = off.
	PatrolMinutes int    `json:"patrolMinutes"`
	Theme         string `json:"theme"` // "system" | "dark" | "light"
	// Language is the UI language preference: "" (follow system) | "zh-CN" | "en".
	// It also lives in the plaintext prefs so the lock screen can use it.
	Language string `json:"language,omitempty"`
}

type AppState struct {
	Hosts           []HostMeta           `json:"hosts"`
	Groups          []ServiceGroup       `json:"groups"`
	HostGroups      []HostGroup          `json:"hostGroups,omitempty"`
	Recent          []RecentItem         `json:"recent,omitempty"`
	Workbench       []WorkbenchItem      `json:"workbench"`
	GitRepos        []GitRepoBinding     `json:"gitRepos"`
	GitCredMetas    []GitCredMeta        `json:"gitCredMetas"`
	DBConns         []DBConnMeta         `json:"dbConns,omitempty"`
	ComposeProjects []ComposeProjectMeta `json:"composeProjects,omitempty"`
	Relays          []RelayProfile       `json:"relays,omitempty"`
	Settings        Settings             `json:"settings"`
}

type SecureBackend interface {
	GetEncryptedState() ([]byte, error)
	SetEncryptedState(raw []byte) error
}

type publicSettings struct {
	AutoLockMinutes int    `json:"autoLockMinutes"`
	Theme           string `json:"theme"`
	Language        string `json:"language,omitempty"`
	// CloseToTray decides what closing the window does, which can happen while locked.
	CloseToTray bool `json:"closeToTray,omitempty"`
}

type publicPrefsFile struct {
	Settings publicSettings `json:"settings"`
}

type Store struct {
	mu      sync.RWMutex
	dataDir string
	path    string
	state   AppState
	secure  SecureBackend
}

func DefaultDataDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
			return filepath.Join(cfgDir, "SSHPanel"), nil
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "SSHPanel"), nil
	default:
		// Linux / BSD: prefer XDG config directory, keeping backward compatibility if legacy path already has vault.enc
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			legacy := filepath.Join(home, "Library", "Application Support", "SSHPanel")
			if _, serr := os.Stat(filepath.Join(legacy, "vault.enc")); serr == nil {
				return legacy, nil
			}
		}
		if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
			return filepath.Join(cfgDir, "SSHPanel"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "SSHPanel"), nil
}

func remotePathDir(p string) string {
	trimmed := strings.TrimSpace(p)
	if strings.HasPrefix(trimmed, "/") {
		return path.Dir(trimmed)
	}
	if strings.Contains(trimmed, `\`) {
		norm := strings.ReplaceAll(trimmed, `\`, "/")
		return strings.ReplaceAll(path.Dir(norm), "/", `\`)
	}
	return path.Dir(trimmed)
}

func remotePathBase(p string) string {
	trimmed := strings.TrimSpace(p)
	if strings.HasPrefix(trimmed, "/") {
		return path.Base(trimmed)
	}
	norm := strings.ReplaceAll(trimmed, `\`, "/")
	return path.Base(norm)
}

func NewStore(dataDir string) (*Store, error) {
	if dataDir == "" {
		var err error
		dataDir, err = DefaultDataDir()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{
		dataDir: dataDir,
		path:    filepath.Join(dataDir, "state.json"),
		state: AppState{
			Hosts:           []HostMeta{},
			Groups:          []ServiceGroup{},
			HostGroups:      []HostGroup{},
			Workbench:       []WorkbenchItem{},
			GitRepos:        []GitRepoBinding{},
			GitCredMetas:    []GitCredMeta{},
			DBConns:         []DBConnMeta{},
			ComposeProjects: []ComposeProjectMeta{},
			Relays:          []RelayProfile{},
			Settings:        DefaultSettings(),
		},
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) DataDir() string {
	return s.dataDir
}

// BindSecureBackend attaches an encrypted Vault backend so all sensitive metadata
// (hosts, credentials metadata, workbench, git repos, and AgentGlobalEnabled) is stored
// inside AES-256-GCM authenticated vault.enc instead of plaintext state.json.
func (s *Store) BindSecureBackend(b SecureBackend) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secure = b
	// Keep only non-sensitive UI preferences in memory until Vault is unlocked.
	s.clearSensitiveLocked()
}

// ClearSensitiveInMemory wipes all sensitive state from memory when the Vault locks.
func (s *Store) ClearSensitiveInMemory() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearSensitiveLocked()
}

func (s *Store) clearSensitiveLocked() {
	s.state.Hosts = []HostMeta{}
	s.state.Groups = []ServiceGroup{}
	s.state.HostGroups = []HostGroup{}
	s.state.Recent = nil
	s.state.Workbench = []WorkbenchItem{}
	s.state.GitRepos = []GitRepoBinding{}
	s.state.GitCredMetas = []GitCredMeta{}
	s.state.DBConns = []DBConnMeta{}
	s.state.ComposeProjects = []ComposeProjectMeta{}
	s.state.Relays = []RelayProfile{}
	s.state.Settings.AgentGlobalEnabled = false
}

// SyncOnUnlock loads encrypted AppState from vault.enc. If vault.enc does not yet have an
// AppState (upgrading from legacy plaintext state.json), it performs a lossless one-time
// migration into vault.enc and scrubs sensitive data from state.json on disk.
func (s *Store) SyncOnUnlock() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.secure == nil {
		return nil
	}

	encRaw, err := s.secure.GetEncryptedState()
	if err != nil {
		return err
	}

	if len(encRaw) > 0 {
		// Pre-fill defaults: fields missing from older files keep them, while
		// explicit values (including 0 = never lock / patrol off) are kept.
		loaded := AppState{Settings: DefaultSettings()}
		if err := json.Unmarshal(encRaw, &loaded); err != nil {
			return fmt.Errorf("parse encrypted appState: %w", err)
		}
		normalizeAppState(&loaded)
		// The language preference can change while the vault is locked (it lives in the
		// plaintext prefs), so the value loaded before unlock wins over the encrypted copy.
		if lang := s.state.Settings.Language; lang != "" {
			loaded.Settings.Language = lang
		}
		s.state = loaded
		// Ensure plaintext state.json contains ONLY non-sensitive public prefs (scrub any external tampering)
		_ = s.savePublicPrefsLocked()
		return nil
	}

	// One-time lossless migration from legacy plaintext state.json (if present)
	legacy := AppState{Settings: DefaultSettings()}
	if raw, rerr := os.ReadFile(s.path); rerr == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &legacy)
	}
	normalizeAppState(&legacy)
	s.state = legacy
	return s.saveLocked()
}

func normalizeAppState(st *AppState) {
	if st.Hosts == nil {
		st.Hosts = []HostMeta{}
	}
	if st.Groups == nil {
		st.Groups = []ServiceGroup{}
	}
	if st.HostGroups == nil {
		st.HostGroups = []HostGroup{}
	}
	if st.Workbench == nil {
		st.Workbench = []WorkbenchItem{}
	}
	if st.GitRepos == nil {
		st.GitRepos = []GitRepoBinding{}
	}
	if st.GitCredMetas == nil {
		st.GitCredMetas = []GitCredMeta{}
	}
	if st.DBConns == nil {
		st.DBConns = []DBConnMeta{}
	}
	if st.ComposeProjects == nil {
		st.ComposeProjects = []ComposeProjectMeta{}
	}
	if st.Relays == nil {
		st.Relays = []RelayProfile{}
	}
	normalizeSettings(&st.Settings)
	if st.Settings.Theme == "" {
		st.Settings.Theme = "system"
	}
}

// DefaultSettings are the settings of a fresh install.
func DefaultSettings() Settings {
	return Settings{AutoLockMinutes: 15, Theme: "system", TerminalFontSize: 13, TerminalScrollback: 5000, PatrolMinutes: 5}
}

func normalizeSettings(c *Settings) {
	if c.AutoLockMinutes < 0 {
		c.AutoLockMinutes = 15
	}
	if c.AutoLockMinutes > 24*60 {
		c.AutoLockMinutes = 24 * 60
	}
	if c.TerminalFontSize == 0 {
		c.TerminalFontSize = 13
	}
	if c.TerminalFontSize < 10 {
		c.TerminalFontSize = 10
	}
	if c.TerminalFontSize > 24 {
		c.TerminalFontSize = 24
	}
	if c.TerminalScrollback == 0 {
		c.TerminalScrollback = 5000
	}
	if c.TerminalScrollback < 1000 {
		c.TerminalScrollback = 1000
	}
	if c.TerminalScrollback > 100000 {
		c.TerminalScrollback = 100000
	}
	if c.PatrolMinutes < 0 {
		c.PatrolMinutes = 5
	}
	if c.PatrolMinutes > 24*60 {
		c.PatrolMinutes = 24 * 60
	}
	if c.Theme == "" {
		c.Theme = "system"
	}
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read state.json: %w", err)
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, &s.state); err != nil {
		return fmt.Errorf("parse state.json: %w", err)
	}
	normalizeAppState(&s.state)
	return nil
}

func (s *Store) savePublicPrefsLocked() error {
	prefs := publicPrefsFile{
		Settings: publicSettings{
			AutoLockMinutes: s.state.Settings.AutoLockMinutes,
			Theme:           s.state.Settings.Theme,
			Language:        s.state.Settings.Language,
			CloseToTray:     s.state.Settings.CloseToTray,
		},
	}
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(s.path, data, 0o600)
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	// Keep fields written by other (e.g. newer) builds that this build does not know about,
	// so saving here never silently deletes their data.
	var prev []byte
	if s.secure != nil {
		prev, _ = s.secure.GetEncryptedState()
	} else {
		prev, _ = os.ReadFile(s.path)
	}
	if merged, merr := PreserveUnknownJSON(prev, data, reflect.TypeOf(AppState{})); merr == nil && !bytes.Equal(merged, data) {
		var buf bytes.Buffer
		if err := json.Indent(&buf, merged, "", "  "); err == nil {
			data = buf.Bytes()
		} else {
			data = merged
		}
	}
	if s.secure != nil {
		if err := s.secure.SetEncryptedState(data); err != nil {
			return err
		}
		return s.savePublicPrefsLocked()
	}
	return WriteFileAtomic(s.path, data, 0o600)
}

func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	rnd := make([]byte, 8)
	_, _ = rand.Read(rnd)
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.%s.tmp", filepath.Base(path), hex.EncodeToString(rnd)))
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func NewID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func ValidateAlias(alias string) error {
	if !aliasRegex.MatchString(alias) {
		return apperr.New("store.alias_invalid", "host aliases may contain only letters, digits, hyphens and underscores (1-48 characters)")
	}
	return nil
}

// --- Hosts ---

func (s *Store) ListHosts() []HostMeta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]HostMeta, len(s.state.Hosts))
	copy(out, s.state.Hosts)
	return out
}

func (s *Store) GetHost(id string) (HostMeta, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, h := range s.state.Hosts {
		if h.ID == id {
			return h, true
		}
	}
	return HostMeta{}, false
}

func (s *Store) GetHostByAlias(alias string) (HostMeta, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, h := range s.state.Hosts {
		if h.Alias == alias {
			return h, true
		}
	}
	return HostMeta{}, false
}

func currentLocalUsername() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	if env := os.Getenv("USER"); env != "" {
		return env
	}
	return "local"
}

func defaultLocalNginxDir() string {
	candidates := []string{
		"/opt/homebrew/etc/nginx/servers",
		"/usr/local/etc/nginx/servers",
		"/opt/homebrew/etc/nginx",
		"/usr/local/etc/nginx",
		"/etc/nginx/conf.d",
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return "/opt/homebrew/etc/nginx/servers"
}

func defaultLocalHost() HostMeta {
	home, _ := os.UserHomeDir()
	bookmarks := []string{}
	if home != "" {
		bookmarks = append(bookmarks, home)
	}
	bookmarks = append(bookmarks, "/opt/homebrew/etc", "/etc")
	osLabel := runtime.GOOS
	if runtime.GOOS == "darwin" {
		osLabel = "macOS"
	}
	return HostMeta{
		ID:         LocalHostID,
		Alias:      "local",
		Name:       i18n.T("store.local_host_name"),
		Host:       "127.0.0.1",
		Port:       0,
		Username:   currentLocalUsername(),
		AuthType:   "local",
		IsLocal:    true,
		BypassTun:  false,
		AllowAgent: false,
		Hue:        "#10b981",
		Bookmarks:  bookmarks,
		OSName:     osLabel,
		OSFamily:   runtime.GOOS,
		ShellType:  "sh",
		NginxDir:   defaultLocalNginxDir(),
	}
}

// EnsureLocalHost guarantees the built-in local host exists at the head of state.Hosts
// while preserving any persisted user preferences (e.g. nginxDir, bookmarks, osName).
func (s *Store) EnsureLocalHost() (HostMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	def := defaultLocalHost()
	idx := -1
	for i, h := range s.state.Hosts {
		if h.ID == LocalHostID || h.IsLocal {
			idx = i
			break
		}
	}

	if idx == -1 {
		s.state.Hosts = append([]HostMeta{def}, s.state.Hosts...)
		if err := s.saveLocked(); err != nil {
			return HostMeta{}, err
		}
		return def, nil
	}

	cur := s.state.Hosts[idx]
	merged := cur
	merged.ID = LocalHostID
	merged.Alias = "local"
	if merged.Name == "" {
		merged.Name = def.Name
	}
	merged.Host = "127.0.0.1"
	merged.Port = 0
	merged.Username = def.Username
	merged.AuthType = "local"
	merged.IsLocal = true
	merged.BypassTun = false
	merged.AllowAgent = false
	if merged.Hue == "" {
		merged.Hue = def.Hue
	}
	if merged.NginxDir == "" {
		merged.NginxDir = def.NginxDir
	}
	if len(merged.Bookmarks) == 0 {
		merged.Bookmarks = def.Bookmarks
	}
	if merged.OSName == "" {
		merged.OSName = def.OSName
	}

	changed := idx != 0 ||
		cur.ID != merged.ID ||
		cur.Alias != merged.Alias ||
		cur.Name != merged.Name ||
		cur.Host != merged.Host ||
		cur.Port != merged.Port ||
		cur.Username != merged.Username ||
		cur.AuthType != merged.AuthType ||
		cur.IsLocal != merged.IsLocal ||
		cur.BypassTun != merged.BypassTun ||
		cur.AllowAgent != merged.AllowAgent ||
		cur.Hue != merged.Hue ||
		cur.NginxDir != merged.NginxDir ||
		cur.OSName != merged.OSName

	if idx != 0 {
		rest := append([]HostMeta{}, s.state.Hosts[:idx]...)
		rest = append(rest, s.state.Hosts[idx+1:]...)
		s.state.Hosts = append([]HostMeta{merged}, rest...)
	} else {
		s.state.Hosts[0] = merged
	}
	if changed {
		if err := s.saveLocked(); err != nil {
			return HostMeta{}, err
		}
	}
	return merged, nil
}

func (s *Store) SaveHost(h HostMeta) (HostMeta, error) {
	if h.ID == LocalHostID || h.IsLocal {
		def := defaultLocalHost()
		h.ID = LocalHostID
		h.Alias = "local"
		if h.Name == "" {
			h.Name = def.Name
		}
		h.Host = "127.0.0.1"
		h.Port = 0
		h.Username = def.Username
		h.AuthType = "local"
		h.IsLocal = true
		h.CloudProvider = ""
		h.GroupID = ""
		h.BypassTun = false
		h.AllowAgent = false
		if h.Hue == "" {
			h.Hue = def.Hue
		}
		if h.NginxDir == "" {
			h.NginxDir = def.NginxDir
		}
		if len(h.Bookmarks) == 0 {
			h.Bookmarks = def.Bookmarks
		}
	} else {
		if err := ValidateAlias(h.Alias); err != nil {
			return HostMeta{}, err
		}
		if h.Alias == "local" {
			return HostMeta{}, apperr.New("store.alias_reserved", `the alias "local" is reserved for the built-in local host`)
		}
		if h.ConnMode == "relay" {
			if strings.TrimSpace(h.RelayID) == "" || strings.TrimSpace(h.RelayNodeID) == "" {
				return HostMeta{}, apperr.New("store.relay_host_target_required", "a relay host needs a relay and a target node")
			}
			if strings.TrimSpace(h.Host) == "" {
				h.Host = "relay-" + h.RelayNodeID + ".local"
			}
			if h.Port <= 0 {
				h.Port = 22
			}
		} else {
			if h.ConnMode == "jump" && strings.TrimSpace(h.JumpHostID) == "" {
				return HostMeta{}, apperr.New("store.jump_host_required", "jump host mode needs a jump host")
			}
			if h.Host == "" {
				return HostMeta{}, apperr.New("store.host_address_user_required", "host address and username cannot be empty")
			}
		}
		if h.Username == "" {
			return HostMeta{}, apperr.New("store.host_address_user_required", "host address and username cannot be empty")
		}
		if h.Port <= 0 {
			h.Port = 22
		}
		if h.AuthType != "password" && h.AuthType != "ssh_key" {
			h.AuthType = "ssh_key"
		}
		if h.Hue == "" {
			h.Hue = "#7c6cff"
		}
		h.CloudProvider = normalizeCloudProvider(h.CloudProvider)
		if h.IsWindows() {
			if h.ShellType == "" {
				h.ShellType = "powershell"
			}
			if len(h.Bookmarks) == 0 {
				h.Bookmarks = []string{"/C:/Users", "/C:/"}
			}
		} else {
			if h.NginxDir == "" {
				h.NginxDir = "/etc/nginx/conf.d"
			}
			if len(h.Bookmarks) == 0 {
				h.Bookmarks = []string{"/", "/etc/nginx", "/var/www", "/opt"}
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if h.GroupID != "" && !s.hostGroupExistsLocked(h.GroupID) {
		h.GroupID = ""
	}
	for _, existing := range s.state.Hosts {
		if existing.Alias == h.Alias && existing.ID != h.ID {
			return HostMeta{}, apperr.New("store.alias_taken", `the alias "{alias}" is already used by another host`, "alias", h.Alias)
		}
	}

	if h.ID == "" {
		h.ID = NewID("host")
		s.state.Hosts = append(s.state.Hosts, h)
	} else {
		found := false
		for i, existing := range s.state.Hosts {
			if existing.ID == h.ID {
				if sameSSHEndpoint(existing, h) {
					if h.HostKeyPub == "" {
						h.HostKeyPub = existing.HostKeyPub
					}
				} else if h.HostKeyPub == existing.HostKeyPub {
					// The address changed but the caller sent back the old key: it
					// belongs to a different machine. Drop it so the next connection
					// trusts the new host on first use instead of failing forever.
					h.HostKeyPub = ""
				}
				if h.OSName == "" {
					h.OSName = existing.OSName
				}
				if h.OSFamily == "" {
					h.OSFamily = existing.OSFamily
				}
				if h.ShellType == "" {
					h.ShellType = existing.ShellType
				}
				if h.DefaultWSLDistro == "" {
					h.DefaultWSLDistro = existing.DefaultWSLDistro
				}
				s.state.Hosts[i] = h
				found = true
				break
			}
		}
		if !found {
			if h.IsLocal {
				s.state.Hosts = append([]HostMeta{h}, s.state.Hosts...)
			} else {
				s.state.Hosts = append(s.state.Hosts, h)
			}
		}
	}
	if err := s.saveLocked(); err != nil {
		return HostMeta{}, err
	}
	return h, nil
}

// sameSSHEndpoint reports whether two host configs point at the same SSH server,
// i.e. whether a stored host key is still valid.
func sameSSHEndpoint(a, b HostMeta) bool {
	if a.ConnMode == "relay" || b.ConnMode == "relay" {
		return a.ConnMode == b.ConnMode && a.RelayID == b.RelayID && a.RelayNodeID == b.RelayNodeID
	}
	return strings.EqualFold(strings.TrimSpace(a.Host), strings.TrimSpace(b.Host)) && a.Port == b.Port
}

func (s *Store) UpdateHostKeyPub(hostID, pubLine string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Hosts {
		if s.state.Hosts[i].ID == hostID {
			s.state.Hosts[i].HostKeyPub = pubLine
			return s.saveLocked()
		}
	}
	return errors.New("host not found")
}

func (s *Store) UpdateHostOS(hostID, osName string) error {
	return s.UpdateHostPlatform(hostID, osName, "", "")
}

func (s *Store) UpdateHostPlatform(hostID, osName, osFamily, shellType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Hosts {
		if s.state.Hosts[i].ID == hostID {
			changed := false
			if osName != "" && s.state.Hosts[i].OSName != osName {
				s.state.Hosts[i].OSName = osName
				changed = true
			}
			if osFamily != "" && s.state.Hosts[i].OSFamily != osFamily {
				s.state.Hosts[i].OSFamily = osFamily
				changed = true
			}
			if shellType != "" && s.state.Hosts[i].ShellType != shellType {
				s.state.Hosts[i].ShellType = shellType
				changed = true
			}
			if !changed {
				return nil
			}
			return s.saveLocked()
		}
	}
	return nil
}

func (s *Store) UpdateHostBookmarks(hostID string, bookmarks []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Hosts {
		if s.state.Hosts[i].ID == hostID {
			s.state.Hosts[i].Bookmarks = bookmarks
			return s.saveLocked()
		}
	}
	return errors.New("host not found")
}

func (s *Store) UpdateHostNginxDir(hostID, nginxDir string) (HostMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Hosts {
		if s.state.Hosts[i].ID == hostID {
			s.state.Hosts[i].NginxDir = nginxDir
			if err := s.saveLocked(); err != nil {
				return HostMeta{}, err
			}
			return s.state.Hosts[i], nil
		}
	}
	return HostMeta{}, errors.New("host not found")
}

func (s *Store) DeleteHost(id string) error {
	if IsLocalHostID(id) {
		return apperr.New("store.local_host_undeletable", "the built-in local node cannot be deleted")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.Hosts[:0]
	for _, h := range s.state.Hosts {
		if h.ID != id {
			next = append(next, h)
		}
	}
	s.state.Hosts = next
	// Clear references to the deleted host. Jump-mode hosts keep ConnMode "jump"
	// so they fail with "no jump host selected" instead of silently going direct.
	for i := range s.state.Hosts {
		if s.state.Hosts[i].JumpHostID == id {
			s.state.Hosts[i].JumpHostID = ""
		}
	}
	for i := range s.state.Relays {
		if s.state.Relays[i].ManagedHostID == id {
			s.state.Relays[i].ManagedHostID = ""
		}
	}
	// Cascade remove workbench items and git repos bound to deleted host
	wb := s.state.Workbench[:0]
	for _, w := range s.state.Workbench {
		if w.HostID != id {
			wb = append(wb, w)
		}
	}
	s.state.Workbench = wb
	gr := s.state.GitRepos[:0]
	for _, r := range s.state.GitRepos {
		if r.HostID != id {
			gr = append(gr, r)
		}
	}
	s.state.GitRepos = gr
	dc := s.state.DBConns[:0]
	for _, c := range s.state.DBConns {
		if c.HostID != id {
			dc = append(dc, c)
		}
	}
	s.state.DBConns = dc
	cp := s.state.ComposeProjects[:0]
	for _, p := range s.state.ComposeProjects {
		if p.HostID != id {
			cp = append(cp, p)
		}
	}
	s.state.ComposeProjects = cp
	return s.saveLocked()
}

// --- Groups ---

func (s *Store) ListGroups() []ServiceGroup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ServiceGroup, len(s.state.Groups))
	copy(out, s.state.Groups)
	return out
}

func (s *Store) SaveGroup(g ServiceGroup) (ServiceGroup, error) {
	if g.Name == "" {
		return ServiceGroup{}, apperr.New("store.group_name_required", "group name cannot be empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if g.ID == "" {
		g.ID = NewID("grp")
		s.state.Groups = append(s.state.Groups, g)
	} else {
		updated := false
		for i := range s.state.Groups {
			if s.state.Groups[i].ID == g.ID {
				s.state.Groups[i].Name = g.Name
				updated = true
				break
			}
		}
		if !updated {
			s.state.Groups = append(s.state.Groups, g)
		}
	}
	return g, s.saveLocked()
}

func (s *Store) DeleteGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.Groups[:0]
	for _, g := range s.state.Groups {
		if g.ID != id {
			next = append(next, g)
		}
	}
	s.state.Groups = next
	for i := range s.state.Workbench {
		if s.state.Workbench[i].GroupID == id {
			s.state.Workbench[i].GroupID = ""
		}
	}
	return s.saveLocked()
}

// --- Host Groups ---

func (s *Store) hostGroupExistsLocked(id string) bool {
	for _, g := range s.state.HostGroups {
		if g.ID == id {
			return true
		}
	}
	return false
}

func (s *Store) ListHostGroups() []HostGroup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]HostGroup, len(s.state.HostGroups))
	copy(out, s.state.HostGroups)
	return out
}

// SaveHostGroup creates a group when ID is empty, otherwise renames it.
func (s *Store) SaveHostGroup(g HostGroup) (HostGroup, error) {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" {
		return HostGroup{}, apperr.New("store.group_name_required", "group name cannot be empty")
	}
	if len([]rune(g.Name)) > 40 {
		return HostGroup{}, apperr.New("store.group_name_too_long", "group name cannot exceed {max} characters", "max", 40)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.state.HostGroups {
		if existing.Name == g.Name && existing.ID != g.ID {
			return HostGroup{}, apperr.New("store.host_group_exists", `a host group named "{name}" already exists`, "name", g.Name)
		}
	}
	if g.ID == "" {
		g.ID = NewID("hgrp")
		s.state.HostGroups = append(s.state.HostGroups, g)
		return g, s.saveLocked()
	}
	for i := range s.state.HostGroups {
		if s.state.HostGroups[i].ID == g.ID {
			s.state.HostGroups[i].Name = g.Name
			return g, s.saveLocked()
		}
	}
	return HostGroup{}, apperr.New("store.host_group_not_found", "host group not found")
}

// DeleteHostGroup removes the group and moves its hosts back to ungrouped.
// Hosts themselves are never deleted here.
func (s *Store) DeleteHostGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.HostGroups[:0]
	for _, g := range s.state.HostGroups {
		if g.ID != id {
			next = append(next, g)
		}
	}
	s.state.HostGroups = next
	for i := range s.state.Hosts {
		if s.state.Hosts[i].GroupID == id {
			s.state.Hosts[i].GroupID = ""
		}
	}
	return s.saveLocked()
}

// SetHostGroup moves one host into a group ("" = ungrouped) without touching
// any other host field.
func (s *Store) SetHostGroup(hostID, groupID string) (HostMeta, error) {
	if IsLocalHostID(hostID) {
		return HostMeta{}, apperr.New("store.local_host_no_group", "the built-in local node is always shown at the top and cannot be grouped")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if groupID != "" && !s.hostGroupExistsLocked(groupID) {
		return HostMeta{}, apperr.New("store.host_group_not_found", "host group not found")
	}
	for i := range s.state.Hosts {
		if s.state.Hosts[i].ID == hostID {
			s.state.Hosts[i].GroupID = groupID
			return s.state.Hosts[i], s.saveLocked()
		}
	}
	return HostMeta{}, apperr.New("store.host_not_found", "host not found")
}

// --- Recent ---

func (s *Store) recentTargetExistsLocked(kind, id string) bool {
	switch kind {
	case "host":
		for _, h := range s.state.Hosts {
			if h.ID == id {
				return true
			}
		}
	case "service":
		for _, w := range s.state.Workbench {
			if w.ID == id {
				return true
			}
		}
	}
	return false
}

// liveRecentLocked drops entries whose host or service no longer exists, so
// deletes elsewhere never need to cascade into the recent list.
func (s *Store) liveRecentLocked() []RecentItem {
	out := make([]RecentItem, 0, len(s.state.Recent))
	for _, r := range s.state.Recent {
		if s.recentTargetExistsLocked(r.Kind, r.ID) {
			out = append(out, r)
		}
	}
	return out
}

// ListRecent returns the recent list, newest first.
func (s *Store) ListRecent() []RecentItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.liveRecentLocked()
}

// TouchRecent moves (or adds) an entry to the front and returns the new list.
func (s *Store) TouchRecent(kind, id string, at int64) ([]RecentItem, error) {
	if kind != "host" && kind != "service" {
		return nil, apperr.New("store.recent_kind_unknown", `unknown recent item type "{kind}"`, "kind", kind)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.recentTargetExistsLocked(kind, id) {
		return nil, apperr.New("store.recent_target_not_found", "host or service not found")
	}
	next := []RecentItem{{Kind: kind, ID: id, At: at}}
	for _, r := range s.liveRecentLocked() {
		if r.Kind == kind && r.ID == id {
			continue
		}
		if len(next) >= MaxRecentItems {
			break
		}
		next = append(next, r)
	}
	s.state.Recent = next
	out := make([]RecentItem, len(next))
	copy(out, next)
	return out, s.saveLocked()
}

// --- Workbench ---

func (s *Store) ListWorkbench() []WorkbenchItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]WorkbenchItem, len(s.state.Workbench))
	copy(out, s.state.Workbench)
	return out
}

func (s *Store) SaveWorkbenchItem(item WorkbenchItem) (WorkbenchItem, error) {
	if item.Title == "" || item.HostID == "" {
		return WorkbenchItem{}, apperr.New("store.workbench_title_host_required", "card title and host cannot be empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.ID == "" {
		item.ID = NewID("wb")
		s.state.Workbench = append([]WorkbenchItem{item}, s.state.Workbench...)
	} else {
		found := false
		for i := range s.state.Workbench {
			if s.state.Workbench[i].ID == item.ID {
				s.state.Workbench[i] = item
				found = true
				break
			}
		}
		if !found {
			s.state.Workbench = append([]WorkbenchItem{item}, s.state.Workbench...)
		}
	}
	return item, s.saveLocked()
}

func (s *Store) RemoveWorkbenchItem(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.Workbench[:0]
	for _, w := range s.state.Workbench {
		if w.ID != id {
			next = append(next, w)
		}
	}
	s.state.Workbench = next
	return s.saveLocked()
}

// --- Git Repos ---

func (s *Store) ListGitRepos(hostID string) []GitRepoBinding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []GitRepoBinding
	for _, r := range s.state.GitRepos {
		if hostID == "" || r.HostID == hostID {
			out = append(out, r)
		}
	}
	if out == nil {
		out = []GitRepoBinding{}
	}
	return out
}

func (s *Store) GetGitRepo(id string) (GitRepoBinding, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.state.GitRepos {
		if r.ID == id {
			return r, true
		}
	}
	return GitRepoBinding{}, false
}

func (s *Store) SaveGitRepo(r GitRepoBinding) (GitRepoBinding, error) {
	if r.HostID == "" || r.Path == "" {
		return GitRepoBinding{}, apperr.New("store.git_repo_host_path_required", "host and repository path cannot be empty")
	}
	if r.PullStrategy == "" {
		r.PullStrategy = "ff-only"
	}
	if r.AuthMode == "" {
		r.AuthMode = "server_local"
	}
	if r.Name == "" {
		r.Name = remotePathBase(r.Path)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.ID == "" {
		r.ID = NewID("git")
		s.state.GitRepos = append(s.state.GitRepos, r)
	} else {
		found := false
		for i := range s.state.GitRepos {
			if s.state.GitRepos[i].ID == r.ID {
				s.state.GitRepos[i] = r
				found = true
				break
			}
		}
		if !found {
			s.state.GitRepos = append(s.state.GitRepos, r)
		}
	}
	return r, s.saveLocked()
}

func (s *Store) DeleteGitRepo(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.GitRepos[:0]
	for _, r := range s.state.GitRepos {
		if r.ID != id {
			next = append(next, r)
		}
	}
	s.state.GitRepos = next
	return s.saveLocked()
}

// --- Git Cred Metas ---

func (s *Store) ListGitCredMetas() []GitCredMeta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]GitCredMeta, len(s.state.GitCredMetas))
	copy(out, s.state.GitCredMetas)
	return out
}

func (s *Store) SaveGitCredMeta(m GitCredMeta) (GitCredMeta, error) {
	if m.Label == "" {
		return GitCredMeta{}, apperr.New("store.git_cred_name_required", "credential name cannot be empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.ID == "" {
		m.ID = NewID("gc")
		s.state.GitCredMetas = append(s.state.GitCredMetas, m)
	} else {
		found := false
		for i := range s.state.GitCredMetas {
			if s.state.GitCredMetas[i].ID == m.ID {
				s.state.GitCredMetas[i] = m
				found = true
				break
			}
		}
		if !found {
			s.state.GitCredMetas = append(s.state.GitCredMetas, m)
		}
	}
	return m, s.saveLocked()
}

func (s *Store) DeleteGitCredMeta(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.GitCredMetas[:0]
	for _, m := range s.state.GitCredMetas {
		if m.ID != id {
			next = append(next, m)
		}
	}
	s.state.GitCredMetas = next
	return s.saveLocked()
}

// --- Settings ---

func (s *Store) GetSettings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Settings
}

func (s *Store) SaveSettings(cfg Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	normalizeSettings(&cfg)
	s.state.Settings = cfg
	return s.saveLocked()
}

// SetLanguage stores the UI language preference. It works while the vault is
// locked: the plaintext prefs are always written, and the encrypted state is
// updated too when it is available.
func (s *Store) SetLanguage(lang string, unlocked bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Settings.Language = lang
	if s.secure != nil && !unlocked {
		return s.savePublicPrefsLocked()
	}
	return s.saveLocked()
}

// --- DB Connections ---

func (s *Store) ListDBConns(hostID string) []DBConnMeta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []DBConnMeta
	for _, c := range s.state.DBConns {
		if hostID == "" || c.HostID == hostID {
			out = append(out, c)
		}
	}
	if out == nil {
		out = []DBConnMeta{}
	}
	return out
}

func (s *Store) GetDBConn(id string) (DBConnMeta, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.state.DBConns {
		if c.ID == id {
			return c, true
		}
	}
	return DBConnMeta{}, false
}

func (s *Store) SaveDBConn(c DBConnMeta) (DBConnMeta, error) {
	if c.HostID == "" || c.Engine == "" {
		return DBConnMeta{}, apperr.New("store.db_conn_host_engine_required", "host and database type cannot be empty")
	}
	if c.Addr == "" {
		c.Addr = "127.0.0.1"
	}
	if c.Port <= 0 {
		switch c.Engine {
		case "mysql":
			c.Port = 3306
		case "redis":
			c.Port = 6379
		case "postgres":
			c.Port = 5432
		case "mongo":
			c.Port = 27017
		}
	}
	if c.Source == "" {
		c.Source = "host"
	}
	if c.Name == "" {
		c.Name = fmt.Sprintf("%s (%s:%d)", c.Engine, c.Addr, c.Port)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.ID == "" {
		c.ID = NewID("db")
		s.state.DBConns = append(s.state.DBConns, c)
	} else {
		found := false
		for i := range s.state.DBConns {
			if s.state.DBConns[i].ID == c.ID {
				s.state.DBConns[i] = c
				found = true
				break
			}
		}
		if !found {
			s.state.DBConns = append(s.state.DBConns, c)
		}
	}
	return c, s.saveLocked()
}

func (s *Store) DeleteDBConn(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.DBConns[:0]
	for _, c := range s.state.DBConns {
		if c.ID != id {
			next = append(next, c)
		}
	}
	s.state.DBConns = next
	return s.saveLocked()
}

// --- Compose Projects ---

func (s *Store) ListComposeProjects(hostID string) []ComposeProjectMeta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []ComposeProjectMeta
	for _, p := range s.state.ComposeProjects {
		if hostID == "" || p.HostID == hostID {
			out = append(out, p)
		}
	}
	if out == nil {
		out = []ComposeProjectMeta{}
	}
	return out
}

func (s *Store) SaveComposeProject(p ComposeProjectMeta) (ComposeProjectMeta, error) {
	if p.HostID == "" || p.ConfigPath == "" {
		return ComposeProjectMeta{}, apperr.New("store.compose_host_path_required", "host and Compose file path cannot be empty")
	}
	if p.Workdir == "" {
		p.Workdir = remotePathDir(p.ConfigPath)
	}
	if p.Name == "" {
		p.Name = remotePathBase(p.Workdir)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = NewID("cmp")
		s.state.ComposeProjects = append(s.state.ComposeProjects, p)
	} else {
		found := false
		for i := range s.state.ComposeProjects {
			if s.state.ComposeProjects[i].ID == p.ID {
				s.state.ComposeProjects[i] = p
				found = true
				break
			}
		}
		if !found {
			s.state.ComposeProjects = append(s.state.ComposeProjects, p)
		}
	}
	return p, s.saveLocked()
}

func (s *Store) DeleteComposeProject(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.ComposeProjects[:0]
	for _, p := range s.state.ComposeProjects {
		if p.ID != id {
			next = append(next, p)
		}
	}
	s.state.ComposeProjects = next
	return s.saveLocked()
}

// --- Relays ---

func (s *Store) ListRelays() []RelayProfile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]RelayProfile, len(s.state.Relays))
	copy(out, s.state.Relays)
	return out
}

func (s *Store) GetRelay(id string) (RelayProfile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.state.Relays {
		if r.ID == id {
			return r, true
		}
	}
	return RelayProfile{}, false
}

func (s *Store) SaveRelay(rp RelayProfile) (RelayProfile, error) {
	rp.Name = strings.TrimSpace(rp.Name)
	rp.Endpoint = strings.TrimSpace(rp.Endpoint)
	if rp.Name == "" || rp.Endpoint == "" {
		return RelayProfile{}, apperr.New("store.relay_name_endpoint_required", "relay server name and address cannot be empty")
	}
	if rp.Kind != "official" && rp.Kind != "self_hosted" {
		rp.Kind = "self_hosted"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rp.ID == "" {
		rp.ID = NewID("relay")
		s.state.Relays = append(s.state.Relays, rp)
	} else {
		found := false
		for i := range s.state.Relays {
			if s.state.Relays[i].ID == rp.ID {
				s.state.Relays[i] = rp
				found = true
				break
			}
		}
		if !found {
			s.state.Relays = append(s.state.Relays, rp)
		}
	}
	return rp, s.saveLocked()
}

func (s *Store) DeleteRelay(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.Relays[:0]
	for _, r := range s.state.Relays {
		if r.ID != id {
			next = append(next, r)
		}
	}
	s.state.Relays = next
	return s.saveLocked()
}
