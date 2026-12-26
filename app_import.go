package main

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/apperr"
	"sshpanel/internal/sshconfig"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

// SSHImportCandidate is one host from ~/.ssh/config shown in the import preview.
type SSHImportCandidate struct {
	Alias       string `json:"alias"`       // alias in ~/.ssh/config
	ImportAlias string `json:"importAlias"` // valid, unused SSHPanel alias
	HostName    string `json:"hostName"`
	User        string `json:"user"`
	Port        int    `json:"port"`
	KeyPath     string `json:"keyPath,omitempty"`
	// KeyStatus: "ok" | "encrypted" (needs passphrase) | "missing" (file not
	// found) | "none" (no key; password must be added later) | "inlibrary".
	KeyStatus      string `json:"keyStatus"`
	KeyFingerprint string `json:"keyFingerprint,omitempty"`
	ProxyJump      string `json:"proxyJump,omitempty"`
	JumpAlias      string `json:"jumpAlias,omitempty"` // first hop resolved to a config alias
	Exists         bool   `json:"exists"`              // a host with this address/user/port already exists
	Source         string `json:"source"`
}

type SSHImportScan struct {
	ConfigPath string               `json:"configPath"`
	Found      bool                 `json:"found"`
	Candidates []SSHImportCandidate `json:"candidates"`
	Warnings   []string             `json:"warnings"`
}

var reAliasBad = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func sanitizeAlias(a string) string {
	a = strings.Trim(reAliasBad.ReplaceAllString(a, "-"), "-")
	if len(a) > 48 {
		a = a[:48]
	}
	if a == "" || a == "local" {
		a = "host-" + a
	}
	return a
}

// keyInfo inspects a private key file without a passphrase.
func keyInfo(p string) (status, fp string) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return "missing", ""
	}
	if len(raw) > 64<<10 {
		return "missing", ""
	}
	defer clear(raw)
	if _, fp, err := vault.ParseKeyInfo(raw, nil); err == nil {
		return "ok", fp
	} else {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == "vault.key_passphrase_required" {
			if pub, err := os.ReadFile(p + ".pub"); err == nil {
				if pk, _, _, _, err := ssh.ParseAuthorizedKey(pub); err == nil {
					return "encrypted", ssh.FingerprintSHA256(pk)
				}
			}
			return "encrypted", ""
		}
	}
	return "missing", ""
}

// ScanSSHConfig reads ~/.ssh/config and returns an import preview. Nothing is saved.
func (a *App) ScanSSHConfig() (SSHImportScan, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return SSHImportScan{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return SSHImportScan{}, err
	}
	cfgPath := filepath.Join(home, ".ssh", "config")
	scan := SSHImportScan{ConfigPath: cfgPath, Candidates: []SSHImportCandidate{}, Warnings: []string{}}
	res, err := sshconfig.Parse(cfgPath, home)
	if errors.Is(err, os.ErrNotExist) {
		return scan, nil
	}
	if err != nil {
		return scan, apperr.Wrap(err, "app.ssh_config_read_failed", "cannot read {path}", "path", cfgPath)
	}
	scan.Found = true
	scan.Warnings = append(scan.Warnings, res.Warnings...)

	libFP := map[string]bool{}
	if keys, err := a.vault.ListSSHKeys(); err == nil {
		for _, k := range keys {
			libFP[k.Fingerprint] = true
		}
	}
	existing := a.store.ListHosts()
	used := map[string]bool{}
	for _, h := range existing {
		used[h.Alias] = true
	}
	aliases := map[string]bool{}
	for _, e := range res.Entries {
		aliases[e.Alias] = true
	}
	for _, e := range res.Entries {
		c := SSHImportCandidate{Alias: e.Alias, HostName: e.HostName, User: e.User, Port: e.Port, ProxyJump: e.ProxyJump, Source: e.Source}
		if c.User == "" {
			if u, err := user.Current(); err == nil {
				c.User = u.Username
				if i := strings.LastIndexAny(c.User, `\`); i >= 0 { // DOMAIN\name on Windows
					c.User = c.User[i+1:]
				}
			}
		}
		for _, h := range existing {
			if !h.IsLocal && strings.EqualFold(h.Host, c.HostName) && h.Port == c.Port && h.Username == c.User {
				c.Exists = true
			}
		}
		// Pick an alias: the config alias when valid and free, else a variant.
		base := sanitizeAlias(e.Alias)
		alias := base
		for i := 2; used[alias]; i++ {
			alias = fmt.Sprintf("%s-%d", base, i)
		}
		used[alias] = true
		c.ImportAlias = alias

		files := e.IdentityFiles
		explicit := len(files) > 0
		if !explicit {
			files = sshconfig.DefaultIdentityFiles(home)
		}
		c.KeyStatus = "none"
		for _, f := range files {
			st, fp := keyInfo(f)
			if st == "missing" {
				if explicit && c.KeyPath == "" {
					c.KeyPath, c.KeyStatus = f, "missing"
				}
				continue
			}
			c.KeyPath, c.KeyStatus, c.KeyFingerprint = f, st, fp
			if fp != "" && libFP[fp] {
				c.KeyStatus = "inlibrary"
			}
			break
		}
		if hops := sshconfig.ParseProxyJump(e.ProxyJump); len(hops) > 0 {
			first := hops[0]
			if aliases[first.Host] && first.User == "" && first.Port == 0 {
				c.JumpAlias = first.Host
			}
			if len(hops) > 1 {
				scan.Warnings = append(scan.Warnings, fmt.Sprintf("%s: ProxyJump has %d hops; only the last hop is linked", e.Alias, len(hops)))
			}
		}
		scan.Candidates = append(scan.Candidates, c)
	}
	return scan, nil
}

type SSHImportItem struct {
	Alias       string `json:"alias"`       // config alias (from the scan)
	ImportAlias string `json:"importAlias"` // possibly edited by the user
	Name        string `json:"name,omitempty"`
}

type SSHImportRequest struct {
	Items []SSHImportItem `json:"items"`
	// Passphrases for encrypted key files, keyed by key path.
	Passphrases map[string]string `json:"passphrases"`
	GroupID     string            `json:"groupId,omitempty"`
}

type SSHImportResult struct {
	Imported   int      `json:"imported"`
	KeysAdded  int      `json:"keysAdded"`
	KeysReused int      `json:"keysReused"`
	NeedSecret []string `json:"needSecret"` // aliases imported without a usable key
	Warnings   []string `json:"warnings"`
}

// ImportSSHHosts saves the chosen hosts. Keys are copied into the Vault key
// library (deduplicated by fingerprint), so SSHPanel no longer reads ~/.ssh
// afterwards. ProxyJump is mapped to SSHPanel's jump host setting.
func (a *App) ImportSSHHosts(req SSHImportRequest) (SSHImportResult, error) {
	res := SSHImportResult{NeedSecret: []string{}, Warnings: []string{}}
	scan, err := a.ScanSSHConfig()
	if err != nil {
		return res, err
	}
	byAlias := map[string]SSHImportCandidate{}
	for _, c := range scan.Candidates {
		byAlias[c.Alias] = c
	}
	keyIDs := map[string]string{} // key path -> library key id
	saved := map[string]string{}  // config alias -> host id
	jumps := map[string][]sshconfig.JumpHop{}
	for _, it := range req.Items {
		c, ok := byAlias[it.Alias]
		if !ok {
			res.Warnings = append(res.Warnings, it.Alias+": not found in ~/.ssh/config")
			continue
		}
		alias := strings.TrimSpace(it.ImportAlias)
		if alias == "" {
			alias = c.ImportAlias
		}
		name := strings.TrimSpace(it.Name)
		if name == "" {
			name = c.Alias
		}
		keyID := ""
		if c.KeyPath != "" && c.KeyStatus != "missing" && c.KeyStatus != "none" {
			if id, ok := keyIDs[c.KeyPath]; ok {
				keyID = id
				res.KeysReused++
			} else if raw, err := os.ReadFile(c.KeyPath); err == nil && len(raw) <= 64<<10 {
				pass := []byte(req.Passphrases[c.KeyPath])
				id, created, err := a.vault.AddSSHKey(filepath.Base(c.KeyPath), raw, pass)
				clear(raw)
				clear(pass)
				if err != nil {
					res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %s", c.Alias, err.Error()))
				} else {
					keyID = id
					keyIDs[c.KeyPath] = id
					if created {
						res.KeysAdded++
					} else {
						res.KeysReused++
					}
				}
			}
		}
		meta := store.HostMeta{
			Alias:    alias,
			Name:     name,
			Host:     c.HostName,
			Port:     c.Port,
			Username: c.User,
			AuthType: "ssh_key",
			GroupID:  req.GroupID,
		}
		if keyID == "" {
			meta.AuthType = "password"
		}
		// Store directly: hosts without a key are saved too and flagged so the
		// user can add a password later.
		h, err := a.store.SaveHost(meta)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %s", c.Alias, err.Error()))
			continue
		}
		if keyID != "" {
			if err := a.vault.SetHostKeyRef(h.ID, keyID); err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %s", c.Alias, err.Error()))
			}
		} else {
			res.NeedSecret = append(res.NeedSecret, alias)
		}
		saved[c.Alias] = h.ID
		if hops := sshconfig.ParseProxyJump(c.ProxyJump); len(hops) > 0 {
			jumps[c.Alias] = hops
		}
		res.Imported++
	}

	// Link ProxyJump: the last hop is the bastion SSHPanel dials through; it
	// must be a host that exists (imported now or before).
	all := a.store.ListHosts()
	findHost := func(hop sshconfig.JumpHop) string {
		if id, ok := saved[hop.Host]; ok && hop.User == "" && hop.Port == 0 {
			return id
		}
		for _, h := range all {
			if h.IsLocal {
				continue
			}
			if h.Alias == hop.Host && hop.User == "" && hop.Port == 0 {
				return h.ID
			}
			port := hop.Port
			if port == 0 {
				port = 22
			}
			if strings.EqualFold(h.Host, hop.Host) && h.Port == port && (hop.User == "" || hop.User == h.Username) {
				return h.ID
			}
		}
		return ""
	}
	for cfgAlias, hops := range jumps {
		hid := saved[cfgAlias]
		jumpID := findHost(hops[len(hops)-1])
		if jumpID == "" || jumpID == hid {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: jump host %s is not in SSHPanel; add it and set it in the host settings", cfgAlias, hops[len(hops)-1].Host))
			continue
		}
		h, ok := a.store.GetHost(hid)
		if !ok {
			continue
		}
		h.ConnMode, h.JumpHostID = "jump", jumpID
		if _, err := a.store.SaveHost(h); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %s", cfgAlias, err.Error()))
		}
	}
	return res, nil
}

// --- Shared SSH key library ---

func (a *App) ListSSHKeys() ([]vault.SSHKeyMeta, error) { return a.vault.ListSSHKeys() }

func (a *App) AddSSHKey(name, privateKeyPEM, passphrase string) (string, error) {
	pem, pass := []byte(privateKeyPEM), []byte(passphrase)
	defer clear(pem)
	defer clear(pass)
	id, _, err := a.vault.AddSSHKey(name, pem, pass)
	return id, err
}

func (a *App) RenameSSHKey(id, name string) error { return a.vault.RenameSSHKey(id, name) }

func (a *App) RotateSSHKey(id, privateKeyPEM, passphrase string) error {
	pem, pass := []byte(privateKeyPEM), []byte(passphrase)
	defer clear(pem)
	defer clear(pass)
	if err := a.vault.RotateSSHKey(id, pem, pass); err != nil {
		return err
	}
	// Reconnect hosts using the key so the new one takes effect.
	if keys, err := a.vault.ListSSHKeys(); err == nil {
		for _, k := range keys {
			if k.ID == id {
				for _, hid := range k.HostIDs {
					a.pool.CloseHost(hid)
				}
			}
		}
	}
	return nil
}

func (a *App) DeleteSSHKey(id string) error { return a.vault.DeleteSSHKey(id) }

// SetHostSSHKey makes a host use a library key.
func (a *App) SetHostSSHKey(hostID, keyID string) error {
	if err := a.vault.SetHostKeyRef(hostID, keyID); err != nil {
		return err
	}
	if h, ok := a.store.GetHost(hostID); ok && h.AuthType != "ssh_key" {
		h.AuthType = "ssh_key"
		if _, err := a.store.SaveHost(h); err != nil {
			return err
		}
	}
	a.pool.CloseHost(hostID)
	return nil
}

func (a *App) GetHostSSHKeyRef(hostID string) string { return a.vault.HostKeyRef(hostID) }
