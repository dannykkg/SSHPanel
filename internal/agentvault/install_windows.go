//go:build windows

package agentvault

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"sshpanel/internal/apperr"
)

// installSpWindows copies sp.exe to %LOCALAPPDATA%\SSHPanel\bin (no admin
// rights needed) and appends that folder to the user PATH in HKCU\Environment.
func installSpWindows(src string) (string, error) {
	dir := windowsSpDir()
	if dir == "" {
		return "", apperr.New("agentvault.symlink_failed", "failed to create symlink")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", apperr.Wrap(err, "agentvault.symlink_failed", "failed to create symlink")
	}
	dst := filepath.Join(dir, "sp.exe")
	if err := copyFile(src, dst); err != nil {
		return "", apperr.Wrap(err, "agentvault.symlink_failed", "failed to create symlink")
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return dst, apperr.Wrap(err, "agentvault.path_update_failed", "sp.exe was copied to {dir}, but it could not be added to PATH; add it manually", "dir", dir)
	}
	defer k.Close()
	cur, valType, err := k.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return dst, apperr.Wrap(err, "agentvault.path_update_failed", "sp.exe was copied to {dir}, but it could not be added to PATH; add it manually", "dir", dir)
	}
	for _, p := range strings.Split(cur, ";") {
		if strings.EqualFold(strings.TrimRight(os.ExpandEnv(p), `\`), strings.TrimRight(dir, `\`)) {
			return dst, nil
		}
	}
	next := dir
	if strings.TrimSpace(cur) != "" {
		next = strings.TrimRight(cur, ";") + ";" + dir
	}
	if valType == registry.EXPAND_SZ {
		err = k.SetExpandStringValue("Path", next)
	} else {
		err = k.SetStringValue("Path", next)
	}
	if err != nil {
		return dst, apperr.Wrap(err, "agentvault.path_update_failed", "sp.exe was copied to {dir}, but it could not be added to PATH; add it manually", "dir", dir)
	}
	return dst, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Remove(dst)
	return os.Rename(tmp, dst)
}
