package check

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

// checkUDP sends data and returns nil if a response (containing --expect, if set) is received within the timeout.
// UDP has no handshake, so without a response it is not possible to tell whether the service is up.
func checkUDP(cfg config.Config, u *url.URL) error {
	addr, err := address(u)
	if err != nil {
		return err
	}
	if len(cfg.Send) == 0 {
		return errors.New("udp requires data to send (--send / HEALTHCHECK_SEND)")
	}

	start := time.Now()
	conn, err := net.DialTimeout("udp", addr, cfg.Timeout)
	if err != nil {
		return fmt.Errorf("udp check failed: %w", err)
	}
	defer conn.Close()

	if err := conn.SetDeadline(start.Add(cfg.Timeout)); err != nil {
		return fmt.Errorf("udp check failed: %w", err)
	}
	if _, err := conn.Write(cfg.Send); err != nil {
		return fmt.Errorf("udp check failed: %w", err)
	}
	// Max. UDP payload; a smaller buffer fails on Windows if the response is larger.
	buf := make([]byte, 65535)
	n, err := conn.Read(buf)
	if err != nil {
		return fmt.Errorf("udp check failed, no response: %w", err)
	}
	cfg.Debugf("response from %s in %s: %s", addr, time.Since(start).Round(time.Millisecond), snippet(buf[:n]))
	if len(cfg.Expect) > 0 && !bytes.Contains(buf[:n], cfg.Expect) {
		return fmt.Errorf("response does not contain %q (received %s)", cfg.Expect, snippet(buf[:n]))
	}
	return nil
}
