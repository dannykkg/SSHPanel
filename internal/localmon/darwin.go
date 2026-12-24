//go:build darwin

package localmon

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation

#include <mach/mach.h>
#include <mach/host_info.h>
#include <mach/mach_host.h>
#include <mach/processor_info.h>
#include <mach/vm_map.h>
#include <sys/types.h>
#include <sys/sysctl.h>
#include <sys/time.h>
#include <sys/socket.h>
#include <net/if.h>
#include <net/if_dl.h>
#include <net/route.h>
#include <notify.h>
#include <dlfcn.h>
#include <pthread.h>
#include <stdlib.h>
#include <string.h>
#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/IOKitLib.h>

typedef struct {
	unsigned long long user;
	unsigned long long sys;
	unsigned long long idle;
	unsigned long long nice;
} sp_core_ticks_t;

static int sp_read_per_core_ticks(sp_core_ticks_t *out, int maxCores) {
	natural_t numCPUs = 0;
	processor_info_array_t cpuInfo = NULL;
	mach_msg_type_number_t numCPUInfo = 0;
	mach_port_t host = mach_host_self();
	kern_return_t kr = host_processor_info(
		host,
		PROCESSOR_CPU_LOAD_INFO,
		&numCPUs,
		&cpuInfo,
		&numCPUInfo
	);
	mach_port_deallocate(mach_task_self(), host);
	if (kr != KERN_SUCCESS || cpuInfo == NULL) {
		return -1;
	}
	int count = (int)numCPUs;
	if (count > maxCores) {
		count = maxCores;
	}
	for (int i = 0; i < count; i++) {
		int base = i * CPU_STATE_MAX;
		out[i].user = (unsigned long long)(unsigned int)cpuInfo[base + CPU_STATE_USER];
		out[i].sys  = (unsigned long long)(unsigned int)cpuInfo[base + CPU_STATE_SYSTEM];
		out[i].idle = (unsigned long long)(unsigned int)cpuInfo[base + CPU_STATE_IDLE];
		out[i].nice = (unsigned long long)(unsigned int)cpuInfo[base + CPU_STATE_NICE];
	}
	vm_deallocate(mach_task_self(), (vm_address_t)cpuInfo, (vm_size_t)(numCPUInfo * sizeof(integer_t)));
	return count;
}

typedef struct {
	unsigned long long totalBytes;
	unsigned long long appBytes;
	unsigned long long wiredBytes;
	unsigned long long compressedBytes;
	unsigned long long cachedBytes;
	unsigned long long freeBytes;
	unsigned long long usedBytes;
	unsigned long long swapTotal;
	unsigned long long swapUsed;
	unsigned long long swapFree;
	unsigned long long pageIns;
	unsigned long long pageOuts;
	int pressureLevel;
} sp_mem_detail_t;

static int sp_read_mem_detail(sp_mem_detail_t *out) {
	memset(out, 0, sizeof(*out));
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

	uint64_t ps = (uint64_t)pageSize;
	uint64_t appPages = vm.internal_page_count > vm.purgeable_count
		? (vm.internal_page_count - vm.purgeable_count)
		: vm.internal_page_count;
	uint64_t appBytes = appPages * ps;
	uint64_t wiredBytes = (uint64_t)vm.wire_count * ps;
	uint64_t compressedBytes = (uint64_t)vm.compressor_page_count * ps;
	uint64_t cachedBytes = ((uint64_t)vm.external_page_count + (uint64_t)vm.purgeable_count) * ps;
	uint64_t usedBytes = appBytes + wiredBytes + compressedBytes;
	if (usedBytes > memsize) {
		usedBytes = memsize;
	}
	uint64_t freeBytes = memsize > (usedBytes + cachedBytes)
		? (memsize - usedBytes - cachedBytes)
		: 0;

	out->totalBytes = memsize;
	out->appBytes = appBytes;
	out->wiredBytes = wiredBytes;
	out->compressedBytes = compressedBytes;
	out->cachedBytes = cachedBytes;
	out->usedBytes = usedBytes;
	out->freeBytes = freeBytes;
	out->pageIns = (unsigned long long)vm.pageins;
	out->pageOuts = (unsigned long long)vm.pageouts;

	struct xsw_usage xsw;
	size_t xsz = sizeof(xsw);
	if (sysctlbyname("vm.swapusage", &xsw, &xsz, NULL, 0) == 0) {
		out->swapTotal = (unsigned long long)xsw.xsu_total;
		out->swapUsed = (unsigned long long)xsw.xsu_used;
		out->swapFree = (unsigned long long)xsw.xsu_avail;
	}

	int pressure = 1;
	size_t psz = sizeof(pressure);
	if (sysctlbyname("kern.memorystatus_vm_pressure_level", &pressure, &psz, NULL, 0) == 0) {
		out->pressureLevel = pressure;
	} else {
		out->pressureLevel = 1;
	}
	return 0;
}

static int sp_read_sysctl_string(const char *name, char *buf, size_t bufLen) {
	size_t sz = bufLen - 1;
	if (sysctlbyname(name, buf, &sz, NULL, 0) != 0) {
		buf[0] = '\0';
		return -1;
	}
	buf[sz] = '\0';
	return 0;
}

static int sp_read_sysctl_int(const char *name, int *val) {
	size_t sz = sizeof(*val);
	if (sysctlbyname(name, val, &sz, NULL, 0) != 0) {
		*val = 0;
		return -1;
	}
	return 0;
}

static long long sp_read_uptime_sec(void) {
	struct timeval boottime;
	size_t sz = sizeof(boottime);
	if (sysctlbyname("kern.boottime", &boottime, &sz, NULL, 0) != 0) {
		return 0;
	}
	struct timeval now;
	gettimeofday(&now, NULL);
	if (now.tv_sec > boottime.tv_sec) {
		return (long long)(now.tv_sec - boottime.tv_sec);
	}
	return 0;
}

static int sp_read_loadavg(double *l1, double *l5, double *l15) {
	double loads[3] = {0, 0, 0};
	if (getloadavg(loads, 3) < 0) {
		return -1;
	}
	*l1 = loads[0];
	*l5 = loads[1];
	*l15 = loads[2];
	return 0;
}

// --- Network 64-bit interface counters via NET_RT_IFLIST2 ---

typedef struct {
	char name[32];
	unsigned long long rxBytes;
	unsigned long long txBytes;
	int isUp;
} sp_net_if_t;

static int sp_read_net_counters(sp_net_if_t *out, int maxIfs) {
	int mib[6] = {CTL_NET, PF_ROUTE, 0, 0, NET_RT_IFLIST2, 0};
	size_t len = 0;
	if (sysctl(mib, 6, NULL, &len, NULL, 0) != 0 || len == 0) {
		return -1;
	}
	char *buf = (char *)malloc(len);
	if (buf == NULL) {
		return -1;
	}
	if (sysctl(mib, 6, buf, &len, NULL, 0) != 0) {
		free(buf);
		return -1;
	}
	int count = 0;
	char *next = buf;
	char *lim = buf + len;
	while (next < lim && count < maxIfs) {
		struct if_msghdr *ifm = (struct if_msghdr *)next;
		if (ifm->ifm_msglen == 0) {
			break;
		}
		next += ifm->ifm_msglen;
		if (ifm->ifm_type == RTM_IFINFO2) {
			struct if_msghdr2 *if2m = (struct if_msghdr2 *)ifm;
			struct sockaddr_dl *sdl = (struct sockaddr_dl *)(if2m + 1);
			if (sdl->sdl_nlen > 0 && sdl->sdl_nlen < sizeof(out[count].name)) {
				memcpy(out[count].name, sdl->sdl_data, sdl->sdl_nlen);
				out[count].name[sdl->sdl_nlen] = '\0';
				out[count].rxBytes = (unsigned long long)if2m->ifm_data.ifi_ibytes;
				out[count].txBytes = (unsigned long long)if2m->ifm_data.ifi_obytes;
				out[count].isUp = ((if2m->ifm_flags & IFF_UP) && (if2m->ifm_flags & IFF_RUNNING)) ? 1 : 0;
				count++;
			}
		}
	}
	free(buf);
	return count;
}

// --- IOKit helpers ---

static int sp_cf_get_int64(CFDictionaryRef dict, CFStringRef key, long long *out) {
	if (dict == NULL) return 0;
	CFTypeRef val = CFDictionaryGetValue(dict, key);
	if (val == NULL || CFGetTypeID(val) != CFNumberGetTypeID()) return 0;
	return CFNumberGetValue((CFNumberRef)val, kCFNumberSInt64Type, out) ? 1 : 0;
}

static int sp_cf_get_bool(CFDictionaryRef dict, CFStringRef key, int *out) {
	if (dict == NULL) return 0;
	CFTypeRef val = CFDictionaryGetValue(dict, key);
	if (val == NULL || CFGetTypeID(val) != CFBooleanGetTypeID()) return 0;
	*out = CFBooleanGetValue((CFBooleanRef)val) ? 1 : 0;
	return 1;
}

// --- Disk I/O via IOBlockStorageDriver ---

typedef struct {
	unsigned long long readBytes;
	unsigned long long writeBytes;
	unsigned long long readOps;
	unsigned long long writeOps;
} sp_disk_io_t;

static int sp_read_disk_io(sp_disk_io_t *out) {
	memset(out, 0, sizeof(*out));
	io_iterator_t iter = 0;
	kern_return_t kr = IOServiceGetMatchingServices(0, IOServiceMatching("IOBlockStorageDriver"), &iter);
	if (kr != KERN_SUCCESS || iter == 0) {
		return -1;
	}
	io_object_t svc = 0;
	while ((svc = IOIteratorNext(iter)) != 0) {
		CFMutableDictionaryRef props = NULL;
		if (IORegistryEntryCreateCFProperties(svc, &props, kCFAllocatorDefault, kNilOptions) == KERN_SUCCESS && props != NULL) {
			CFTypeRef statsRef = CFDictionaryGetValue(props, CFSTR("Statistics"));
			if (statsRef != NULL && CFGetTypeID(statsRef) == CFDictionaryGetTypeID()) {
				CFDictionaryRef stats = (CFDictionaryRef)statsRef;
				long long v = 0;
				if (sp_cf_get_int64(stats, CFSTR("Bytes (Read)"), &v) && v > 0) out->readBytes += (unsigned long long)v;
				if (sp_cf_get_int64(stats, CFSTR("Bytes (Write)"), &v) && v > 0) out->writeBytes += (unsigned long long)v;
				if (sp_cf_get_int64(stats, CFSTR("Operations (Read)"), &v) && v > 0) out->readOps += (unsigned long long)v;
				if (sp_cf_get_int64(stats, CFSTR("Operations (Write)"), &v) && v > 0) out->writeOps += (unsigned long long)v;
			}
			CFRelease(props);
		}
		IOObjectRelease(svc);
	}
	IOObjectRelease(iter);
	return 0;
}

// --- GPU via IOAccelerator ---

typedef struct {
	int available;
	char name[128];
	long long deviceUtil;
	long long rendererUtil;
	long long tilerUtil;
	unsigned long long inUseMem;
	unsigned long long allocMem;
} sp_gpu_stat_t;

static int sp_read_gpu_stat(sp_gpu_stat_t *out) {
	memset(out, 0, sizeof(*out));
	io_iterator_t iter = 0;
	kern_return_t kr = IOServiceGetMatchingServices(0, IOServiceMatching("IOAccelerator"), &iter);
	if (kr != KERN_SUCCESS || iter == 0) {
		return -1;
	}
	io_object_t svc = 0;
	while ((svc = IOIteratorNext(iter)) != 0) {
		CFMutableDictionaryRef props = NULL;
		if (IORegistryEntryCreateCFProperties(svc, &props, kCFAllocatorDefault, kNilOptions) == KERN_SUCCESS && props != NULL) {
			CFTypeRef statsRef = CFDictionaryGetValue(props, CFSTR("PerformanceStatistics"));
			if (statsRef != NULL && CFGetTypeID(statsRef) == CFDictionaryGetTypeID()) {
				CFDictionaryRef stats = (CFDictionaryRef)statsRef;
				long long v = 0;
				int found = 0;
				if (sp_cf_get_int64(stats, CFSTR("Device Utilization %"), &v)) {
					out->deviceUtil = v;
					found = 1;
				}
				if (sp_cf_get_int64(stats, CFSTR("Renderer Utilization %"), &v)) {
					out->rendererUtil = v;
					found = 1;
				}
				if (sp_cf_get_int64(stats, CFSTR("Tiler Utilization %"), &v)) {
					out->tilerUtil = v;
				}
				if (sp_cf_get_int64(stats, CFSTR("In use system memory"), &v) && v > 0) {
					out->inUseMem = (unsigned long long)v;
				}
				if (sp_cf_get_int64(stats, CFSTR("Alloc system memory"), &v) && v > 0) {
					out->allocMem = (unsigned long long)v;
				}
				CFTypeRef modelRef = CFDictionaryGetValue(props, CFSTR("model"));
				if (modelRef != NULL && CFGetTypeID(modelRef) == CFStringGetTypeID()) {
					CFStringGetCString((CFStringRef)modelRef, out->name, sizeof(out->name), kCFStringEncodingUTF8);
				}
				if (found) {
					out->available = 1;
					CFRelease(props);
					IOObjectRelease(svc);
					break;
				}
			}
			CFRelease(props);
		}
		IOObjectRelease(svc);
	}
	IOObjectRelease(iter);
	return out->available ? 0 : -1;
}

// --- Battery via AppleSmartBattery ---

typedef struct {
	int present;
	int percent;
	int isCharging;
	int externalPower;
	int cycleCount;
	int healthPct;
	int timeRemainMin;
	double powerWatts;
	double tempC;
} sp_battery_t;

static int sp_read_battery(sp_battery_t *out) {
	memset(out, 0, sizeof(*out));
	out->timeRemainMin = -1;
	io_service_t svc = IOServiceGetMatchingService(0, IOServiceMatching("AppleSmartBattery"));
	if (svc == 0) {
		return -1;
	}
	CFMutableDictionaryRef props = NULL;
	if (IORegistryEntryCreateCFProperties(svc, &props, kCFAllocatorDefault, kNilOptions) != KERN_SUCCESS || props == NULL) {
		IOObjectRelease(svc);
		return -1;
	}

	int installed = 0;
	sp_cf_get_bool(props, CFSTR("BatteryInstalled"), &installed);
	long long curCap = 0, maxCap = 0, rawMax = 0, designCap = 0;
	sp_cf_get_int64(props, CFSTR("CurrentCapacity"), &curCap);
	sp_cf_get_int64(props, CFSTR("MaxCapacity"), &maxCap);
	sp_cf_get_int64(props, CFSTR("AppleRawMaxCapacity"), &rawMax);
	sp_cf_get_int64(props, CFSTR("DesignCapacity"), &designCap);

	// Desktop Macs (Mac mini / Mac Studio / iMac) report BatteryInstalled=false and MaxCapacity=0.
	if (!installed || maxCap <= 0) {
		CFRelease(props);
		IOObjectRelease(svc);
		return 0;
	}

	out->present = 1;
	if (maxCap > 0) {
		long long pct = (curCap * 100 + maxCap / 2) / maxCap;
		if (pct < 0) pct = 0;
		if (pct > 100) pct = 100;
		out->percent = (int)pct;
	}
	if (designCap > 0 && rawMax > 0) {
		long long h = (rawMax * 100 + designCap / 2) / designCap;
		if (h > 100) h = 100;
		if (h > 0) out->healthPct = (int)h;
	}

	int charging = 0, extConn = 0;
	sp_cf_get_bool(props, CFSTR("IsCharging"), &charging);
	sp_cf_get_bool(props, CFSTR("ExternalConnected"), &extConn);
	out->isCharging = charging;
	out->externalPower = extConn;

	long long cycles = 0, timeRem = 0, voltage = 0, amperage = 0, temp = 0;
	if (sp_cf_get_int64(props, CFSTR("CycleCount"), &cycles)) out->cycleCount = (int)cycles;
	if (sp_cf_get_int64(props, CFSTR("TimeRemaining"), &timeRem) && timeRem >= 0 && timeRem < 6000) {
		out->timeRemainMin = (int)timeRem;
	}
	if (sp_cf_get_int64(props, CFSTR("Voltage"), &voltage) && sp_cf_get_int64(props, CFSTR("InstantAmperage"), &amperage)) {
		// Voltage in mV, InstantAmperage in mA (signed)
		out->powerWatts = ((double)voltage * (double)amperage) / 1000000.0;
	}
	if (sp_cf_get_int64(props, CFSTR("Temperature"), &temp) && temp > 0) {
		out->tempC = (double)temp / 100.0;
	}

	CFRelease(props);
	IOObjectRelease(svc);
	return 0;
}

// --- Thermal Pressure + Apple Silicon HID Temperature Sensors (dynamically loaded) ---

static int sp_read_thermal_pressure(void) {
	int token = 0;
	uint64_t state = 0;
	if (notify_register_check("com.apple.system.thermalpressurelevel", &token) != NOTIFY_STATUS_OK) {
		return 0;
	}
	notify_get_state(token, &state);
	notify_cancel(token);
	return (int)state;
}

typedef void* (*fn_IOHIDEventSystemClientCreate)(CFAllocatorRef);
typedef int (*fn_IOHIDEventSystemClientSetMatching)(void*, CFDictionaryRef);
typedef CFArrayRef (*fn_IOHIDEventSystemClientCopyServices)(void*);
typedef CFTypeRef (*fn_IOHIDServiceClientCopyProperty)(void*, CFStringRef);
typedef void* (*fn_IOHIDServiceClientCopyEvent)(void*, int64_t, int32_t, int64_t);
typedef double (*fn_IOHIDEventGetFloatValue)(void*, int32_t);

typedef struct {
	int available;
	double cpuTempC;
	double gpuTempC;
	double socTempC;
	double ssdTempC;
} sp_hid_temps_t;

static pthread_once_t sp_hid_once = PTHREAD_ONCE_INIT;
static fn_IOHIDEventSystemClientCreate sp_pCreate = NULL;
static fn_IOHIDEventSystemClientSetMatching sp_pSetMatching = NULL;
static fn_IOHIDEventSystemClientCopyServices sp_pCopyServices = NULL;
static fn_IOHIDServiceClientCopyProperty sp_pCopyProperty = NULL;
static fn_IOHIDServiceClientCopyEvent sp_pCopyEvent = NULL;
static fn_IOHIDEventGetFloatValue sp_pGetFloatValue = NULL;

static void sp_init_hid_syms(void) {
	void *h = dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", RTLD_LAZY);
	if (h != NULL) {
		sp_pCreate = (fn_IOHIDEventSystemClientCreate)dlsym(h, "IOHIDEventSystemClientCreate");
		sp_pSetMatching = (fn_IOHIDEventSystemClientSetMatching)dlsym(h, "IOHIDEventSystemClientSetMatching");
		sp_pCopyServices = (fn_IOHIDEventSystemClientCopyServices)dlsym(h, "IOHIDEventSystemClientCopyServices");
		sp_pCopyProperty = (fn_IOHIDServiceClientCopyProperty)dlsym(h, "IOHIDServiceClientCopyProperty");
		sp_pCopyEvent = (fn_IOHIDServiceClientCopyEvent)dlsym(h, "IOHIDServiceClientCopyEvent");
		sp_pGetFloatValue = (fn_IOHIDEventGetFloatValue)dlsym(h, "IOHIDEventGetFloatValue");
	}
}

static int sp_read_hid_temps(sp_hid_temps_t *out) {
	memset(out, 0, sizeof(*out));
	pthread_once(&sp_hid_once, sp_init_hid_syms);
	fn_IOHIDEventSystemClientCreate pCreate = sp_pCreate;
	fn_IOHIDEventSystemClientSetMatching pSetMatching = sp_pSetMatching;
	fn_IOHIDEventSystemClientCopyServices pCopyServices = sp_pCopyServices;
	fn_IOHIDServiceClientCopyProperty pCopyProperty = sp_pCopyProperty;
	fn_IOHIDServiceClientCopyEvent pCopyEvent = sp_pCopyEvent;
	fn_IOHIDEventGetFloatValue pGetFloatValue = sp_pGetFloatValue;
	if (!pCreate || !pSetMatching || !pCopyServices || !pCopyProperty || !pCopyEvent || !pGetFloatValue) {
		return -1;
	}

	void *client = pCreate(kCFAllocatorDefault);
	if (client == NULL) {
		return -1;
	}

	int page = 0xff00; // kHIDPage_AppleVendor
	int usage = 5;     // kHIDUsage_AppleVendor_TemperatureSensor
	CFNumberRef pageNum = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &page);
	CFNumberRef usageNum = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &usage);
	CFStringRef keys[2] = {CFSTR("PrimaryUsagePage"), CFSTR("PrimaryUsage")};
	CFTypeRef vals[2] = {pageNum, usageNum};
	CFDictionaryRef matching = CFDictionaryCreate(
		kCFAllocatorDefault,
		(const void **)keys,
		(const void **)vals,
		2,
		&kCFTypeDictionaryKeyCallBacks,
		&kCFTypeDictionaryValueCallBacks
	);
	CFRelease(pageNum);
	CFRelease(usageNum);

	pSetMatching(client, matching);
	CFRelease(matching);

	CFArrayRef services = pCopyServices(client);
	if (services == NULL) {
		CFRelease(client);
		return -1;
	}

	double cpuSum = 0, gpuSum = 0, socSum = 0, ssdSum = 0;
	int cpuCnt = 0, gpuCnt = 0, socCnt = 0, ssdCnt = 0;

	CFIndex count = CFArrayGetCount(services);
	for (CFIndex i = 0; i < count; i++) {
		void *svc = (void *)CFArrayGetValueAtIndex(services, i);
		if (svc == NULL) continue;
		CFTypeRef nameRef = pCopyProperty(svc, CFSTR("Product"));
		if (nameRef == NULL) continue;
		char name[128] = {0};
		if (CFGetTypeID(nameRef) == CFStringGetTypeID()) {
			CFStringGetCString((CFStringRef)nameRef, name, sizeof(name), kCFStringEncodingUTF8);
		}
		CFRelease(nameRef);
		if (name[0] == '\0') continue;

		void *ev = pCopyEvent(svc, 15, 0, 0); // kIOHIDEventTypeTemperature = 15
		if (ev == NULL) continue;
		double val = pGetFloatValue(ev, 15 << 16);
		CFRelease(ev);

		if (val <= 5.0 || val >= 125.0) continue;

		if (strncmp(name, "pACC MTR Temp", 13) == 0 ||
		    strncmp(name, "eACC MTR Temp", 13) == 0 ||
		    strncmp(name, "PMU tdie", 8) == 0 ||
		    strncmp(name, "PMU TP", 6) == 0) {
			cpuSum += val;
			cpuCnt++;
		}
		if (strncmp(name, "GPU MTR Temp", 12) == 0) {
			gpuSum += val;
			gpuCnt++;
		}
		if (strncmp(name, "SOC MTR Temp", 12) == 0 || strncmp(name, "PMU tdie", 8) == 0) {
			socSum += val;
			socCnt++;
		}
		if (strncmp(name, "NAND CH", 7) == 0) {
			ssdSum += val;
			ssdCnt++;
		}
	}

	CFRelease(services);
	CFRelease(client);

	if (cpuCnt > 0) {
		out->cpuTempC = cpuSum / cpuCnt;
		out->available = 1;
	}
	if (gpuCnt > 0) {
		out->gpuTempC = gpuSum / gpuCnt;
		out->available = 1;
	}
	if (socCnt > 0) {
		out->socTempC = socSum / socCnt;
		out->available = 1;
	}
	if (ssdCnt > 0) {
		out->ssdTempC = ssdSum / ssdCnt;
		out->available = 1;
	}
	return out->available ? 0 : -1;
}
*/
import "C"

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"sshpanel/internal/i18n"
)

func sysctlString(name string) string {
	cs := C.CString(name)
	defer C.free(unsafe.Pointer(cs))
	var buf [256]C.char
	if C.sp_read_sysctl_string(cs, &buf[0], C.size_t(len(buf))) == 0 {
		return strings.TrimSpace(C.GoString(&buf[0]))
	}
	return ""
}

func sysctlInt(name string) int {
	cs := C.CString(name)
	defer C.free(unsafe.Pointer(cs))
	var val C.int
	if C.sp_read_sysctl_int(cs, &val) == 0 {
		return int(val)
	}
	return 0
}

func readDarwinStaticInfo() (chip, osName string, logical, perf, eff int) {
	chip = sysctlString("machdep.cpu.brand_string")
	if chip == "" {
		chip = runtime.GOARCH
	}

	if ver := sysctlString("kern.osproductversion"); ver != "" {
		osName = "macOS " + ver
	}
	if osName == "" {
		osName = "macOS"
	}

	logical = sysctlInt("hw.logicalcpu")
	perf = sysctlInt("hw.perflevel0.logicalcpu")
	eff = sysctlInt("hw.perflevel1.logicalcpu")
	if logical <= 0 {
		logical = runtime.NumCPU()
	}
	return chip, osName, logical, perf, eff
}

func readDarwinCoreTicks() []rawCoreTicks {
	const maxCores = 256
	var raw [maxCores]C.sp_core_ticks_t
	n := int(C.sp_read_per_core_ticks(&raw[0], maxCores))
	if n <= 0 {
		return nil
	}
	res := make([]rawCoreTicks, n)
	for i := 0; i < n; i++ {
		res[i] = rawCoreTicks{
			user: uint64(raw[i].user),
			sys:  uint64(raw[i].sys),
			idle: uint64(raw[i].idle),
			nice: uint64(raw[i].nice),
		}
	}
	return res
}

func readDarwinNetRaw() map[string]struct {
	rx uint64
	tx uint64
	up bool
} {
	const maxIfs = 128
	var raw [maxIfs]C.sp_net_if_t
	n := int(C.sp_read_net_counters(&raw[0], maxIfs))
	res := make(map[string]struct {
		rx uint64
		tx uint64
		up bool
	}, n)
	for i := 0; i < n; i++ {
		name := C.GoString(&raw[i].name[0])
		if name == "" {
			continue
		}
		res[name] = struct {
			rx uint64
			tx uint64
			up bool
		}{
			rx: uint64(raw[i].rxBytes),
			tx: uint64(raw[i].txBytes),
			up: raw[i].isUp != 0,
		}
	}
	return res
}

func readInterfaceIPv4Map() map[string]string {
	out := make(map[string]string)
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				if v4 := ipNet.IP.To4(); v4 != nil {
					out[iface.Name] = v4.String()
					break
				}
			}
		}
	}
	return out
}

func classifyInterface(name string) (keep bool, kind string) {
	switch {
	case strings.HasPrefix(name, "en"):
		return true, "physical"
	case strings.HasPrefix(name, "utun") || strings.HasPrefix(name, "ppp") || strings.HasPrefix(name, "ipsec"):
		return true, "tun"
	default:
		return false, "other"
	}
}

func readDarwinVolumes() []DiskVolume {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil || n <= 0 {
		return nil
	}
	buf := make([]unix.Statfs_t, n+4)
	n, err = unix.Getfsstat(buf, unix.MNT_NOWAIT)
	if err != nil || n <= 0 {
		return nil
	}

	allowedFS := map[string]bool{
		"apfs": true, "hfs": true, "exfat": true, "msdos": true,
		"ntfs": true, "smbfs": true, "nfs": true, "afpfs": true,
		"webdav": true, "macfuse": true, "osxfuse": true, "fusefs": true,
	}

	var primary *DiskVolume
	var rootFallback *DiskVolume
	var extras []DiskVolume
	seenMount := make(map[string]bool)

	for i := 0; i < n; i++ {
		st := buf[i]
		mp := unix.ByteSliceToString(st.Mntonname[:])
		fsType := strings.ToLower(unix.ByteSliceToString(st.Fstypename[:]))
		if mp == "" || seenMount[mp] || !allowedFS[fsType] {
			continue
		}
		bsize := uint64(st.Bsize)
		total := st.Blocks * bsize
		avail := st.Bavail * bsize
		if total == 0 {
			continue
		}
		used := uint64(0)
		if total > avail {
			used = total - avail
		}
		pct := round1(float64(used) * 100.0 / float64(total))
		if pct > 100 {
			pct = 100
		}

		if mp == "/System/Volumes/Data" {
			v := DiskVolume{
				MountPoint: mp,
				Name:       i18n.T("localmon.disk.data_volume"),
				FSType:     fsType,
				TotalBytes: total,
				UsedBytes:  used,
				AvailBytes: avail,
				UsedPct:    pct,
				IsPrimary:  true,
			}
			primary = &v
			seenMount[mp] = true
			continue
		}
		if mp == "/" {
			v := DiskVolume{
				MountPoint: mp,
				Name:       i18n.T("localmon.disk.system_volume"),
				FSType:     fsType,
				TotalBytes: total,
				UsedBytes:  used,
				AvailBytes: avail,
				UsedPct:    pct,
				IsPrimary:  true,
			}
			rootFallback = &v
			seenMount[mp] = true
			continue
		}
		if strings.HasPrefix(mp, "/Volumes/") {
			rel := strings.TrimPrefix(mp, "/Volumes/")
			if rel == "" || strings.Contains(rel, "/") {
				continue
			}
			// Skip tiny read-only disk images or Time Machine snapshot mounts < 64MB unless mounted as normal drive
			if total < 64*1024*1024 {
				continue
			}
			seenMount[mp] = true
			extras = append(extras, DiskVolume{
				MountPoint: mp,
				Name:       filepath.Base(mp),
				FSType:     fsType,
				TotalBytes: total,
				UsedBytes:  used,
				AvailBytes: avail,
				UsedPct:    pct,
				IsPrimary:  false,
			})
		}
	}

	sort.Slice(extras, func(i, j int) bool {
		return extras[i].Name < extras[j].Name
	})

	vols := make([]DiskVolume, 0, 1+len(extras))
	if primary != nil {
		vols = append(vols, *primary)
	} else if rootFallback != nil {
		vols = append(vols, *rootFallback)
	}
	vols = append(vols, extras...)
	return vols
}

func withPOSIXLocale(env []string) []string {
	out := make([]string, 0, len(env)+3)
	for _, kv := range env {
		if strings.HasPrefix(kv, "LANG=") || strings.HasPrefix(kv, "LC_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "LC_ALL=C", "LC_NUMERIC=C", "LANG=C")
}

func readDarwinProcesses(ctx context.Context, memTotalBytes uint64) (int, []ProcessInfo) {
	pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(pctx, "/bin/ps", "-axo", "pid=,ppid=,pcpu=,rss=,args=")
	// Force C/POSIX numeric locale so `ps` always formats pcpu with '.' rather than ','
	// (e.g. under LANG=hy_AM.UTF-8 or European locales).
	cmd.Env = withPOSIXLocale(os.Environ())
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return 0, nil
	}
	return parsePSOutput(out.String(), memTotalBytes, 40)
}

func (c *Collector) collectPlatform(ctx context.Context, includeProcesses bool) (Snapshot, error) {
	now := time.Now()
	snap := Snapshot{
		TimestampMs: now.UnixMilli(),
	}

	// 1. Static system info (cached once)
	c.mu.Lock()
	if !c.staticLoaded {
		c.cachedChip, c.cachedOS, c.cachedCores, c.cachedPerf, c.cachedEff = readDarwinStaticInfo()
		c.staticLoaded = true
	}
	chip := c.cachedChip
	osName := c.cachedOS
	logicalCores := c.cachedCores
	perfCores := c.cachedPerf
	effCores := c.cachedEff
	prevAt := c.lastAt
	prevCores := c.lastCores
	prevCPU := c.lastCPU
	prevNet := c.lastNet
	prevDisk := c.lastDisk
	prevPage := c.lastPage
	c.mu.Unlock()

	hostname, _ := os.Hostname()
	var l1, l5, l15 C.double
	_ = C.sp_read_loadavg(&l1, &l5, &l15)

	snap.System = SystemInfo{
		Hostname:      hostname,
		OSName:        osName,
		Arch:          runtime.GOARCH,
		ChipModel:     chip,
		LogicalCores:  logicalCores,
		PerfCores:     perfCores,
		EffCores:      effCores,
		UptimeSeconds: int64(C.sp_read_uptime_sec()),
		Load1:         round1(float64(l1)),
		Load5:         round1(float64(l5)),
		Load15:        round1(float64(l15)),
	}

	// 2. CPU per-core & total (on very first call, take a short 120ms baseline)
	var curCores []rawCoreTicks
	var curNetRaw map[string]struct {
		rx uint64
		tx uint64
		up bool
	}
	var curDiskC C.sp_disk_io_t
	var curMemC C.sp_mem_detail_t
	elapsedSec := 0.0

	if prevAt.IsZero() {
		prevCores = readDarwinCoreTicks()
		baseNet := readDarwinNetRaw()
		prevNet = make(map[string]rawNetCounters, len(baseNet))
		for k, v := range baseNet {
			prevNet[k] = rawNetCounters{rx: v.rx, tx: v.tx}
		}
		var d0 C.sp_disk_io_t
		if C.sp_read_disk_io(&d0) == 0 {
			prevDisk = &rawDiskIO{
				readBytes:  uint64(d0.readBytes),
				writeBytes: uint64(d0.writeBytes),
				readOps:    uint64(d0.readOps),
				writeOps:   uint64(d0.writeOps),
			}
		}
		var m0 C.sp_mem_detail_t
		if C.sp_read_mem_detail(&m0) == 0 {
			prevPage = &rawPageIO{
				pageIns:  uint64(m0.pageIns),
				pageOuts: uint64(m0.pageOuts),
			}
		}
		t0 := time.Now()
		select {
		case <-ctx.Done():
			return snap, ctx.Err()
		case <-time.After(140 * time.Millisecond):
		}
		now = time.Now()
		elapsedSec = now.Sub(t0).Seconds()
		snap.TimestampMs = now.UnixMilli()
	} else {
		elapsedSec = now.Sub(prevAt).Seconds()
	}
	if elapsedSec < 0.05 {
		elapsedSec = 0.05
	}

	curCores = readDarwinCoreTicks()
	snap.CPU = computeCoreUsage(prevCores, curCores, perfCores, effCores)
	if !prevAt.IsZero() && now.Sub(prevAt) < 50*time.Millisecond && snap.CPU.TotalPct == 0 && len(prevCPU.Cores) > 0 {
		snap.CPU = prevCPU
	}

	// 3. Memory + Swap + Pressure + Page I/O
	var curPage *rawPageIO
	if C.sp_read_mem_detail(&curMemC) == 0 && curMemC.totalBytes > 0 {
		usedPct := round1(float64(curMemC.usedBytes) * 100.0 / float64(curMemC.totalBytes))
		if usedPct > 100 {
			usedPct = 100
		}
		pressureStr := "normal"
		switch int(curMemC.pressureLevel) {
		case 2:
			pressureStr = "warn"
		case 4:
			pressureStr = "critical"
		default:
			if int(curMemC.pressureLevel) > 2 {
				pressureStr = "critical"
			}
		}
		curPage = &rawPageIO{
			pageIns:  uint64(curMemC.pageIns),
			pageOuts: uint64(curMemC.pageOuts),
		}
		pageInRate, pageOutRate := 0.0, 0.0
		if prevPage != nil {
			if curPage.pageIns >= prevPage.pageIns {
				pageInRate = round1(float64(curPage.pageIns-prevPage.pageIns) / elapsedSec)
			}
			if curPage.pageOuts >= prevPage.pageOuts {
				pageOutRate = round1(float64(curPage.pageOuts-prevPage.pageOuts) / elapsedSec)
			}
		}
		snap.Memory = MemorySnapshot{
			TotalBytes:      uint64(curMemC.totalBytes),
			UsedBytes:       uint64(curMemC.usedBytes),
			AppBytes:        uint64(curMemC.appBytes),
			WiredBytes:      uint64(curMemC.wiredBytes),
			CompressedBytes: uint64(curMemC.compressedBytes),
			CachedBytes:     uint64(curMemC.cachedBytes),
			FreeBytes:       uint64(curMemC.freeBytes),
			UsedPct:         usedPct,
			PressureLevel:   pressureStr,
			SwapTotalBytes:  uint64(curMemC.swapTotal),
			SwapUsedBytes:   uint64(curMemC.swapUsed),
			SwapFreeBytes:   uint64(curMemC.swapFree),
			PageInsPerSec:   pageInRate,
			PageOutsPerSec:  pageOutRate,
		}
	}

	// 4. GPU via IOKit IOAccelerator
	var gpuC C.sp_gpu_stat_t
	if C.sp_read_gpu_stat(&gpuC) == 0 && gpuC.available != 0 {
		gpuName := strings.TrimSpace(C.GoString(&gpuC.name[0]))
		if gpuName == "" {
			gpuName = chip + " GPU"
		}
		snap.GPU = GPUSnapshot{
			Available:       true,
			Name:            gpuName,
			DeviceUtilPct:   float64(gpuC.deviceUtil),
			RendererUtilPct: float64(gpuC.rendererUtil),
			TilerUtilPct:    float64(gpuC.tilerUtil),
			InUseMemBytes:   uint64(gpuC.inUseMem),
			AllocMemBytes:   uint64(gpuC.allocMem),
		}
	}

	// 5. Network throughput
	curNetRaw = readDarwinNetRaw()
	ipv4Map := readInterfaceIPv4Map()
	nextNet := make(map[string]rawNetCounters, len(curNetRaw))
	var ifStats []NetInterfaceStat
	var physRxSec, physTxSec float64
	var physTotRx, physTotTx uint64
	var anyRxSec, anyTxSec float64
	var anyTotRx, anyTotTx uint64
	hasPhys := false

	for name, cur := range curNetRaw {
		nextNet[name] = rawNetCounters{rx: cur.rx, tx: cur.tx}
		keep, kind := classifyInterface(name)
		if !keep {
			continue
		}
		ip4 := ipv4Map[name]
		// Skip completely dormant interfaces with no IP and zero traffic
		if !cur.up && ip4 == "" && cur.rx == 0 && cur.tx == 0 {
			continue
		}
		if kind == "tun" && ip4 == "" && cur.rx == 0 && cur.tx == 0 {
			continue
		}
		rxSec, txSec := 0.0, 0.0
		if prev, ok := prevNet[name]; ok {
			if cur.rx >= prev.rx {
				rxSec = float64(cur.rx-prev.rx) / elapsedSec
			}
			if cur.tx >= prev.tx {
				txSec = float64(cur.tx-prev.tx) / elapsedSec
			}
		}
		ifStats = append(ifStats, NetInterfaceStat{
			Name:       name,
			Kind:       kind,
			IPv4:       ip4,
			RxBytesSec: rxSec,
			TxBytesSec: txSec,
			TotalRx:    cur.rx,
			TotalTx:    cur.tx,
			Up:         cur.up,
		})
		if kind == "physical" && (cur.up || cur.rx > 0 || cur.tx > 0) {
			hasPhys = true
			physRxSec += rxSec
			physTxSec += txSec
			physTotRx += cur.rx
			physTotTx += cur.tx
		}
		anyRxSec += rxSec
		anyTxSec += txSec
		anyTotRx += cur.rx
		anyTotTx += cur.tx
	}
	sort.Slice(ifStats, func(i, j int) bool {
		// Active physical interfaces with IP first, then by traffic rate
		if (ifStats[i].Kind == "physical") != (ifStats[j].Kind == "physical") {
			return ifStats[i].Kind == "physical"
		}
		if (ifStats[i].IPv4 != "") != (ifStats[j].IPv4 != "") {
			return ifStats[i].IPv4 != ""
		}
		ri := ifStats[i].RxBytesSec + ifStats[i].TxBytesSec
		rj := ifStats[j].RxBytesSec + ifStats[j].TxBytesSec
		if ri != rj {
			return ri > rj
		}
		return ifStats[i].Name < ifStats[j].Name
	})
	if len(ifStats) > 8 {
		ifStats = ifStats[:8]
	}
	if hasPhys {
		snap.Network = NetworkSnapshot{
			RxBytesSec: physRxSec,
			TxBytesSec: physTxSec,
			TotalRx:    physTotRx,
			TotalTx:    physTotTx,
			Interfaces: ifStats,
		}
	} else {
		snap.Network = NetworkSnapshot{
			RxBytesSec: anyRxSec,
			TxBytesSec: anyTxSec,
			TotalRx:    anyTotRx,
			TotalTx:    anyTotTx,
			Interfaces: ifStats,
		}
	}

	// 6. Disk I/O & Volumes
	var curDisk *rawDiskIO
	if C.sp_read_disk_io(&curDiskC) == 0 {
		curDisk = &rawDiskIO{
			readBytes:  uint64(curDiskC.readBytes),
			writeBytes: uint64(curDiskC.writeBytes),
			readOps:    uint64(curDiskC.readOps),
			writeOps:   uint64(curDiskC.writeOps),
		}
		snap.Disk.TotalRead = curDisk.readBytes
		snap.Disk.TotalWrite = curDisk.writeBytes
		if prevDisk != nil {
			if curDisk.readBytes >= prevDisk.readBytes {
				snap.Disk.ReadBytesSec = float64(curDisk.readBytes-prevDisk.readBytes) / elapsedSec
			}
			if curDisk.writeBytes >= prevDisk.writeBytes {
				snap.Disk.WriteBytesSec = float64(curDisk.writeBytes-prevDisk.writeBytes) / elapsedSec
			}
			if curDisk.readOps >= prevDisk.readOps {
				snap.Disk.ReadOpsSec = round1(float64(curDisk.readOps-prevDisk.readOps) / elapsedSec)
			}
			if curDisk.writeOps >= prevDisk.writeOps {
				snap.Disk.WriteOpsSec = round1(float64(curDisk.writeOps-prevDisk.writeOps) / elapsedSec)
			}
		}
	}
	snap.Disk.Volumes = readDarwinVolumes()

	// 7. Battery (if present)
	var batC C.sp_battery_t
	if C.sp_read_battery(&batC) == 0 && batC.present != 0 {
		snap.Battery = BatterySnapshot{
			Present:       true,
			Percent:       int(batC.percent),
			IsCharging:    batC.isCharging != 0,
			ExternalPower: batC.externalPower != 0,
			CycleCount:    int(batC.cycleCount),
			HealthPct:     int(batC.healthPct),
			TimeRemainMin: int(batC.timeRemainMin),
			PowerWatts:    round1(float64(batC.powerWatts)),
			TemperatureC:  round1(float64(batC.tempC)),
		}
	}

	// 8. Thermal pressure + HID temperature sensors
	pLevel := int(C.sp_read_thermal_pressure())
	pState := "nominal"
	switch pLevel {
	case 0:
		pState = "nominal"
	case 1:
		pState = "fair"
	case 2:
		pState = "serious"
	default:
		if pLevel >= 3 {
			pState = "critical"
		}
	}
	snap.Thermal = ThermalSnapshot{
		PressureState: pState,
	}
	var hidC C.sp_hid_temps_t
	if C.sp_read_hid_temps(&hidC) == 0 && hidC.available != 0 {
		snap.Thermal.Available = true
		snap.Thermal.CPUTempC = round1(float64(hidC.cpuTempC))
		snap.Thermal.GPUTempC = round1(float64(hidC.gpuTempC))
		snap.Thermal.SoCTempC = round1(float64(hidC.socTempC))
		snap.Thermal.SSDTempC = round1(float64(hidC.ssdTempC))
	}

	// Persist counters for next delta
	c.mu.Lock()
	c.lastAt = now
	if len(curCores) > 0 {
		c.lastCores = curCores
	}
	if len(snap.CPU.Cores) > 0 {
		c.lastCPU = snap.CPU
	}
	c.lastNet = nextNet
	if curDisk != nil {
		c.lastDisk = curDisk
	}
	if curPage != nil {
		c.lastPage = curPage
	}
	c.mu.Unlock()

	// 9. Top Processes (only when requested, i.e., user is on Performance Monitor tab)
	if includeProcesses {
		totalCnt, procs := readDarwinProcesses(ctx, snap.Memory.TotalBytes)
		snap.System.ProcessCount = totalCnt
		snap.Processes = procs
	}

	return snap, nil
}
