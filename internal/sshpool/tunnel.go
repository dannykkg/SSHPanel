package sshpool

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"sshpanel/internal/apperr"
	"sshpanel/internal/store"
)

type TunnelInfo struct {
	ID          string `json:"id"`
	HostID      string `json:"hostId"`
	Label       string `json:"label"`
	LocalAddr   string `json:"localAddr"`
	LocalPort   int    `json:"localPort"`
	RemoteAddr  string `json:"remoteAddr"`
	ActiveConns int64  `json:"activeConns"`
}

type localTunnel struct {
	id         string
	hostID     string
	label      string
	remoteAddr string
	localAddr  string
	localPort  int
	ln         net.Listener
	active     atomic.Int64
	once       sync.Once
	connMu     sync.Mutex
	conns      map[net.Conn]struct{}
	closed     bool
}

func (t *localTunnel) trackConn(c net.Conn) bool {
	t.connMu.Lock()
	defer t.connMu.Unlock()
	if t.closed {
		return false
	}
	if t.conns == nil {
		t.conns = make(map[net.Conn]struct{})
	}
	t.conns[c] = struct{}{}
	return true
}

func (t *localTunnel) untrackConn(c net.Conn) {
	t.connMu.Lock()
	delete(t.conns, c)
	t.connMu.Unlock()
}

func (t *localTunnel) close() {
	t.once.Do(func() {
		if t.ln != nil {
			_ = t.ln.Close()
		}
		t.connMu.Lock()
		t.closed = true
		active := make([]net.Conn, 0, len(t.conns))
		for c := range t.conns {
			active = append(active, c)
		}
		t.conns = nil
		t.connMu.Unlock()
		for _, c := range active {
			_ = c.Close()
		}
	})
}

// DialRemote opens a TCP connection to remoteAddr through the pooled SSH connection for hostID.
// Automatically retries once if the pooled SSH client went stale.
// The returned net.Conn supports SetDeadline/SetReadDeadline/SetWriteDeadline, unlike raw ssh.tcpChanConn.
func (p *Pool) DialRemote(ctx context.Context, hostID, remoteAddr string) (net.Conn, error) {
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return nil, err
		}
		if !isBackgroundProbe(ctx) {
			p.vault.TouchActivity()
		}
		d := &net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		conn, err := d.DialContext(ctx, "tcp", remoteAddr)
		if err != nil {
			return nil, apperr.Wrap(err, "sshpool.local_dial_failed", "direct local connection to {addr} failed", "addr", remoteAddr)
		}
		return conn, nil
	}
	conn, err := p.dialRawRemote(ctx, hostID, remoteAddr)
	if err != nil {
		return nil, err
	}
	return wrapDeadlineConn(conn), nil
}

func (p *Pool) dialRawRemote(ctx context.Context, hostID, remoteAddr string) (net.Conn, error) {
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return nil, err
		}
		if !isBackgroundProbe(ctx) {
			p.vault.TouchActivity()
		}
		d := &net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		return d.DialContext(ctx, "tcp", remoteAddr)
	}
	if !isBackgroundProbe(ctx) {
		p.vault.TouchActivity()
	}
	for attempt := 0; attempt < 2; attempt++ {
		pc, err := p.getOrConnect(ctx, hostID)
		if err != nil {
			return nil, err
		}
		conn, err := pc.client.DialContext(ctx, "tcp", remoteAddr)
		if err != nil {
			// Only reconnect if the SSH transport itself dropped, not when remote port refuses connection.
			if attempt == 0 && isSSHTransportClosed(pc) {
				p.CloseHost(hostID)
				continue
			}
			return nil, apperr.Wrap(err, "sshpool.tunnel_dial_failed", "SSH tunnel connection to {addr} failed", "addr", remoteAddr)
		}
		return conn, nil
	}
	return nil, apperr.New("sshpool.tunnel_failed", "SSH tunnel connection failed")
}

// deadlineSSHConn bridges an ssh.tcpChanConn (whose Set*Deadline methods return
// "ssh: tcpChan deadline not supported") through an in-memory net.Pipe so database
// drivers (go-redis, go-sql-driver/mysql, pgx, mongo-driver) get genuine deadline support.
type deadlineSSHConn struct {
	net.Conn
	sshConn   net.Conn
	closeOnce sync.Once
}

func wrapDeadlineConn(sshConn net.Conn) net.Conn {
	clientEnd, bridgeEnd := net.Pipe()
	c := &deadlineSSHConn{
		Conn:    clientEnd,
		sshConn: sshConn,
	}
	go func() {
		_, _ = io.Copy(bridgeEnd, sshConn)
		_ = bridgeEnd.Close()
	}()
	go func() {
		_, _ = io.Copy(sshConn, bridgeEnd)
		if cw, ok := sshConn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	return c
}

func (c *deadlineSSHConn) LocalAddr() net.Addr  { return c.sshConn.LocalAddr() }
func (c *deadlineSSHConn) RemoteAddr() net.Addr { return c.sshConn.RemoteAddr() }

func (c *deadlineSSHConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		err = c.Conn.Close()
		_ = c.sshConn.Close()
	})
	return err
}

func isSSHTransportClosed(pc *pooledConn) bool {
	if pc == nil || pc.client == nil {
		return true
	}
	return sendKeepalive(context.Background(), pc.client, 5*time.Second) != nil
}

// StartLocalForward binds 127.0.0.1:<localPort> (0 for random free port) and forwards connections
// to remoteAddr through the SSH connection of hostID (or direct loopback/network on local host).
func (p *Pool) StartLocalForward(ctx context.Context, hostID, label, remoteAddr string, localPort int) (TunnelInfo, error) {
	if err := p.vault.RequireUnlocked(); err != nil {
		return TunnelInfo{}, err
	}
	if !p.IsLocalHost(hostID) {
		if _, err := p.getOrConnect(ctx, hostID); err != nil {
			return TunnelInfo{}, err
		}
	}

	bindAddr := fmt.Sprintf("127.0.0.1:%d", localPort)
	ln, err := net.Listen("tcp", bindAddr)
	if err != nil {
		return TunnelInfo{}, apperr.Wrap(err, "sshpool.listen_failed", "failed to listen on local port {addr}", "addr", bindAddr)
	}
	tcpAddr := ln.Addr().(*net.TCPAddr)

	t := &localTunnel{
		id:         store.NewID("tun"),
		hostID:     hostID,
		label:      label,
		remoteAddr: remoteAddr,
		localAddr:  tcpAddr.String(),
		localPort:  tcpAddr.Port,
		ln:         ln,
		conns:      make(map[net.Conn]struct{}),
	}

	p.tunMu.Lock()
	p.tunnels[t.id] = t
	p.tunMu.Unlock()

	go p.serveLocalForward(t)

	return TunnelInfo{
		ID:          t.id,
		HostID:      t.hostID,
		Label:       t.label,
		LocalAddr:   t.localAddr,
		LocalPort:   t.localPort,
		RemoteAddr:  t.remoteAddr,
		ActiveConns: 0,
	}, nil
}

func (p *Pool) serveLocalForward(t *localTunnel) {
	for {
		localConn, err := t.ln.Accept()
		if err != nil {
			return
		}
		go func(lc net.Conn) {
			if !t.trackConn(lc) {
				_ = lc.Close()
				return
			}
			t.active.Add(1)
			// An open forwarded connection (e.g. a DB client) counts as activity,
			// so auto-lock does not cut it mid-session.
			p.vault.BeginActiveOp()
			defer func() {
				p.vault.EndActiveOp()
				t.untrackConn(lc)
				t.active.Add(-1)
				_ = lc.Close()
			}()
			rc, err := p.dialRawRemote(context.Background(), t.hostID, t.remoteAddr)
			if err != nil {
				return
			}
			if !t.trackConn(rc) {
				_ = rc.Close()
				return
			}
			defer func() {
				t.untrackConn(rc)
				_ = rc.Close()
			}()

			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				_, _ = io.Copy(rc, lc)
				if cw, ok := rc.(interface{ CloseWrite() error }); ok {
					_ = cw.CloseWrite()
				}
			}()
			go func() {
				defer wg.Done()
				_, _ = io.Copy(lc, rc)
				if cw, ok := lc.(interface{ CloseWrite() error }); ok {
					_ = cw.CloseWrite()
				}
			}()
			wg.Wait()
		}(localConn)
	}
}

func (p *Pool) StopLocalForward(tunnelID string) {
	p.tunMu.Lock()
	t := p.tunnels[tunnelID]
	delete(p.tunnels, tunnelID)
	p.tunMu.Unlock()
	if t != nil {
		t.close()
	}
}

func (p *Pool) ListLocalForwards(hostID string) []TunnelInfo {
	p.tunMu.Lock()
	defer p.tunMu.Unlock()
	out := make([]TunnelInfo, 0)
	for _, t := range p.tunnels {
		if hostID == "" || t.hostID == hostID {
			out = append(out, TunnelInfo{
				ID:          t.id,
				HostID:      t.hostID,
				Label:       t.label,
				LocalAddr:   t.localAddr,
				LocalPort:   t.localPort,
				RemoteAddr:  t.remoteAddr,
				ActiveConns: t.active.Load(),
			})
		}
	}
	return out
}

func (p *Pool) closeHostTunnels(hostID string) {
	p.tunMu.Lock()
	var list []*localTunnel
	for id, t := range p.tunnels {
		if t.hostID == hostID {
			list = append(list, t)
			delete(p.tunnels, id)
		}
	}
	p.tunMu.Unlock()
	for _, t := range list {
		t.close()
	}
}
