//go:build darwin && cgo

package sshpool

/*
#include <mach/mach.h>
#include <mach/host_info.h>
#include <mach/mach_host.h>
#include <sys/sysctl.h>

static int sp_read_cpu_ticks(unsigned long long *user, unsigned long long *sys, unsigned long long *idle, unsigned long long *nice) {
	host_cpu_load_info_data_t cpu;
	mach_msg_type_number_t count = HOST_CPU_LOAD_INFO_COUNT;
	mach_port_t host = mach_host_self();
	kern_return_t kr = host_statistics(host, HOST_CPU_LOAD_INFO, (host_info_t)&cpu, &count);
	mach_port_deallocate(mach_task_self(), host);
	if (kr != KERN_SUCCESS) {
		return -1;
	}
	*user = (unsigned long long)cpu.cpu_ticks[CPU_STATE_USER];
	*sys  = (unsigned long long)cpu.cpu_ticks[CPU_STATE_SYSTEM];
	*idle = (unsigned long long)cpu.cpu_ticks[CPU_STATE_IDLE];
	*nice = (unsigned long long)cpu.cpu_ticks[CPU_STATE_NICE];
	return 0;
}

static int sp_read_vm_mem(unsigned long long *totalBytes, unsigned long long *usedBytes) {
	uint64_t memsize = 0;
	size_t sz = sizeof(memsize);
	if (sysctlbyname("hw.memsize", &memsize, &sz, NULL, 0) != 0 || memsize == 0) {
		return -1;
	}
	mach_port_t host = mach_host_self();
	vm_size_t pageSize = 0;
	if (host_page_size(host, &pageSize) != KERN_SUCCESS || pageSize == 0) {
		pageSize = 4096;
	}
	vm_statistics64_data_t vm;
	mach_msg_type_number_t count = HOST_VM_INFO64_COUNT;
	kern_return_t vmKr = host_statistics64(host, HOST_VM_INFO64, (host_info64_t)&vm, &count);
	mach_port_deallocate(mach_task_self(), host);
	if (vmKr != KERN_SUCCESS) {
		return -1;
	}
	// Match macOS Activity Monitor "Memory Used": app (internal - purgeable) + wired + compressed
	uint64_t appPages = vm.internal_page_count > vm.purgeable_count
		? (vm.internal_page_count - vm.purgeable_count)
		: vm.internal_page_count;
	uint64_t usedPages = appPages + vm.wire_count + vm.compressor_page_count;
	uint64_t used = usedPages * (uint64_t)pageSize;
	if (used > memsize) {
		used = memsize;
	}
	*totalBytes = (unsigned long long)memsize;
	*usedBytes  = (unsigned long long)used;
	return 0;
}
*/
import "C"

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func readDarwinCPUSample() *cpuSample {
	var user, sys, idle, nice C.ulonglong
	if C.sp_read_cpu_ticks(&user, &sys, &idle, &nice) != 0 {
		return nil
	}
	total := uint64(user) + uint64(sys) + uint64(idle) + uint64(nice)
	return &cpuSample{
		total: total,
		idle:  uint64(idle),
	}
}

func readDarwinMemory() (usedBytes, totalBytes uint64, ok bool) {
	var total, used C.ulonglong
	if C.sp_read_vm_mem(&total, &used) != 0 || total == 0 {
		return 0, 0, false
	}
	return uint64(used), uint64(total), true
}

func readDarwinDisk() (totalBytes uint64, pct int, ok bool) {
	var st syscall.Statfs_t
	// On macOS APFS, /System/Volumes/Data reflects real user disk usage; fall back to /.
	if err := syscall.Statfs("/System/Volumes/Data", &st); err != nil {
		if err := syscall.Statfs("/", &st); err != nil {
			return 0, 0, false
		}
	}
	bsize := uint64(st.Bsize)
	total := st.Blocks * bsize
	avail := st.Bavail * bsize
	if total == 0 {
		return 0, 0, false
	}
	used := uint64(0)
	if total > avail {
		used = total - avail
	}
	pct = int((used * 100) / total)
	if pct > 100 {
		pct = 100
	}
	return total, pct, true
}

func readDarwinOSName() string {
	nameOut, err1 := exec.Command("sw_vers", "-productName").Output()
	verOut, err2 := exec.Command("sw_vers", "-productVersion").Output()
	name := strings.TrimSpace(string(nameOut))
	ver := strings.TrimSpace(string(verOut))
	if err1 == nil && err2 == nil && name != "" && ver != "" {
		return name + " " + ver
	}
	return "macOS"
}

func (p *Pool) collectLocalMetrics(ctx context.Context, hostID string) HostMetrics {
	res := HostMetrics{
		HostID:    hostID,
		Online:    true,
		LatencyMs: 0,
	}

	p.localMu.Lock()
	prev := p.localLastCPU
	osName := p.localOSName
	p.localMu.Unlock()

	var cur *cpuSample
	if prev == nil {
		s0 := readDarwinCPUSample()
		select {
		case <-ctx.Done():
		case <-time.After(220 * time.Millisecond):
		}
		cur = readDarwinCPUSample()
		if s0 != nil && cur != nil {
			res.CPU = calcCPUPct(s0, cur)
		}
	} else {
		cur = readDarwinCPUSample()
		if cur != nil {
			res.CPU = calcCPUPct(prev, cur)
		}
	}

	if osName == "" {
		osName = readDarwinOSName()
	}

	p.localMu.Lock()
	if cur != nil {
		p.localLastCPU = cur
	}
	p.localOSName = osName
	p.localMu.Unlock()

	if used, total, ok := readDarwinMemory(); ok {
		res.MemPct = int((used * 100) / total)
		res.MemUsed = fmt.Sprintf("%.1fG", float64(used)/(1<<30))
		res.MemTotal = fmt.Sprintf("%.1fG", float64(total)/(1<<30))
	}

	if total, pct, ok := readDarwinDisk(); ok {
		res.DiskPct = pct
		res.DiskTotal = fmt.Sprintf("%.0f GB", float64(total)/(1<<30))
	}

	if osName != "" {
		res.OSName = osName
		_ = p.store.UpdateHostOS(hostID, osName)
	}

	return res
}
