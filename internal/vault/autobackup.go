package vault

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"sshpanel/internal/store"
)

const (
	autoBackupDirName = "backups"

	prevBackupName      = "vault.prev.enc"
	guardBackupPrefix   = "vault-guard-"
	dailyBackupPrefix   = "vault-daily-"
	weeklyBackupPrefix  = "vault-weekly-"
	backupFileExtension = ".enc"

	maxGuardBackups  = 3
	maxDailyBackups  = 7
	maxWeeklyBackups = 4

	// shrinkGuardMinBytes avoids false positives on nearly-empty newly created vaults.
	shrinkGuardMinBytes = 4096
	// Trigger shrink guard when the new encrypted file drops by more than 25%.
	shrinkGuardNum = 3
	shrinkGuardDen = 4
)

// AutoBackupEntry describes one automatic encrypted snapshot kept under <dataDir>/backups/.
type AutoBackupEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Kind    string `json:"kind"`    // "prev" | "guard" | "daily" | "weekly"
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"` // unix seconds
}

// AutoBackupDir returns the directory where bounded automatic snapshots of vault.enc live.
func (v *Vault) AutoBackupDir() string {
	return filepath.Join(filepath.Dir(v.path), autoBackupDirName)
}

func (v *Vault) now() time.Time {
	if v.nowFn != nil {
		return v.nowFn()
	}
	return time.Now()
}

// snapshotOnUnlockLocked ensures today's daily and this week's weekly snapshots exist
// for a vault.enc that just passed decryption. Best-effort; never blocks unlocking.
func (v *Vault) snapshotOnUnlockLocked(raw []byte) {
	if len(raw) == 0 {
		return
	}
	_ = v.maybeWritePeriodicBackupsLocked(raw, v.now())
}

// snapshotBeforePersistLocked preserves the existing on-disk vault.enc into bounded
// local backup tiers right before vault.enc is atomically replaced with newRaw.
// Total files are strictly capped at 1 (prev) + 3 (guard) + 7 (daily) + 4 (weekly) = 15.
func (v *Vault) snapshotBeforePersistLocked(newRaw []byte) {
	oldRaw, err := os.ReadFile(v.path)
	if err != nil || len(oldRaw) == 0 || bytes.Equal(oldRaw, newRaw) {
		return
	}

	dir := v.AutoBackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}

	now := v.now()

	// Tier 1: always keep the immediately preceding version (1 file).
	_ = store.WriteFileAtomic(filepath.Join(dir, prevBackupName), oldRaw, 0o600)

	// Tier 2: shrink-guard snapshot when ciphertext suddenly drops by >25% (max 3 files).
	if len(oldRaw) >= shrinkGuardMinBytes && len(newRaw)*shrinkGuardDen < len(oldRaw)*shrinkGuardNum {
		_ = writeGuardBackup(dir, oldRaw, now)
	}

	// Tier 3: daily (max 7) & weekly (max 4) snapshots of the pre-overwrite state.
	_ = v.maybeWritePeriodicBackupsLocked(oldRaw, now)
}

func (v *Vault) maybeWritePeriodicBackupsLocked(raw []byte, now time.Time) error {
	dir := v.AutoBackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	dailyName := fmt.Sprintf("%s%s%s", dailyBackupPrefix, now.Format("20060102"), backupFileExtension)
	if err := writePeriodicSlot(dir, dailyBackupPrefix, dailyName, raw, maxDailyBackups); err != nil {
		return err
	}

	isoYear, isoWeek := now.ISOWeek()
	weeklyName := fmt.Sprintf("%s%04d-W%02d%s", weeklyBackupPrefix, isoYear, isoWeek, backupFileExtension)
	return writePeriodicSlot(dir, weeklyBackupPrefix, weeklyName, raw, maxWeeklyBackups)
}

func writeGuardBackup(dir string, raw []byte, now time.Time) error {
	existing := listTierFiles(dir, guardBackupPrefix)
	if len(existing) > 0 {
		latestPath := filepath.Join(dir, existing[len(existing)-1])
		if sameFileSHA256(latestPath, raw) {
			return nil
		}
	}

	base := fmt.Sprintf("%s%s", guardBackupPrefix, now.Format("20060102-150405"))
	name := base + backupFileExtension
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
			break
		}
		name = fmt.Sprintf("%s-%d%s", base, i, backupFileExtension)
	}

	if err := store.WriteFileAtomic(filepath.Join(dir, name), raw, 0o600); err != nil {
		return err
	}
	pruneTierFiles(dir, guardBackupPrefix, maxGuardBackups)
	return nil
}

func writePeriodicSlot(dir, prefix, targetName string, raw []byte, maxKeep int) error {
	targetPath := filepath.Join(dir, targetName)
	if _, err := os.Stat(targetPath); err == nil {
		// Already captured for this day/week.
		return nil
	}

	// Skip creating a new day/week copy if the encrypted file is byte-identical
	// to the most recent snapshot in the same tier.
	existing := listTierFiles(dir, prefix)
	if len(existing) > 0 {
		latestPath := filepath.Join(dir, existing[len(existing)-1])
		if sameFileSHA256(latestPath, raw) {
			return nil
		}
	}

	if err := store.WriteFileAtomic(targetPath, raw, 0o600); err != nil {
		return err
	}
	pruneTierFiles(dir, prefix, maxKeep)
	return nil
}

func sameFileSHA256(path string, raw []byte) bool {
	prev, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return sha256.Sum256(prev) == sha256.Sum256(raw)
}

func listTierFiles(dir, prefix string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, backupFileExtension) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func pruneTierFiles(dir, prefix string, maxKeep int) {
	names := listTierFiles(dir, prefix)
	if len(names) <= maxKeep {
		return
	}
	for _, old := range names[:len(names)-maxKeep] {
		_ = os.Remove(filepath.Join(dir, old))
	}
}

func classifyAutoBackup(name string) string {
	switch {
	case name == prevBackupName:
		return "prev"
	case strings.HasPrefix(name, guardBackupPrefix) && strings.HasSuffix(name, backupFileExtension):
		return "guard"
	case strings.HasPrefix(name, dailyBackupPrefix) && strings.HasSuffix(name, backupFileExtension):
		return "daily"
	case strings.HasPrefix(name, weeklyBackupPrefix) && strings.HasSuffix(name, backupFileExtension):
		return "weekly"
	default:
		return ""
	}
}

// ListAutoBackups returns available automatic local backups sorted newest first.
// Safe to call even while the Vault is locked (returns metadata only).
func (v *Vault) ListAutoBackups() ([]AutoBackupEntry, error) {
	dir := v.AutoBackupDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []AutoBackupEntry{}, nil
		}
		return nil, err
	}
	out := make([]AutoBackupEntry, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		kind := classifyAutoBackup(e.Name())
		if kind == "" {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil {
			continue
		}
		out = append(out, AutoBackupEntry{
			Name:    e.Name(),
			Path:    filepath.Join(dir, e.Name()),
			Kind:    kind,
			Size:    info.Size(),
			ModTime: info.ModTime().Unix(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ModTime != out[j].ModTime {
			return out[i].ModTime > out[j].ModTime
		}
		return out[i].Name > out[j].Name
	})
	return out, nil
}
