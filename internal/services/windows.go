package services

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
)

type WSLDistro struct {
	Name      string `json:"name"`
	State     string `json:"state"`     // Running | Stopped
	Version   string `json:"version"`   // 1 | 2
	IsDefault bool   `json:"isDefault"`
}

type TmuxSession struct {
	Distro   string `json:"distro"`
	Name     string `json:"name"`
	Windows  int    `json:"windows"`
	Attached bool   `json:"attached"`
	Created  string `json:"created"`
}

type WindowsService struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Status      string `json:"status"`    // Running | Stopped | Paused
	StartType   string `json:"startType"` // Automatic | Manual | Disabled
}

var winSvcNameRe = regexp.MustCompile(`^[a-zA-Z0-9._$\- ]{1,128}$`)

// ListWSLDistros enumerates WSL distributions installed on a Windows remote host.
func ListWSLDistros(ctx context.Context, pool *sshpool.Pool, hostID string) ([]WSLDistro, error) {
	if !pool.IsWindowsHost(hostID) {
		return []WSLDistro{}, nil
	}
	ps := `try {
  $out = & wsl.exe -l -v 2>$null
  if ($out) { $out | ForEach-Object { Write-Output $_ } }
} catch {}`
	out, err := pool.Exec(ctx, hostID, "", ps)
	if err != nil && strings.TrimSpace(out) == "" {
		return []WSLDistro{}, nil
	}
	return parseWSLDistros(out), nil
}

func parseWSLDistros(raw string) []WSLDistro {
	clean := sshpool.CleanUTF16Output(raw)
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	var list []WSLDistro
	for _, line := range strings.Split(clean, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		low := strings.ToLower(trim)
		if strings.HasPrefix(low, "name") && strings.Contains(low, "state") && strings.Contains(low, "version") {
			continue
		}
		if strings.HasPrefix(low, "windows subsystem for linux") {
			continue
		}
		isDef := false
		if strings.HasPrefix(trim, "*") {
			isDef = true
			trim = strings.TrimSpace(strings.TrimPrefix(trim, "*"))
		}
		fields := strings.Fields(trim)
		if len(fields) < 3 {
			continue
		}
		ver := fields[len(fields)-1]
		if ver != "1" && ver != "2" {
			continue
		}
		state := fields[len(fields)-2]
		switch strings.ToLower(state) {
		case "running", "stopped", "installing", "uninstalling", "converting":
		default:
			continue
		}
		name := strings.Join(fields[:len(fields)-2], " ")
		if name == "" {
			continue
		}
		list = append(list, WSLDistro{
			Name:      name,
			State:     state,
			Version:   ver,
			IsDefault: isDef,
		})
	}
	if list == nil {
		return []WSLDistro{}
	}
	return list
}

// ListWSLTmuxSessions lists active tmux sessions inside a WSL 2 distro (or Linux host),
// making it effortless to re-attach to long-running model training jobs.
func ListWSLTmuxSessions(ctx context.Context, pool *sshpool.Pool, hostID, distro string) ([]TmuxSession, error) {
	cmd := `command -v tmux >/dev/null 2>&1 && tmux list-sessions -F '#{session_name}	#{session_windows}	#{session_attached}	#{session_created_string}' 2>/dev/null || true`
	var out string
	var err error
	if pool.IsWindowsHost(hostID) {
		out, err = pool.ExecWSL(ctx, hostID, distro, "", cmd)
	} else {
		out, err = pool.Exec(ctx, hostID, "", cmd)
	}
	if err != nil && strings.TrimSpace(out) == "" {
		return []TmuxSession{}, nil
	}
	return parseTmuxSessions(distro, out), nil
}

func parseTmuxSessions(distro, raw string) []TmuxSession {
	var sessions []TmuxSession
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		wins, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		attached := strings.TrimSpace(parts[2]) != "0" && strings.TrimSpace(parts[2]) != ""
		created := ""
		if len(parts) >= 4 {
			created = strings.TrimSpace(parts[3])
		}
		sessions = append(sessions, TmuxSession{
			Distro:   distro,
			Name:     strings.TrimSpace(parts[0]),
			Windows:  wins,
			Attached: attached,
			Created:  created,
		})
	}
	if sessions == nil {
		return []TmuxSession{}
	}
	return sessions
}

// ListWindowsServices lists Windows services via PowerShell Get-Service.
func ListWindowsServices(ctx context.Context, pool *sshpool.Pool, hostID string) ([]WindowsService, error) {
	if !pool.IsWindowsHost(hostID) {
		return []WindowsService{}, nil
	}
	ps := `Get-Service | Select-Object Name, DisplayName, @{Name='Status';Expression={$_.Status.ToString()}}, @{Name='StartType';Expression={$_.StartType.ToString()}} | ConvertTo-Json -Compress`
	out, err := pool.Exec(ctx, hostID, "", ps)
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, err
	}
	return parseWindowsServicesJSON(out)
}

func parseWindowsServicesJSON(raw string) ([]WindowsService, error) {
	trim := strings.TrimSpace(sshpool.CleanUTF16Output(raw))
	if trim == "" {
		return []WindowsService{}, nil
	}
	type rawSvc struct {
		Name        string `json:"Name"`
		DisplayName string `json:"DisplayName"`
		Status      string `json:"Status"`
		StartType   string `json:"StartType"`
	}
	var items []rawSvc
	if strings.HasPrefix(trim, "[") {
		if err := json.Unmarshal([]byte(trim), &items); err != nil {
			return nil, apperr.Wrap(err, "services.windows_services_parse_failed", "failed to parse the Windows service list")
		}
	} else if strings.HasPrefix(trim, "{") {
		var one rawSvc
		if err := json.Unmarshal([]byte(trim), &one); err != nil {
			return nil, apperr.Wrap(err, "services.windows_service_parse_failed", "failed to parse the Windows service")
		}
		items = []rawSvc{one}
	} else {
		return []WindowsService{}, nil
	}

	out := make([]WindowsService, 0, len(items))
	for _, it := range items {
		if it.Name == "" {
			continue
		}
		out = append(out, WindowsService{
			Name:        it.Name,
			DisplayName: it.DisplayName,
			Status:      it.Status,
			StartType:   it.StartType,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		ri := out[i].Status == "Running"
		rj := out[j].Status == "Running"
		if ri != rj {
			return ri
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// ControlWindowsService starts, stops, or restarts a Windows service.
func ControlWindowsService(ctx context.Context, pool *sshpool.Pool, hostID, name, action string) (string, error) {
	name = strings.TrimSpace(name)
	if !winSvcNameRe.MatchString(name) {
		return "", apperr.New("services.invalid_windows_service_name", "invalid Windows service name")
	}
	var cmdlet string
	switch action {
	case "start":
		cmdlet = "Start-Service"
	case "stop":
		cmdlet = "Stop-Service"
	case "restart":
		cmdlet = "Restart-Service"
	default:
		return "", apperr.New("services.unsupported_action", "unsupported action: {action}", "action", action)
	}
	ps := fmt.Sprintf("%s -Name %s -Force -ErrorAction Stop; (Get-Service -Name %s).Status.ToString()",
		cmdlet, sshpool.PSQuote(name), sshpool.PSQuote(name))
	return pool.Exec(ctx, hostID, "", ps)
}

// WindowsSetupScript returns an administrator PowerShell script to configure OpenSSH Server,
// PowerShell default shell, UTF-8, firewall, no-sleep (for model training), and WSL 2 keepalive.
func WindowsSetupScript() string {
	return `# ` + i18n.T("services.winsetup.header") + `

# ` + i18n.T("services.winsetup.step1") + `
Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0
Start-Service sshd
Set-Service -Name sshd -StartupType Automatic

# ` + i18n.T("services.winsetup.step2") + `
if (-not (Get-NetFirewallRule -Name "OpenSSH-Server-In-TCP" -ErrorAction SilentlyContinue)) {
  New-NetFirewallRule -Name "OpenSSH-Server-In-TCP" -DisplayName "OpenSSH Server (sshd)" -Enabled True -Direction Inbound -Protocol TCP -Action Allow -LocalPort 22
}

# ` + i18n.T("services.winsetup.step3") + `
$shellPath = "C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe"
if (Test-Path "C:\Program Files\PowerShell\7\pwsh.exe") {
  $shellPath = "C:\Program Files\PowerShell\7\pwsh.exe"
}
New-ItemProperty -Path "HKLM:\SOFTWARE\OpenSSH" -Name DefaultShell -Value $shellPath -PropertyType String -Force | Out-Null

# ` + i18n.T("services.winsetup.step4") + `
powercfg /change standby-timeout-ac 0

# ` + i18n.T("services.winsetup.step5") + `
$wslCfg = Join-Path $env:USERPROFILE ".wslconfig"
if (-not (Test-Path $wslCfg) -or -not (Select-String -Path $wslCfg -Pattern "vmIdleTimeout" -Quiet)) {
  Add-Content -Path $wslCfg -Value "` + "`r`n[wsl2]`r`nvmIdleTimeout=-1" + `"
}

# ` + i18n.T("services.winsetup.step6") + `
Restart-Service sshd
Write-Host "` + i18n.T("services.winsetup.done") + `" -ForegroundColor Green
`
}
