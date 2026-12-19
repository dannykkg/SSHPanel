//go:build !darwin

package netdial

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"
)

type LocalNetStatus struct {
	PhysIface      string   `json:"physIface"`
	PhysIP         string   `json:"physIP"`
	PhysIndex      int      `json:"physIndex"`
	PhysSubnet     string   `json:"physSubnet,omitempty"`
	HasIPv6Default bool     `json:"hasIPv6Default"`
	HasTun         bool     `json:"hasTun"`
	TunIfaces      []string `json:"tunIfaces"`
}

func isVirtualIfaceOther(name string) bool {
	low := strings.ToLower(name)
	for _, kw := range []string{"tun", "tap", "wg", "tailscale", "zerotier", "loopback", "vethernet", "docker", "br-", "wsl"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// DetectLocalNetStatus inspects active network interfaces on non-Darwin platforms (Windows/Linux).
func DetectLocalNetStatus() LocalNetStatus {
	st := LocalNetStatus{
		TunIfaces: []string{},
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return st
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		if isVirtualIfaceOther(iface.Name) {
			low := strings.ToLower(iface.Name)
			if strings.Contains(low, "tun") || strings.Contains(low, "wintun") || strings.Contains(low, "clash") || strings.Contains(low, "sing-box") {
				st.HasTun = true
				st.TunIfaces = append(st.TunIfaces, iface.Name)
			}
			continue
		}
		if st.PhysIndex == 0 {
			for _, a := range addrs {
				if ipn, ok := a.(*net.IPNet); ok {
					if ip4 := ipn.IP.To4(); ip4 != nil && !ip4.IsLinkLocalUnicast() && !ip4.IsLoopback() {
						st.PhysIface = iface.Name
						st.PhysIndex = iface.Index
						st.PhysIP = ip4.String()
						st.PhysSubnet = ipn.String()
						break
					}
				}
			}
		}
	}
	return st
}

// DialContext opens a standard TCP connection on non-Darwin platforms.
func DialContext(ctx context.Context, host string, port int, _ bool) (net.Conn, error) {
	d := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
}
