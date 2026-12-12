package check

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

// checkHTTP returns nil if the status code is accepted and the body contains --expect (if set).
func checkHTTP(cfg config.Config, u *url.URL) error {
	if len(cfg.ExpectStatus) == 0 {
		cfg.ExpectStatus = config.DefaultExpectStatus
	}
	tlsConfig, err := buildTLSConfig(cfg.TLS, "")
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout:   cfg.Timeout,
		Transport: &http.Transport{TLSClientConfig: tlsConfig},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 { // same limit as Go's default
				return errors.New("stopped after 10 redirects")
			}
			cfg.Debugf("redirect %d -> %s", req.Response.StatusCode, req.URL.Redacted())
			return nil
		},
	}

	req, err := http.NewRequest("GET", cfg.URL, nil)
	if err != nil {
		return fmt.Errorf("could not create request: %w", err)
	}
	req.Header.Set("User-Agent", "healthcheck")
	seen := map[string]bool{}
	for _, h := range cfg.Headers {
		if strings.EqualFold(h[0], "Host") {
			req.Host = h[1] // Go ignores a Host entry in req.Header
			continue
		}
		// The first occurrence replaces defaults like User-Agent, further ones are added.
		if !seen[strings.ToLower(h[0])] {
			req.Header.Del(h[0])
			seen[strings.ToLower(h[0])] = true
		}
		req.Header.Add(h[0], h[1])
	}
	// Set on the request (not the transport), so Go drops it on redirects to another host.
	if cfg.Username != "" || cfg.Password != "" {
		req.SetBasicAuth(cfg.Username, cfg.Password)
	}

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck failed: %w", err)
	}
	defer resp.Body.Close()
	cfg.Debugf("GET %s -> %s in %s", u.Redacted(), resp.Status, time.Since(start).Round(time.Millisecond))

	var body []byte
	if len(cfg.Expect) > 0 || cfg.Verbose {
		body, err = io.ReadAll(io.LimitReader(resp.Body, maxResponse))
		if err != nil {
			return fmt.Errorf("could not read response body: %w", err)
		}
		cfg.Debugf("response body: %s", snippet(body))
	}

	if !cfg.ExpectStatus.Contains(resp.StatusCode) {
		return fmt.Errorf("unexpected status code %d (expected %s)", resp.StatusCode, cfg.ExpectStatus)
	}
	if err := checkCertExpiry(cfg, resp.TLS); err != nil {
		return err
	}
	if len(cfg.Expect) > 0 && !bytes.Contains(body, cfg.Expect) {
		return fmt.Errorf("response body does not contain %q", cfg.Expect)
	}
	return nil
}
