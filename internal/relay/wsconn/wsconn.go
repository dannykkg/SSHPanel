package wsconn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"sshpanel/internal/apperr"

	"github.com/gorilla/websocket"
)

// DialFunc matches sshpool/netdial's dialer signature so BypassTun can be reused cleanly.
type DialFunc func(ctx context.Context, host string, port int, bypassTun bool) (net.Conn, error)

type DialConfig struct {
	Endpoint         string
	CertFingerprint  string
	BearerToken      string
	BypassTun        bool
	DialFunc         DialFunc
	HandshakeTimeout time.Duration
}

// NormalizeEndpoint converts user input into a canonical ws:// or wss:// base URL without trailing slash.
func NormalizeEndpoint(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", apperr.New("relay.endpoint_empty", "Relay address is required")
	}
	if !strings.Contains(s, "://") {
		s = "wss://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", apperr.Wrap(err, "relay.endpoint_invalid", "invalid Relay address {endpoint}", "endpoint", strconv.Quote(raw))
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	case "wss", "ws":
	default:
		return "", apperr.New("relay.endpoint_bad_scheme", "unsupported Relay scheme {scheme} (only wss/https/ws/http)", "scheme", strconv.Quote(u.Scheme))
	}
	if u.Host == "" {
		return "", apperr.New("relay.endpoint_no_host", "Relay address is missing a host name: {endpoint}", "endpoint", strconv.Quote(raw))
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// HTTPBaseURL converts a ws/wss endpoint to http/https for REST API calls.
func HTTPBaseURL(wsEndpoint string) (string, error) {
	norm, err := NormalizeEndpoint(wsEndpoint)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(norm, "wss://") {
		return "https://" + strings.TrimPrefix(norm, "wss://"), nil
	}
	return "http://" + strings.TrimPrefix(norm, "ws://"), nil
}

// CertFingerprintFromDER computes canonical "sha256:<lowercase-hex>" fingerprint for a certificate DER.
func CertFingerprintFromDER(der []byte) string {
	sum := sha256.Sum256(der)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// CertPubKeyPinFromCert computes curl's "--pinnedpubkey" SPKI digest ("sha256//<base64>").
func CertPubKeyPinFromCert(cert *x509.Certificate) string {
	if cert == nil || len(cert.RawSubjectPublicKeyInfo) == 0 {
		return ""
	}
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return "sha256//" + base64.StdEncoding.EncodeToString(sum[:])
}

// CertPubKeyPinFromDER parses a DER certificate and computes its curl "--pinnedpubkey" SPKI pin.
func CertPubKeyPinFromDER(der []byte) string {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return ""
	}
	return CertPubKeyPinFromCert(cert)
}

func normalizeFingerprint(fp string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(fp))
	s = strings.TrimPrefix(s, "sha256:")
	s = strings.ReplaceAll(s, ":", "")
	if s == "" {
		return "", nil
	}
	if len(s) != 64 {
		return "", apperr.New("relay.fingerprint_bad_length", "invalid TLS certificate fingerprint length (expected 64 hex characters of SHA-256)")
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", apperr.Wrap(err, "relay.fingerprint_bad_hex", "TLS certificate fingerprint is not valid hex")
	}
	return "sha256:" + s, nil
}

// BuildTLSConfig builds TLS configuration with optional SHA-256 certificate pinning.
// When certFingerprint is set, self-signed IP certificates are verified strictly against the pinned SHA-256 digest.
func BuildTLSConfig(certFingerprint string) (*tls.Config, error) {
	expected, err := normalizeFingerprint(certFingerprint)
	if err != nil {
		return nil, err
	}
	if expected == "" {
		return &tls.Config{
			MinVersion: tls.VersionTLS12,
		}, nil
	}
	expectedBytes := []byte(expected)
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true, // CA chain bypassed strictly in favor of explicit SHA-256 pin verification below
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return apperr.New("relay.no_tls_cert", "Relay did not present a TLS certificate")
			}
			got := CertFingerprintFromDER(cs.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare([]byte(got), expectedBytes) != 1 {
				return apperr.New("relay.fingerprint_mismatch", "Relay TLS certificate fingerprint mismatch (expected {expected}, got {actual})", "expected", expected, "actual", got)
			}
			return nil
		},
	}, nil
}

func buildNetDialContext(cfg DialConfig) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if cfg.DialFunc != nil && cfg.BypassTun {
		return func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, portStr, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			port, err := strconv.Atoi(portStr)
			if err != nil {
				return nil, err
			}
			return cfg.DialFunc(ctx, host, port, true)
		}
	}
	d := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return d.DialContext
}

// NewHTTPClient creates an HTTP client matching DialConfig (TLS Pinning + optional BypassTun).
func NewHTTPClient(cfg DialConfig) (*http.Client, error) {
	tlsCfg, err := BuildTLSConfig(cfg.CertFingerprint)
	if err != nil {
		return nil, err
	}
	timeout := cfg.HandshakeTimeout
	if timeout <= 0 {
		timeout = 12 * time.Second
	}
	tr := &http.Transport{
		TLSClientConfig:     tlsCfg,
		DialContext:         buildNetDialContext(cfg),
		TLSHandshakeTimeout: 10 * time.Second,
		IdleConnTimeout:     60 * time.Second,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
}

// DialWebSocket opens a WebSocket connection to <Endpoint><pathAndQuery> with auth and TLS pinning.
func DialWebSocket(ctx context.Context, cfg DialConfig, pathAndQuery string) (*websocket.Conn, *http.Response, error) {
	base, err := NormalizeEndpoint(cfg.Endpoint)
	if err != nil {
		return nil, nil, err
	}
	tlsCfg, err := BuildTLSConfig(cfg.CertFingerprint)
	if err != nil {
		return nil, nil, err
	}
	timeout := cfg.HandshakeTimeout
	if timeout <= 0 {
		timeout = 12 * time.Second
	}
	dialer := websocket.Dialer{
		NetDialContext:   buildNetDialContext(cfg),
		TLSClientConfig:  tlsCfg,
		HandshakeTimeout: timeout,
		ReadBufferSize:   32 * 1024,
		WriteBufferSize:  32 * 1024,
	}
	hdr := http.Header{}
	if cfg.BearerToken != "" {
		hdr.Set("Authorization", "Bearer "+cfg.BearerToken)
	}
	targetURL := base + pathAndQuery
	return dialer.DialContext(ctx, targetURL, hdr)
}

// WSConn adapts a gorilla/websocket binary stream into a standard net.Conn for golang.org/x/crypto/ssh.
type WSConn struct {
	ws        *websocket.Conn
	readMu    sync.Mutex
	writeMu   sync.Mutex
	reader    io.Reader
	closeOnce sync.Once
	closed    chan struct{}
}

func NewWSConn(ws *websocket.Conn) *WSConn {
	if ws != nil {
		ws.SetReadLimit(16 << 20)
	}
	return &WSConn{
		ws:     ws,
		closed: make(chan struct{}),
	}
}

func (c *WSConn) Read(p []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()

	for {
		if c.reader == nil {
			msgType, r, err := c.ws.NextReader()
			if err != nil {
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					return 0, io.EOF
				}
				return 0, err
			}
			if msgType != websocket.BinaryMessage {
				_, _ = io.Copy(io.Discard, r)
				continue
			}
			c.reader = r
		}
		n, err := c.reader.Read(p)
		if errors.Is(err, io.EOF) {
			c.reader = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (c *WSConn) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if err := c.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *WSConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.closed)
		// Never acquire writeMu here: a blocked Write on a congested/half-open TCP socket
		// holds writeMu indefinitely. Closing the underlying websocket directly is safe and
		// immediately interrupts both blocked Reads and Writes without deadlock.
		_ = c.ws.SetWriteDeadline(time.Now())
		err = c.ws.Close()
	})
	return err
}

func (c *WSConn) LocalAddr() net.Addr                { return c.ws.LocalAddr() }
func (c *WSConn) RemoteAddr() net.Addr               { return c.ws.RemoteAddr() }
func (c *WSConn) SetDeadline(t time.Time) error      { _ = c.ws.SetReadDeadline(t); return c.ws.SetWriteDeadline(t) }
func (c *WSConn) SetReadDeadline(t time.Time) error  { return c.ws.SetReadDeadline(t) }
func (c *WSConn) SetWriteDeadline(t time.Time) error { return c.ws.SetWriteDeadline(t) }
