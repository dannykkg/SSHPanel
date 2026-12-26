package services

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

type ReloadCapability struct {
	Supported   bool   `json:"supported"`
	ServiceID   string `json:"serviceId,omitempty"`
	ServiceName string `json:"serviceName,omitempty"`
	ServiceKind string `json:"serviceKind,omitempty"`
	RestartCmd  string `json:"restartCmd,omitempty"`
	Warning     string `json:"warning,omitempty"`
}

type ConfigInspectResult struct {
	Doc              ConfigDoc        `json:"doc"`
	ReloadCapability ReloadCapability `json:"reloadCapability"`
	WriteCmdPreview  string           `json:"writeCmdPreview"`
}

type ConfigApplyRequest struct {
	HostID       string `json:"hostId"`
	FilePath     string `json:"filePath"`
	ItemID       string `json:"itemId,omitempty"`
	NewContent   string `json:"newContent"`
	ExpectedHash string `json:"expectedHash,omitempty"`
	Force        bool   `json:"force,omitempty"`
	DoRestart    bool   `json:"doRestart"`
}

type ConfigApplyResult struct {
	OK             bool            `json:"ok"`
	Conflict       bool            `json:"conflict,omitempty"`
	Written        bool            `json:"written"`
	NewHash        string          `json:"newHash,omitempty"`
	Restarted      bool            `json:"restarted"`
	RestartAttempt bool            `json:"restartAttempt"`
	BackupPath     string          `json:"backupPath,omitempty"`
	WriteCommand   string          `json:"writeCommand"`
	RestartCommand string          `json:"restartCommand,omitempty"`
	RestartOutput  string          `json:"restartOutput,omitempty"`
	Warning        string          `json:"warning,omitempty"`
	Error          string          `json:"error,omitempty"`
	ErrorInfo      *apperr.Payload `json:"errorInfo,omitempty"`
}

func noRestartCmdWarning() string    { return i18n.T("services.config.warn_no_restart_cmd") }
func noLinkedServiceWarning() string { return i18n.T("services.config.warn_no_linked") }

// ResolveReloadCapability determines whether modifying filePath can trigger a service restart/reload.
func ResolveReloadCapability(st *store.Store, hostID, filePath, itemID string) (ReloadCapability, *store.WorkbenchItem) {
	items := st.ListWorkbench()
	var matched *store.WorkbenchItem

	if itemID != "" {
		for _, w := range items {
			if w.ID == itemID {
				cp := w
				matched = &cp
				break
			}
		}
	}
	if matched == nil && filePath != "" {
		cleanTarget := path.Clean(filePath)
		for _, w := range items {
			if w.HostID == hostID && w.ConfigPath != "" && path.Clean(w.ConfigPath) == cleanTarget {
				cp := w
				matched = &cp
				break
			}
		}
	}
	if matched == nil {
		return ReloadCapability{
			Supported: false,
			Warning:   noLinkedServiceWarning(),
		}, nil
	}

	cap := ReloadCapability{
		ServiceID:   matched.ID,
		ServiceName: matched.Title,
		ServiceKind: matched.Kind,
	}

	switch matched.Kind {
	case "systemd":
		cap.Supported = true
		cap.RestartCmd = "systemctl restart " + sshpool.ShellQuote(matched.Target)
	case "pm2":
		cap.Supported = true
		cap.RestartCmd = "pm2 reload " + sshpool.ShellQuote(matched.Target)
	case "nginx":
		cap.Supported = true
		cap.RestartCmd = "nginx -t && nginx -s reload"
	case "custom":
		if matched.CustomCmds != nil {
			rc := strings.TrimSpace(matched.CustomCmds.RestartCmd)
			sc := strings.TrimSpace(matched.CustomCmds.StopCmd)
			stc := strings.TrimSpace(matched.CustomCmds.StartCmd)
			if rc != "" {
				cap.Supported = true
				cap.RestartCmd = rc
			} else if sc != "" && stc != "" {
				cap.Supported = true
				cap.RestartCmd = sc + "; " + stc
			}
		}
		if !cap.Supported {
			cap.Warning = noRestartCmdWarning()
		}
	default:
		cap.Supported = false
		cap.Warning = noRestartCmdWarning()
	}

	return cap, matched
}

// BuildAtomicWritePreview returns a clean, human-readable preview of the atomic write-back command.
func BuildAtomicWritePreview(remotePath string) string {
	sum := sha1.Sum([]byte(remotePath))
	bak := fmt.Sprintf("/tmp/.sshpanel_cfg_%s.bak", hex.EncodeToString(sum[:6]))
	dir := path.Dir(remotePath)
	tmp := path.Join(dir, ".sshpanel_tmp")
	return fmt.Sprintf(
		"cp -p %s %s && cat > %s && mv -f %s %s  # %s",
		sshpool.ShellQuote(remotePath),
		sshpool.ShellQuote(bak),
		sshpool.ShellQuote(tmp),
		sshpool.ShellQuote(tmp),
		sshpool.ShellQuote(remotePath),
		i18n.T("services.config.write_preview_note"),
	)
}

// BuildAtomicWriteCommand builds a cross-platform POSIX atomic backup + write-via-stdin + replace script.
// Preserves symlinks (writes to resolved target), creates backups under umask 077, and preserves original
// file mode & owner across GNU Linux, BusyBox/Alpine, and macOS/BSD.
func BuildAtomicWriteCommand(remotePath, bakPath, randHex string) string {
	qTarget := sshpool.ShellQuote(remotePath)
	qBak := sshpool.ShellQuote(bakPath)
	qSuffix := sshpool.ShellQuote(".sshpanel_tmp_" + randHex)

	return fmt.Sprintf(
		`set -e
umask 077
_T=%s
_B=%s
_REAL="$_T"
if [ -L "$_T" ]; then
  _R="$(readlink -f "$_T" 2>/dev/null || python3 -c 'import os,sys; print(os.path.realpath(sys.argv[1]))' "$_T" 2>/dev/null || true)"
  [ -n "$_R" ] && _REAL="$_R"
fi
_DIR="$(dirname "$_REAL")"
_TMP="$_DIR/"%s
if [ -f "$_REAL" ]; then cp -p "$_REAL" "$_B"; chmod 600 "$_B" 2>/dev/null || true; fi
if ! cat > "$_TMP"; then rm -f "$_TMP"; exit 1; fi
if [ -f "$_REAL" ]; then
  _MODE="$(stat -c '%%a' "$_REAL" 2>/dev/null || stat -f '%%Lp' "$_REAL" 2>/dev/null || true)"
  if [ -n "$_MODE" ]; then chmod "$_MODE" "$_TMP" 2>/dev/null || true; else chmod --reference="$_REAL" "$_TMP" 2>/dev/null || true; fi
  _OWN="$(stat -c '%%u:%%g' "$_REAL" 2>/dev/null || stat -f '%%u:%%g' "$_REAL" 2>/dev/null || true)"
  if [ -n "$_OWN" ]; then chown "$_OWN" "$_TMP" 2>/dev/null || true; else chown --reference="$_REAL" "$_TMP" 2>/dev/null || true; fi
else
  chmod 0644 "$_TMP" 2>/dev/null || true
fi
mv -f "$_TMP" "$_REAL"`,
		qTarget, qBak, qSuffix,
	)
}

func buildRollbackCommand(remotePath, bakPath string) string {
	return fmt.Sprintf(
		`set -e
_T=%s
_B=%s
[ -f "$_B" ]
_REAL="$_T"
if [ -L "$_T" ]; then
  _R="$(readlink -f "$_T" 2>/dev/null || python3 -c 'import os,sys; print(os.path.realpath(sys.argv[1]))' "$_T" 2>/dev/null || true)"
  [ -n "$_R" ] && _REAL="$_R"
fi
if [ -f "$_REAL" ]; then
  _MODE="$(stat -c '%%a' "$_REAL" 2>/dev/null || stat -f '%%Lp' "$_REAL" 2>/dev/null || true)"
  [ -n "$_MODE" ] && chmod "$_MODE" "$_B" 2>/dev/null || true
  _OWN="$(stat -c '%%u:%%g' "$_REAL" 2>/dev/null || stat -f '%%u:%%g' "$_REAL" 2>/dev/null || true)"
  [ -n "$_OWN" ] && chown "$_OWN" "$_B" 2>/dev/null || true
fi
mv -f "$_B" "$_REAL"`,
		sshpool.ShellQuote(remotePath),
		sshpool.ShellQuote(bakPath),
	)
}

func isConfigPermErr(out string, err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(out + " " + err.Error())
	return strings.Contains(low, "permission denied") ||
		strings.Contains(low, "operation not permitted") ||
		strings.Contains(low, "access denied")
}

func readConfigFileWithSudoFallback(ctx context.Context, pool *sshpool.Pool, hostID, filePath string) (string, error) {
	raw, err := pool.ReadTextFile(ctx, hostID, filePath)
	if err == nil {
		return raw, nil
	}
	if isConfigPermErr("", err) && !pool.IsWindowsHost(hostID) {
		return pool.ExecSudo(ctx, hostID, "", "cat -- "+sshpool.ShellQuote(filePath))
	}
	return "", err
}

func InspectConfigFile(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID, filePath, itemID string) (ConfigInspectResult, error) {
	raw, err := readConfigFileWithSudoFallback(ctx, pool, hostID, filePath)
	if err != nil {
		return ConfigInspectResult{}, err
	}
	doc := DetectAndParseConfig(filePath, raw)
	cap, _ := ResolveReloadCapability(st, hostID, filePath, itemID)
	return ConfigInspectResult{
		Doc:              doc,
		ReloadCapability: cap,
		WriteCmdPreview:  writePreviewFor(pool, hostID, filePath),
	}, nil
}

// Windows hosts (remote or the local node on Windows) have no POSIX shell, so the
// cp/cat/mv script cannot run there. They are written through SFTP / local file
// I/O instead, and the rollback copy is kept in memory under a memBackupPrefix
// path, since there is no shared /tmp to put it in.
const memBackupPrefix = "sshpanel-mem:"

type memBackup struct {
	hostID, path, content string
	created               time.Time
}

var (
	memBackupsMu sync.Mutex
	memBackups   = map[string]memBackup{}
)

const memBackupTTL = 2 * time.Hour

func saveMemBackup(hostID, filePath, content string) string {
	rnd := make([]byte, 8)
	_, _ = rand.Read(rnd)
	id := memBackupPrefix + hex.EncodeToString(rnd)
	memBackupsMu.Lock()
	defer memBackupsMu.Unlock()
	for k, b := range memBackups {
		if time.Since(b.created) > memBackupTTL {
			delete(memBackups, k)
		}
	}
	memBackups[id] = memBackup{hostID: hostID, path: filePath, content: content, created: time.Now()}
	return id
}

func takeMemBackup(id, hostID, filePath string) (string, bool) {
	memBackupsMu.Lock()
	defer memBackupsMu.Unlock()
	b, ok := memBackups[id]
	if !ok || b.hostID != hostID || b.path != filePath {
		return "", false
	}
	delete(memBackups, id)
	return b.content, true
}

func dropMemBackup(id string) {
	memBackupsMu.Lock()
	delete(memBackups, id)
	memBackupsMu.Unlock()
}

func usesShellFreeWrite(pool *sshpool.Pool, hostID string) bool {
	return pool.IsWindowsHost(hostID)
}

func writePreviewFor(pool *sshpool.Pool, hostID, filePath string) string {
	if usesShellFreeWrite(pool, hostID) {
		return i18n.T("services.config.write_preview_sftp", "path", filePath)
	}
	return BuildAtomicWritePreview(filePath)
}

// ApplyConfigWithCommand verifies optimistic lock hash, atomically writes the updated config
// via SSH stdin command with backup, and optionally restarts the bound service.
func ApplyConfigWithCommand(ctx context.Context, st *store.Store, pool *sshpool.Pool, req ConfigApplyRequest) (ConfigApplyResult, error) {
	if strings.TrimSpace(req.FilePath) == "" {
		return ConfigApplyResult{}, apperr.New("services.config_path_required", "config file path is required")
	}

	cap, matched := ResolveReloadCapability(st, req.HostID, req.FilePath, req.ItemID)
	previewCmd := writePreviewFor(pool, req.HostID, req.FilePath)
	shellFree := usesShellFreeWrite(pool, req.HostID)

	// Optimistic lock check against concurrent remote edits
	if !req.Force && req.ExpectedHash != "" {
		curRaw, err := readConfigFileWithSudoFallback(ctx, pool, req.HostID, req.FilePath)
		if err != nil && strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
			return ConfigApplyResult{}, err
		}
		if err == nil && HashText(curRaw) != req.ExpectedHash {
			cerr := apperr.New("services.config_conflict", "the remote config file was changed by another process or user; refresh to review it, or force the write")
			return ConfigApplyResult{
				OK:           false,
				Conflict:     true,
				WriteCommand: previewCmd,
				Error:        cerr.Error(),
				ErrorInfo:    apperr.ToPayload(cerr),
			}, nil
		}
	}

	var (
		bakPath  string
		out      string
		err      error
		usedSudo bool
	)
	if shellFree {
		// Back up the current content (if the file exists) before replacing it.
		if cur, rerr := pool.ReadTextFile(ctx, req.HostID, req.FilePath); rerr == nil {
			bakPath = saveMemBackup(req.HostID, req.FilePath, cur)
		}
		err = pool.ReplaceTextFile(ctx, req.HostID, req.FilePath, req.NewContent)
		if err != nil && bakPath != "" {
			dropMemBackup(bakPath)
			bakPath = ""
		}
	} else {
		rnd := make([]byte, 6)
		_, _ = rand.Read(rnd)
		randHex := hex.EncodeToString(rnd)
		sum := sha1.Sum([]byte(req.FilePath))
		bakPath = fmt.Sprintf("/tmp/.sshpanel_cfg_%s_%s_%d.bak", hex.EncodeToString(sum[:6]), randHex, time.Now().Unix())
		out, usedSudo, err = writeConfigPOSIX(ctx, pool, req, bakPath, randHex)
		if err != nil && strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
			return ConfigApplyResult{}, err
		}
	}
	if err != nil {
		errMsg := strings.TrimSpace(out)
		if errMsg == "" {
			errMsg = err.Error()
		}
		werr := apperr.New("services.config_write_failed", "failed to write config: {detail}", "detail", errMsg)
		return ConfigApplyResult{
			OK:           false,
			Written:      false,
			WriteCommand: previewCmd,
			Error:        werr.Error(),
			ErrorInfo:    apperr.ToPayload(werr),
		}, nil
	}

	res := ConfigApplyResult{
		OK:           true,
		Written:      true,
		NewHash:      HashText(req.NewContent),
		BackupPath:   bakPath,
		WriteCommand: previewCmd,
	}

	if !cap.Supported {
		res.Warning = cap.Warning
		return res, nil
	}

	if !req.DoRestart {
		res.RestartCommand = cap.RestartCmd
		res.Warning = i18n.T("services.config.warn_not_restarted")
		return res, nil
	}

	// Execute service restart / reload
	res.RestartAttempt = true
	res.RestartCommand = cap.RestartCmd
	var rOut string
	var rErr error

	switch matched.Kind {
	case "systemd":
		rOut, rErr = ControlSystemd(ctx, pool, req.HostID, matched.Target, "restart")
	case "pm2":
		rOut, rErr = ControlPm2(ctx, pool, req.HostID, matched.Target, "reload")
	case "nginx":
		ok, testOut, tErr := testNginxInternal(ctx, pool, req.HostID)
		if tErr != nil {
			rErr = tErr
		} else if !ok {
			rOut = testOut
			rErr = apperr.New("services.nginx_test_failed", "nginx -t syntax check failed")
		} else {
			reloadOut, err := ReloadNginx(ctx, pool, req.HostID)
			rOut = strings.TrimSpace(testOut + "\n" + reloadOut)
			rErr = err
		}
	case "custom":
		rOut, rErr = pool.Exec(ctx, req.HostID, matched.Workdir, cap.RestartCmd+" 2>&1")
	}

	res.RestartOutput = strings.TrimSpace(rOut)
	if rErr != nil {
		if strings.Contains(rErr.Error(), "SUDO_PASSWORD_REQUIRED") {
			return res, rErr
		}
		res.OK = false
		res.Restarted = false
		rsErr := apperr.Wrap(rErr, "services.config_restart_failed", "config written, but restarting the service failed (use rollback to restore the original config)")
		res.Error, res.ErrorInfo = rsErr.Error(), apperr.ToPayload(rsErr)
		return res, nil
	}

	res.Restarted = true
	// Cleanup backup after clean write + restart
	if shellFree {
		dropMemBackup(bakPath)
	} else if usedSudo {
		_, _ = pool.ExecSudo(ctx, req.HostID, "", "rm -f "+sshpool.ShellQuote(bakPath))
	} else {
		_, _ = pool.Exec(ctx, req.HostID, "", "rm -f "+sshpool.ShellQuote(bakPath))
	}
	res.BackupPath = ""
	return res, nil
}

// writeConfigPOSIX runs the atomic backup + write script, retrying with sudo on a
// permission error.
func writeConfigPOSIX(ctx context.Context, pool *sshpool.Pool, req ConfigApplyRequest, bakPath, randHex string) (string, bool, error) {
	writeCmd := BuildAtomicWriteCommand(req.FilePath, bakPath, randHex)
	out, err := pool.ExecWithStdin(ctx, req.HostID, "", writeCmd+" 2>&1", []byte(req.NewContent))
	if err != nil && isConfigPermErr(out, err) {
		out, err = pool.ExecSudoWithStdin(ctx, req.HostID, "", writeCmd+" 2>&1", []byte(req.NewContent))
		return out, true, err
	}
	return out, false, err
}

// RollbackConfigBackup restores a remote config file from its temporary backup path.
func RollbackConfigBackup(ctx context.Context, pool *sshpool.Pool, hostID, remotePath, bakPath string) error {
	if strings.HasPrefix(bakPath, memBackupPrefix) {
		content, ok := takeMemBackup(bakPath, hostID, remotePath)
		if !ok {
			return apperr.New("services.invalid_backup_path", "invalid backup file path")
		}
		if err := pool.ReplaceTextFile(ctx, hostID, remotePath, content); err != nil {
			// Keep the backup so the user can retry.
			memBackupsMu.Lock()
			memBackups[bakPath] = memBackup{hostID: hostID, path: remotePath, content: content, created: time.Now()}
			memBackupsMu.Unlock()
			return err
		}
		return nil
	}
	if !strings.HasPrefix(bakPath, "/tmp/.sshpanel_cfg_") || strings.Contains(bakPath, "..") {
		return apperr.New("services.invalid_backup_path", "invalid backup file path")
	}
	cmd := buildRollbackCommand(remotePath, bakPath)
	out, err := pool.Exec(ctx, hostID, "", cmd+" 2>&1")
	if err != nil && isConfigPermErr(out, err) {
		out, err = pool.ExecSudo(ctx, hostID, "", cmd+" 2>&1")
	}
	if err != nil {
		if strings.Contains(err.Error(), "SUDO_PASSWORD_REQUIRED") {
			return err
		}
		if strings.TrimSpace(out) != "" {
			return errors.New(strings.TrimSpace(out))
		}
		return err
	}
	return nil
}
