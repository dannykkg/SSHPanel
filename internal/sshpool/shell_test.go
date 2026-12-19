package sshpool

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf16"
)

func decodePSCommand(t *testing.T, encoded string) string {
	t.Helper()
	const prefix = "powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand "
	if !strings.HasPrefix(encoded, prefix) {
		t.Fatalf("unexpected PowerShell prefix: %s", encoded)
	}
	b64 := strings.TrimPrefix(encoded, prefix)
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("invalid base64: %v", err)
	}
	if len(raw)%2 != 0 {
		t.Fatalf("expected even UTF-16LE byte length, got %d", len(raw))
	}
	u16 := make([]uint16, len(raw)/2)
	for i := range u16 {
		u16[i] = uint16(raw[i*2]) | uint16(raw[i*2+1])<<8
	}
	return string(utf16.Decode(u16))
}

func TestEncodePowerShellCommandPreservesUTF8AndQuotes(t *testing.T) {
	script := `Write-Output "你好 'World' $HOME"`
	cmd := EncodePowerShellCommand(script)
	decoded := decodePSCommand(t, cmd)
	if !strings.Contains(decoded, "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8") {
		t.Fatalf("missing UTF-8 prelude in decoded script: %s", decoded)
	}
	if !strings.Contains(decoded, script) {
		t.Fatalf("original script not preserved: %s", decoded)
	}
}

func TestWindowsPathNormalizationAndConversion(t *testing.T) {
	cases := []struct {
		in   string
		norm string
		win  string
	}{
		{"", "/", `C:\`},
		{"/", "/", `C:\`},
		{"c:", "/C:/", `C:\`},
		{`c:\`, "/C:/", `C:\`},
		{"/d:", "/D:/", `D:\`},
		{`C:\Users\danny\work`, "/C:/Users/danny/work", `C:\Users\danny\work`},
		{"/d:/AI Models/train", "/D:/AI Models/train", `D:\AI Models\train`},
		{"/C:/Users/danny/../admin", "/C:/Users/admin", `C:\Users\admin`},
	}
	for _, tc := range cases {
		if got := NormalizeSFTPPath("windows", tc.in); got != tc.norm {
			t.Errorf("NormalizeSFTPPath(windows, %q) = %q, want %q", tc.in, got, tc.norm)
		}
		if got := SFTPPathToWindows(tc.in); got != tc.win {
			t.Errorf("SFTPPathToWindows(%q) = %q, want %q", tc.in, got, tc.win)
		}
	}

	if got := JoinSFTPPath("windows", "/C:/", "Users"); got != "/C:/Users" {
		t.Errorf("JoinSFTPPath root child = %q, want /C:/Users", got)
	}
	if got := JoinSFTPPath("windows", "/C:/Users", "danny"); got != "/C:/Users/danny" {
		t.Errorf("JoinSFTPPath nested child = %q, want /C:/Users/danny", got)
	}
	if got := JoinSFTPPath("windows", "/", "D:"); got != "/D:/" {
		t.Errorf("JoinSFTPPath drive root = %q, want /D:/", got)
	}
}

func TestIsProtectedRootPath(t *testing.T) {
	for _, p := range []string{"", "/", `\`, "C:", `C:\`, "/C:", "/C:/", "/d:/"} {
		if !IsProtectedRootPath("windows", p) {
			t.Errorf("expected %q to be protected on windows", p)
		}
	}
	if IsProtectedRootPath("windows", "/C:/Users/danny/tmp") {
		t.Error("expected /C:/Users/danny/tmp not to be protected")
	}
	if !IsProtectedRootPath("linux", "/") || IsProtectedRootPath("linux", "/tmp/a") {
		t.Error("unexpected linux root protection result")
	}
}

func TestBuildTerminalInitSequence(t *testing.T) {
	if got := BuildTerminalInitSequence("linux", "sh", "/var/www", ""); got != "cd '/var/www' && clear\n" {
		t.Errorf("linux init seq = %q", got)
	}
	if got := BuildTerminalInitSequence("windows", "powershell", "/D:/Projects/App's", ""); got != "Set-Location -LiteralPath 'D:\\Projects\\App''s'; Clear-Host\r\n" {
		t.Errorf("windows ps init seq = %q", got)
	}
	if got := BuildTerminalInitSequence("windows", "cmd", "/D:/Projects/App", ""); got != "cd /d \"D:\\Projects\\App\" && cls\r\n" {
		t.Errorf("windows cmd init seq = %q", got)
	}
	if got := BuildTerminalInitSequence("windows", "powershell", "/", "wsl.exe -d Ubuntu"); got != "wsl.exe -d Ubuntu\r\n" {
		t.Errorf("windows explicit initCmd = %q", got)
	}
}

func TestParseNvidiaSMICSVAndWindowsMetrics(t *testing.T) {
	raw := `===CPU===
37
===MEM===
33554432 12582912
===DISK===
64 1000
===OS===
Microsoft Windows 11 Pro
===GPU===
NVIDIA GeForce RTX 4090, 82, 18432, 24564, 68
NVIDIA GeForce RTX 3090, 12, 2048, 24576, 45
`
	var seenOS string
	got := parseWindowsMetricsOutput(raw, HostMetrics{HostID: "h1", Online: true}, func(s string) { seenOS = s })
	if got.CPU != 37 || got.MemPct != 62 || got.DiskPct != 64 || got.DiskTotal != "C: 1000 GB" {
		t.Fatalf("unexpected Windows metrics: %+v", got)
	}
	if seenOS != "Microsoft Windows 11 Pro" {
		t.Fatalf("expected OS callback with Windows 11 Pro, got %q", seenOS)
	}
	if len(got.GPUs) != 2 {
		t.Fatalf("expected 2 GPUs, got %d", len(got.GPUs))
	}
	if got.GPUs[0].Name != "NVIDIA GeForce RTX 4090" || got.GPUs[0].UtilPct != 82 || got.GPUs[0].MemUsedMB != 18432 || got.GPUs[0].TempC != 68 {
		t.Fatalf("unexpected GPU[0]: %+v", got.GPUs[0])
	}
}

func TestParseWindowsDrivesOutput(t *testing.T) {
	out := "D:\t2000.0\t1200.5\r\nC:\t500.0\t100.0\r\n"
	drives := parseWindowsDrivesOutput(out)
	if len(drives) != 2 {
		t.Fatalf("expected 2 drives, got %d", len(drives))
	}
	if drives[0].Name != "C:" || drives[0].Path != "/C:/" || drives[0].UsedPct != 80 {
		t.Fatalf("unexpected C drive: %+v", drives[0])
	}
	if drives[1].Name != "D:" || drives[1].Path != "/D:/" {
		t.Fatalf("unexpected D drive: %+v", drives[1])
	}
}

func TestWrapWSLCommand(t *testing.T) {
	cmd := WrapWSLCommand("Ubuntu-24.04", "/home/danny/train", "pytest -q")
	decoded := decodePSCommand(t, cmd)
	if !strings.Contains(decoded, "wsl.exe -d 'Ubuntu-24.04' -- sh -c ") {
		t.Fatalf("expected wsl.exe invocation, got: %s", decoded)
	}
	if !strings.Contains(decoded, "base64 -d") {
		t.Fatalf("expected base64 payload wrapper, got: %s", decoded)
	}
}

func TestPlatformDetectionParsers(t *testing.T) {
	if !isWindowsServerBanner("SSH-2.0-OpenSSH_for_Windows_9.5") {
		t.Fatal("expected Windows OpenSSH banner to be detected")
	}
	if isWindowsServerBanner("SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13") {
		t.Fatal("Ubuntu OpenSSH banner should not match Windows")
	}

	// Echoed command line should never fool POSIX parser
	if _, _, ok := parsePOSIXPlatformProbe(`echo "OSFAMILY=linux"; echo "OSNAME=$(cat /etc/os-release)"`); ok {
		t.Fatal("echoed command line must not parse as valid POSIX probe")
	}
	name, fam, ok := parsePOSIXPlatformProbe("OSFAMILY=linux\nOSNAME=Ubuntu 24.04.1 LTS\n")
	if !ok || fam != "linux" || name != "Ubuntu 24.04.1 LTS" {
		t.Fatalf("unexpected POSIX parse: name=%q fam=%q ok=%v", name, fam, ok)
	}

	winName, sh, distros, winOK := parseWindowsPlatformProbe("OSFAMILY=windows\r\nOSNAME=Microsoft Windows 11 Pro\r\nSHELL=powershell\r\n===WSL===\r\nU\x00b\x00u\x00n\x00t\x00u\x00\r\n")
	if !winOK || winName != "Microsoft Windows 11 Pro" || sh != "powershell" || len(distros) != 1 || distros[0] != "Ubuntu" {
		t.Fatalf("unexpected Windows probe parse: name=%q sh=%q distros=%v ok=%v", winName, sh, distros, winOK)
	}

	verName, verOK := parseWindowsVerOutput("\r\nMicrosoft Windows [Version 10.0.22631.4317]\r\n")
	if !verOK || !strings.Contains(verName, "Microsoft Windows") {
		t.Fatalf("unexpected ver parse: %q ok=%v", verName, verOK)
	}
}

func TestCopyWithProgressCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	stopWatch := context.AfterFunc(ctx, func() { _ = pr.Close() })
	defer stopWatch()

	go func() {
		_, _ = pw.Write(bytes.Repeat([]byte("a"), 32*1024))
		cancel()
		// Keep writer open; cancellation must unblock the blocked reader immediately via AfterFunc
	}()

	var events []TransferProgress
	var dst bytes.Buffer
	err := copyWithProgress(ctx, &dst, pr, 1024*1024, "dl-test", "big.bin", "download", func(p TransferProgress) {
		events = append(events, p)
	})
	_ = pw.Close()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if len(events) < 2 {
		t.Fatalf("expected initial + final progress events, got %d", len(events))
	}
	last := events[len(events)-1]
	if !last.Done || !last.Canceled || last.Err != "" {
		t.Fatalf("expected final event Done=true Canceled=true Err='', got %+v", last)
	}
}
