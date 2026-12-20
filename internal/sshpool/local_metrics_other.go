//go:build !darwin || !cgo

package sshpool

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func (p *Pool) collectLocalMetrics(ctx context.Context, hostID string) HostMetrics {
	res := HostMetrics{
		HostID:    hostID,
		Online:    true,
		LatencyMs: 0,
		OSName:    runtime.GOOS,
	}

	if runtime.GOOS == "windows" {
		return p.collectWindowsMetrics(ctx, hostID, res)
	}

	p.localMu.Lock()
	hasPrev := p.localLastCPU != nil
	p.localMu.Unlock()

	var script string
	if hasPrev {
		script = `echo "===STAT1==="; head -n1 /proc/stat 2>/dev/null; echo "===MEM==="; grep -E '^(MemTotal|MemAvailable):' /proc/meminfo 2>/dev/null; echo "===DISK==="; df -Pk / 2>/dev/null | tail -n1; echo "===OS==="; grep -m1 '^PRETTY_NAME=' /etc/os-release 2>/dev/null | cut -d= -f2 | tr -d '"'`
	} else {
		script = `echo "===STAT0==="; head -n1 /proc/stat 2>/dev/null; sleep 0.25; echo "===STAT1==="; head -n1 /proc/stat 2>/dev/null; echo "===MEM==="; grep -E '^(MemTotal|MemAvailable):' /proc/meminfo 2>/dev/null; echo "===DISK==="; df -Pk / 2>/dev/null | tail -n1; echo "===OS==="; grep -m1 '^PRETTY_NAME=' /etc/os-release 2>/dev/null | cut -d= -f2 | tr -d '"'`
	}

	out, _ := p.execLocalWithStdin(ctx, "", script, nil)
	sections := parseSections(out)

	var s0, s1 *cpuSample
	if line, ok := sections["STAT0"]; ok {
		s0 = parseProcStat(line)
	}
	if line, ok := sections["STAT1"]; ok {
		s1 = parseProcStat(line)
	}

	p.localMu.Lock()
	if s0 != nil && s1 != nil {
		res.CPU = calcCPUPct(s0, s1)
		p.localLastCPU = s1
	} else if p.localLastCPU != nil && s1 != nil {
		res.CPU = calcCPUPct(p.localLastCPU, s1)
		p.localLastCPU = s1
	}
	p.localMu.Unlock()

	if memOut, ok := sections["MEM"]; ok {
		var totalKB, availKB uint64
		for _, line := range strings.Split(memOut, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			val, _ := strconv.ParseUint(fields[1], 10, 64)
			if strings.HasPrefix(fields[0], "MemTotal:") {
				totalKB = val
			} else if strings.HasPrefix(fields[0], "MemAvailable:") {
				availKB = val
			}
		}
		if totalKB > 0 {
			usedKB := totalKB - availKB
			res.MemPct = int((usedKB * 100) / totalKB)
			res.MemUsed = fmt.Sprintf("%.1fG", float64(usedKB)/1024/1024)
			res.MemTotal = fmt.Sprintf("%.1fG", float64(totalKB)/1024/1024)
		}
	}

	if diskLine, ok := sections["DISK"]; ok {
		fields := strings.Fields(diskLine)
		if len(fields) >= 5 {
			totalKB, _ := strconv.ParseUint(fields[1], 10, 64)
			pctStr := strings.TrimSuffix(fields[4], "%")
			res.DiskPct, _ = strconv.Atoi(pctStr)
			if totalKB > 0 {
				res.DiskTotal = fmt.Sprintf("%.0f GB", float64(totalKB)/1024/1024)
			}
		}
	}

	if osLine, ok := sections["OS"]; ok {
		if s := strings.TrimSpace(osLine); s != "" {
			res.OSName = s
			_ = p.store.UpdateHostOS(hostID, s)
		}
	}
	_ = time.Now()
	return res
}
