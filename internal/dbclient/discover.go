package dbclient

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"sshpanel/internal/i18n"
	"sshpanel/internal/store"
)

var portEndRe = regexp.MustCompile(`:(\d+)$`)

// DiscoverHostDBs scans listening ports and running Docker containers on hostID to detect
// MySQL/MariaDB, Redis, PostgreSQL, and MongoDB instances.
func (m *Manager) DiscoverHostDBs(ctx context.Context, hostID string) ([]DiscoveredDB, error) {
	if err := m.vault.RequireUnlocked(); err != nil {
		return nil, err
	}

	if m.pool.IsWindowsHost(hostID) {
		return m.discoverWindowsHostDBs(ctx, hostID)
	}

	script := `echo "===SS==="
if command -v ss >/dev/null 2>&1; then
  ss -tlnp 2>/dev/null || true
elif command -v lsof >/dev/null 2>&1; then
  echo "===LSOF==="
  lsof -nP -iTCP -sTCP:LISTEN 2>/dev/null || true
else
  netstat -tlnp 2>/dev/null || true
fi
echo "===DOCKER==="
if command -v docker >/dev/null 2>&1; then
  docker ps --format '{{.Names}}\t{{.Image}}\t{{.Ports}}' 2>/dev/null | while IFS="$(printf '\t')" read -r name img ports; do
    [ -z "$name" ] && continue
    ip="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "$name" 2>/dev/null | awk '{print $1}')"
    printf '%s\t%s\t%s\t%s\n' "$name" "$img" "$ports" "$ip"
  done
fi`

	out, err := m.pool.Exec(ctx, hostID, "", script)
	if err != nil && out == "" {
		return nil, err
	}

	saved := m.store.ListDBConns(hostID)
	savedKeys := make(map[string]bool)
	for _, c := range saved {
		savedKeys[fmt.Sprintf("%s:%s:%d", c.Engine, c.Addr, c.Port)] = true
		if c.ContainerName != "" {
			savedKeys[fmt.Sprintf("%s:docker:%s", c.Engine, c.ContainerName)] = true
		}
	}

	discovered := parseDiscoveredDBs(out, savedKeys)
	if discovered == nil {
		discovered = []DiscoveredDB{}
	}
	return discovered, nil
}

func (m *Manager) discoverWindowsHostDBs(ctx context.Context, hostID string) ([]DiscoveredDB, error) {
	ps := `Write-Output "===WINLISTEN==="
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | ForEach-Object {
  $p = Get-Process -Id $_.OwningProcess -ErrorAction SilentlyContinue
  $pname = if ($p) { $p.ProcessName } else { '' }
  Write-Output ("$($_.LocalAddress)` + "`t" + `$($_.LocalPort)` + "`t" + `$pname")
}
Write-Output "===DOCKER==="
if (Get-Command docker.exe -ErrorAction SilentlyContinue) {
  docker ps --format "{{.Names}}` + "`t" + `{{.Image}}` + "`t" + `{{.Ports}}" 2>$null
}`
	out, err := m.pool.Exec(ctx, hostID, "", ps)
	if err != nil && out == "" {
		return nil, err
	}
	saved := m.store.ListDBConns(hostID)
	savedKeys := make(map[string]bool)
	for _, c := range saved {
		savedKeys[fmt.Sprintf("%s:%s:%d", c.Engine, c.Addr, c.Port)] = true
		if c.ContainerName != "" {
			savedKeys[fmt.Sprintf("%s:docker:%s", c.Engine, c.ContainerName)] = true
		}
	}
	discovered := parseWindowsDiscoveredDBs(out, savedKeys)
	if discovered == nil {
		discovered = []DiscoveredDB{}
	}
	return discovered, nil
}

func parseWindowsDiscoveredDBs(out string, savedKeys map[string]bool) []DiscoveredDB {
	var results []DiscoveredDB
	seen := make(map[string]bool)
	dockerHostPorts := make(map[int]bool)

	var winLines, dockerLines []string
	section := ""
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		trim := strings.TrimSpace(line)
		switch trim {
		case "===WINLISTEN===":
			section = "win"
			continue
		case "===DOCKER===":
			section = "docker"
			continue
		}
		if trim == "" {
			continue
		}
		if section == "win" {
			winLines = append(winLines, trim)
		} else if section == "docker" {
			dockerLines = append(dockerLines, trim)
		}
	}

	for _, line := range dockerLines {
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		name, img, ports := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
		engine, defaultPort := classifyDockerImage(img, name)
		if engine == "" {
			continue
		}
		port := defaultPort
		detail := fmt.Sprintf("Docker Desktop (%s)", img)
		if mp := extractMappedPort(ports, defaultPort); mp > 0 {
			port = mp
			dockerHostPorts[mp] = true
			detail = i18n.T("dbclient.discover.docker_desktop_mapped", "port", mp)
		}
		dedup := fmt.Sprintf("%s:127.0.0.1:%d", engine, port)
		if seen[dedup] {
			continue
		}
		seen[dedup] = true
		results = append(results, DiscoveredDB{
			Engine:        engine,
			Name:          name,
			Addr:          "127.0.0.1",
			Port:          port,
			Source:        "docker",
			ContainerName: name,
			Detail:        detail,
			AlreadySaved:  savedKeys[dedup] || savedKeys[fmt.Sprintf("%s:docker:%s", engine, name)],
		})
	}

	for _, line := range winLines {
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		localAddr := strings.TrimSpace(parts[0])
		port, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		proc := ""
		if len(parts) >= 3 {
			proc = strings.TrimSpace(parts[2])
		}
		if port <= 0 || dockerHostPorts[port] {
			continue
		}
		lowProc := strings.ToLower(proc)
		if isDockerProxyProc(lowProc) || strings.Contains(lowProc, "com.docker") || strings.Contains(lowProc, "wslrelay") {
			continue
		}
		engine := classifyHostSocket(lowProc, port)
		if engine == "" {
			continue
		}
		dedup := fmt.Sprintf("%s:127.0.0.1:%d", engine, port)
		if seen[dedup] {
			continue
		}
		seen[dedup] = true
		results = append(results, DiscoveredDB{
			Engine:       engine,
			Name:         fmt.Sprintf("%s :%d", engineLabel(engine), port),
			Addr:         "127.0.0.1",
			Port:         port,
			Source:       "host",
			Detail:       i18n.T("dbclient.discover.windows_listen", "addr", localAddr, "port", port, "proc", proc),
			AlreadySaved: savedKeys[dedup],
		})
	}
	return results
}

func parseDiscoveredDBs(out string, savedKeys map[string]bool) []DiscoveredDB {
	var results []DiscoveredDB
	seen := make(map[string]bool)
	dockerHostPorts := make(map[int]bool)

	ssPart, lsofPart, dockerPart := splitDiscoveryOutput(out)

	// 1. Parse Docker containers first so we know which host ports belong to Docker.
	for _, line := range strings.Split(dockerPart, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		img := strings.TrimSpace(parts[1])
		ports := strings.TrimSpace(parts[2])
		ip := ""
		if len(parts) >= 4 {
			ip = strings.TrimSpace(parts[3])
		}

		engine, defaultPort := classifyDockerImage(img, name)
		if engine == "" {
			continue
		}

		addr := "127.0.0.1"
		port := defaultPort
		detail := i18n.T("dbclient.discover.docker_container", "image", img)

		if mappedPort := extractMappedPort(ports, defaultPort); mappedPort > 0 {
			port = mappedPort
			dockerHostPorts[mappedPort] = true
			detail = i18n.T("dbclient.discover.docker_mapped", "port", mappedPort)
		} else if ip != "" {
			addr = ip
			detail = i18n.T("dbclient.discover.docker_internal_ip", "ip", ip, "port", defaultPort)
		}

		dedup := fmt.Sprintf("%s:%s:%d", engine, addr, port)
		if seen[dedup] {
			continue
		}
		seen[dedup] = true

		results = append(results, DiscoveredDB{
			Engine:        engine,
			Name:          name,
			Addr:          addr,
			Port:          port,
			Source:        "docker",
			ContainerName: name,
			Detail:        detail,
			AlreadySaved:  savedKeys[dedup] || savedKeys[fmt.Sprintf("%s:docker:%s", engine, name)],
		})
	}

	// 2. Parse host listening sockets via ss/netstat.
	for _, line := range strings.Split(ssPart, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "State") || strings.HasPrefix(line, "Proto") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		localAddr := fields[3]
		m := portEndRe.FindStringSubmatch(localAddr)
		if len(m) != 2 {
			continue
		}
		port, _ := strconv.Atoi(m[1])
		if port <= 0 || dockerHostPorts[port] {
			continue
		}

		lowLine := strings.ToLower(line)
		if strings.Contains(lowLine, "docker-proxy") {
			continue
		}

		engine := classifyHostSocket(lowLine, port)
		if engine == "" {
			continue
		}

		addr := "127.0.0.1"
		dedup := fmt.Sprintf("%s:%s:%d", engine, addr, port)
		if seen[dedup] {
			continue
		}
		seen[dedup] = true

		label := engineLabel(engine)

		results = append(results, DiscoveredDB{
			Engine:       engine,
			Name:         fmt.Sprintf("%s :%d", label, port),
			Addr:         addr,
			Port:         port,
			Source:       "host",
			Detail:       i18n.T("dbclient.discover.docker_host_listen", "addr", localAddr),
			AlreadySaved: savedKeys[dedup],
		})
	}

	// 3. Parse macOS/BSD host listening sockets via lsof -nP -iTCP -sTCP:LISTEN.
	for _, line := range strings.Split(lsofPart, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "COMMAND") {
			continue
		}
		procName, localAddr, port, ok := parseLsofListenLine(line)
		if !ok || port <= 0 || dockerHostPorts[port] {
			continue
		}
		lowProc := strings.ToLower(procName)
		if isDockerProxyProc(lowProc) {
			continue
		}
		engine := classifyHostSocket(lowProc, port)
		if engine == "" {
			continue
		}
		addr := "127.0.0.1"
		dedup := fmt.Sprintf("%s:%s:%d", engine, addr, port)
		if seen[dedup] {
			continue
		}
		seen[dedup] = true

		label := engineLabel(engine)
		results = append(results, DiscoveredDB{
			Engine:       engine,
			Name:         fmt.Sprintf("%s :%d", label, port),
			Addr:         addr,
			Port:         port,
			Source:       "host",
			Detail:       i18n.T("dbclient.discover.local_listen", "addr", localAddr, "proc", procName),
			AlreadySaved: savedKeys[dedup],
		})
	}

	return results
}

func engineLabel(engine string) string {
	return map[string]string{
		"mysql":    "MySQL / MariaDB",
		"redis":    "Redis",
		"postgres": "PostgreSQL",
		"mongo":    "MongoDB",
	}[engine]
}

func isDockerProxyProc(lowProc string) bool {
	return strings.Contains(lowProc, "docker-proxy") ||
		strings.Contains(lowProc, "com.docke") ||
		strings.Contains(lowProc, "vpnkit") ||
		strings.Contains(lowProc, "orbstack") ||
		strings.Contains(lowProc, "limactl")
}

// parseLsofListenLine extracts (command, localAddr, port) from `lsof -nP -iTCP -sTCP:LISTEN` output.
// Example: `mysqld 1234 danny 25u IPv4 0x... 0t0 TCP 127.0.0.1:3306 (LISTEN)`
func parseLsofListenLine(line string) (string, string, int, bool) {
	fields := strings.Fields(line)
	if len(fields) < 9 {
		return "", "", 0, false
	}
	procName := fields[0]
	// Find the address field right before "(LISTEN)" or the last field containing ":<port>"
	addrField := ""
	for i := len(fields) - 1; i >= 1; i-- {
		f := fields[i]
		if f == "(LISTEN)" {
			continue
		}
		if portEndRe.MatchString(f) {
			addrField = f
			break
		}
	}
	if addrField == "" {
		return "", "", 0, false
	}
	m := portEndRe.FindStringSubmatch(addrField)
	if len(m) != 2 {
		return "", "", 0, false
	}
	port, err := strconv.Atoi(m[1])
	if err != nil || port <= 0 {
		return "", "", 0, false
	}
	return procName, addrField, port, true
}

func splitDiscoveryOutput(out string) (string, string, string) {
	ssIdx := strings.Index(out, "===SS===")
	lsofIdx := strings.Index(out, "===LSOF===")
	dkIdx := strings.Index(out, "===DOCKER===")

	sectionEnd := func(start int) int {
		end := len(out)
		for _, idx := range []int{ssIdx, lsofIdx, dkIdx} {
			if idx > start && idx < end {
				end = idx
			}
		}
		return end
	}

	var ssPart, lsofPart, dkPart string
	if ssIdx >= 0 {
		s := ssIdx + len("===SS===")
		ssPart = out[s:sectionEnd(ssIdx)]
	}
	if lsofIdx >= 0 {
		s := lsofIdx + len("===LSOF===")
		lsofPart = out[s:sectionEnd(lsofIdx)]
	}
	if dkIdx >= 0 {
		s := dkIdx + len("===DOCKER===")
		dkPart = out[s:sectionEnd(dkIdx)]
	}
	return ssPart, lsofPart, dkPart
}

func classifyDockerImage(img, name string) (string, int) {
	low := strings.ToLower(img + " " + name)
	switch {
	case strings.Contains(low, "mysql") || strings.Contains(low, "mariadb") || strings.Contains(low, "percona"):
		return "mysql", 3306
	case strings.Contains(low, "redis") || strings.Contains(low, "valkey") || strings.Contains(low, "keydb"):
		return "redis", 6379
	case strings.Contains(low, "postgres") || strings.Contains(low, "pgvector") || strings.Contains(low, "timescaledb"):
		return "postgres", 5432
	case strings.Contains(low, "mongo"):
		return "mongo", 27017
	default:
		return "", 0
	}
}

func classifyHostSocket(lowLine string, port int) string {
	switch {
	case strings.Contains(lowLine, "mysqld") || strings.Contains(lowLine, "mariadbd"):
		// Port 33060 is MySQL X Protocol (not classic SQL protocol).
		if port == 33060 {
			return ""
		}
		return "mysql"
	case strings.Contains(lowLine, "redis-ser") || strings.Contains(lowLine, "valkey-se"):
		return "redis"
	case strings.Contains(lowLine, "postgres"):
		return "postgres"
	case strings.Contains(lowLine, "mongod"):
		return "mongo"
	}
	// Fallback by well-known standard ports (when non-root ss hides process names).
	switch port {
	case 3306:
		return "mysql"
	case 6379:
		return "redis"
	case 5432:
		return "postgres"
	case 27017:
		return "mongo"
	}
	return ""
}

var dockerPortMapRe = regexp.MustCompile(`(?:[\d.:\[\]]+):(\d+)->(\d+)/tcp`)

func extractMappedPort(portsStr string, targetContainerPort int) int {
	matches := dockerPortMapRe.FindAllStringSubmatch(portsStr, -1)
	for _, m := range matches {
		if len(m) == 3 {
			hostPort, _ := strconv.Atoi(m[1])
			cPort, _ := strconv.Atoi(m[2])
			if cPort == targetContainerPort && hostPort > 0 {
				return hostPort
			}
		}
	}
	if len(matches) > 0 && len(matches[0]) == 3 {
		hostPort, _ := strconv.Atoi(matches[0][1])
		return hostPort
	}
	return 0
}

// Unused import guard for store.
var _ = store.DBConnMeta{}
