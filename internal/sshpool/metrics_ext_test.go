package sshpool

import (
	"os/exec"
	"runtime"
	"testing"
	"time"
)

const procNetDevSample = `Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 9000000   1000    0    0    0     0          0         0  9000000    1000    0    0    0     0       0          0
  eth0: 1000000   2000    0    0    0     0          0         0   500000    1500    0    0    0     0       0          0
docker0: 7777777   10    0    0    0     0          0         0   7777777    10    0    0    0     0       0          0
  ens5: 20000      30    0    0    0     0          0         0    10000      20    0    0    0     0       0          0
`

func TestParseProcNetDevSkipsVirtual(t *testing.T) {
	rx, tx, ok := parseProcNetDev(procNetDevSample)
	if !ok || rx != 1020000 || tx != 510000 {
		t.Fatalf("rx=%d tx=%d ok=%v", rx, tx, ok)
	}
	r, w := netRate(netSample{rx: 1000, tx: 500, at: time.Unix(100, 0)}, netSample{rx: 3000, tx: 1500, at: time.Unix(102, 0)})
	if r != 1000 || w != 500 {
		t.Fatalf("rate %d %d", r, w)
	}
	if r, _ := netRate(netSample{rx: 5000, at: time.Unix(1, 0)}, netSample{rx: 10, at: time.Unix(2, 0)}); r != 0 {
		t.Fatal("counter reset must give 0")
	}
}

func TestParseLoadUptime(t *testing.T) {
	if l, ok := parseLoadavg("0.52 0.31 0.20 1/123 4567"); !ok || l[0] != 0.52 || l[2] != 0.20 {
		t.Fatalf("%v %v", l, ok)
	}
	if l, ok := parseLoadavg("{ 1.93 2.10 2.25 }"); !ok || l[1] != 2.10 {
		t.Fatalf("%v %v", l, ok)
	}
	if parseUptime("86400.55 12345.00") != 86400 {
		t.Fatal("uptime")
	}
	now := time.Unix(1_700_000_000, 0)
	if got := parseBoottime("{ sec = 1699990000, usec = 12345 } Tue Nov 14", now); got != 10000 {
		t.Fatalf("boottime %d", got)
	}
}

func TestParseVnstatJSON(t *testing.T) {
	v2 := `{"vnstatversion":"2.10","jsonversion":"2","interfaces":[
	 {"name":"eth0","traffic":{"month":[{"date":{"year":2026,"month":11},"rx":100,"tx":50},{"date":{"year":2026,"month":12},"rx":3000,"tx":1000}]}},
	 {"name":"docker0","traffic":{"month":[{"date":{"year":2026,"month":12},"rx":99999,"tx":99999}]}}]}`
	rx, tx, m, ok := parseVnstatJSON(v2)
	if !ok || rx != 3000 || tx != 1000 || m != "2026-12" {
		t.Fatalf("v2: %d %d %s %v", rx, tx, m, ok)
	}
	v1 := `{"vnstatversion":"1.18","jsonversion":"1","interfaces":[{"id":"ens3","traffic":{"months":[{"id":0,"date":{"year":2026,"month":12},"rx":2,"tx":3}]}}]}`
	rx, tx, _, ok = parseVnstatJSON(v1)
	if !ok || rx != 2048 || tx != 3072 {
		t.Fatalf("v1 KiB: %d %d", rx, tx)
	}
	if _, _, _, ok := parseVnstatJSON("Error: Unable to open database"); ok {
		t.Fatal("error output must not parse")
	}
}

func TestParseDarwinSamples(t *testing.T) {
	vm := `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                               10000.
Pages active:                            200000.
Pages inactive:                          190000.
Pages wired down:                        100000.
Pages occupied by compressor:             50000.`
	used, total, ok := parseDarwinMem("17179869184", vm)
	if !ok || total != 17179869184 || used != 350000*16384 {
		t.Fatalf("mem %d %d %v", used, total, ok)
	}
	if pct, ok := parseDarwinCPU(" 50.0\n 25.0\n  5.0\n", "8"); !ok || pct != 10 {
		t.Fatalf("cpu %d", pct)
	}
	ns := `Name       Mtu   Network       Address            Ipkts Ierrs     Ibytes    Opkts Oerrs     Obytes  Coll
lo0        16384 <Link#1>                        100     0      99999      100     0      99999     0
en0        1500  <Link#11>   aa:bb:cc:dd:ee:ff   5000     0    1234567     4000     0     765432     0
en0        1500  192.168.1     192.168.1.5        5000     -    1234567     4000     -     765432     -
utun3      1380  <Link#20>                         10     0       1000       10     0       1000     0`
	rx, tx, ok := parseNetstatIbn(ns)
	if !ok || rx != 1234567 || tx != 765432 {
		t.Fatalf("netstat rx=%d tx=%d", rx, tx)
	}
}

// On a Mac, run the real tools the Darwin collector uses and make sure every
// parser gets a value.
func TestDarwinCollectorAgainstThisMac(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	run := func(cmd string) string {
		out, err := exec.Command("/bin/sh", "-c", cmd).Output()
		if err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
		return string(out)
	}
	if _, ok := parseDarwinCPU(run("ps -A -o %cpu="), run("sysctl -n hw.ncpu")); !ok {
		t.Fatal("cpu")
	}
	if _, _, ok := parseDarwinMem(run("sysctl -n hw.memsize"), run("vm_stat")); !ok {
		t.Fatal("mem")
	}
	if _, ok := parseLoadavg(run("sysctl -n vm.loadavg")); !ok {
		t.Fatal("load")
	}
	if parseBoottime(run("sysctl -n kern.boottime"), time.Now()) <= 0 {
		t.Fatal("boottime")
	}
	if _, _, ok := parseNetstatIbn(run("netstat -ibn")); !ok {
		t.Fatal("netstat")
	}
}
