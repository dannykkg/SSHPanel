package localmon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
)

type rawCoreTicks struct {
	user uint64
	sys  uint64
	idle uint64
	nice uint64
}

type rawNetCounters struct {
	rx uint64
	tx uint64
}

type rawDiskIO struct {
	readBytes  uint64
	writeBytes uint64
	readOps    uint64
	writeOps   uint64
}

type rawPageIO struct {
	pageIns  uint64
	pageOuts uint64
}

// Collector tracks previous native counters to compute accurate per-second rates
// with zero persistent background polling (samples are collected strictly on demand).
type Collector struct {
	mu           sync.Mutex
	lastAt       time.Time
	lastCores    []rawCoreTicks
	lastNet      map[string]rawNetCounters
	lastDisk     *rawDiskIO
	lastPage     *rawPageIO
	cachedChip   string
	cachedOS     string
	cachedPerf   int
	cachedEff    int
	cachedCores  int
	staticLoaded bool
}

func NewCollector() *Collector {
	return &Collector{
		lastNet: make(map[string]rawNetCounters),
	}
}

// Collect captures a point-in-time performance snapshot of the local machine.
// When includeProcesses is false, process enumeration is skipped for minimal latency.
func (c *Collector) Collect(ctx context.Context, includeProcesses bool) (Snapshot, error) {
	return c.collectPlatform(ctx, includeProcesses)
}

// KillProcess sends SIGTERM (force=false) or SIGKILL (force=true) to a local process.
func KillProcess(pid int, force bool) error {
	if pid <= 1 {
		return errors.New("拒绝结束系统核心进程")
	}
	if pid == os.Getpid() {
		return errors.New("不能结束 SSHPanel 自身进程")
	}
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(pid, sig); err != nil {
		if errors.Is(err, syscall.EPERM) {
			return fmt.Errorf("权限不足，无法结束进程 PID %d（可能属于 root 或系统保护进程）", pid)
		}
		if errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("进程 PID %d 已不存在", pid)
		}
		return err
	}
	return nil
}

func computeCoreUsage(prev, cur []rawCoreTicks, perfCores, effCores int) CPUSnapshot {
	n := len(cur)
	if n == 0 {
		return CPUSnapshot{}
	}
	cores := make([]CoreUsage, n)
	var sumUser, sumSys, sumIdle, sumTotal uint64

	for i := 0; i < n; i++ {
		var du, ds, di, dn uint64
		if i < len(prev) {
			if cur[i].user >= prev[i].user {
				du = cur[i].user - prev[i].user
			}
			if cur[i].sys >= prev[i].sys {
				ds = cur[i].sys - prev[i].sys
			}
			if cur[i].idle >= prev[i].idle {
				di = cur[i].idle - prev[i].idle
			}
			if cur[i].nice >= prev[i].nice {
				dn = cur[i].nice - prev[i].nice
			}
		}
		dt := du + ds + di + dn
		uPct, sPct, tPct := 0.0, 0.0, 0.0
		if dt > 0 {
			uPct = round1(float64(du+dn) * 100.0 / float64(dt))
			sPct = round1(float64(ds) * 100.0 / float64(dt))
			tPct = round1(float64(dt-di) * 100.0 / float64(dt))
			if tPct > 100 {
				tPct = 100
			}
		}

		// On Apple Silicon, XNU processor_list puts E-cores first (0..effCores-1) and P-cores after.
		kind := "C"
		if perfCores > 0 && effCores > 0 && perfCores+effCores == n {
			if i < effCores {
				kind = "E"
			} else {
				kind = "P"
			}
		}

		cores[i] = CoreUsage{
			Index:  i,
			Kind:   kind,
			Total:  tPct,
			User:   uPct,
			System: sPct,
		}
		sumUser += du + dn
		sumSys += ds
		sumIdle += di
		sumTotal += dt
	}

	res := CPUSnapshot{Cores: cores}
	if sumTotal > 0 {
		res.UserPct = round1(float64(sumUser) * 100.0 / float64(sumTotal))
		res.SystemPct = round1(float64(sumSys) * 100.0 / float64(sumTotal))
		res.IdlePct = round1(float64(sumIdle) * 100.0 / float64(sumTotal))
		res.TotalPct = round1(float64(sumTotal-sumIdle) * 100.0 / float64(sumTotal))
		if res.TotalPct > 100 {
			res.TotalPct = 100
		}
	} else {
		res.IdlePct = 100
	}
	return res
}
