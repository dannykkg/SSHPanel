package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/argon2"

	"sshpanel/internal/apperr"
	"sshpanel/internal/store"
)

const (
	StateUninitialized = "uninitialized"
	StateLocked        = "locked"
	StateUnlocked      = "unlocked"
)

var (
	ErrVaultUninitialized = apperr.New("vault.uninitialized", "vault is not initialized; create a master password first")
	ErrVaultLocked        = apperr.New("vault.locked", "vault is locked; enter the master password to unlock")
	ErrWrongPassword      = apperr.New("vault.wrong_password", "wrong master password")
	ErrAlreadyInitialized = apperr.New("vault.already_initialized", "vault is already initialized")
)

type Argon2Params struct {
	Time     uint32 `json:"time"`
	MemoryKB uint32 `json:"memoryKB"`
	Threads  uint8  `json:"threads"`
}

type VaultFile struct {
	Version    int          `json:"version"`
	KDF        string       `json:"kdf"`
	Salt       string       `json:"salt"`
	Argon2     Argon2Params `json:"argon2"`
	Nonce      string       `json:"nonce"`
	Ciphertext string       `json:"ciphertext"`
}

type HostSecret struct {
	Password      []byte `json:"password,omitempty"`
	PrivateKeyPEM []byte `json:"privateKeyPem,omitempty"`
	Passphrase    []byte `json:"passphrase,omitempty"`
	// KeyRef points at a shared key in VaultSecrets.SSHKeys. When set, the
	// key material comes from there (rotating the key updates every host).
	KeyRef string `json:"keyRef,omitempty"`
}

// SSHKeySecret is a private key stored once and referenced by many hosts.
type SSHKeySecret struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	PrivateKeyPEM []byte `json:"privateKeyPem"`
	Passphrase    []byte `json:"passphrase,omitempty"`
	PublicKey     string `json:"publicKey"`   // authorized_keys line
	Fingerprint   string `json:"fingerprint"` // SHA256:...
	CreatedAt     int64  `json:"createdAt"`
}

func (k *SSHKeySecret) Zero() {
	if k == nil {
		return
	}
	clear(k.PrivateKeyPEM)
	clear(k.Passphrase)
	k.PrivateKeyPEM, k.Passphrase = nil, nil
}

// SSHKeyMeta is the non-secret view of a shared key.
type SSHKeyMeta struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	PublicKey   string   `json:"publicKey"`
	Fingerprint string   `json:"fingerprint"`
	Encrypted   bool     `json:"encrypted"` // has a passphrase stored
	CreatedAt   int64    `json:"createdAt"`
	HostIDs     []string `json:"hostIds"`
}

func (h *HostSecret) Zero() {
	if h == nil {
		return
	}
	clear(h.Password)
	clear(h.PrivateKeyPEM)
	clear(h.Passphrase)
	h.Password = nil
	h.PrivateKeyPEM = nil
	h.Passphrase = nil
}

func (h *HostSecret) Clone() *HostSecret {
	if h == nil {
		return &HostSecret{}
	}
	return &HostSecret{
		Password:      cloneBytes(h.Password),
		PrivateKeyPEM: cloneBytes(h.PrivateKeyPEM),
		Passphrase:    cloneBytes(h.Passphrase),
		KeyRef:        h.KeyRef,
	}
}

type GitSecret struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"` // "ssh_key" | "https_token"
	PrivateKeyPEM []byte `json:"privateKeyPem,omitempty"`
	Passphrase    []byte `json:"passphrase,omitempty"`
	Token         []byte `json:"token,omitempty"`
	Username      string `json:"username,omitempty"`
}

type DBSecret struct {
	ID       string `json:"id"`
	Password []byte `json:"password,omitempty"`
}

type RelaySecret struct {
	ID          string `json:"id"`
	MasterToken []byte `json:"masterToken,omitempty"`
}

func (r *RelaySecret) Zero() {
	if r == nil {
		return
	}
	clear(r.MasterToken)
	r.MasterToken = nil
}

func (r *RelaySecret) Clone() *RelaySecret {
	if r == nil {
		return nil
	}
	return &RelaySecret{
		ID:          r.ID,
		MasterToken: cloneBytes(r.MasterToken),
	}
}

func (d *DBSecret) Zero() {
	if d == nil {
		return
	}
	clear(d.Password)
	d.Password = nil
}

func (d *DBSecret) Clone() *DBSecret {
	if d == nil {
		return nil
	}
	return &DBSecret{
		ID:       d.ID,
		Password: cloneBytes(d.Password),
	}
}

func (g *GitSecret) Zero() {
	if g == nil {
		return
	}
	clear(g.PrivateKeyPEM)
	clear(g.Passphrase)
	clear(g.Token)
	g.PrivateKeyPEM = nil
	g.Passphrase = nil
	g.Token = nil
}

func (g *GitSecret) Clone() *GitSecret {
	if g == nil {
		return nil
	}
	return &GitSecret{
		ID:            g.ID,
		Kind:          g.Kind,
		PrivateKeyPEM: cloneBytes(g.PrivateKeyPEM),
		Passphrase:    cloneBytes(g.Passphrase),
		Token:         cloneBytes(g.Token),
		Username:      g.Username,
	}
}

type VaultSecrets struct {
	HostCreds  map[string]*HostSecret   `json:"hostCreds"`
	GitCreds   map[string]*GitSecret    `json:"gitCreds"`
	DBCreds    map[string]*DBSecret     `json:"dbCreds,omitempty"`
	RelayCreds map[string]*RelaySecret  `json:"relayCreds,omitempty"`
	SSHKeys    map[string]*SSHKeySecret `json:"sshKeys,omitempty"`
	AppState   json.RawMessage          `json:"appState,omitempty"`
}

func newEmptySecrets() *VaultSecrets {
	return &VaultSecrets{
		HostCreds:  make(map[string]*HostSecret),
		GitCreds:   make(map[string]*GitSecret),
		DBCreds:    make(map[string]*DBSecret),
		RelayCreds: make(map[string]*RelaySecret),
		SSHKeys:    make(map[string]*SSHKeySecret),
	}
}

func (vs *VaultSecrets) Zero() {
	if vs == nil {
		return
	}
	for k, h := range vs.HostCreds {
		h.Zero()
		delete(vs.HostCreds, k)
	}
	for k, g := range vs.GitCreds {
		g.Zero()
		delete(vs.GitCreds, k)
	}
	for k, d := range vs.DBCreds {
		d.Zero()
		delete(vs.DBCreds, k)
	}
	for k, r := range vs.RelayCreds {
		r.Zero()
		delete(vs.RelayCreds, k)
	}
	for k, sk := range vs.SSHKeys {
		sk.Zero()
		delete(vs.SSHKeys, k)
	}
	clear(vs.AppState)
	vs.AppState = nil
}

type Vault struct {
	mu                 sync.RWMutex
	path               string
	state              string
	salt               []byte
	params             Argon2Params
	masterKey          []byte
	secrets            *VaultSecrets
	lastActivity       time.Time
	activeOps          atomic.Int64
	autoLockMinutes    atomic.Int64
	failedUnlocks      int
	unlockBlockedUntil time.Time
	onLock             []func(reason string)
	stopWatch          chan struct{}

	// lastPlain is the decrypted JSON as last read or written. It may hold fields from newer
	// builds that VaultSecrets does not know; persistLocked carries them over. Zeroed on lock.
	lastPlain []byte

	// nowFn overrides time.Now in tests; defaults to time.Now when nil.
	nowFn func() time.Time
}

func NewVault(dataDir string, autoLockMinutes int) *Vault {
	v := &Vault{
		path:         filepath.Join(dataDir, "vault.enc"),
		params:       Argon2Params{Time: 3, MemoryKB: 65536, Threads: 4},
		lastActivity: time.Now(),
		stopWatch:    make(chan struct{}),
	}
	if autoLockMinutes < 0 {
		autoLockMinutes = 15
	}
	v.autoLockMinutes.Store(int64(autoLockMinutes))

	if _, err := os.Stat(v.path); err == nil {
		v.state = StateLocked
	} else {
		v.state = StateUninitialized
	}
	go v.idleLoop()
	return v
}

func (v *Vault) Close() {
	select {
	case <-v.stopWatch:
	default:
		close(v.stopWatch)
	}
	v.Lock("shutdown")
}

func (v *Vault) OnLock(fn func(reason string)) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.onLock = append(v.onLock, fn)
}

func (v *Vault) SetAutoLockMinutes(mins int) {
	if mins < 0 {
		mins = 0
	}
	v.autoLockMinutes.Store(int64(mins))
}

func (v *Vault) TouchActivity() {
	v.mu.Lock()
	v.lastActivity = time.Now()
	v.mu.Unlock()
}

func (v *Vault) BeginActiveOp() {
	v.activeOps.Add(1)
	v.TouchActivity()
}

func (v *Vault) EndActiveOp() {
	if v.activeOps.Add(-1) < 0 {
		v.activeOps.Store(0)
	}
	v.TouchActivity()
}

func (v *Vault) idleLoop() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-v.stopWatch:
			return
		case <-ticker.C:
			mins := v.autoLockMinutes.Load()
			if mins <= 0 || v.activeOps.Load() > 0 {
				continue
			}
			v.mu.RLock()
			unlocked := v.state == StateUnlocked
			idle := time.Since(v.lastActivity)
			v.mu.RUnlock()
			if unlocked && idle >= time.Duration(mins)*time.Minute {
				v.Lock("idle_timeout")
			}
		}
	}
}

func (v *Vault) State() string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.state
}

func (v *Vault) RequireUnlocked() error {
	v.mu.RLock()
	defer v.mu.RUnlock()
	switch v.state {
	case StateUninitialized:
		return ErrVaultUninitialized
	case StateLocked:
		return ErrVaultLocked
	default:
		return nil
	}
}

func (v *Vault) Init(masterPassword []byte) error {
	if len(masterPassword) < 4 {
		return apperr.New("vault.password_too_short", "the master password must be at least 4 characters")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUninitialized {
		return ErrAlreadyInitialized
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	key := deriveKey(masterPassword, salt, v.params)
	v.salt = salt
	v.masterKey = key
	v.secrets = newEmptySecrets()
	v.state = StateUnlocked
	v.lastActivity = time.Now()
	if err := v.persistLocked(); err != nil {
		v.zeroLocked()
		v.state = StateUninitialized
		return err
	}
	return nil
}

func (v *Vault) Unlock(masterPassword []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state == StateUninitialized {
		return ErrVaultUninitialized
	}
	if now := time.Now(); !v.unlockBlockedUntil.IsZero() && now.Before(v.unlockBlockedUntil) {
		waitSec := int(v.unlockBlockedUntil.Sub(now).Seconds()) + 1
		return apperr.New("vault.too_many_attempts", "too many wrong passwords; try again in {seconds} seconds", "seconds", waitSec)
	}
	raw, err := os.ReadFile(v.path)
	if err != nil {
		return fmt.Errorf("read vault.enc: %w", err)
	}
	vf, salt, nonce, ciphertext, err := parseVaultFile(raw)
	if err != nil {
		return err
	}
	key := deriveKey(masterPassword, salt, vf.Argon2)
	plain, err := decryptAESGCM(key, nonce, ciphertext)
	if err != nil {
		clear(key)
		v.failedUnlocks++
		if v.failedUnlocks >= 4 {
			shift := v.failedUnlocks - 4
			if shift > 5 {
				shift = 5
			}
			delay := time.Second << shift
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			v.unlockBlockedUntil = time.Now().Add(delay)
		}
		return ErrWrongPassword
	}
	defer clear(plain)
	v.failedUnlocks = 0
	v.unlockBlockedUntil = time.Time{}

	sec := newEmptySecrets()
	if err := json.Unmarshal(plain, sec); err != nil {
		clear(key)
		return fmt.Errorf("parse vault secrets: %w", err)
	}
	if sec.HostCreds == nil {
		sec.HostCreds = make(map[string]*HostSecret)
	}
	if sec.GitCreds == nil {
		sec.GitCreds = make(map[string]*GitSecret)
	}
	if sec.DBCreds == nil {
		sec.DBCreds = make(map[string]*DBSecret)
	}
	if sec.RelayCreds == nil {
		sec.RelayCreds = make(map[string]*RelaySecret)
	}
	if sec.SSHKeys == nil {
		sec.SSHKeys = make(map[string]*SSHKeySecret)
	}

	v.zeroLocked()
	v.salt = salt
	v.params = vf.Argon2
	v.masterKey = key
	v.secrets = sec
	v.lastPlain = cloneBytes(plain)
	v.state = StateUnlocked
	v.lastActivity = time.Now()
	v.snapshotOnUnlockLocked(raw)
	return nil
}

// parseVaultFile decodes and sanity-checks a vault.enc file without decrypting it.
func parseVaultFile(raw []byte) (VaultFile, []byte, []byte, []byte, error) {
	var vf VaultFile
	if err := json.Unmarshal(raw, &vf); err != nil {
		return vf, nil, nil, nil, apperr.Wrap(err, "vault.file_corrupted", "the vault file is damaged or not an SSHPanel vault")
	}
	if vf.KDF != "" && vf.KDF != "argon2id" {
		return vf, nil, nil, nil, apperr.New("vault.file_corrupted", "the vault file is damaged or not an SSHPanel vault")
	}
	if err := validateArgon2Params(vf.Argon2); err != nil {
		return vf, nil, nil, nil, apperr.Wrap(err, "vault.file_corrupted", "the vault file is damaged or not an SSHPanel vault")
	}
	salt, err := base64.StdEncoding.DecodeString(vf.Salt)
	if err != nil || len(salt) < 8 {
		return vf, nil, nil, nil, apperr.New("vault.file_corrupted", "the vault file is damaged or not an SSHPanel vault")
	}
	nonce, err := base64.StdEncoding.DecodeString(vf.Nonce)
	if err != nil || len(nonce) != 12 {
		return vf, nil, nil, nil, apperr.New("vault.file_corrupted", "the vault file is damaged or not an SSHPanel vault")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(vf.Ciphertext)
	if err != nil || len(ciphertext) < 16 {
		return vf, nil, nil, nil, apperr.New("vault.file_corrupted", "the vault file is damaged or not an SSHPanel vault")
	}
	return vf, salt, nonce, ciphertext, nil
}

// ExportBackup copies the current encrypted vault.enc to dst. The copy stays
// encrypted with the master password in effect now.
func (v *Vault) ExportBackup(dst string) error {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	raw, err := os.ReadFile(v.path)
	if err != nil {
		return fmt.Errorf("read vault.enc: %w", err)
	}
	return store.WriteFileAtomic(dst, raw, 0o600)
}

// VerifyBackup checks that raw is a vault file that masterPassword decrypts.
func VerifyBackup(raw, masterPassword []byte) error {
	vf, salt, nonce, ciphertext, err := parseVaultFile(raw)
	if err != nil {
		return err
	}
	key := deriveKey(masterPassword, salt, vf.Argon2)
	defer clear(key)
	plain, err := decryptAESGCM(key, nonce, ciphertext)
	if err != nil {
		return apperr.New("vault.backup_wrong_password", "wrong master password for this backup")
	}
	defer clear(plain)
	var probe VaultSecrets
	if err := json.Unmarshal(plain, &probe); err != nil {
		return apperr.New("vault.file_corrupted", "the vault file is damaged or not an SSHPanel vault")
	}
	probe.Zero()
	return nil
}

// sideCopyName returns a sibling path for keeping the replaced vault.enc around.
func (v *Vault) sideCopyName(tag string) string {
	return fmt.Sprintf("%s.%s-%s", v.path, tag, time.Now().Format("20060102-150405"))
}

// ImportBackup replaces vault.enc with a verified backup. The current file is
// kept as vault.enc.before-import-<time>. The vault is locked afterwards; unlock
// with the backup's master password. Returns the path of the kept copy ("" if
// there was no vault).
func (v *Vault) ImportBackup(raw, masterPassword []byte) (string, error) {
	if err := VerifyBackup(raw, masterPassword); err != nil {
		return "", err
	}
	v.Lock("import_backup")
	v.mu.Lock()
	defer v.mu.Unlock()
	kept := ""
	if _, err := os.Stat(v.path); err == nil {
		kept = v.sideCopyName("before-import")
		if err := os.Rename(v.path, kept); err != nil {
			return "", err
		}
	}
	if err := store.WriteFileAtomic(v.path, raw, 0o600); err != nil {
		if kept != "" {
			_ = os.Rename(kept, v.path)
		}
		return "", err
	}
	v.zeroLocked()
	v.state = StateLocked
	v.failedUnlocks = 0
	v.unlockBlockedUntil = time.Time{}
	return kept, nil
}

// Reset forgets the vault after a lost master password. The encrypted file is
// moved aside to vault.enc.reset-<time> (never deleted, in case the password is
// remembered later) and the vault returns to the uninitialized state.
func (v *Vault) Reset() (string, error) {
	v.Lock("reset")
	v.mu.Lock()
	defer v.mu.Unlock()
	kept := ""
	if _, err := os.Stat(v.path); err == nil {
		kept = v.sideCopyName("reset")
		if err := os.Rename(v.path, kept); err != nil {
			return "", err
		}
	}
	v.zeroLocked()
	v.state = StateUninitialized
	v.failedUnlocks = 0
	v.unlockBlockedUntil = time.Time{}
	return kept, nil
}

func (v *Vault) Lock(reason string) {
	v.mu.Lock()
	if v.state != StateUnlocked {
		v.mu.Unlock()
		return
	}
	v.zeroLocked()
	v.state = StateLocked
	callbacks := make([]func(string), len(v.onLock))
	copy(callbacks, v.onLock)
	v.mu.Unlock()

	for _, fn := range callbacks {
		fn(reason)
	}
}

// VerifyMasterPassword checks pwd against the unlocked vault's key.
func (v *Vault) VerifyMasterPassword(pwd []byte) error {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	k := deriveKey(pwd, v.salt, v.params)
	defer clear(k)
	if subtle.ConstantTimeCompare(k, v.masterKey) != 1 {
		return ErrWrongPassword
	}
	return nil
}

func (v *Vault) ChangeMasterPassword(oldPwd, newPwd []byte) error {
	if len(newPwd) < 4 {
		return apperr.New("vault.new_password_too_short", "the new master password must be at least 4 characters")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	checkKey := deriveKey(oldPwd, v.salt, v.params)
	match := subtle.ConstantTimeCompare(checkKey, v.masterKey) == 1
	clear(checkKey)
	if !match {
		return ErrWrongPassword
	}
	newSalt := make([]byte, 16)
	if _, err := rand.Read(newSalt); err != nil {
		return err
	}
	newKey := deriveKey(newPwd, newSalt, v.params)
	oldKey := v.masterKey
	oldSalt := v.salt
	v.masterKey = newKey
	v.salt = newSalt
	if err := v.persistLocked(); err != nil {
		clear(newKey)
		v.masterKey = oldKey
		v.salt = oldSalt
		return err
	}
	clear(oldKey)
	clear(oldSalt)
	v.lastActivity = time.Now()
	return nil
}

func (v *Vault) SetHostSecret(hostID string, sec *HostSecret) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	if old, ok := v.secrets.HostCreds[hostID]; ok {
		old.Zero()
	}
	v.secrets.HostCreds[hostID] = sec.Clone()
	v.lastActivity = time.Now()
	return v.persistLocked()
}

func (v *Vault) GetHostSecretCopy(hostID string) (*HostSecret, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return nil, ErrVaultLocked
	}
	sec, ok := v.secrets.HostCreds[hostID]
	if !ok {
		return nil, apperr.New("vault.host_secret_missing", "no encrypted credentials found for host {id}", "id", hostID)
	}
	out := sec.Clone()
	if sec.KeyRef != "" {
		k, ok := v.secrets.SSHKeys[sec.KeyRef]
		if !ok {
			out.Zero()
			return nil, apperr.New("vault.ssh_key_missing", "the SSH key used by this host was deleted from the key library")
		}
		clear(out.PrivateKeyPEM)
		clear(out.Passphrase)
		out.PrivateKeyPEM = cloneBytes(k.PrivateKeyPEM)
		out.Passphrase = cloneBytes(k.Passphrase)
	}
	return out, nil
}

func (v *Vault) HasHostSecret(hostID string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return false
	}
	_, ok := v.secrets.HostCreds[hostID]
	return ok
}

func (v *Vault) DeleteHostSecret(hostID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	if old, ok := v.secrets.HostCreds[hostID]; ok {
		old.Zero()
		delete(v.secrets.HostCreds, hostID)
		return v.persistLocked()
	}
	return nil
}

func (v *Vault) SetGitSecret(sec *GitSecret) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	if old, ok := v.secrets.GitCreds[sec.ID]; ok {
		old.Zero()
	}
	v.secrets.GitCreds[sec.ID] = sec.Clone()
	v.lastActivity = time.Now()
	return v.persistLocked()
}

func (v *Vault) GetGitSecretCopy(credID string) (*GitSecret, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return nil, ErrVaultLocked
	}
	sec, ok := v.secrets.GitCreds[credID]
	if !ok {
		return nil, apperr.New("vault.git_secret_missing", "Git credential {id} not found", "id", credID)
	}
	return sec.Clone(), nil
}

func (v *Vault) DeleteGitSecret(credID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	if old, ok := v.secrets.GitCreds[credID]; ok {
		old.Zero()
		delete(v.secrets.GitCreds, credID)
		return v.persistLocked()
	}
	return nil
}

func (v *Vault) SetDBSecret(sec *DBSecret) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	if v.secrets.DBCreds == nil {
		v.secrets.DBCreds = make(map[string]*DBSecret)
	}
	if old, ok := v.secrets.DBCreds[sec.ID]; ok {
		old.Zero()
	}
	v.secrets.DBCreds[sec.ID] = sec.Clone()
	v.lastActivity = time.Now()
	return v.persistLocked()
}

func (v *Vault) GetDBSecretCopy(connID string) (*DBSecret, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return nil, ErrVaultLocked
	}
	sec, ok := v.secrets.DBCreds[connID]
	if !ok {
		return &DBSecret{ID: connID}, nil
	}
	return sec.Clone(), nil
}

func (v *Vault) DeleteDBSecret(connID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	if old, ok := v.secrets.DBCreds[connID]; ok {
		old.Zero()
		delete(v.secrets.DBCreds, connID)
		return v.persistLocked()
	}
	return nil
}

func (v *Vault) SetRelaySecret(relayID string, sec *RelaySecret) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	if v.secrets.RelayCreds == nil {
		v.secrets.RelayCreds = make(map[string]*RelaySecret)
	}
	if old, ok := v.secrets.RelayCreds[relayID]; ok {
		old.Zero()
	}
	cp := sec.Clone()
	cp.ID = relayID
	v.secrets.RelayCreds[relayID] = cp
	v.lastActivity = time.Now()
	return v.persistLocked()
}

func (v *Vault) GetRelaySecretCopy(relayID string) (*RelaySecret, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return nil, ErrVaultLocked
	}
	sec, ok := v.secrets.RelayCreds[relayID]
	if !ok {
		return nil, apperr.New("vault.relay_secret_missing", "no access token found for relay server {id}", "id", relayID)
	}
	return sec.Clone(), nil
}

func (v *Vault) DeleteRelaySecret(relayID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	if old, ok := v.secrets.RelayCreds[relayID]; ok {
		old.Zero()
		delete(v.secrets.RelayCreds, relayID)
		return v.persistLocked()
	}
	return nil
}

func (v *Vault) GetEncryptedState() ([]byte, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.state != StateUnlocked {
		return nil, ErrVaultLocked
	}
	return cloneBytes(v.secrets.AppState), nil
}

func (v *Vault) SetEncryptedState(raw []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state != StateUnlocked {
		return ErrVaultLocked
	}
	clear(v.secrets.AppState)
	v.secrets.AppState = cloneBytes(raw)
	v.lastActivity = time.Now()
	return v.persistLocked()
}

func (v *Vault) zeroLocked() {
	clear(v.masterKey)
	v.masterKey = nil
	clear(v.lastPlain)
	v.lastPlain = nil
	if v.secrets != nil {
		v.secrets.Zero()
		v.secrets = nil
	}
}

func (v *Vault) persistLocked() error {
	plain, err := json.Marshal(v.secrets)
	if err != nil {
		return err
	}
	// Keep top-level and nested fields written by other (e.g. newer) builds.
	if merged, merr := store.PreserveUnknownJSON(v.lastPlain, plain, reflect.TypeOf(VaultSecrets{})); merr == nil && len(merged) > 0 && &merged[0] != &plain[0] {
		clear(plain)
		plain = merged
	}
	written := false
	defer func() {
		if !written {
			clear(plain)
		}
	}()

	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	ct, err := encryptAESGCM(v.masterKey, nonce, plain)
	if err != nil {
		return err
	}
	vf := VaultFile{
		Version:    1,
		KDF:        "argon2id",
		Salt:       base64.StdEncoding.EncodeToString(v.salt),
		Argon2:     v.params,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
	}
	raw, err := json.MarshalIndent(vf, "", "  ")
	if err != nil {
		return err
	}
	v.snapshotBeforePersistLocked(raw)
	if err := store.WriteFileAtomic(v.path, raw, 0o600); err != nil {
		return err
	}
	clear(v.lastPlain)
	v.lastPlain = plain
	written = true
	return nil
}

func validateArgon2Params(p Argon2Params) error {
	if p.Time < 1 || p.Time > 64 {
		return fmt.Errorf("argon2 time out of range: %d", p.Time)
	}
	if p.MemoryKB < 8*1024 || p.MemoryKB > 4*1024*1024 {
		return fmt.Errorf("argon2 memory out of range: %d", p.MemoryKB)
	}
	if p.Threads < 1 || p.Threads > 64 {
		return fmt.Errorf("argon2 threads out of range: %d", p.Threads)
	}
	return nil
}

func deriveKey(password, salt []byte, p Argon2Params) []byte {
	return argon2.IDKey(password, salt, p.Time, p.MemoryKB, p.Threads, 32)
}

func encryptAESGCM(key, nonce, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("invalid gcm nonce length")
	}
	return gcm.Seal(nil, nonce, plaintext, nil), nil
}

func decryptAESGCM(key, nonce, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("invalid gcm nonce length")
	}
	return gcm.Open(nil, nonce, ciphertext, nil)
}

func cloneBytes(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	out := make([]byte, len(b))
	copy(out, b)
	return out
}
