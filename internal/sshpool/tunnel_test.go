package sshpool

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// mockSSHChanConn mimics golang.org/x/crypto/ssh's tcpChanConn,
// where Set*Deadline always returns "ssh: tcpChan deadline not supported".
type mockSSHChanConn struct {
	net.Conn
}

func (m *mockSSHChanConn) SetDeadline(time.Time) error {
	return errors.New("ssh: tcpChan deadline not supported")
}
func (m *mockSSHChanConn) SetReadDeadline(time.Time) error {
	return errors.New("ssh: tcpChan deadline not supported")
}
func (m *mockSSHChanConn) SetWriteDeadline(time.Time) error {
	return errors.New("ssh: tcpChan deadline not supported")
}

func TestWrapDeadlineConn_TimeoutAndRecovery(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()

	wrapped := wrapDeadlineConn(&mockSSHChanConn{Conn: a})
	defer wrapped.Close()

	// SetReadDeadline must succeed and trigger a timeout when no data arrives.
	if err := wrapped.SetReadDeadline(time.Now().Add(30 * time.Millisecond)); err != nil {
		t.Fatalf("SetReadDeadline failed: %v", err)
	}
	buf := make([]byte, 16)
	_, err := wrapped.Read(buf)
	if err == nil {
		t.Fatalf("expected timeout error, got nil")
	}
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("expected net.Error timeout, got %v", err)
	}

	// Clearing deadline and sending data from peer must succeed without losing bytes.
	if err := wrapped.SetReadDeadline(time.Time{}); err != nil {
		t.Fatalf("clear SetReadDeadline failed: %v", err)
	}
	go func() {
		_, _ = b.Write([]byte("hello-ssh"))
	}()
	n, err := wrapped.Read(buf)
	if err != nil {
		t.Fatalf("Read after recovery failed: %v", err)
	}
	if string(buf[:n]) != "hello-ssh" {
		t.Fatalf("unexpected data: %q", string(buf[:n]))
	}
}

func TestWrapDeadlineConn_GoRedisPing(t *testing.T) {
	// Fake minimal Redis server speaking RESP over an in-memory pipe wrapped as mockSSHChanConn.
	opts := &redis.Options{
		Addr: "127.0.0.1:6379",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			clientSide, serverSide := net.Pipe()
			go func() {
				defer serverSide.Close()
				r := bufio.NewReader(serverSide)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "*") {
						// Read RESP array elements
						var n int
						for _, ch := range line[1:] {
							if ch >= '0' && ch <= '9' {
								n = n*10 + int(ch-'0')
							}
						}
						args := make([]string, 0, n)
						for i := 0; i < n; i++ {
							_, err := r.ReadString('\n') // $<len>
							if err != nil {
								return
							}
							val, err := r.ReadString('\n')
							if err != nil {
								return
							}
							args = append(args, strings.TrimSpace(val))
						}
						if len(args) == 0 {
							continue
						}
						cmd := strings.ToUpper(args[0])
						switch cmd {
						case "HELLO":
							// Reply with simple RESP2 error so go-redis falls back cleanly, or RESP3 map
							_, _ = io.WriteString(serverSide, "-ERR unknown command 'HELLO'\r\n")
						case "CLIENT":
							_, _ = io.WriteString(serverSide, "+OK\r\n")
						case "PING":
							_, _ = io.WriteString(serverSide, "+PONG\r\n")
						default:
							_, _ = io.WriteString(serverSide, "+OK\r\n")
						}
					}
				}
			}()
			return wrapDeadlineConn(&mockSSHChanConn{Conn: clientSide}), nil
		},
		DialTimeout:  2 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
		Protocol:     2,
	}

	c := redis.NewClient(opts)
	defer c.Close()

	res, err := c.Ping(context.Background()).Result()
	if err != nil {
		t.Fatalf("go-redis Ping failed: %v", err)
	}
	if res != "PONG" {
		t.Fatalf("expected PONG, got %q", res)
	}
}
