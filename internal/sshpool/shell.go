package sshpool

import (
	"encoding/base64"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

var (
	winDriveOnlyRe   = regexp.MustCompile(`^/?([a-zA-Z]):/?$`)
	winDrivePrefixRe = regexp.MustCompile(`^/?([a-zA-Z]):/(.*)$`)
)

// PSQuote wraps s in a PowerShell single-quoted literal string.
func PSQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// CmdQuote wraps s in double quotes for cmd.exe while escaping embedded double quotes.
func CmdQuote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func encodePowerShellBase64(script string) string {
	// $ProgressPreference: without it, the first use of a module writes progress
	// records that a redirected powershell.exe serializes as "#< CLIXML" noise
	// into the captured output.
	prelude := "$ProgressPreference = 'SilentlyContinue'; [Console]::InputEncoding = [System.Text.Encoding]::UTF8; [Console]::OutputEncoding = [System.Text.Encoding]::UTF8; $OutputEncoding = [System.Text.Encoding]::UTF8;\n"
	full := prelude + script
	u16 := utf16.Encode([]rune(full))
	raw := make([]byte, len(u16)*2)
	for i, v := range u16 {
		raw[i*2] = byte(v)
		raw[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// EncodePowerShellCommand encodes a PowerShell script as UTF-16LE Base64 and invokes
// powershell.exe -EncodedCommand. This works identically regardless of whether the
// remote Windows OpenSSH DefaultShell is cmd.exe, powershell.exe, or pwsh.exe, and
// guarantees UTF-8 stdout/stderr with zero quoting/escaping loss.
func EncodePowerShellCommand(script string) string {
	return "powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand " + encodePowerShellBase64(script)
}

// NormalizeSFTPPath normalizes remote paths for Linux or Windows OpenSSH SFTP.
// For Windows:
//   - "C:\Users\danny" or "C:/Users/danny" -> "/C:/Users/danny"
//   - "C:" or "C:\" or "/c:" -> "/C:/"
//   - "" or "/" -> "/" (virtual drive root list)
func NormalizeSFTPPath(osFamily, p string) string {
	p = strings.TrimSpace(p)
	if osFamily != "windows" {
		if p == "" {
			return "/"
		}
		cleaned := path.Clean(p)
		if !strings.HasPrefix(cleaned, "/") {
			return "/" + cleaned
		}
		return cleaned
	}

	if p == "" || p == "/" || p == `\` {
		return "/"
	}
	slash := strings.ReplaceAll(p, `\`, "/")
	if m := winDriveOnlyRe.FindStringSubmatch(slash); len(m) == 2 {
		return "/" + strings.ToUpper(m[1]) + ":/"
	}
	if m := winDrivePrefixRe.FindStringSubmatch(slash); len(m) == 3 {
		drive := strings.ToUpper(m[1])
		rest := path.Clean("/" + m[2])
		if rest == "/" || rest == "." {
			return "/" + drive + ":/"
		}
		return "/" + drive + ":" + rest
	}
	cleaned := path.Clean(slash)
	if !strings.HasPrefix(cleaned, "/") {
		return "/" + cleaned
	}
	return cleaned
}

// JoinSFTPPath joins a directory and child entry name cleanly across Linux and Windows SFTP paths.
func JoinSFTPPath(osFamily, dirPath, name string) string {
	normDir := NormalizeSFTPPath(osFamily, dirPath)
	if osFamily == "windows" {
		if normDir == "/" {
			return NormalizeSFTPPath("windows", name)
		}
		if strings.HasSuffix(normDir, "/") {
			return normDir + name
		}
		return normDir + "/" + name
	}
	return path.Join(normDir, name)
}

// SFTPPathToWindows converts an SFTP-style Windows path ("/C:/Users/danny") to native
// Windows syntax ("C:\Users\danny"). Non-drive paths are returned with backslashes.
func SFTPPathToWindows(p string) string {
	norm := NormalizeSFTPPath("windows", p)
	if norm == "/" {
		return `C:\`
	}
	if m := winDriveOnlyRe.FindStringSubmatch(norm); len(m) == 2 {
		return strings.ToUpper(m[1]) + `:\`
	}
	if m := winDrivePrefixRe.FindStringSubmatch(norm); len(m) == 3 {
		drive := strings.ToUpper(m[1])
		rest := strings.TrimPrefix(m[2], "/")
		if rest == "" {
			return drive + `:\`
		}
		return drive + `:\` + strings.ReplaceAll(rest, "/", `\`)
	}
	return strings.ReplaceAll(p, "/", `\`)
}

// IsProtectedRootPath reports whether deleting p would target a filesystem or drive root.
func IsProtectedRootPath(osFamily, p string) bool {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" || trimmed == "/" || trimmed == `\` {
		return true
	}
	if osFamily == "windows" {
		norm := NormalizeSFTPPath("windows", trimmed)
		if norm == "/" {
			return true
		}
		if winDriveOnlyRe.MatchString(norm) {
			return true
		}
	}
	return false
}

// WrapWindowsPowerShellCmd wraps cmd with optional working directory in a PowerShell EncodedCommand.
func WrapWindowsPowerShellCmd(workdir, cmd string) string {
	var b strings.Builder
	if strings.TrimSpace(workdir) != "" && workdir != "/" {
		winDir := SFTPPathToWindows(workdir)
		b.WriteString("Set-Location -LiteralPath ")
		b.WriteString(PSQuote(winDir))
		b.WriteString(" -ErrorAction Stop\n")
	}
	b.WriteString(cmd)
	return EncodePowerShellCommand(b.String())
}

// WrapWSLCommand wraps a POSIX command to run inside WSL 2 on a Windows host.
// Uses base64-encoded payload with eval so arbitrary quotes, newlines, UTF-8, and stdin are preserved.
func WrapWSLCommand(distro, workdir, cmd string) string {
	posixCmd := wrapLoginPathCmd(workdir, cmd)
	b64 := base64.StdEncoding.EncodeToString([]byte(posixCmd))
	inner := fmt.Sprintf(`eval "$(printf '%%s' '%s' | base64 -d)"`, b64)
	var ps strings.Builder
	ps.WriteString("wsl.exe ")
	if strings.TrimSpace(distro) != "" {
		ps.WriteString("-d ")
		ps.WriteString(PSQuote(strings.TrimSpace(distro)))
		ps.WriteString(" ")
	}
	ps.WriteString("-- sh -c ")
	ps.WriteString(PSQuote(inner))
	return EncodePowerShellCommand(ps.String())
}

// BuildTerminalInitSequence returns the initial command string sent to an interactive PTY
// when opening a terminal in cwd or with an explicit initCmd.
func BuildTerminalInitSequence(osFamily, shellType, cwd, initCmd string) string {
	if initCmd != "" {
		if osFamily == "windows" {
			return initCmd + "\r\n"
		}
		return initCmd + "\n"
	}
	cwd = strings.TrimSpace(cwd)
	if cwd == "" || cwd == "/" {
		return ""
	}
	if osFamily != "windows" {
		return "cd " + ShellQuote(cwd) + " && clear\n"
	}
	winDir := SFTPPathToWindows(cwd)
	switch strings.ToLower(strings.TrimSpace(shellType)) {
	case "cmd":
		return "cd /d " + CmdQuote(winDir) + " && cls\r\n"
	case "wsl":
		return "cd " + ShellQuote(cwd) + " && clear\n"
	default:
		return "Set-Location -LiteralPath " + PSQuote(winDir) + "; Clear-Host\r\n"
	}
}

// CleanUTF16Output strips NUL bytes and UTF-8/UTF-16 BOM markers often produced by wsl.exe on Windows.
func CleanUTF16Output(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.TrimPrefix(s, "\xff\xfe")
	s = strings.TrimPrefix(s, "\xfe\xff")
	return s
}

// ParseNvidiaSMICSV parses output of:
// nvidia-smi --query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu --format=csv,noheader,nounits
func ParseNvidiaSMICSV(raw string) []GPUMetric {
	var gpus []GPUMetric
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 5 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		if name == "" || strings.HasPrefix(strings.ToLower(name), "failed") || strings.HasPrefix(strings.ToLower(name), "nvidia-smi") {
			continue
		}
		util, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		memUsed, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
		memTotal, _ := strconv.Atoi(strings.TrimSpace(parts[3]))
		temp, _ := strconv.Atoi(strings.TrimSpace(parts[4]))
		memPct := 0
		if memTotal > 0 {
			memPct = (memUsed * 100) / memTotal
			if memPct > 100 {
				memPct = 100
			}
		}
		gpus = append(gpus, GPUMetric{
			Index:      len(gpus),
			Name:       name,
			UtilPct:    util,
			MemUsedMB:  memUsed,
			MemTotalMB: memTotal,
			MemPct:     memPct,
			TempC:      temp,
		})
	}
	return gpus
}
