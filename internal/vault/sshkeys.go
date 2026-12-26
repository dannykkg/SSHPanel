package vault

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/apperr"
)

// ParseKeyInfo checks a private key (with optional passphrase) and returns its
// public key line and SHA256 fingerprint.
func ParseKeyInfo(pemBytes, passphrase []byte) (pub, fp string, err error) {
	var raw any
	if len(passphrase) > 0 {
		raw, err = ssh.ParseRawPrivateKeyWithPassphrase(pemBytes, passphrase)
	} else {
		raw, err = ssh.ParseRawPrivateKey(pemBytes)
	}
	if err != nil {
		var missing *ssh.PassphraseMissingError
		if errors.As(err, &missing) {
			return "", "", apperr.New("vault.key_passphrase_required", "this private key is encrypted; enter its passphrase")
		}
		return "", "", apperr.Wrap(err, "vault.key_invalid", "the private key cannot be read (wrong format or passphrase)")
	}
	signer, err := ssh.NewSignerFromKey(raw)
	if err != nil {
		return "", "", apperr.Wrap(err, "vault.key_invalid", "the private key cannot be read (wrong format or passphrase)")
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), ssh.FingerprintSHA256(signer.PublicKey()), nil
}

func newKeyID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "key_" + hex.EncodeToString(b)
}

// AddSSHKey stores a key in the library. A key whose fingerprint is already
// there is not duplicated: the existing ID is returned (and created=false).
func (v *Vault) AddSSHKey(name string, pemBytes, passphrase []byte) (id string, created bool, err error) {
	pub, fp, err := ParseKeyInfo(pemBytes, passphrase)
	if err != nil {
		return "", false, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return "", false, ErrVaultLocked
	}
	for _, k := range v.secrets.SSHKeys {
		if k.Fingerprint == fp {
			// Same key, maybe now with a passphrase that works: keep it current.
			if len(passphrase) > 0 && len(k.Passphrase) == 0 {
				k.Passphrase = cloneBytes(passphrase)
				return k.ID, false, v.persistLocked()
			}
			return k.ID, false, nil
		}
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = fp[len(fp)-8:]
	}
	k := &SSHKeySecret{
		ID: newKeyID(), Name: name, PrivateKeyPEM: cloneBytes(pemBytes), Passphrase: cloneBytes(passphrase),
		PublicKey: pub, Fingerprint: fp, CreatedAt: time.Now().Unix(),
	}
	v.secrets.SSHKeys[k.ID] = k
	v.lastActivity = time.Now()
	return k.ID, true, v.persistLocked()
}

// RenameSSHKey changes a key's display name.
func (v *Vault) RenameSSHKey(id, name string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	k, ok := v.secrets.SSHKeys[id]
	if !ok {
		return apperr.New("vault.ssh_key_not_found", "SSH key not found")
	}
	if n := strings.TrimSpace(name); n != "" {
		k.Name = n
	}
	return v.persistLocked()
}

// RotateSSHKey replaces the key material of id; every host referencing it uses
// the new key from the next connection on.
func (v *Vault) RotateSSHKey(id string, pemBytes, passphrase []byte) error {
	pub, fp, err := ParseKeyInfo(pemBytes, passphrase)
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	k, ok := v.secrets.SSHKeys[id]
	if !ok {
		return apperr.New("vault.ssh_key_not_found", "SSH key not found")
	}
	for _, other := range v.secrets.SSHKeys {
		if other.ID != id && other.Fingerprint == fp {
			return apperr.New("vault.ssh_key_duplicate", "this key is already in the library as {name}", "name", other.Name)
		}
	}
	k.Zero()
	k.PrivateKeyPEM, k.Passphrase = cloneBytes(pemBytes), cloneBytes(passphrase)
	k.PublicKey, k.Fingerprint = pub, fp
	return v.persistLocked()
}

// DeleteSSHKey removes a key that no host uses.
func (v *Vault) DeleteSSHKey(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	k, ok := v.secrets.SSHKeys[id]
	if !ok {
		return nil
	}
	n := 0
	for _, h := range v.secrets.HostCreds {
		if h.KeyRef == id {
			n++
		}
	}
	if n > 0 {
		return apperr.New("vault.ssh_key_in_use", "{n} {n|host still uses|hosts still use} this key", "n", n)
	}
	k.Zero()
	delete(v.secrets.SSHKeys, id)
	return v.persistLocked()
}

// ListSSHKeys returns the library without secrets, newest first.
func (v *Vault) ListSSHKeys() ([]SSHKeyMeta, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return nil, ErrVaultLocked
	}
	users := map[string][]string{}
	for hid, h := range v.secrets.HostCreds {
		if h.KeyRef != "" {
			users[h.KeyRef] = append(users[h.KeyRef], hid)
		}
	}
	out := make([]SSHKeyMeta, 0, len(v.secrets.SSHKeys))
	for _, k := range v.secrets.SSHKeys {
		hosts := users[k.ID]
		sort.Strings(hosts)
		if hosts == nil {
			hosts = []string{}
		}
		out = append(out, SSHKeyMeta{ID: k.ID, Name: k.Name, PublicKey: k.PublicKey, Fingerprint: k.Fingerprint, Encrypted: len(k.Passphrase) > 0, CreatedAt: k.CreatedAt, HostIDs: hosts})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// SetHostKeyRef makes hostID authenticate with library key keyID (keeping any
// stored password, used e.g. for sudo).
func (v *Vault) SetHostKeyRef(hostID, keyID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	if _, ok := v.secrets.SSHKeys[keyID]; !ok {
		return apperr.New("vault.ssh_key_not_found", "SSH key not found")
	}
	sec := &HostSecret{KeyRef: keyID}
	if old, ok := v.secrets.HostCreds[hostID]; ok {
		sec.Password = cloneBytes(old.Password)
		old.Zero()
	}
	v.secrets.HostCreds[hostID] = sec
	v.lastActivity = time.Now()
	return v.persistLocked()
}

// HostKeyRef returns the library key a host uses ("" when inline or none).
func (v *Vault) HostKeyRef(hostID string) string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return ""
	}
	if h, ok := v.secrets.HostCreds[hostID]; ok {
		return h.KeyRef
	}
	return ""
}

// GetSSHKeyCopy returns a copy of a library key (caller must Zero it).
func (v *Vault) GetSSHKeyCopy(id string) (*SSHKeySecret, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return nil, ErrVaultLocked
	}
	k, ok := v.secrets.SSHKeys[id]
	if !ok {
		return nil, apperr.New("vault.ssh_key_not_found", "SSH key not found")
	}
	cp := *k
	cp.PrivateKeyPEM, cp.Passphrase = cloneBytes(k.PrivateKeyPEM), cloneBytes(k.Passphrase)
	return &cp, nil
}
