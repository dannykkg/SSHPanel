//go:build !darwin && !windows

package localmon

import (
	"context"
	"os"
	"runtime"
	"time"
)

func (c *Collector) collectPlatform(_ context.Context, _ bool) (Snapshot, error) {
	hostname, _ := os.Hostname()
	return Snapshot{
		TimestampMs: time.Now().UnixMilli(),
		System: SystemInfo{
			Hostname:     hostname,
			OSName:       runtime.GOOS,
			Arch:         runtime.GOARCH,
			ChipModel:    runtime.GOOS + " / " + runtime.GOARCH,
			LogicalCores: runtime.NumCPU(),
		},
		CPU: CPUSnapshot{
			IdlePct: 100,
			Cores:   []CoreUsage{},
		},
		Memory: MemorySnapshot{
			PressureLevel: "normal",
		},
		Network: NetworkSnapshot{
			Interfaces: []NetInterfaceStat{},
		},
		Disk: DiskSnapshot{
			Volumes: []DiskVolume{},
		},
		Thermal: ThermalSnapshot{
			PressureState: "nominal",
		},
		Processes: []ProcessInfo{},
	}, nil
}
