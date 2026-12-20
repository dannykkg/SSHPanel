package localmon

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Snapshot is a complete point-in-time performance reading of the local machine.
type Snapshot struct {
	TimestampMs int64           `json:"timestampMs"`
	System      SystemInfo      `json:"system"`
	CPU         CPUSnapshot     `json:"cpu"`
	Memory      MemorySnapshot  `json:"memory"`
	GPU         GPUSnapshot     `json:"gpu"`
	Network     NetworkSnapshot `json:"network"`
	Disk        DiskSnapshot    `json:"disk"`
	Battery     BatterySnapshot `json:"battery"`
	Thermal     ThermalSnapshot `json:"thermal"`
	Processes   []ProcessInfo   `json:"processes"`
}

type SystemInfo struct {
	Hostname      string  `json:"hostname"`
	OSName        string  `json:"osName"`
	Arch          string  `json:"arch"`
	ChipModel     string  `json:"chipModel"`
	LogicalCores  int     `json:"logicalCores"`
	PerfCores     int     `json:"perfCores"`
	EffCores      int     `json:"effCores"`
	UptimeSeconds int64   `json:"uptimeSeconds"`
	Load1         float64 `json:"load1"`
	Load5         float64 `json:"load5"`
	Load15        float64 `json:"load15"`
	ProcessCount  int     `json:"processCount"`
}

type CoreUsage struct {
	Index  int     `json:"index"`
	Kind   string  `json:"kind"` // "P", "E", or "C"
	Total  float64 `json:"total"`
	User   float64 `json:"user"`
	System float64 `json:"system"`
}

type CPUSnapshot struct {
	TotalPct  float64     `json:"totalPct"`
	UserPct   float64     `json:"userPct"`
	SystemPct float64     `json:"systemPct"`
	IdlePct   float64     `json:"idlePct"`
	Cores     []CoreUsage `json:"cores"`
}

type MemorySnapshot struct {
	TotalBytes      uint64  `json:"totalBytes"`
	UsedBytes       uint64  `json:"usedBytes"`
	AppBytes        uint64  `json:"appBytes"`
	WiredBytes      uint64  `json:"wiredBytes"`
	CompressedBytes uint64  `json:"compressedBytes"`
	CachedBytes     uint64  `json:"cachedBytes"`
	FreeBytes       uint64  `json:"freeBytes"`
	UsedPct         float64 `json:"usedPct"`
	PressureLevel   string  `json:"pressureLevel"` // "normal" | "warn" | "critical"
	SwapTotalBytes  uint64  `json:"swapTotalBytes"`
	SwapUsedBytes   uint64  `json:"swapUsedBytes"`
	SwapFreeBytes   uint64  `json:"swapFreeBytes"`
	PageInsPerSec   float64 `json:"pageInsPerSec"`
	PageOutsPerSec  float64 `json:"pageOutsPerSec"`
}

type GPUSnapshot struct {
	Available       bool    `json:"available"`
	Name            string  `json:"name"`
	DeviceUtilPct   float64 `json:"deviceUtilPct"`
	RendererUtilPct float64 `json:"rendererUtilPct"`
	TilerUtilPct    float64 `json:"tilerUtilPct"`
	InUseMemBytes   uint64  `json:"inUseMemBytes"`
	AllocMemBytes   uint64  `json:"allocMemBytes"`
}

type NetInterfaceStat struct {
	Name       string  `json:"name"`
	Kind       string  `json:"kind"` // "physical" | "tun" | "other"
	IPv4       string  `json:"ipv4,omitempty"`
	RxBytesSec float64 `json:"rxBytesSec"`
	TxBytesSec float64 `json:"txBytesSec"`
	TotalRx    uint64  `json:"totalRx"`
	TotalTx    uint64  `json:"totalTx"`
	Up         bool    `json:"up"`
}

type NetworkSnapshot struct {
	RxBytesSec float64            `json:"rxBytesSec"`
	TxBytesSec float64            `json:"txBytesSec"`
	TotalRx    uint64             `json:"totalRx"`
	TotalTx    uint64             `json:"totalTx"`
	Interfaces []NetInterfaceStat `json:"interfaces"`
}

type DiskVolume struct {
	MountPoint string  `json:"mountPoint"`
	Name       string  `json:"name"`
	FSType     string  `json:"fsType"`
	TotalBytes uint64  `json:"totalBytes"`
	UsedBytes  uint64  `json:"usedBytes"`
	AvailBytes uint64  `json:"availBytes"`
	UsedPct    float64 `json:"usedPct"`
	IsPrimary  bool    `json:"isPrimary"`
}

type DiskSnapshot struct {
	ReadBytesSec  float64      `json:"readBytesSec"`
	WriteBytesSec float64      `json:"writeBytesSec"`
	ReadOpsSec    float64      `json:"readOpsSec"`
	WriteOpsSec   float64      `json:"writeOpsSec"`
	TotalRead     uint64       `json:"totalRead"`
	TotalWrite    uint64       `json:"totalWrite"`
	Volumes       []DiskVolume `json:"volumes"`
}

type BatterySnapshot struct {
	Present       bool    `json:"present"`
	Percent       int     `json:"percent"`
	IsCharging    bool    `json:"isCharging"`
	ExternalPower bool    `json:"externalPower"`
	CycleCount    int     `json:"cycleCount"`
	HealthPct     int     `json:"healthPct"`
	TimeRemainMin int     `json:"timeRemainMin"` // -1 if unknown
	PowerWatts    float64 `json:"powerWatts"`
	TemperatureC  float64 `json:"temperatureC"`
}

type ThermalSnapshot struct {
	Available     bool    `json:"available"`
	PressureState string  `json:"pressureState"` // "nominal" | "fair" | "serious" | "critical"
	CPUTempC      float64 `json:"cpuTempC"`
	GPUTempC      float64 `json:"gpuTempC"`
	SoCTempC      float64 `json:"socTempC"`
	SSDTempC      float64 `json:"ssdTempC"`
}

type ProcessInfo struct {
	PID      int     `json:"pid"`
	PPID     int     `json:"ppid"`
	Name     string  `json:"name"`
	Command  string  `json:"command"`
	CPUPct   float64 `json:"cpuPct"`
	MemBytes uint64  `json:"memBytes"`
	MemPct   float64 `json:"memPct"`
	Category string  `json:"category"` // "db" | "container" | "runtime" | "web" | "app"
}

func classifyProcess(name, cmd string) string {
	lowName := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".exe")
	lowCmd := strings.ToLower(cmd)
	switch {
	case strings.Contains(lowName, "mysqld") ||
		strings.Contains(lowName, "mariadbd") ||
		strings.Contains(lowName, "postgres") ||
		strings.Contains(lowName, "redis") ||
		strings.Contains(lowName, "valkey") ||
		strings.Contains(lowName, "mongod") ||
		strings.Contains(lowName, "sqlservr") ||
		strings.Contains(lowName, "clickhouse") ||
		strings.Contains(lowName, "sqlite"):
		return "db"
	case strings.Contains(lowName, "docker") ||
		strings.Contains(lowName, "orbstack") ||
		strings.Contains(lowName, "containerd") ||
		strings.Contains(lowName, "colima") ||
		strings.Contains(lowName, "limactl") ||
		strings.Contains(lowName, "vmmem") ||
		lowName == "wsl" || lowName == "wslhost" || lowName == "wslservice" ||
		strings.Contains(lowName, "qemu") ||
		strings.Contains(lowName, "virtualization"):
		return "container"
	case strings.Contains(lowName, "nginx") ||
		strings.Contains(lowName, "caddy") ||
		strings.Contains(lowName, "traefik") ||
		strings.Contains(lowName, "haproxy") ||
		strings.Contains(lowName, "httpd") ||
		lowName == "w3wp":
		return "web"
	case lowName == "node" || lowName == "bun" || lowName == "deno" ||
		strings.HasPrefix(lowName, "python") ||
		lowName == "go" || lowName == "java" || lowName == "javaw" || lowName == "ruby" ||
		lowName == "php" || lowName == "php-fpm" || lowName == "php-cgi" ||
		lowName == "dotnet" ||
		strings.Contains(lowCmd, "pm2") ||
		strings.Contains(lowName, "supervisord"):
		return "runtime"
	default:
		return "app"
	}
}

func extractProcessName(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return "unknown"
	}
	// macOS app bundles often contain spaces in path like "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --flag"
	if idx := strings.Index(cmd, ".app/Contents/MacOS/"); idx > 0 {
		rest := cmd[idx+len(".app/Contents/MacOS/"):]
		// Take up to first " -" flag if present
		if flagIdx := strings.Index(rest, " -"); flagIdx > 0 {
			rest = rest[:flagIdx]
		}
		rest = strings.TrimSpace(rest)
		if rest != "" {
			return rest
		}
	}
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return "unknown"
	}
	first := fields[0]
	if strings.HasPrefix(first, "-") {
		first = strings.TrimPrefix(first, "-")
	}
	base := filepath.Base(first)
	if base == "" || base == "." || base == "/" {
		return first
	}
	return base
}

// parsePSOutput parses lines from `ps -axo pid=,ppid=,pcpu=,rss=,args=`.
// Returns total process count and the merged top CPU + top Memory process slice.
func parsePSOutput(raw string, memTotalBytes uint64, topLimit int) (int, []ProcessInfo) {
	lines := strings.Split(raw, "\n")
	all := make([]ProcessInfo, 0, len(lines))

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Split first 4 whitespace-separated fields: pid, ppid, pcpu, rss, then rest is args.
		fields := splitNFields(line, 5)
		if len(fields) < 5 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		cpuPct, err3 := strconv.ParseFloat(strings.ReplaceAll(fields[2], ",", "."), 64)
		rssKB, err4 := strconv.ParseUint(fields[3], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || pid <= 0 {
			continue
		}
		cmd := strings.TrimSpace(fields[4])
		if strings.HasPrefix(cmd, "ps -axo ") || strings.HasPrefix(cmd, "/bin/ps -axo ") {
			continue
		}
		name := extractProcessName(cmd)
		memBytes := rssKB * 1024
		memPct := 0.0
		if memTotalBytes > 0 {
			memPct = float64(memBytes) * 100.0 / float64(memTotalBytes)
		}
		all = append(all, ProcessInfo{
			PID:      pid,
			PPID:     ppid,
			Name:     name,
			Command:  cmd,
			CPUPct:   round1(cpuPct),
			MemBytes: memBytes,
			MemPct:   round1(memPct),
			Category: classifyProcess(name, cmd),
		})
	}

	totalCount := len(all)
	return totalCount, mergeTopProcesses(all, topLimit)
}

func mergeTopProcesses(all []ProcessInfo, topLimit int) []ProcessInfo {
	if len(all) == 0 {
		return []ProcessInfo{}
	}
	if topLimit <= 0 || len(all) <= topLimit {
		sort.Slice(all, func(i, j int) bool {
			if all[i].CPUPct != all[j].CPUPct {
				return all[i].CPUPct > all[j].CPUPct
			}
			return all[i].MemBytes > all[j].MemBytes
		})
		return all
	}

	// Pick union of top CPU and top Memory processes so switching sort mode in UI is rich and accurate.
	byCPU := make([]ProcessInfo, len(all))
	copy(byCPU, all)
	sort.Slice(byCPU, func(i, j int) bool {
		if byCPU[i].CPUPct != byCPU[j].CPUPct {
			return byCPU[i].CPUPct > byCPU[j].CPUPct
		}
		return byCPU[i].MemBytes > byCPU[j].MemBytes
	})

	byMem := make([]ProcessInfo, len(all))
	copy(byMem, all)
	sort.Slice(byMem, func(i, j int) bool {
		if byMem[i].MemBytes != byMem[j].MemBytes {
			return byMem[i].MemBytes > byMem[j].MemBytes
		}
		return byMem[i].CPUPct > byMem[j].CPUPct
	})

	seen := make(map[int]struct{}, topLimit*2)
	merged := make([]ProcessInfo, 0, topLimit*2)
	half := topLimit
	for i := 0; i < len(byCPU) && i < half; i++ {
		if _, ok := seen[byCPU[i].PID]; !ok {
			seen[byCPU[i].PID] = struct{}{}
			merged = append(merged, byCPU[i])
		}
	}
	for i := 0; i < len(byMem) && i < half; i++ {
		if _, ok := seen[byMem[i].PID]; !ok {
			seen[byMem[i].PID] = struct{}{}
			merged = append(merged, byMem[i])
		}
	}
	return merged
}

func splitNFields(s string, n int) []string {
	res := make([]string, 0, n)
	i := 0
	length := len(s)
	for len(res) < n-1 {
		for i < length && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= length {
			return res
		}
		start := i
		for i < length && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		res = append(res, s[start:i])
	}
	for i < length && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i < length {
		res = append(res, s[i:])
	}
	return res
}

func round1(v float64) float64 {
	if v < 0 {
		return 0
	}
	return float64(int(v*10+0.5)) / 10
}
