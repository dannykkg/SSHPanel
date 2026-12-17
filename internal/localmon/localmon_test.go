package localmon

import (
	"context"
	"testing"
	"time"
)

func TestParsePSOutputAndClassify(t *testing.T) {
	sample := `
    1     0   0.0  12416 /sbin/launchd
  412     1  14.5 524288 /opt/homebrew/opt/mysql/bin/mysqld --datadir=/opt/homebrew/var/mysql
  518     1   3.2 262144 /Applications/OrbStack.app/Contents/MacOS/OrbStack --background
  620   518   8.7 131072 /opt/homebrew/bin/node /Users/dev/app/server.js
  710     1   0.4  65536 /opt/homebrew/bin/nginx -g daemon off;
  812     1  25.0 1048576 /Applications/Google Chrome.app/Contents/MacOS/Google Chrome --type=renderer
`
	total, procs := parsePSOutput(sample, 16*1024*1024*1024, 10)
	if total != 6 {
		t.Fatalf("expected total=6, got %d", total)
	}
	if len(procs) != 6 {
		t.Fatalf("expected 6 procs, got %d", len(procs))
	}

	byPID := make(map[int]ProcessInfo)
	for _, p := range procs {
		byPID[p.PID] = p
	}
	if byPID[412].Category != "db" || byPID[412].Name != "mysqld" {
		t.Fatalf("unexpected mysqld entry: %+v", byPID[412])
	}
	if byPID[518].Category != "container" || byPID[518].Name != "OrbStack" {
		t.Fatalf("unexpected OrbStack entry: %+v", byPID[518])
	}
	if byPID[620].Category != "runtime" || byPID[620].Name != "node" {
		t.Fatalf("unexpected node entry: %+v", byPID[620])
	}
	if byPID[710].Category != "web" || byPID[710].Name != "nginx" {
		t.Fatalf("unexpected nginx entry: %+v", byPID[710])
	}
	if byPID[812].Name != "Google Chrome" {
		t.Fatalf("expected macOS app bundle name 'Google Chrome', got %q", byPID[812].Name)
	}
}

func TestParsePSOutputCommaDecimalLocale(t *testing.T) {
	sample := `
    1     0   0,0  22688 /sbin/launchd
   94     1   0,1  54496 /usr/libexec/logd
  412     1  14,5 524288 /opt/homebrew/opt/mysql/bin/mysqld --datadir=/opt/homebrew/var/mysql
`
	total, procs := parsePSOutput(sample, 16*1024*1024*1024, 10)
	if total != 3 || len(procs) != 3 {
		t.Fatalf("expected 3 processes with comma decimals, got total=%d len=%d", total, len(procs))
	}
	if procs[0].PID != 412 || procs[0].CPUPct != 14.5 {
		t.Fatalf("expected top CPU process PID=412 cpu=14.5, got %+v", procs[0])
	}
}

func TestCollectorLiveSnapshot(t *testing.T) {
	c := NewCollector()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	snap, err := c.Collect(ctx, true)
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}
	if snap.System.LogicalCores <= 0 {
		t.Fatalf("expected LogicalCores > 0, got %+v", snap.System)
	}
	if len(snap.CPU.Cores) != snap.System.LogicalCores {
		t.Fatalf("expected %d core entries, got %d", snap.System.LogicalCores, len(snap.CPU.Cores))
	}
	if snap.Memory.TotalBytes == 0 || snap.Memory.UsedBytes == 0 {
		t.Fatalf("expected non-zero memory readings, got %+v", snap.Memory)
	}
	if len(snap.Disk.Volumes) == 0 {
		t.Fatalf("expected at least one mounted volume, got %+v", snap.Disk)
	}
	if len(snap.Processes) == 0 {
		t.Fatalf("expected non-empty processes list")
	}

	// Second call should be instant and use previous counters
	t0 := time.Now()
	snap2, err := c.Collect(ctx, false)
	if err != nil {
		t.Fatalf("second Collect failed: %v", err)
	}
	if elapsed := time.Since(t0); elapsed > 500*time.Millisecond {
		t.Fatalf("expected fast second collect without processes, took %v", elapsed)
	}
	if len(snap2.Processes) != 0 {
		t.Fatalf("expected empty processes when includeProcesses=false")
	}

	t.Logf("System: %+v", snap.System)
	t.Logf("CPU: total=%.1f%% user=%.1f%% sys=%.1f%% cores=%d", snap.CPU.TotalPct, snap.CPU.UserPct, snap.CPU.SystemPct, len(snap.CPU.Cores))
	t.Logf("Mem: used=%.1f%% pressure=%s swap=%.1fM/%.1fM", snap.Memory.UsedPct, snap.Memory.PressureLevel, float64(snap.Memory.SwapUsedBytes)/(1<<20), float64(snap.Memory.SwapTotalBytes)/(1<<20))
	t.Logf("GPU: %+v", snap.GPU)
	t.Logf("Thermal: %+v", snap.Thermal)
	t.Logf("Battery: %+v", snap.Battery)
	t.Logf("Net: rx=%.1fB/s tx=%.1fB/s ifs=%d", snap.Network.RxBytesSec, snap.Network.TxBytesSec, len(snap.Network.Interfaces))
	t.Logf("Disk: r=%.1fB/s w=%.1fB/s vols=%d", snap.Disk.ReadBytesSec, snap.Disk.WriteBytesSec, len(snap.Disk.Volumes))
}

func TestKillProcessGuards(t *testing.T) {
	if err := KillProcess(1, false); err == nil {
		t.Fatal("expected error when killing PID 1")
	}
	if err := KillProcess(0, true); err == nil {
		t.Fatal("expected error when killing PID 0")
	}
}
