//go:build !darwin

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
			LogicalCores: runtime.NumCPU(),
		},
		Thermal: ThermalSnapshot{
			PressureState: "nominal",
		},
	}, nil
}
