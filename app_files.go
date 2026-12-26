package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

func (a *App) fileCtx(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.ctx, d)
}

func (a *App) RenamePath(hostID, oldPath, newPath string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	ctx, cancel := a.fileCtx(20 * time.Second)
	defer cancel()
	return a.pool.RenamePath(ctx, hostID, oldPath, newPath)
}

func (a *App) CreateEmptyFile(hostID, remotePath string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	ctx, cancel := a.fileCtx(15 * time.Second)
	defer cancel()
	return a.pool.CreateEmptyFile(ctx, hostID, remotePath)
}

func (a *App) ChmodPath(hostID, remotePath, octal string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	ctx, cancel := a.fileCtx(15 * time.Second)
	defer cancel()
	return a.pool.ChmodPath(ctx, hostID, remotePath, octal)
}

// CopyPath copies a file or folder on the same host (runs on the server).
func (a *App) CopyPath(hostID, srcPath, dstPath string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	ctx, cancel := a.fileCtx(10 * time.Minute)
	defer cancel()
	return a.pool.CopyPath(ctx, hostID, srcPath, dstPath)
}

// PickUploadPaths opens a native picker for files ("files") or one folder ("folder").
func (a *App) PickUploadPaths(mode, remoteDir string) ([]string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	sanitizeMacWindowAppearance()
	home, _ := os.UserHomeDir()
	if mode == "folder" {
		dir, err := wailsRuntime.OpenDirectoryDialog(a.ctx, wailsRuntime.OpenDialogOptions{
			Title:            i18n.T("app.dialog.upload_folder", "dir", remoteDir),
			DefaultDirectory: home,
		})
		if err != nil || dir == "" {
			return nil, err
		}
		return []string{dir}, nil
	}
	return wailsRuntime.OpenMultipleFilesDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:            i18n.T("app.dialog.upload_files", "dir", remoteDir),
		DefaultDirectory: home,
	})
}

// UploadConflicts returns the top-level names of localPaths that already exist in remoteDir.
func (a *App) UploadConflicts(hostID, remoteDir string, localPaths []string) ([]string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := a.fileCtx(20 * time.Second)
	defer cancel()
	osFamily := a.pool.HostOSFamily(hostID)
	local := a.pool.IsLocalHost(hostID)
	out := []string{}
	for _, lp := range localPaths {
		name := filepath.Base(filepath.Clean(lp))
		target := sshpool.JoinSFTPPath(osFamily, remoteDir, name)
		if local {
			target = filepath.Join(remoteDir, name)
		}
		ok, err := a.pool.PathExists(ctx, hostID, target)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, name)
		}
	}
	return out, nil
}

// UploadPaths uploads local files/folders into remoteDir with a conflict policy
// ("overwrite" | "skip" | "rename"). Progress is emitted as one batch.
func (a *App) UploadPaths(hostID, remoteDir string, localPaths []string, conflict string) (int, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return 0, err
	}
	if len(localPaths) == 0 {
		return 0, nil
	}
	switch conflict {
	case sshpool.ConflictOverwrite, sshpool.ConflictSkip, sshpool.ConflictRename:
	default:
		return 0, apperr.New("app.invalid_conflict_policy", "invalid conflict policy")
	}
	for _, lp := range localPaths {
		if !filepath.IsAbs(lp) || strings.ContainsRune(lp, 0) {
			return 0, apperr.New("app.invalid_local_path", "invalid local path")
		}
	}
	taskID := store.NewID("up")
	txCtx, cleanup := a.registerTransfer(taskID)
	defer cleanup()
	n, err := a.pool.UploadLocalPaths(txCtx, hostID, taskID, localPaths, remoteDir, conflict, func(p sshpool.TransferProgress) {
		wailsRuntime.EventsEmit(a.ctx, "sftp:progress", p)
	})
	if err != nil && errors.Is(err, context.Canceled) {
		return n, errors.New("TRANSFER_CANCELED")
	}
	return n, err
}
