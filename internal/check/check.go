// Package check runs the healthcheck for http/https, tcp, tls and udp.
package check

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

const maxResponse = 1 << 20 // max. bytes read from a response for --expect / --verbose

// Run runs the check matching the URL scheme (http/https, tcp, tls or udp).
func Run(cfg config.Config) error {
	u, err := url.Parse(cfg.URL)
	if err != nil {
		// Only the inner error: the URL itself may contain a password.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return fmt.Errorf("invalid URL: %v", err)
	}

	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return checkHTTP(cfg, u)
	case "tcp":
		return checkStream(cfg, u, false)
	case "tls":
		return checkStream(cfg, u, true)
	case "udp":
		return checkUDP(cfg, u)
	default:
		return fmt.Errorf("unsupported protocol %q (use http, https, tcp, tls or udp)", u.Scheme)
	}
}

// address returns host:port of a tcp/tls/udp URL; the port is required (tls: 443), the host defaults to localhost.
func address(u *url.URL) (string, error) {
	port := u.Port()
	if port == "" && strings.EqualFold(u.Scheme, "tls") {
		port = "443"
	}
	if port == "" {
		return "", fmt.Errorf("port is required for %s (--port / HEALTHCHECK_PORT)", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		host = "localhost"
	}
	return net.JoinHostPort(host, port), nil
}

// snippet returns the start of data as quoted string for log output.
func snippet(b []byte) string {
	const max = 200
	if len(b) > max {
		return fmt.Sprintf("%q...", b[:max])
	}
	return fmt.Sprintf("%q", b)
}
