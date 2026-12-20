//go:build windows

package localmon

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	modNtdll    = windows.NewLazySystemDLL("ntdll.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modPsapi    = windows.NewLazySystemDLL("psapi.dll")
	modIphlpapi = windows.NewLazySystemDLL("iphlpapi.dll")

	procNtQuerySystemInformation = modNtdll.NewProc("NtQuerySystemInformation")
	procGetSystemTimes           = modKernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx     = modKernel32.NewProc("GlobalMemoryStatusEx")
	procGetTickCount64           = modKernel32.NewProc("GetTickCount64")
	procGetSystemPowerStatus     = modKernel32.NewProc("GetSystemPowerStatus")
	procGetLogicalDrives         = modKernel32.NewProc("GetLogicalDrives")
	procGetDriveTypeW            = modKernel32.NewProc("GetDriveTypeW")
	procGetDiskFreeSpaceExW      = modKernel32.NewProc("GetDiskFreeSpaceExW")
	procGetVolumeInformationW    = modKernel32.NewProc("GetVolumeInformationW")
	procGetPerformanceInfo       = modPsapi.NewProc("GetPerformanceInfo")
	procGetProcessMemoryInfo     = modPsapi.NewProc("GetProcessMemoryInfo")
	procGetIfTable2              = modIphlpapi.NewProc("GetIfTable2")
	procFreeMibTable             = modIphlpapi.NewProc("FreeMibTable")
)

const (
	systemProcessorPerformanceInformationClass = 8
	ioctlDiskPerformance                       = 0x00070020
	driveRemovable                             = 2
	driveFixed                                 = 3
	ifOperStatusUp                             = 1
	ifTypeSoftwareLoopback                     = 24
	ifTypeTunnel                               = 131
	ifTypePropVirtual                          = 53
	ifTypeEthernetCsmacd                       = 6
	ifTypeIEEE80211                            = 71
)

type systemProcessorPerformanceInfo struct {
	IdleTime       int64
	KernelTime     int64 // Includes IdleTime on Windows
	UserTime       int64
	DpcTime        int64
	InterruptTime  int64
	InterruptCount uint32
	_              uint32
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type performanceInformation struct {
	Cb                uint32
	CommitTotal       uintptr
	CommitLimit       uintptr
	CommitPeak        uintptr
	PhysicalTotal     uintptr
	PhysicalAvailable uintptr
	SystemCache       uintptr
	KernelTotal       uintptr
	KernelPaged       uintptr
	KernelNonpaged    uintptr
	PageSize          uintptr
	HandleCount       uint32
	ProcessCount      uint32
	ThreadCount       uint32
}

type processMemoryCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

type diskPerformance struct {
	BytesRead           int64
	BytesWritten        int64
	ReadTime            int64
	WriteTime           int64
	IdleTime            int64
	ReadCount           uint32
	WriteCount          uint32
	QueueDepth          uint32
	SplitCount          uint32
	QueryTime           int64
	StorageDeviceNumber uint32
	StorageManagerName  [8]uint16
	_                   uint32
}

// mibIfRow2 matches Win32 MIB_IF_ROW2 (1352 bytes on amd64/arm64).
type mibIfRow2 struct {
	InterfaceLuid               uint64
	InterfaceIndex              uint32
	InterfaceGuid               [16]byte
	Alias                       [257]uint16
	Description                 [257]uint16
	PhysicalAddressLength       uint32
	PhysicalAddress             [32]byte
	PermanentPhysicalAddress    [32]byte
	Mtu                         uint32
	Type                        uint32
	TunnelType                  uint32
	MediaType                   uint32
	PhysicalMediumType          uint32
	AccessType                  uint32
	DirectionType               uint32
	InterfaceAndOperStatusFlags byte
	OperStatus                  uint32
	AdminStatus                 uint32
	MediaConnectState           uint32
	NetworkGuid                 [16]byte
	ConnectionType              uint32
	TransmitLinkSpeed           uint64
	ReceiveLinkSpeed            uint64
	InOctets                    uint64
	InUcastPkts                 uint64
	InNUcastPkts                uint64
	InDiscards                  uint64
	InErrors                    uint64
	InUnknownProtos             uint64
	InUcastOctets               uint64
	InMulticastOctets           uint64
	InBroadcastOctets           uint64
	OutOctets                   uint64
	OutUcastPkts                uint64
	OutNUcastPkts               uint64
	OutDiscards                 uint64
	OutErrors                   uint64
	OutUcastOctets              uint64
	OutMulticastOctets          uint64
	OutBroadcastOctets          uint64
	OutQLen                     uint64
}

type mibIfTable2 struct {
	NumEntries uint32
	_          uint32
	Table      [1]mibIfRow2
}

// Compile-time verification of Win32 ABI struct sizes and offsets.
var (
	_ [48]byte   = [unsafe.Sizeof(systemProcessorPerformanceInfo{})]byte{}
	_ [64]byte   = [unsafe.Sizeof(memoryStatusEx{})]byte{}
	_ [12]byte   = [unsafe.Sizeof(systemPowerStatus{})]byte{}
	_ [88]byte   = [unsafe.Sizeof(diskPerformance{})]byte{}
	_ [1352]byte = [unsafe.Sizeof(mibIfRow2{})]byte{}
	_ [1208]byte = [unsafe.Offsetof(mibIfRow2{}.InOctets)]byte{}
	_ [1280]byte = [unsafe.Offsetof(mibIfRow2{}.OutOctets)]byte{}
	_ [8]byte    = [unsafe.Offsetof(mibIfTable2{}.Table)]byte{}
)

func (c *Collector) loadStaticWindows() {
	if c.staticLoaded {
		return
	}
	c.staticLoaded = true
	c.cachedCores = runtime.NumCPU()
	c.cachedChip = readWindowsCPUName()
	if c.cachedChip == "" {
		c.cachedChip = "Windows " + runtime.GOARCH
	}
	c.cachedOS = readWindowsOSName()
	if c.cachedOS == "" {
		c.cachedOS = "Windows"
	}
}

func readWindowsCPUName() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	name, _, err := k.GetStringValue("ProcessorNameString")
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(name), " ")
}

func readWindowsOSName() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "Windows"
	}
	defer k.Close()
	prod, _, _ := k.GetStringValue("ProductName")
	disp, _, _ := k.GetStringValue("DisplayVersion")
	buildStr, _, _ := k.GetStringValue("CurrentBuildNumber")
	if build, err := strconv.Atoi(strings.TrimSpace(buildStr)); err == nil && build >= 22000 {
		prod = strings.Replace(prod, "Windows 10", "Windows 11", 1)
	}
	prod = strings.TrimSpace(prod)
	if prod == "" {
		prod = "Windows"
	}
	if disp = strings.TrimSpace(disp); disp != "" {
		return prod + " " + disp
	}
	return prod
}

func readWindowsUptimeSeconds() int64 {
	r1, _, _ := procGetTickCount64.Call()
	return int64(uint64(r1) / 1000)
}

func readWindowsCoreTicks() []rawCoreTicks {
	numCPU := runtime.NumCPU()
	if numCPU <= 0 {
		numCPU = 1
	}
	buf := make([]systemProcessorPerformanceInfo, numCPU)
	var retLen uint32
	status, _, _ := procNtQuerySystemInformation.Call(
		uintptr(systemProcessorPerformanceInformationClass),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf))*unsafe.Sizeof(buf[0]),
		uintptr(unsafe.Pointer(&retLen)),
	)
	if status == 0 && retLen >= uint32(unsafe.Sizeof(buf[0])) {
		count := int(retLen / uint32(unsafe.Sizeof(buf[0])))
		if count > len(buf) {
			count = len(buf)
		}
		out := make([]rawCoreTicks, count)
		for i := 0; i < count; i++ {
			idle := buf[i].IdleTime
			if idle < 0 {
				idle = 0
			}
			sys := buf[i].KernelTime - buf[i].IdleTime
			if sys < 0 {
				sys = 0
			}
			user := buf[i].UserTime
			if user < 0 {
				user = 0
			}
			out[i] = rawCoreTicks{
				user: uint64(user),
				sys:  uint64(sys),
				idle: uint64(idle),
			}
		}
		return out
	}

	// Fallback: aggregate GetSystemTimes as a single logical bucket
	var idleFT, kernelFT, userFT windows.Filetime
	r1, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idleFT)),
		uintptr(unsafe.Pointer(&kernelFT)),
		uintptr(unsafe.Pointer(&userFT)),
	)
	if r1 == 0 {
		return nil
	}
	idle := filetimeToUint64(idleFT)
	kernel := filetimeToUint64(kernelFT)
	user := filetimeToUint64(userFT)
	var sys uint64
	if kernel > idle {
		sys = kernel - idle
	}
	return []rawCoreTicks{{user: user, sys: sys, idle: idle}}
}

func filetimeToUint64(ft windows.Filetime) uint64 {
	return (uint64(ft.HighDateTime) << 32) | uint64(ft.LowDateTime)
}

func readWindowsMemory() (MemorySnapshot, int) {
	mem := MemorySnapshot{PressureLevel: "normal"}
	procCount := 0

	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	r1, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms)))
	if r1 != 0 && ms.TotalPhys > 0 {
		mem.TotalBytes = ms.TotalPhys
		mem.FreeBytes = ms.AvailPhys
		if ms.TotalPhys >= ms.AvailPhys {
			mem.UsedBytes = ms.TotalPhys - ms.AvailPhys
		}
		mem.UsedPct = round1(float64(mem.UsedBytes) * 100.0 / float64(ms.TotalPhys))
		if ms.TotalPageFile > ms.TotalPhys {
			mem.SwapTotalBytes = ms.TotalPageFile - ms.TotalPhys
			commitUsed := uint64(0)
			if ms.TotalPageFile >= ms.AvailPageFile {
				commitUsed = ms.TotalPageFile - ms.AvailPageFile
			}
			if commitUsed > mem.UsedBytes {
				mem.SwapUsedBytes = commitUsed - mem.UsedBytes
				if mem.SwapUsedBytes > mem.SwapTotalBytes {
					mem.SwapUsedBytes = mem.SwapTotalBytes
				}
			}
			if mem.SwapTotalBytes >= mem.SwapUsedBytes {
				mem.SwapFreeBytes = mem.SwapTotalBytes - mem.SwapUsedBytes
			}
		}
	}

	var pi performanceInformation
	pi.Cb = uint32(unsafe.Sizeof(pi))
	if r2, _, _ := procGetPerformanceInfo.Call(uintptr(unsafe.Pointer(&pi)), uintptr(pi.Cb)); r2 != 0 && pi.PageSize > 0 {
		ps := uint64(pi.PageSize)
		mem.CachedBytes = uint64(pi.SystemCache) * ps
		mem.WiredBytes = uint64(pi.KernelNonpaged) * ps
		mem.CompressedBytes = uint64(pi.KernelPaged) * ps
		procCount = int(pi.ProcessCount)
	}

	// App memory = used minus non-paged kernel pool (clamped >= 0)
	if mem.UsedBytes > mem.WiredBytes {
		mem.AppBytes = mem.UsedBytes - mem.WiredBytes
	}

	swapPct := 0.0
	if mem.SwapTotalBytes > 0 {
		swapPct = float64(mem.SwapUsedBytes) * 100.0 / float64(mem.SwapTotalBytes)
	}
	if mem.UsedPct >= 90 || swapPct >= 85 {
		mem.PressureLevel = "critical"
	} else if mem.UsedPct >= 75 || swapPct >= 65 {
		mem.PressureLevel = "warn"
	}
	return mem, procCount
}

func readWindowsNetwork(prev map[string]rawNetCounters, dt float64) (NetworkSnapshot, map[string]rawNetCounters) {
	snap := NetworkSnapshot{Interfaces: []NetInterfaceStat{}}
	next := make(map[string]rawNetCounters)

	ipByIndex := map[int]string{}
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			addrs, _ := iface.Addrs()
			for _, a := range addrs {
				if ipn, ok := a.(*net.IPNet); ok {
					if v4 := ipn.IP.To4(); v4 != nil && !v4.IsLoopback() {
						ipByIndex[iface.Index] = v4.String()
						break
					}
				}
			}
		}
	}

	var tablePtr *mibIfTable2
	r1, _, _ := procGetIfTable2.Call(uintptr(unsafe.Pointer(&tablePtr)))
	if r1 != 0 || tablePtr == nil {
		return snap, next
	}
	defer procFreeMibTable.Call(uintptr(unsafe.Pointer(tablePtr)))

	count := int(tablePtr.NumEntries)
	if count <= 0 || count > 4096 {
		return snap, next
	}
	rows := unsafe.Slice(&tablePtr.Table[0], count)

	for i := range rows {
		row := &rows[i]
		if row.Type == ifTypeSoftwareLoopback {
			continue
		}
		// Skip miniport/filter pseudo-adapters (Bit 0 of InterfaceAndOperStatusFlags is HardwareInterface;
		// Bit 1 is FilterInterface). Keep physical hardware + active VPN/TUN interfaces.
		isFilter := (row.InterfaceAndOperStatusFlags & 0x02) != 0
		if isFilter {
			continue
		}
		alias := strings.TrimSpace(windows.UTF16ToString(row.Alias[:]))
		desc := strings.TrimSpace(windows.UTF16ToString(row.Description[:]))
		name := alias
		if name == "" {
			name = desc
		}
		if name == "" {
			continue
		}

		ipv4 := ipByIndex[int(row.InterfaceIndex)]
		up := row.OperStatus == ifOperStatusUp
		rx := row.InOctets
		tx := row.OutOctets

		// Filter out dormant virtual adapters with no IP and zero traffic
		if !up && ipv4 == "" && rx == 0 && tx == 0 {
			continue
		}
		lowDesc := strings.ToLower(desc + " " + alias)
		kind := "physical"
		if row.Type == ifTypeTunnel || row.Type == ifTypePropVirtual ||
			strings.Contains(lowDesc, "tun") || strings.Contains(lowDesc, "tap") ||
			strings.Contains(lowDesc, "wintun") || strings.Contains(lowDesc, "wireguard") ||
			strings.Contains(lowDesc, "tailscale") || strings.Contains(lowDesc, "vpn") ||
			strings.Contains(lowDesc, "clash") || strings.Contains(lowDesc, "sing-box") ||
			strings.Contains(lowDesc, "hyper-v") || strings.Contains(lowDesc, "wsl") {
			kind = "tun"
		} else if row.Type != ifTypeEthernetCsmacd && row.Type != ifTypeIEEE80211 {
			// Skip non-ethernet/non-wifi/non-tun system pseudo interfaces without IP
			if ipv4 == "" {
				continue
			}
			kind = "other"
		}

		key := fmt.Sprintf("%d:%s", row.InterfaceIndex, name)
		next[key] = rawNetCounters{rx: rx, tx: tx}

		var rxRate, txRate float64
		if dt > 0 {
			if p, ok := prev[key]; ok {
				if rx >= p.rx {
					rxRate = float64(rx-p.rx) / dt
				}
				if tx >= p.tx {
					txRate = float64(tx-p.tx) / dt
				}
			}
		}

		stat := NetInterfaceStat{
			Name:       name,
			Kind:       kind,
			IPv4:       ipv4,
			RxBytesSec: round1(rxRate),
			TxBytesSec: round1(txRate),
			TotalRx:    rx,
			TotalTx:    tx,
			Up:         up,
		}
		snap.Interfaces = append(snap.Interfaces, stat)
		// Avoid double-counting TUN overlays in aggregate throughput (same as darwin.go)
		if kind == "physical" {
			snap.RxBytesSec += rxRate
			snap.TxBytesSec += txRate
			snap.TotalRx += rx
			snap.TotalTx += tx
		}
	}

	// If no physical interface was detected (e.g. VM with virtual NIC classified as tun), sum all
	if snap.TotalRx == 0 && snap.TotalTx == 0 {
		for _, s := range snap.Interfaces {
			snap.RxBytesSec += s.RxBytesSec
			snap.TxBytesSec += s.TxBytesSec
			snap.TotalRx += s.TotalRx
			snap.TotalTx += s.TotalTx
		}
	}
	snap.RxBytesSec = round1(snap.RxBytesSec)
	snap.TxBytesSec = round1(snap.TxBytesSec)

	sort.Slice(snap.Interfaces, func(i, j int) bool {
		if snap.Interfaces[i].Up != snap.Interfaces[j].Up {
			return snap.Interfaces[i].Up
		}
		ti := snap.Interfaces[i].RxBytesSec + snap.Interfaces[i].TxBytesSec
		tj := snap.Interfaces[j].RxBytesSec + snap.Interfaces[j].TxBytesSec
		if ti != tj {
			return ti > tj
		}
		return (snap.Interfaces[i].TotalRx + snap.Interfaces[i].TotalTx) > (snap.Interfaces[j].TotalRx + snap.Interfaces[j].TotalTx)
	})
	return snap, next
}

func readWindowsVolumes() []DiskVolume {
	vols := []DiskVolume{}
	mask, _, _ := procGetLogicalDrives.Call()
	if mask == 0 {
		return vols
	}
	sysDrive := strings.ToUpper(strings.TrimSpace(os.Getenv("SystemDrive")))
	if sysDrive == "" {
		sysDrive = "C:"
	}

	for i := 0; i < 26; i++ {
		if (mask & (1 << uint(i))) == 0 {
			continue
		}
		letter := string(rune('A' + i))
		root := letter + `:\`
		rootPtr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dtype, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(rootPtr)))
		if dtype != driveFixed && dtype != driveRemovable {
			continue
		}

		var freeAvail, totalBytes, totalFree uint64
		r1, _, _ := procGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(rootPtr)),
			uintptr(unsafe.Pointer(&freeAvail)),
			uintptr(unsafe.Pointer(&totalBytes)),
			uintptr(unsafe.Pointer(&totalFree)),
		)
		if r1 == 0 || totalBytes == 0 {
			continue
		}

		var volNameBuf [256]uint16
		var fsNameBuf [64]uint16
		procGetVolumeInformationW.Call(
			uintptr(unsafe.Pointer(rootPtr)),
			uintptr(unsafe.Pointer(&volNameBuf[0])),
			uintptr(len(volNameBuf)),
			0, 0, 0,
			uintptr(unsafe.Pointer(&fsNameBuf[0])),
			uintptr(len(fsNameBuf)),
		)
		label := strings.TrimSpace(windows.UTF16ToString(volNameBuf[:]))
		fsType := strings.TrimSpace(windows.UTF16ToString(fsNameBuf[:]))
		if fsType == "" {
			fsType = "NTFS"
		}
		displayName := letter + ":"
		if label != "" {
			displayName = fmt.Sprintf("%s (%s:)", label, letter)
		}

		used := uint64(0)
		if totalBytes >= freeAvail {
			used = totalBytes - freeAvail
		}
		vols = append(vols, DiskVolume{
			MountPoint: letter + ":",
			Name:       displayName,
			FSType:     fsType,
			TotalBytes: totalBytes,
			UsedBytes:  used,
			AvailBytes: freeAvail,
			UsedPct:    round1(float64(used) * 100.0 / float64(totalBytes)),
			IsPrimary:  strings.EqualFold(letter+":", sysDrive),
		})
	}
	return vols
}

func readWindowsDiskIO() *rawDiskIO {
	var total rawDiskIO
	found := false
	for idx := 0; idx < 16; idx++ {
		path := fmt.Sprintf(`\\.\PhysicalDrive%d`, idx)
		pPtr, err := windows.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		// DesiredAccess = 0 queries device metadata/counters without requiring Administrator privileges.
		h, err := windows.CreateFile(
			pPtr,
			0,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
			nil,
			windows.OPEN_EXISTING,
			0,
			0,
		)
		if err != nil || h == windows.InvalidHandle {
			continue
		}
		var dp diskPerformance
		var ret uint32
		err = windows.DeviceIoControl(
			h,
			ioctlDiskPerformance,
			nil,
			0,
			(*byte)(unsafe.Pointer(&dp)),
			uint32(unsafe.Sizeof(dp)),
			&ret,
			nil,
		)
		_ = windows.CloseHandle(h)
		if err != nil {
			continue
		}
		found = true
		if dp.BytesRead > 0 {
			total.readBytes += uint64(dp.BytesRead)
		}
		if dp.BytesWritten > 0 {
			total.writeBytes += uint64(dp.BytesWritten)
		}
		total.readOps += uint64(dp.ReadCount)
		total.writeOps += uint64(dp.WriteCount)
	}
	if !found {
		return nil
	}
	return &total
}

func readWindowsBattery() BatterySnapshot {
	var sps systemPowerStatus
	r1, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&sps)))
	if r1 == 0 {
		return BatterySnapshot{TimeRemainMin: -1}
	}
	// Bit 7 (128) = no system battery; 255 = unknown status
	if sps.BatteryFlag == 255 || (sps.BatteryFlag&128) != 0 || sps.BatteryLifePercent > 100 {
		return BatterySnapshot{TimeRemainMin: -1}
	}
	remainMin := -1
	if sps.BatteryLifeTime != 0xFFFFFFFF && sps.BatteryLifeTime > 0 {
		remainMin = int(sps.BatteryLifeTime / 60)
	}
	return BatterySnapshot{
		Present:       true,
		Percent:       int(sps.BatteryLifePercent),
		IsCharging:    (sps.BatteryFlag & 8) != 0,
		ExternalPower: sps.ACLineStatus == 1,
		TimeRemainMin: remainMin,
	}
}

func (c *Collector) readWindowsNVIDIA(ctx context.Context) (GPUSnapshot, ThermalSnapshot) {
	thermal := ThermalSnapshot{PressureState: "nominal"}
	if !c.nvidiaSMILooked {
		c.nvidiaSMILooked = true
		if p, err := exec.LookPath("nvidia-smi"); err == nil {
			c.nvidiaSMIPath = p
		} else {
			// Common NVIDIA driver location on Windows even if not in PATH
			cand := `C:\Windows\System32\nvidia-smi.exe`
			if _, err := os.Stat(cand); err == nil {
				c.nvidiaSMIPath = cand
			}
		}
	}
	if c.nvidiaSMIPath == "" {
		return GPUSnapshot{}, thermal
	}

	gctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(
		gctx,
		c.nvidiaSMIPath,
		"--query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu",
		"--format=csv,noheader,nounits",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	out, err := cmd.Output()
	if err != nil {
		return GPUSnapshot{}, thermal
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.Split(line, ",")
		if len(parts) < 5 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		util, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		memUsedMB, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
		memTotalMB, _ := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
		tempC, _ := strconv.ParseFloat(strings.TrimSpace(parts[4]), 64)

		gpu := GPUSnapshot{
			Available:     true,
			Name:          name,
			DeviceUtilPct: round1(util),
			InUseMemBytes: uint64(memUsedMB * 1024 * 1024),
			AllocMemBytes: uint64(memTotalMB * 1024 * 1024),
		}
		if tempC > 0 {
			thermal.Available = true
			thermal.GPUTempC = round1(tempC)
			switch {
			case tempC >= 85:
				thermal.PressureState = "critical"
			case tempC >= 75:
				thermal.PressureState = "serious"
			case tempC >= 65:
				thermal.PressureState = "fair"
			}
		}
		return gpu, thermal
	}
	return GPUSnapshot{}, thermal
}

func (c *Collector) readWindowsProcesses(memTotalBytes uint64, now time.Time, topLimit int) (int, []ProcessInfo) {
	snapHandle, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, []ProcessInfo{}
	}
	defer windows.CloseHandle(snapHandle)

	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snapHandle, &pe); err != nil {
		return 0, []ProcessInfo{}
	}

	dtTicks := 0.0
	if !c.lastProcAt.IsZero() {
		if el := now.Sub(c.lastProcAt); el > 50*time.Millisecond {
			// 100ns units elapsed on wall clock
			dtTicks = float64(el.Nanoseconds()) / 100.0
		}
	}

	nextProcCPU := make(map[uint32]rawProcCPU, 256)
	all := make([]ProcessInfo, 0, 256)
	var pathBuf [windows.MAX_PATH]uint16

	for {
		pid := pe.ProcessID
		if pid > 0 {
			name := windows.UTF16ToString(pe.ExeFile[:])
			cmdLine := name
			var memBytes uint64
			var cpuPct float64

			h, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
			if openErr == nil && h != 0 {
				var pmc processMemoryCounters
				pmc.Cb = uint32(unsafe.Sizeof(pmc))
				if r1, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.Cb)); r1 != 0 {
					memBytes = uint64(pmc.WorkingSetSize)
				}

				var cTime, eTime, kTime, uTime windows.Filetime
				if err := windows.GetProcessTimes(h, &cTime, &eTime, &kTime, &uTime); err == nil {
					ct := int64(filetimeToUint64(cTime))
					ticks := filetimeToUint64(kTime) + filetimeToUint64(uTime)
					nextProcCPU[pid] = rawProcCPU{createTime: ct, cpuTicks: ticks}
					if dtTicks > 0 {
						if prev, ok := c.lastProcCPU[pid]; ok && prev.createTime == ct && ticks >= prev.cpuTicks {
							cpuPct = float64(ticks-prev.cpuTicks) * 100.0 / dtTicks
							maxPct := float64(runtime.NumCPU()) * 100.0
							if cpuPct > maxPct {
								cpuPct = maxPct
							}
						}
					}
				}

				bufLen := uint32(len(pathBuf))
				if err := windows.QueryFullProcessImageName(h, 0, &pathBuf[0], &bufLen); err == nil && bufLen > 0 {
					cmdLine = windows.UTF16ToString(pathBuf[:bufLen])
				}
				_ = windows.CloseHandle(h)
			}

			memPct := 0.0
			if memTotalBytes > 0 && memBytes > 0 {
				memPct = float64(memBytes) * 100.0 / float64(memTotalBytes)
			}
			all = append(all, ProcessInfo{
				PID:      int(pid),
				PPID:     int(pe.ParentProcessID),
				Name:     name,
				Command:  cmdLine,
				CPUPct:   round1(cpuPct),
				MemBytes: memBytes,
				MemPct:   round1(memPct),
				Category: classifyProcess(name, cmdLine),
			})
		}
		if err := windows.Process32Next(snapHandle, &pe); err != nil {
			break
		}
	}

	c.lastProcAt = now
	c.lastProcCPU = nextProcCPU
	return len(all), mergeTopProcesses(all, topLimit)
}

func (c *Collector) collectPlatform(ctx context.Context, includeProcesses bool) (Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.loadStaticWindows()
	now := time.Now()
	dt := 0.0
	if !c.lastAt.IsZero() {
		dt = now.Sub(c.lastAt).Seconds()
	}

	// 1. CPU per-core ticks (on very first call, take a short 120ms delta for real initial reading)
	curCores := readWindowsCoreTicks()
	if len(c.lastCores) == 0 && len(curCores) > 0 {
		c.lastCores = curCores
		c.lastAt = now
		select {
		case <-time.After(120 * time.Millisecond):
		case <-ctx.Done():
		}
		now = time.Now()
		dt = now.Sub(c.lastAt).Seconds()
		curCores = readWindowsCoreTicks()
	}

	var cpuSnap CPUSnapshot
	if len(curCores) > 0 && len(c.lastCores) > 0 && dt >= 0.05 {
		cpuSnap = computeCoreUsage(c.lastCores, curCores, 0, 0)
		c.lastCores = curCores
		c.lastCPU = cpuSnap
	} else if len(c.lastCPU.Cores) > 0 {
		cpuSnap = c.lastCPU
	} else {
		cpuSnap = CPUSnapshot{IdlePct: 100, Cores: []CoreUsage{}}
	}
	if cpuSnap.Cores == nil {
		cpuSnap.Cores = []CoreUsage{}
	}

	// 2. Memory & pagefile
	memSnap, procCount := readWindowsMemory()

	// 3. Network interfaces & throughput
	netSnap, nextNet := readWindowsNetwork(c.lastNet, dt)
	c.lastNet = nextNet

	// 4. Disk volumes & physical drive I/O
	diskSnap := DiskSnapshot{
		Volumes: readWindowsVolumes(),
	}
	if curDisk := readWindowsDiskIO(); curDisk != nil {
		diskSnap.TotalRead = curDisk.readBytes
		diskSnap.TotalWrite = curDisk.writeBytes
		if c.lastDisk != nil && dt > 0 {
			if curDisk.readBytes >= c.lastDisk.readBytes {
				diskSnap.ReadBytesSec = round1(float64(curDisk.readBytes-c.lastDisk.readBytes) / dt)
			}
			if curDisk.writeBytes >= c.lastDisk.writeBytes {
				diskSnap.WriteBytesSec = round1(float64(curDisk.writeBytes-c.lastDisk.writeBytes) / dt)
			}
			if curDisk.readOps >= c.lastDisk.readOps {
				diskSnap.ReadOpsSec = round1(float64(curDisk.readOps-c.lastDisk.readOps) / dt)
			}
			if curDisk.writeOps >= c.lastDisk.writeOps {
				diskSnap.WriteOpsSec = round1(float64(curDisk.writeOps-c.lastDisk.writeOps) / dt)
			}
		}
		c.lastDisk = curDisk
	}

	// 5. Battery & NVIDIA GPU/Thermal
	battSnap := readWindowsBattery()
	gpuSnap, thermSnap := c.readWindowsNVIDIA(ctx)

	// 6. Active Processes (optional)
	procs := []ProcessInfo{}
	if includeProcesses {
		var pCount int
		pCount, procs = c.readWindowsProcesses(memSnap.TotalBytes, now, 40)
		if pCount > 0 {
			procCount = pCount
		}
	}

	c.lastAt = now
	hostname, _ := os.Hostname()

	return Snapshot{
		TimestampMs: now.UnixMilli(),
		System: SystemInfo{
			Hostname:      hostname,
			OSName:        c.cachedOS,
			Arch:          runtime.GOARCH,
			ChipModel:     c.cachedChip,
			LogicalCores:  c.cachedCores,
			UptimeSeconds: readWindowsUptimeSeconds(),
			ProcessCount:  procCount,
		},
		CPU:       cpuSnap,
		Memory:    memSnap,
		GPU:       gpuSnap,
		Network:   netSnap,
		Disk:      diskSnap,
		Battery:   battSnap,
		Thermal:   thermSnap,
		Processes: procs,
	}, nil
}
