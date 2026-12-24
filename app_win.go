package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"sshpanel/internal/apperr"
	"sshpanel/internal/services"
	"sshpanel/internal/sshpool"
)

// --- Windows / WSL 2 / External RDP ---

func (a *App) GetInitialDir(hostID string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	return a.pool.GetInitialDir(ctx, hostID)
}

func (a *App) ListDrives(hostID string) ([]sshpool.DriveInfo, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	return a.pool.ListDrives(ctx, hostID)
}

func (a *App) ListWSLDistros(hostID string) ([]services.WSLDistro, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListWSLDistros(ctx, a.pool, hostID)
}

func (a *App) ListWSLTmuxSessions(hostID, distro string) ([]services.TmuxSession, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListWSLTmuxSessions(ctx, a.pool, hostID, distro)
}

func (a *App) ListWindowsServices(hostID string) ([]services.WindowsService, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return services.ListWindowsServices(ctx, a.pool, hostID)
}

func (a *App) ControlWindowsService(hostID, name, action string) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return services.ControlWindowsService(ctx, a.pool, hostID, name, action)
}

func (a *App) GetWindowsSetupScript() string {
	return services.WindowsSetupScript()
}

// OpenExternalRDP writes a clean .rdp connection profile and launches the system's external RDP
// client (e.g. Windows App / Microsoft Remote Desktop on macOS) as a lightweight GUI fallback.
func (a *App) OpenExternalRDP(hostID string) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	meta, ok := a.store.GetHost(hostID)
	if !ok {
		return "", apperr.New("app.host_not_found", "host not found")
	}
	if meta.IsLocal {
		return "", apperr.New("app.local_host_no_rdp", "the local node does not need remote desktop")
	}
	safeAlias := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, meta.Alias)
	if safeAlias == "" {
		safeAlias = "windows"
	}

	sanitizeRDPValue := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == 0 {
				return -1
			}
			return r
		}, strings.TrimSpace(s))
	}

	rdpTarget := ""
	if meta.ConnMode == "relay" {
		// Automatically forward local ephemeral port over SSH/Relay to remote 127.0.0.1:3389
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		tun, err := a.pool.StartLocalForward(ctx, hostID, "RDP · "+meta.Name, "127.0.0.1:3389", 0)
		if err != nil {
			return "", apperr.Wrap(err, "app.rdp_forward_failed", "failed to set up a local RDP forward for the relay host")
		}
		rdpTarget = tun.LocalAddr
	} else {
		cleanHost := sanitizeRDPValue(meta.Host)
		if cleanHost == "" {
			return "", apperr.New("app.host_address_empty", "host address is empty")
		}
		rdpTarget = net.JoinHostPort(cleanHost, "3389")
	}
	cleanUser := sanitizeRDPValue(meta.Username)

	rdpDir := filepath.Join(a.store.DataDir(), "rdp")
	if err := os.MkdirAll(rdpDir, 0o700); err != nil {
		return "", apperr.Wrap(err, "app.rdp_dir_create_failed", "failed to create the RDP config directory")
	}
	rdpPath := filepath.Join(rdpDir, safeAlias+".rdp")
	content := fmt.Sprintf(
		"full address:s:%s\r\nusername:s:%s\r\nprompt for credentials:i:1\r\nsmart sizing:i:1\r\nscreen mode id:i:1\r\ndesktopwidth:i:1440\r\ndesktopheight:i:900\r\n",
		rdpTarget, cleanUser,
	)
	if err := os.WriteFile(rdpPath, []byte(content), 0o600); err != nil {
		return "", apperr.Wrap(err, "app.rdp_file_write_failed", "failed to write the .rdp file")
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rdpPath)
	case "windows":
		cmd = exec.Command("mstsc.exe", rdpPath)
	default:
		cmd = exec.Command("xdg-open", rdpPath)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return rdpPath, apperr.New("app.rdp_client_launch_failed", "created {path}, but failed to launch an external RDP client (make sure Windows App or another RDP client is installed): {output}", "path", rdpPath, "output", strings.TrimSpace(string(out)))
	}
	return rdpPath, nil
}
