//go:build windows

package localmon

import (
	"testing"
	"unsafe"
)

func TestWindowsStructLayouts(t *testing.T) {
	if got := unsafe.Sizeof(systemProcessorPerformanceInfo{}); got != 48 {
		t.Fatalf("sizeof(systemProcessorPerformanceInfo) = %d, want 48", got)
	}
	if got := unsafe.Sizeof(memoryStatusEx{}); got != 64 {
		t.Fatalf("sizeof(memoryStatusEx) = %d, want 64", got)
	}
	if got := unsafe.Sizeof(systemPowerStatus{}); got != 12 {
		t.Fatalf("sizeof(systemPowerStatus) = %d, want 12", got)
	}
	if got := unsafe.Sizeof(diskPerformance{}); got != 88 {
		t.Fatalf("sizeof(diskPerformance) = %d, want 88", got)
	}
	if got := unsafe.Sizeof(mibIfRow2{}); got != 1352 {
		t.Fatalf("sizeof(mibIfRow2) = %d, want 1352", got)
	}
	if got := unsafe.Offsetof(mibIfRow2{}.InOctets); got != 1208 {
		t.Fatalf("offsetof(mibIfRow2.InOctets) = %d, want 1208", got)
	}
	if got := unsafe.Offsetof(mibIfRow2{}.OutOctets); got != 1280 {
		t.Fatalf("offsetof(mibIfRow2.OutOctets) = %d, want 1280", got)
	}
	if got := unsafe.Offsetof(mibIfTable2{}.Table); got != 8 {
		t.Fatalf("offsetof(mibIfTable2.Table) = %d, want 8", got)
	}
	if unsafe.Sizeof(uintptr(0)) == 8 {
		if got := unsafe.Sizeof(performanceInformation{}); got != 104 {
			t.Fatalf("sizeof(performanceInformation) = %d, want 104", got)
		}
		if got := unsafe.Sizeof(processMemoryCounters{}); got != 72 {
			t.Fatalf("sizeof(processMemoryCounters) = %d, want 72", got)
		}
	}
}
