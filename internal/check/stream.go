package check

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

// checkStream connects via TCP (optionally TLS), sends --send (if set) and
// checks that the received data contains --expect (if set).
func checkStream(cfg config.Config, u *url.URL, useTLS bool) error {
	addr, err := address(u)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(cfg.Timeout)
	dialer := &net.Dialer{Deadline: deadline}

	start := time.Now()
	var conn net.Conn
	if useTLS {
		host := u.Hostname()
		if host == "" {
			host = "localhost"
		}
		tlsConfig, err := buildTLSConfig(cfg.TLS, host)
		if err != nil {
			return err
		}
		tlsConn, err := tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
		if err != nil {
			return fmt.Errorf("tls check failed: %w", err)
		}
		defer tlsConn.Close()
		state := tlsConn.ConnectionState()
		cfg.Debugf("connected to %s with %s in %s", addr, tls.VersionName(state.Version), time.Since(start).Round(time.Millisecond))
		if err := checkCertExpiry(cfg, &state); err != nil {
			return err
		}
		conn = tlsConn
	} else {
		conn, err = dialer.Dial("tcp", addr)
		if err != nil {
			return fmt.Errorf("tcp check failed: %w", err)
		}
		defer conn.Close()
		cfg.Debugf("connected to %s in %s", addr, time.Since(start).Round(time.Millisecond))
	}

	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("%s check failed: %w", u.Scheme, err)
	}
	if len(cfg.Send) > 0 {
		if _, err := conn.Write(cfg.Send); err != nil {
			return fmt.Errorf("%s check failed, could not send data: %w", u.Scheme, err)
		}
	}
	if len(cfg.Expect) == 0 {
		return nil
	}

	// Read until the expected text appears, the server closes the connection, the limit or the timeout is reached.
	var received []byte
	buf := make([]byte, 4096)
	for len(received) < maxResponse {
		n, err := conn.Read(buf)
		received = append(received, buf[:n]...)
		if bytes.Contains(received, cfg.Expect) {
			cfg.Debugf("received: %s", snippet(received))
			return nil
		}
		if err != nil {
			break
		}
	}
	cfg.Debugf("received: %s", snippet(received))
	return fmt.Errorf("response does not contain %q (received %s)", cfg.Expect, snippet(received))
}
