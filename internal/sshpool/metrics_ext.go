package sshpool

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// netSample is a cumulative byte counter snapshot used to compute speeds.
type netSample struct {
	rx, tx uint64
	at     time.Time
}

// vnstatCache keeps the last vnstat month reading; vnstat updates slowly, so it
// is read at most every vnstatTTL per connection.
type vnstatCache struct {
	rx, tx uint64
	month  string
	ok     bool
	at     time.Time
}

const vnstatTTL = 10 * time.Minute

// isVirtualNetIface skips loopback and container/VPN interfaces so the speed
// reflects real uplink traffic.
func isVirtualNetIface(name string) bool {
	if name == "lo" || name == "lo0" {
		return true
	}
	for _, p := range []string{"docker", "veth", "br-", "virbr", "cni", "flannel", "cali", "kube", "tun", "tap", "wg", "tailscale", "zt", "gif", "stf", "utun", "awdl", "llw", "bridge", "anpi", "ap1"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// parseProcNetDev sums rx/tx bytes over physical interfaces in /proc/net/dev.
func parseProcNetDev(out string) (rx, tx uint64, ok bool) {
	for _, line := range strings.Split(out, "\n") {
		name, rest, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" || strings.Contains(name, "|") || isVirtualNetIface(name) {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 9 {
			continue
		}
		r, e1 := strconv.ParseUint(f[0], 10, 64)
		t, e2 := strconv.ParseUint(f[8], 10, 64)
		if e1 != nil || e2 != nil {
			continue
		}
		rx += r
		tx += t
		ok = true
	}
	return rx, tx, ok
}

// parseNetstatIbn sums Ibytes/Obytes from macOS `netstat -ibn` (one <Link#> row
// per interface).
func parseNetstatIbn(out string) (rx, tx uint64, ok bool) {
	lines := strings.Split(out, "\n")
	ib, ob := -1, -1
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if f[0] == "Name" {
			for i, h := range f {
				switch h {
				case "Ibytes":
					ib = i
				case "Obytes":
					ob = i
				}
			}
			continue
		}
		if ib < 0 || ob < 0 || len(f) <= ob || !strings.HasPrefix(f[2], "<Link#") {
			continue
		}
		name := strings.TrimSuffix(f[0], "*")
		if isVirtualNetIface(name) {
			continue
		}
		// Rows without an address column shift left by one.
		bi, bo := ib, ob
		if len(f) == ob {
			bi, bo = ib-1, ob-1
		}
		r, e1 := strconv.ParseUint(f[bi], 10, 64)
		t, e2 := strconv.ParseUint(f[bo], 10, 64)
		if e1 != nil || e2 != nil {
			continue
		}
		rx += r
		tx += t
		ok = true
	}
	return rx, tx, ok
}

// netRate turns two samples into bytes per second (0 on counter reset).
func netRate(prev, cur netSample) (int64, int64) {
	dt := cur.at.Sub(prev.at).Seconds()
	if dt <= 0.05 || cur.rx < prev.rx || cur.tx < prev.tx {
		return 0, 0
	}
	return int64(float64(cur.rx-prev.rx) / dt), int64(float64(cur.tx-prev.tx) / dt)
}

// parseLoadavg reads "0.12 0.08 0.05 ..." (/proc/loadavg) or "{ 0.12 0.08 0.05 }"
// (macOS sysctl vm.loadavg).
func parseLoadavg(out string) ([3]float64, bool) {
	var res [3]float64
	f := strings.Fields(strings.NewReplacer("{", " ", "}", " ", ",", ".").Replace(out))
	if len(f) < 3 {
		return res, false
	}
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseFloat(f[i], 64)
		if err != nil {
			return res, false
		}
		res[i] = v
	}
	return res, true
}

// parseUptime reads /proc/uptime ("12345.67 ...") as seconds.
func parseUptime(out string) int64 {
	f := strings.Fields(out)
	if len(f) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return 0
	}
	return int64(v)
}

var reBoottime = regexp.MustCompile(`sec\s*=\s*(\d+)`)

// parseBoottime reads macOS `sysctl -n kern.boottime` and returns uptime seconds.
func parseBoottime(out string, now time.Time) int64 {
	m := reBoottime.FindStringSubmatch(out)
	if len(m) != 2 {
		return 0
	}
	sec, _ := strconv.ParseInt(m[1], 10, 64)
	if sec <= 0 || sec > now.Unix() {
		return 0
	}
	return now.Unix() - sec
}

// parseVnstatJSON reads the current month's rx/tx bytes from `vnstat --json m`.
// vnstat 2.x (jsonversion 2) reports bytes; 1.x (jsonversion 1) reports KiB.
// Traffic of all interfaces in the output is summed.
func parseVnstatJSON(out string) (rx, tx uint64, month string, ok bool) {
	start := strings.IndexByte(out, '{')
	if start < 0 {
		return 0, 0, "", false
	}
	var doc struct {
		JSONVersion string `json:"jsonversion"`
		Interfaces  []struct {
			Name    string `json:"name"`
			ID      string `json:"id"`
			Traffic struct {
				Month  []vnMonth `json:"month"`
				Months []vnMonth `json:"months"`
			} `json:"traffic"`
		} `json:"interfaces"`
	}
	if json.Unmarshal([]byte(out[start:]), &doc) != nil {
		return 0, 0, "", false
	}
	mul := uint64(1)
	if doc.JSONVersion == "1" {
		mul = 1024
	}
	for _, ifc := range doc.Interfaces {
		name := ifc.Name
		if name == "" {
			name = ifc.ID
		}
		if isVirtualNetIface(name) {
			continue
		}
		list := ifc.Traffic.Month
		if len(list) == 0 {
			list = ifc.Traffic.Months
		}
		if len(list) == 0 {
			continue
		}
		// The newest month is the one with the largest year/month.
		best := list[0]
		for _, m := range list[1:] {
			if m.Date.Year > best.Date.Year || (m.Date.Year == best.Date.Year && m.Date.Month > best.Date.Month) {
				best = m
			}
		}
		rx += best.Rx * mul
		tx += best.Tx * mul
		month = strconv.Itoa(best.Date.Year) + "-" + leftPad2(best.Date.Month)
		ok = true
	}
	return rx, tx, month, ok
}

type vnMonth struct {
	Date struct {
		Year  int `json:"year"`
		Month int `json:"month"`
	} `json:"date"`
	Rx uint64 `json:"rx"`
	Tx uint64 `json:"tx"`
}

func leftPad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// parseDarwinMem computes used/total bytes from `sysctl -n hw.memsize` and
// `vm_stat`. "Used" follows Activity Monitor: active + wired + compressed pages.
func parseDarwinMem(memsize, vmstat string) (used, total uint64, ok bool) {
	total, err := strconv.ParseUint(strings.TrimSpace(memsize), 10, 64)
	if err != nil || total == 0 {
		return 0, 0, false
	}
	page := uint64(4096)
	if m := regexp.MustCompile(`page size of (\d+) bytes`).FindStringSubmatch(vmstat); len(m) == 2 {
		page, _ = strconv.ParseUint(m[1], 10, 64)
	}
	pages := map[string]uint64{}
	for _, line := range strings.Split(vmstat, "\n") {
		k, v, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), "."), 10, 64)
		if err == nil {
			pages[strings.TrimSpace(k)] = n
		}
	}
	usedPages := pages["Pages active"] + pages["Pages wired down"] + pages["Pages occupied by compressor"]
	if usedPages == 0 {
		return 0, total, false
	}
	used = usedPages * page
	if used > total {
		used = total
	}
	return used, total, true
}

// parseDarwinCPU reads the summed %cpu of all processes (ps -A -o %cpu) and the
// core count, and returns a 0-100 machine-wide percentage.
func parseDarwinCPU(psOut, ncpu string) (int, bool) {
	cores, err := strconv.Atoi(strings.TrimSpace(ncpu))
	if err != nil || cores <= 0 {
		return 0, false
	}
	var sum float64
	n := 0
	for _, line := range strings.Split(psOut, "\n") {
		// Some locales print "2,4"; accept both separators.
		v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(line), ",", "."), 64)
		if err == nil {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	pct := int(sum/float64(cores) + 0.5)
	if pct > 100 {
		pct = 100
	}
	if pct < 0 {
		pct = 0
	}
	return pct, true
}
