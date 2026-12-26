package sshpool

import (
	"context"
	"time"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/apperr"
)

// keepaliveTimeout bounds a single keepalive round trip. Without it, SendRequest
// blocks until the OS gives up on the TCP connection (10-15 minutes after a Wi-Fi
// switch or sleep/wake), freezing the pool, metrics polling and tunnels.
const keepaliveTimeout = 15 * time.Second

// sendKeepalive sends keepalive@openssh.com and waits at most timeout (or until ctx
// is done) for the reply. On timeout the client is closed so the blocked request
// goroutine is released and later callers see a dead connection right away.
func sendKeepalive(ctx context.Context, client *ssh.Client, timeout time.Duration) error {
	if ctx == nil {
		ctx = context.Background()
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
		done <- err
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		_ = client.Close()
		return apperr.New("sshpool.keepalive_timeout", "SSH connection did not respond within {sec}s", "sec", int(timeout/time.Second))
	case <-ctx.Done():
		// The caller gave up; the connection itself may still be fine, so leave it open.
		return ctx.Err()
	}
}
