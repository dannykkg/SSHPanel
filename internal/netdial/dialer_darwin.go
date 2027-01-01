//go:build darwin

package netdial

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/route"

	"sshpanel/internal/apperr"
)

const (
	ipBoundIF   = 25  // IP_BOUND_IF on Darwin
	ipv6BoundIF = 125 // IPV6_BOUND_IF on Darwin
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

func isVirtualIface(name string) bool {
	prefixes := []string{"utun", "ppp", "ipsec", "lo", "awdl", "llw", "bridge", "anpi", "ap", "gif", "stf", "vmenet", "feth", "pktap", "XHC"}
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// DetectLocalNetStatus reads Darwin's live kernel routing table to identify the real physical
// default-gateway interface (even when a TUN such as Clash/Surge has overridden the primary route).
func DetectLocalNetStatus() LocalNetStatus {
	st := LocalNetStatus{
		TunIfaces: []string{},
	}

	// 1. Scan active utun* interfaces with assigned IPs
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			if strings.HasPrefix(iface.Name, "utun") {
				addrs, _ := iface.Addrs()
				for _, a := range addrs {
					if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLinkLocalUnicast() {
						st.HasTun = true
						st.TunIfaces = append(st.TunIfaces, iface.Name)
						break
					}
				}
			}
		}
	}

	// 2. Parse IPv4 kernel routing table via NET_RT_DUMP
	var unscopedIdx, scopedIdx int
	if rib, err := route.FetchRIB(syscall.AF_INET, route.RIBTypeRoute, 0); err == nil {
		if msgs, err := route.ParseRIB(route.RIBTypeRoute, rib); err == nil {
			for _, m := range msgs {
				rm, ok := m.(*route.RouteMessage)
				if !ok {
					continue
				}
				if rm.Flags&(syscall.RTF_UP|syscall.RTF_GATEWAY) != (syscall.RTF_UP | syscall.RTF_GATEWAY) {
					continue
				}
				if !isDefaultIPv4Route(rm.Addrs) {
					continue
				}
				iface, err := net.InterfaceByIndex(rm.Index)
				if err != nil || iface.Flags&net.FlagUp == 0 || isVirtualIface(iface.Name) {
					continue
				}
				if rm.Flags&syscall.RTF_IFSCOPE == 0 && unscopedIdx == 0 {
					unscopedIdx = rm.Index
				} else if scopedIdx == 0 {
					scopedIdx = rm.Index
				}
			}
		}
	}

	chosenIdx := unscopedIdx
	if chosenIdx == 0 {
		chosenIdx = scopedIdx
	}

	// Fallback: if routing table gave nothing, pick first active non-virtual en* interface with valid IPv4
	if chosenIdx == 0 && err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || isVirtualIface(iface.Name) {
				continue
			}
			if ip, _ := firstValidIPv4(&iface); ip != "" {
				chosenIdx = iface.Index
				break
			}
		}
	}

	if chosenIdx != 0 {
		if iface, err := net.InterfaceByIndex(chosenIdx); err == nil {
			st.PhysIface = iface.Name
			st.PhysIndex = iface.Index
			st.PhysIP, st.PhysSubnet = firstValidIPv4(iface)
		}
	}

	// 3. Check whether chosen physical interface also has a global IPv6 default route
	if st.PhysIndex != 0 {
		if rib6, err := route.FetchRIB(syscall.AF_INET6, route.RIBTypeRoute, 0); err == nil {
			if msgs, err := route.ParseRIB(route.RIBTypeRoute, rib6); err == nil {
				for _, m := range msgs {
					rm, ok := m.(*route.RouteMessage)
					if !ok || rm.Index != st.PhysIndex {
						continue
					}
					if rm.Flags&(syscall.RTF_UP|syscall.RTF_GATEWAY) != (syscall.RTF_UP | syscall.RTF_GATEWAY) {
						continue
					}
					if isDefaultIPv6Route(rm.Addrs) {
						st.HasIPv6Default = true
						break
					}
				}
			}
		}
	}

	return st
}

func isDefaultIPv4Route(addrs []route.Addr) bool {
	if len(addrs) <= syscall.RTAX_DST {
		return false
	}
	dst, ok := addrs[syscall.RTAX_DST].(*route.Inet4Addr)
	if !ok || dst.IP != [4]byte{0, 0, 0, 0} {
		return false
	}
	if len(addrs) > syscall.RTAX_NETMASK && addrs[syscall.RTAX_NETMASK] != nil {
		if mask, ok := addrs[syscall.RTAX_NETMASK].(*route.Inet4Addr); ok {
			return mask.IP == [4]byte{0, 0, 0, 0}
		}
	}
	return true
}

func isDefaultIPv6Route(addrs []route.Addr) bool {
	if len(addrs) <= syscall.RTAX_DST {
		return false
	}
	dst, ok := addrs[syscall.RTAX_DST].(*route.Inet6Addr)
	if !ok || dst.IP != [16]byte{} {
		return false
	}
	if len(addrs) > syscall.RTAX_NETMASK && addrs[syscall.RTAX_NETMASK] != nil {
		if mask, ok := addrs[syscall.RTAX_NETMASK].(*route.Inet6Addr); ok {
			return mask.IP == [16]byte{}
		}
	}
	return true
}

func firstValidIPv4(iface *net.Interface) (string, string) {
	addrs, err := iface.Addrs()
	if err != nil {
		return "", ""
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok {
			if ip4 := ipn.IP.To4(); ip4 != nil && !ip4.IsLinkLocalUnicast() && !ip4.IsLoopback() {
				return ip4.String(), ipn.String()
			}
		}
	}
	return "", ""
}

func boundControl(ifIndex int) func(network, address string, c syscall.RawConn) error {
	return func(network, address string, c syscall.RawConn) error {
		var sockErr error
		err := c.Control(func(fd uintptr) {
			if strings.HasSuffix(network, "6") {
				sockErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IPV6, ipv6BoundIF, ifIndex)
			} else {
				sockErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, ipBoundIF, ifIndex)
			}
		})
		if err != nil {
			return err
		}
		return sockErr
	}
}

func resolveBypassDNS(ctx context.Context, host string, st LocalNetStatus) (net.IP, error) {
	dnsServers := []string{"223.5.5.5:53", "1.1.1.1:53"}
	network := "ip4"
	if st.HasIPv6Default {
		network = "ip"
	}

	var lastErr error
	for _, dnsAddr := range dnsServers {
		rctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		resolver := &net.Resolver{
			PreferGo: true,
			Dial: func(dctx context.Context, netw, _ string) (net.Conn, error) {
				d := &net.Dialer{
					Timeout: 2 * time.Second,
					Control: boundControl(st.PhysIndex),
				}
				dialNet := "udp4"
				if strings.HasPrefix(netw, "tcp") {
					dialNet = "tcp4"
				}
				return d.DialContext(dctx, dialNet, dnsAddr)
			},
		}
		ips, err := resolver.LookupIP(rctx, network, host)
		cancel()
		if err == nil && len(ips) > 0 {
			// Prefer IPv4 if available
			for _, ip := range ips {
				if ip4 := ip.To4(); ip4 != nil {
					return ip4, nil
				}
			}
			return ips[0], nil
		}
		lastErr = err
	}
	return nil, apperr.Wrap(lastErr, "netdial.resolve_failed", "failed to resolve {host} via physical interface {iface}", "iface", st.PhysIface, "host", host)
}

func isLikelyOverlayOrForeignPrivate(ip net.IP, physSubnet string) bool {
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	// CGNAT 100.64.0.0/10 (Tailscale / ZeroTier / etc.)
	if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
		return true
	}
	if ip4.IsPrivate() && physSubnet != "" {
		if _, netCIDR, err := net.ParseCIDR(physSubnet); err == nil {
			if !netCIDR.Contains(ip4) {
				return true
			}
		}
	}
	return false
}

func isLocalNetworkPermissionError(err error, targetIP net.IP) bool {
	if err == nil || targetIP == nil {
		return false
	}
	if !targetIP.IsPrivate() && !targetIP.IsLinkLocalUnicast() {
		return false
	}
	return errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.EPERM)
}

func dialTargetIP(host string, err error) net.IP {
	if ip := net.ParseIP(host); ip != nil {
		return ip
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Addr != nil {
		if tcpAddr, ok := opErr.Addr.(*net.TCPAddr); ok && tcpAddr.IP != nil {
			return tcpAddr.IP
		}
	}
	return nil
}

// DialContext opens a TCP connection to host:port. When bypassTun is true, it resolves DNS
// directly through the active physical interface (avoiding Fake-IP) and binds the TCP socket
// via Darwin IP_BOUND_IF / IPV6_BOUND_IF to bypass local utun virtual interfaces.
func DialContext(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error) {
	if !bypassTun {
		d := &net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			if ip := dialTargetIP(host, err); isLocalNetworkPermissionError(err, ip) {
				return nil, apperr.Wrap(err, "netdial.macos_local_network_denied", "cannot reach LAN host {ip}:{port}; on macOS 15+, check System Settings -> Privacy & Security -> Local Network and enable SSHPanel (or toggle it off/on after rebuilding)", "ip", ip.String(), "port", port)
			}
			return nil, err
		}
		return conn, nil
	}

	st := DetectLocalNetStatus()
	if st.PhysIndex == 0 {
		return nil, apperr.New("netdial.no_physical_iface", "no active physical network interface found; cannot bypass TUN")
	}

	targetIP := net.ParseIP(host)
	if targetIP == nil {
		var err error
		targetIP, err = resolveBypassDNS(ctx, host, st)
		if err != nil {
			return nil, err
		}
	}

	// Never bind loopback addresses to a physical NIC
	if targetIP.IsLoopback() {
		d := &net.Dialer{Timeout: 5 * time.Second}
		return d.DialContext(ctx, "tcp", net.JoinHostPort(targetIP.String(), strconv.Itoa(port)))
	}

	network := "tcp4"
	if targetIP.To4() == nil {
		if !st.HasIPv6Default {
			return nil, apperr.New("netdial.no_ipv6_route", "physical interface {iface} has no IPv6 default route; cannot connect directly to IPv6 address {ip}", "iface", st.PhysIface, "ip", targetIP.String())
		}
		network = "tcp6"
	}

	d := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   boundControl(st.PhysIndex),
	}
	conn, err := d.DialContext(ctx, network, net.JoinHostPort(targetIP.String(), strconv.Itoa(port)))
	if err != nil {
		if isLikelyOverlayOrForeignPrivate(targetIP, st.PhysSubnet) {
			return nil, apperr.Wrap(err, "netdial.overlay_dial_failed", "direct connection to {ip} failed; the target may be an overlay network or VPN private address, try turning off \"Bypass TUN\" for this host", "ip", targetIP.String())
		}
		if isLocalNetworkPermissionError(err, targetIP) {
			return nil, apperr.Wrap(err, "netdial.macos_local_network_denied", "cannot reach LAN host {ip}:{port}; on macOS 15+, check System Settings -> Privacy & Security -> Local Network and enable SSHPanel (or toggle it off/on after rebuilding)", "ip", targetIP.String(), "port", port)
		}
		return nil, apperr.Wrap(err, "netdial.dial_failed", "failed to connect directly to {ip}:{port} via physical interface {iface}", "iface", st.PhysIface, "ip", targetIP.String(), "port", port)
	}
	return conn, nil
}
