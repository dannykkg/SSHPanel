package deploy

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"sshpanel/internal/apperr"
	"sshpanel/internal/relay/proto"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

type DeployRequest struct {
	HostID     string `json:"hostId"`
	Name       string `json:"name"`
	PublicHost string `json:"publicHost"`
	ListenPort int    `json:"listenPort"`
	NoTLS      bool   `json:"noTls"`
}

type DeployResult struct {
	Endpoint           string   `json:"endpoint"`
	CertFingerprint    string   `json:"certFingerprint"`
	MasterToken        string   `json:"masterToken"`
	ListenPort         int      `json:"listenPort"`
	Arch               string   `json:"arch"`
	HostedNodeArches   []string `json:"hostedNodeArches"`
}

type RemoteRelayStatus struct {
	Installed       bool   `json:"installed"`
	Active          bool   `json:"active"`
	ServiceState    string `json:"serviceState"`
	Version         string `json:"version"`
	CertFingerprint string `json:"certFingerprint"`
	Logs            string `json:"logs,omitempty"`
}

// FindOrBuildGzippedBinary locates a pre-bundled gzipped Linux binary (Contents/Resources/relay/ or bin/relay/),
// falling back to local cross-compilation when running inside a Go development workspace.
func FindOrBuildGzippedBinary(binName, goarch string) ([]byte, error) {
	fileName := fmt.Sprintf("%s-linux-%s.gz", binName, goarch)
	var candidates []string

	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "..", "Resources", "relay", fileName), // macOS .app bundle
			filepath.Join(exeDir, "relay", fileName),                    // portable / Windows / Linux
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "bin", "relay", fileName),
			filepath.Join(wd, "build", "bin", "SSHPanel.app", "Contents", "Resources", "relay", fileName),
		)
	}

	for _, p := range candidates {
		if raw, err := os.ReadFile(p); err == nil && len(raw) > 1024 {
			return raw, nil
		}
	}

	// Dev fallback: cross-compile on the fly if workspace cmd/<binName> exists
	wd, err := os.Getwd()
	if err == nil {
		cmdDir := filepath.Join(wd, "cmd", binName)
		if st, serr := os.Stat(cmdDir); serr == nil && st.IsDir() {
			if goBin, gerr := exec.LookPath("go"); gerr == nil {
				outDir := filepath.Join(wd, "bin", "relay")
				_ = os.MkdirAll(outDir, 0o755)
				tmpBin := filepath.Join(outDir, fmt.Sprintf(".%s-linux-%s.tmp", binName, goarch))
				cmd := exec.Command(goBin, "build", "-trimpath", "-ldflags=-s -w", "-o", tmpBin, "./cmd/"+binName)
				hideDeployConsoleWindow(cmd)
				cmd.Dir = wd
				cmd.Env = append(os.Environ(),
					"GOOS=linux",
					"GOARCH="+goarch,
					"CGO_ENABLED=0",
				)
				if out, berr := cmd.CombinedOutput(); berr != nil {
					_ = os.Remove(tmpBin)
					return nil, apperr.Wrap(berr, "relay.cross_compile_failed", "failed to cross-compile {bin} (linux/{arch}) ({output})", "bin", binName, "arch", goarch, "output", strings.TrimSpace(string(out)))
				}
				rawBin, rerr := os.ReadFile(tmpBin)
				_ = os.Remove(tmpBin)
				if rerr != nil {
					return nil, rerr
				}
				var buf bytes.Buffer
				gz, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
				_, _ = gz.Write(rawBin)
				_ = gz.Close()
				gzBytes := buf.Bytes()
				_ = os.WriteFile(filepath.Join(outDir, fileName), gzBytes, 0o644)
				return gzBytes, nil
			}
		}
	}

	return nil, apperr.New("relay.bundle_missing", "bundled {file} not found; run ./start.sh build to build an app package that includes the Relay components", "file", fileName)
}

func uploadBytesSFTP(ctx context.Context, pool *sshpool.Pool, hostID, remotePath string, data []byte) error {
	sc, err := pool.GetSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	f, err := sc.Create(remotePath)
	if err != nil {
		return apperr.Wrap(err, "relay.sftp_write_failed", "SFTP write to {path} failed", "path", remotePath)
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// DeploySelfHostedRelay installs and starts sp-relay as a systemd service on an existing managed Linux host,
// and also stages bundled sp-node binaries into /var/lib/sp-relay/downloads for zero-GitHub inner-network installs.
func DeploySelfHostedRelay(ctx context.Context, pool *sshpool.Pool, meta store.HostMeta, req DeployRequest) (DeployResult, error) {
	if meta.IsLocal {
		return DeployResult{}, apperr.New("relay.deploy_local_host", "the built-in local machine cannot be deployed as a public Relay; choose a public Linux host")
	}
	if meta.IsWindows() {
		return DeployResult{}, apperr.New("relay.deploy_linux_only", "one-click Relay deployment only supports Linux (systemd) hosts")
	}
	port := req.ListenPort
	if port <= 0 {
		port = proto.DefaultRelayPort
	}
	publicHost := strings.TrimSpace(req.PublicHost)
	if publicHost == "" {
		publicHost = strings.TrimSpace(meta.Host)
	}
	if publicHost == "" {
		return DeployResult{}, apperr.New("relay.deploy_public_host_missing", "public address (IP or domain) is required")
	}

	// 1. Detect remote OS & architecture
	probeOut, err := pool.Exec(ctx, meta.ID, "", `printf '%s|%s\n' "$(uname -s)" "$(uname -m)"`)
	if err != nil {
		return DeployResult{}, apperr.Wrap(err, "relay.deploy_probe_failed", "failed to detect the target host architecture")
	}
	parts := strings.Split(strings.TrimSpace(probeOut), "|")
	if len(parts) < 2 || !strings.EqualFold(strings.TrimSpace(parts[0]), "linux") {
		return DeployResult{}, apperr.New("relay.deploy_os_unsupported", "target host OS is {os}; one-click deployment only supports Linux", "os", strconv.Quote(strings.TrimSpace(probeOut)))
	}
	var arch string
	switch strings.ToLower(strings.TrimSpace(parts[1])) {
	case "x86_64", "amd64":
		arch = "amd64"
	case "aarch64", "arm64":
		arch = "arm64"
	default:
		return DeployResult{}, apperr.New("relay.deploy_arch_unsupported", "unsupported target CPU architecture: {arch}", "arch", strings.TrimSpace(parts[1]))
	}

	// 2. Locate bundled sp-relay binary
	relayGz, err := FindOrBuildGzippedBinary("sp-relay", arch)
	if err != nil {
		return DeployResult{}, err
	}

	// 3. Upload sp-relay gzip payload to /tmp (cleaned up on error)
	var uploadedTemps []string
	cleanupSuccess := false
	defer func() {
		if cleanupSuccess || len(uploadedTemps) == 0 {
			return
		}
		quoted := make([]string, 0, len(uploadedTemps))
		for _, p := range uploadedTemps {
			quoted = append(quoted, sshpool.ShellQuote(p))
		}
		_, _ = pool.Exec(ctx, meta.ID, "", "rm -f "+strings.Join(quoted, " "))
	}()

	tmpRelayGz := fmt.Sprintf("/tmp/sp-relay-%d.gz", time.Now().UnixNano())
	if err := uploadBytesSFTP(ctx, pool, meta.ID, tmpRelayGz, relayGz); err != nil {
		return DeployResult{}, apperr.Wrap(err, "relay.deploy_upload_failed", "failed to upload the sp-relay package")
	}
	uploadedTemps = append(uploadedTemps, tmpRelayGz)

	// 4. Upload available sp-node archives for self-hosted /dl/ endpoint
	hostedArches := []string{}
	tmpNodeUploads := map[string]string{}
	for _, na := range []string{"amd64", "arm64"} {
		if gz, gerr := FindOrBuildGzippedBinary("sp-node", na); gerr == nil {
			tmpPath := fmt.Sprintf("/tmp/sp-node-%s-%d.gz", na, time.Now().UnixNano())
			if uerr := uploadBytesSFTP(ctx, pool, meta.ID, tmpPath, gz); uerr == nil {
				tmpNodeUploads[na] = tmpPath
				uploadedTemps = append(uploadedTemps, tmpPath)
				hostedArches = append(hostedArches, na)
			}
		}
	}

	// 5. Generate config & install via sudo (config JSON is piped over stdin with umask 077, never written to world-readable /tmp)
	masterToken := proto.RandomToken("spm_", 24)
	cfgObj := map[string]any{
		"listenAddr":  fmt.Sprintf(":%d", port),
		"dataDir":     "/var/lib/sp-relay",
		"downloadDir": "/var/lib/sp-relay/downloads",
		"noTls":       req.NoTLS,
		"extraHosts":  []string{publicHost},
		"masterToken": masterToken,
	}
	cfgJSON, _ := json.MarshalIndent(cfgObj, "", "  ")

	capLine := ""
	if port < 1024 {
		capLine = "AmbientCapabilities=CAP_NET_BIND_SERVICE\nCapabilityBoundingSet=CAP_NET_BIND_SERVICE"
	}

	var installLines []string
	installLines = append(installLines,
		"set -e",
		"umask 077",
		"mkdir -p /etc/sp-relay /var/lib/sp-relay/downloads",
		"chmod 0700 /etc/sp-relay /var/lib/sp-relay",
		"chmod 0755 /var/lib/sp-relay/downloads",
		"systemctl stop sp-relay 2>/dev/null || true",
		fmt.Sprintf("gzip -dc %s > /usr/local/bin/sp-relay", sshpool.ShellQuote(tmpRelayGz)),
		"chmod 0755 /usr/local/bin/sp-relay",
		fmt.Sprintf("rm -f %s", sshpool.ShellQuote(tmpRelayGz)),
		"cat > /etc/sp-relay/config.json",
		"chmod 0600 /etc/sp-relay/config.json",
	)
	for na, tmpPath := range tmpNodeUploads {
		dst := fmt.Sprintf("/var/lib/sp-relay/downloads/sp-node-linux-%s.gz", na)
		installLines = append(installLines,
			fmt.Sprintf("mv %s %s && chmod 0644 %s", sshpool.ShellQuote(tmpPath), sshpool.ShellQuote(dst), sshpool.ShellQuote(dst)),
		)
	}
	installLines = append(installLines,
		`SERVICE_USER_LINE=""
if id -u sp-relay >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin sp-relay 2>/dev/null || adduser --system --no-create-home --disabled-login sp-relay 2>/dev/null; then
  chown -R sp-relay:sp-relay /etc/sp-relay /var/lib/sp-relay 2>/dev/null || chown -R sp-relay /etc/sp-relay /var/lib/sp-relay 2>/dev/null || true
  SERVICE_USER_LINE="User=sp-relay"
fi`,
		fmt.Sprintf(`cat > /etc/systemd/system/sp-relay.service <<EOF
[Unit]
Description=SSHPanel Relay Server
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
${SERVICE_USER_LINE}
ExecStart=/usr/local/bin/sp-relay --config /etc/sp-relay/config.json
Restart=always
RestartSec=3
LimitNOFILE=65536
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=/var/lib/sp-relay /etc/sp-relay
%s

[Install]
WantedBy=multi-user.target
EOF`, capLine),
		"chmod 0644 /etc/systemd/system/sp-relay.service",
		"systemctl daemon-reload",
		"systemctl enable --now sp-relay",
	)

	if out, err := pool.ExecSudoWithStdin(ctx, meta.ID, "", strings.Join(installLines, "\n"), cfgJSON); err != nil {
		return DeployResult{}, apperr.Wrap(err, "relay.deploy_install_failed", "failed to install and start the sp-relay service ({output})", "output", strings.TrimSpace(out))
	}
	cleanupSuccess = true

	// 6. Wait for service active + TLS fingerprint file
	var fp string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		stateOut, _ := pool.Exec(ctx, meta.ID, "", "systemctl is-active sp-relay 2>/dev/null || true")
		if strings.TrimSpace(stateOut) == "active" {
			if req.NoTLS {
				break
			}
			fpOut, ferr := pool.ExecSudo(ctx, meta.ID, "", "cat /var/lib/sp-relay/fingerprint.txt 2>/dev/null || true")
			if ferr == nil && strings.HasPrefix(strings.TrimSpace(fpOut), "sha256:") {
				fp = strings.TrimSpace(fpOut)
				break
			}
		}
		time.Sleep(400 * time.Millisecond)
	}

	if !req.NoTLS && fp == "" {
		logs, _ := pool.ExecSudo(ctx, meta.ID, "", "journalctl -u sp-relay -n 25 --no-pager 2>/dev/null || true")
		return DeployResult{}, apperr.New("relay.deploy_no_fingerprint", "sp-relay did not produce a TLS certificate fingerprint in time; check the service logs: {logs}", "logs", strings.TrimSpace(logs))
	}

	scheme := "wss"
	if req.NoTLS {
		scheme = "ws"
	}
	endpoint := fmt.Sprintf("%s://%s:%d", scheme, publicHost, port)
	if strings.Contains(publicHost, ":") && !strings.HasPrefix(publicHost, "[") {
		endpoint = fmt.Sprintf("%s://[%s]:%d", scheme, publicHost, port)
	}

	return DeployResult{
		Endpoint:         endpoint,
		CertFingerprint:  fp,
		MasterToken:      masterToken,
		ListenPort:       port,
		Arch:             arch,
		HostedNodeArches: hostedArches,
	}, nil
}

// ManageRemoteRelay inspects or controls a deployed sp-relay systemd service on hostID.
func ManageRemoteRelay(ctx context.Context, pool *sshpool.Pool, hostID, action string) (RemoteRelayStatus, error) {
	switch action {
	case "restart":
		if out, err := pool.ExecSudo(ctx, hostID, "", "systemctl restart sp-relay"); err != nil {
			return RemoteRelayStatus{}, apperr.Wrap(err, "relay.restart_failed", "failed to restart sp-relay ({output})", "output", strings.TrimSpace(out))
		}
	case "stop":
		if out, err := pool.ExecSudo(ctx, hostID, "", "systemctl stop sp-relay"); err != nil {
			return RemoteRelayStatus{}, apperr.Wrap(err, "relay.stop_failed", "failed to stop sp-relay ({output})", "output", strings.TrimSpace(out))
		}
	case "uninstall":
		cmd := "systemctl disable --now sp-relay 2>/dev/null || true; rm -rf /etc/systemd/system/sp-relay.service /usr/local/bin/sp-relay /etc/sp-relay /var/lib/sp-relay; systemctl daemon-reload 2>/dev/null || true"
		if out, err := pool.ExecSudo(ctx, hostID, "", cmd); err != nil {
			return RemoteRelayStatus{}, apperr.Wrap(err, "relay.uninstall_failed", "failed to uninstall sp-relay ({output})", "output", strings.TrimSpace(out))
		}
		return RemoteRelayStatus{Installed: false, Active: false, ServiceState: "uninstalled"}, nil
	case "status", "logs", "":
	default:
		return RemoteRelayStatus{}, apperr.New("relay.unknown_action", "unknown action: {action}", "action", action)
	}

	probeCmd := `
if [ -x /usr/local/bin/sp-relay ]; then
  echo "INSTALLED=1"
  echo "VERSION=$(/usr/local/bin/sp-relay --version 2>/dev/null || true)"
else
  echo "INSTALLED=0"
fi
echo "STATE=$(systemctl is-active sp-relay 2>/dev/null || echo inactive)"
echo "FP=$(cat /var/lib/sp-relay/fingerprint.txt 2>/dev/null || true)"
`
	out, err := pool.Exec(ctx, hostID, "", probeCmd)
	if err != nil && strings.TrimSpace(out) == "" {
		return RemoteRelayStatus{}, err
	}
	st := RemoteRelayStatus{}
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(t, "INSTALLED="); ok {
			st.Installed = v == "1"
		} else if v, ok := strings.CutPrefix(t, "VERSION="); ok {
			st.Version = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(t, "STATE="); ok {
			st.ServiceState = strings.TrimSpace(v)
			st.Active = st.ServiceState == "active"
		} else if v, ok := strings.CutPrefix(t, "FP="); ok {
			st.CertFingerprint = strings.TrimSpace(v)
		}
	}
	if st.Installed && st.CertFingerprint == "" {
		if fpOut, ferr := pool.ExecSudo(ctx, hostID, "", "cat /var/lib/sp-relay/fingerprint.txt 2>/dev/null || true"); ferr == nil {
			st.CertFingerprint = strings.TrimSpace(fpOut)
		}
	}
	if action == "logs" {
		logs, err := pool.ExecSudo(ctx, hostID, "", "journalctl -u sp-relay -n 80 --no-pager 2>/dev/null || true")
		if err != nil {
			return st, err
		}
		st.Logs = logs
	}
	return st, nil
}
