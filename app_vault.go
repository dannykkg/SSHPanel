package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshpanel/internal/apperr"
	"sshpanel/internal/biometric"
	"sshpanel/internal/i18n"
	"sshpanel/internal/vault"
	"sshpanel/internal/version"
)

// appVersion is the release version (see internal/version).
var appVersion = version.Version

const releasesAPI = "https://api.github.com/repos/dannykkg/SSHPanel/releases/latest"
const releasesPage = "https://github.com/dannykkg/SSHPanel/releases"

type AppInfo struct {
	Version  string `json:"version"`
	Commit   string `json:"commit,omitempty"`
	DataDir  string `json:"dataDir"`
	Releases string `json:"releases"`
}

func (a *App) GetAppInfo() AppInfo {
	info := AppInfo{Version: appVersion, DataDir: a.store.DataDir(), Releases: releasesPage}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				info.Commit = s.Value[:7]
			}
		}
	}
	return info
}

type UpdateCheckResult struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	HasUpdate bool   `json:"hasUpdate"`
	URL       string `json:"url"`
	Notes     string `json:"notes,omitempty"`
}

// CheckForUpdate asks GitHub for the latest release. It only runs when the user
// clicks "check for updates"; nothing is sent besides the HTTP request itself.
func (a *App) CheckForUpdate() (UpdateCheckResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesAPI, nil)
	if err != nil {
		return UpdateCheckResult{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "SSHPanel")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return UpdateCheckResult{}, apperr.Wrap(err, "app.update_check_failed", "could not reach the release server")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return UpdateCheckResult{}, apperr.New("app.update_check_failed", "could not reach the release server")
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return UpdateCheckResult{}, apperr.Wrap(err, "app.update_check_failed", "could not reach the release server")
	}
	res := UpdateCheckResult{Current: appVersion, Latest: strings.TrimPrefix(rel.TagName, "v"), URL: releasesPage}
	if strings.HasPrefix(rel.HTMLURL, "https://github.com/") {
		res.URL = rel.HTMLURL
	}
	if len(rel.Body) > 2000 {
		rel.Body = rel.Body[:2000]
	}
	res.Notes = rel.Body
	res.HasUpdate = compareVersions(res.Latest, appVersion) > 0
	return res, nil
}

// compareVersions compares dotted numeric versions ("0.10.2" vs "0.9.0").
func compareVersions(a, b string) int {
	pa, pb := strings.Split(strings.SplitN(a, "-", 2)[0], "."), strings.Split(strings.SplitN(b, "-", 2)[0], ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

// ExportVaultBackup saves a copy of the encrypted vault.enc (hosts, credentials and
// workspace) to a file the user picks. Returns "" when the dialog is cancelled.
func (a *App) ExportVaultBackup() (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	sanitizeMacWindowAppearance()
	dst, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:                i18n.T("app.dialog.export_vault"),
		DefaultDirectory:     defaultDownloadDir(),
		DefaultFilename:      fmt.Sprintf("sshpanel-vault-%s.enc", time.Now().Format("20060102-150405")),
		CanCreateDirectories: true,
	})
	if err != nil || dst == "" {
		return "", err
	}
	if err := a.vault.ExportBackup(dst); err != nil {
		return "", err
	}
	return dst, nil
}

// PickVaultBackupFile lets the user choose a backup file to restore.
func (a *App) PickVaultBackupFile() (string, error) {
	sanitizeMacWindowAppearance()
	return wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:            i18n.T("app.dialog.import_vault"),
		DefaultDirectory: defaultDownloadDir(),
	})
}

// ListVaultAutoBackups returns metadata for bounded automatic snapshots stored
// under <dataDir>/backups/, newest first.
func (a *App) ListVaultAutoBackups() ([]vault.AutoBackupEntry, error) {
	return a.vault.ListAutoBackups()
}

type VaultRestoreResult struct {
	KeptPath string `json:"keptPath,omitempty"` // previous vault.enc kept beside the new one
}

// ImportVaultBackup replaces the current vault with a backup after checking the
// backup's master password, then unlocks with it. Works while locked, so a user
// moving to a new machine can restore from the first-run screen.
func (a *App) ImportVaultBackup(path, masterPwd string) (VaultRestoreResult, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return VaultRestoreResult{}, apperr.Wrap(err, "app.backup_read_failed", "cannot read the backup file")
	}
	if fi.Size() > 64<<20 {
		return VaultRestoreResult{}, apperr.New("vault.file_corrupted", "the vault file is damaged or not an SSHPanel vault")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return VaultRestoreResult{}, apperr.Wrap(err, "app.backup_read_failed", "cannot read the backup file")
	}
	pwd := []byte(masterPwd)
	defer clear(pwd)
	kept, err := a.vault.ImportBackup(raw, pwd)
	if err != nil {
		return VaultRestoreResult{}, err
	}
	biometric.Remove(a.store.DataDir()) // the stored password belonged to the replaced vault
	if err := a.UnlockVault(masterPwd); err != nil {
		return VaultRestoreResult{KeptPath: kept}, err
	}
	return VaultRestoreResult{KeptPath: kept}, nil
}

// ResetVault is the "forgot master password" path. confirm must be the literal
// word RESET. The old encrypted file is kept beside the new one, not deleted.
func (a *App) ResetVault(confirm string) (VaultRestoreResult, error) {
	if strings.TrimSpace(confirm) != "RESET" {
		return VaultRestoreResult{}, apperr.New("app.reset_confirm_mismatch", "type RESET to confirm")
	}
	if a.agentSrv != nil {
		a.agentSrv.RevokeAllEphemeral()
	}
	kept, err := a.vault.Reset()
	if err != nil {
		return VaultRestoreResult{}, err
	}
	biometric.Remove(a.store.DataDir())
	return VaultRestoreResult{KeptPath: kept}, nil
}

// --- Biometric (Touch ID) unlock ---

func (a *App) GetBiometricStatus() biometric.Status {
	return biometric.GetStatus(a.store.DataDir())
}

// EnableBiometricUnlock stores the master password behind Touch ID after
// checking it against the unlocked vault.
func (a *App) EnableBiometricUnlock(masterPwd string) error {
	pwd := []byte(masterPwd)
	defer clear(pwd)
	if err := a.vault.VerifyMasterPassword(pwd); err != nil {
		return err
	}
	return biometric.Enroll(a.store.DataDir(), pwd)
}

func (a *App) DisableBiometricUnlock() {
	biometric.Remove(a.store.DataDir())
}

// UnlockWithBiometric shows the Touch ID prompt and unlocks with the stored
// password. If the stored password no longer works it is removed.
func (a *App) UnlockWithBiometric() error {
	pwd, err := biometric.Load(a.store.DataDir(), i18n.T("app.biometric.reason"))
	if err != nil {
		return err
	}
	defer clear(pwd)
	if err := a.UnlockVault(string(pwd)); err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == "vault.wrong_password" {
			biometric.Remove(a.store.DataDir())
		}
		return err
	}
	return nil
}
