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
	"time"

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
	OK             bool   `json:"ok"`
	Conflict       bool   `json:"conflict,omitempty"`
	Written        bool   `json:"written"`
	Restarted      bool   `json:"restarted"`
	RestartAttempt bool   `json:"restartAttempt"`
	BackupPath     string `json:"backupPath,omitempty"`
	WriteCommand   string `json:"writeCommand"`
	RestartCommand string `json:"restartCommand,omitempty"`
	RestartOutput  string `json:"restartOutput,omitempty"`
	Warning        string `json:"warning,omitempty"`
	Error          string `json:"error,omitempty"`
}

const (
	noRestartCmdWarning    = "当前服务未配置重启命令，本次仅修改配置文件，无法确定是否已生效（除非服务支持热加载）。"
	noLinkedServiceWarning = "该文件未关联支持重启的服务，本次仅修改配置文件，无法确定是否生效。"
)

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
			Warning:   noLinkedServiceWarning,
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
			cap.Warning = noRestartCmdWarning
		}
	default:
		cap.Supported = false
		cap.Warning = noRestartCmdWarning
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
		"cp -p %s %s && cat > %s && mv -f %s %s  # 新配置经 SSH stdin 安全写入",
		sshpool.ShellQuote(remotePath),
		sshpool.ShellQuote(bak),
		sshpool.ShellQuote(tmp),
		sshpool.ShellQuote(tmp),
		sshpool.ShellQuote(remotePath),
	)
}

// BuildAtomicWriteCommand builds a POSIX-compatible atomic backup + write-via-stdin + replace script.
func BuildAtomicWriteCommand(remotePath, bakPath, randHex string) string {
	dir := path.Dir(remotePath)
	tmpPath := path.Join(dir, ".sshpanel_tmp_"+randHex)
	qTarget := sshpool.ShellQuote(remotePath)
	qBak := sshpool.ShellQuote(bakPath)
	qTmp := sshpool.ShellQuote(tmpPath)

	return fmt.Sprintf(
		`set -e
_T=%s
_B=%s
_TMP=%s
if [ -f "$_T" ]; then cp -p "$_T" "$_B"; fi
if ! cat > "$_TMP"; then rm -f "$_TMP"; exit 1; fi
if [ -f "$_T" ]; then
  chmod --reference="$_T" "$_TMP" 2>/dev/null || true
  chown --reference="$_T" "$_TMP" 2>/dev/null || true
fi
mv -f "$_TMP" "$_T"`,
		qTarget, qBak, qTmp,
	)
}

func InspectConfigFile(ctx context.Context, st *store.Store, pool *sshpool.Pool, hostID, filePath, itemID string) (ConfigInspectResult, error) {
	raw, err := pool.ReadTextFile(ctx, hostID, filePath)
	if err != nil {
		return ConfigInspectResult{}, err
	}
	doc := DetectAndParseConfig(filePath, raw)
	cap, _ := ResolveReloadCapability(st, hostID, filePath, itemID)
	return ConfigInspectResult{
		Doc:              doc,
		ReloadCapability: cap,
		WriteCmdPreview:  BuildAtomicWritePreview(filePath),
	}, nil
}

// ApplyConfigWithCommand verifies optimistic lock hash, atomically writes the updated config
// via SSH stdin command with backup, and optionally restarts the bound service.
func ApplyConfigWithCommand(ctx context.Context, st *store.Store, pool *sshpool.Pool, req ConfigApplyRequest) (ConfigApplyResult, error) {
	if strings.TrimSpace(req.FilePath) == "" {
		return ConfigApplyResult{}, errors.New("配置文件路径不能为空")
	}

	cap, matched := ResolveReloadCapability(st, req.HostID, req.FilePath, req.ItemID)
	previewCmd := BuildAtomicWritePreview(req.FilePath)

	// Optimistic lock check against concurrent remote edits
	if !req.Force && req.ExpectedHash != "" {
		curRaw, err := pool.ReadTextFile(ctx, req.HostID, req.FilePath)
		if err == nil && HashText(curRaw) != req.ExpectedHash {
			return ConfigApplyResult{
				OK:           false,
				Conflict:     true,
				WriteCommand: previewCmd,
				Error:        "远端配置文件已被其他进程或用户修改，为避免覆盖请先刷新确认或选择强制写入。",
			}, nil
		}
	}

	rnd := make([]byte, 4)
	_, _ = rand.Read(rnd)
	randHex := hex.EncodeToString(rnd)
	sum := sha1.Sum([]byte(req.FilePath))
	bakPath := fmt.Sprintf("/tmp/.sshpanel_cfg_%s_%d.bak", hex.EncodeToString(sum[:6]), time.Now().Unix())

	writeCmd := BuildAtomicWriteCommand(req.FilePath, bakPath, randHex)
	if out, err := pool.ExecWithStdin(ctx, req.HostID, "", writeCmd, []byte(req.NewContent)); err != nil {
		errMsg := strings.TrimSpace(out)
		if errMsg == "" {
			errMsg = err.Error()
		}
		return ConfigApplyResult{
			OK:           false,
			Written:      false,
			WriteCommand: previewCmd,
			Error:        "写入配置失败: " + errMsg,
		}, nil
	}

	res := ConfigApplyResult{
		OK:           true,
		Written:      true,
		BackupPath:   bakPath,
		WriteCommand: previewCmd,
	}

	if !cap.Supported {
		res.Warning = cap.Warning
		return res, nil
	}

	if !req.DoRestart {
		res.RestartCommand = cap.RestartCmd
		res.Warning = "配置已保存，但尚未重启服务，新配置可能尚未生效。"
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
		ok, testOut := TestNginx(ctx, pool, req.HostID)
		if !ok {
			rOut = testOut
			rErr = errors.New("nginx -t 语法校验失败")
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
		res.OK = false
		res.Restarted = false
		res.Error = fmt.Sprintf("配置已写入，但重启服务失败：%s（可点击回滚恢复原配置）", rErr.Error())
		return res, nil
	}

	res.Restarted = true
	// Cleanup backup after clean write + restart
	_, _ = pool.Exec(ctx, req.HostID, "", "rm -f "+sshpool.ShellQuote(bakPath))
	res.BackupPath = ""
	return res, nil
}

// RollbackConfigBackup restores a remote config file from its temporary backup path.
func RollbackConfigBackup(ctx context.Context, pool *sshpool.Pool, hostID, remotePath, bakPath string) error {
	if !strings.HasPrefix(bakPath, "/tmp/.sshpanel_cfg_") {
		return errors.New("非法的备份文件路径")
	}
	cmd := fmt.Sprintf(
		"set -e; [ -f %s ] && mv -f %s %s",
		sshpool.ShellQuote(bakPath),
		sshpool.ShellQuote(bakPath),
		sshpool.ShellQuote(remotePath),
	)
	out, err := pool.Exec(ctx, hostID, "", cmd+" 2>&1")
	if err != nil {
		if strings.TrimSpace(out) != "" {
			return errors.New(strings.TrimSpace(out))
		}
		return err
	}
	return nil
}
