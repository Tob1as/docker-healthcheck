package check

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

// buildTLSConfig creates the TLS configuration for https and tls checks.
func buildTLSConfig(o config.TLSOptions, serverName string) (*tls.Config, error) {
	tc := &tls.Config{
		InsecureSkipVerify: o.SkipVerify,
		ServerName:         serverName,
	}

	if o.CACert != "" {
		data, err := os.ReadFile(o.CACert)
		if err != nil {
			return nil, fmt.Errorf("could not read --ca-cert: %w", err)
		}
		// Add to the system CAs (if any, scratch images have none).
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(data) {
			return nil, fmt.Errorf("no PEM certificate found in --ca-cert %s", o.CACert)
		}
		tc.RootCAs = pool
	}

	if o.Cert != "" || o.Key != "" {
		if o.Cert == "" || o.Key == "" {
			return nil, errors.New("--cert and --key must be used together")
		}
		pair, err := tls.LoadX509KeyPair(o.Cert, o.Key)
		if err != nil {
			return nil, fmt.Errorf("could not load --cert / --key: %w", err)
		}
		tc.Certificates = []tls.Certificate{pair}
	}

	return tc, nil
}

// checkCertExpiry returns an error if the server certificate expires within --cert-min-days (0 = disabled).
func checkCertExpiry(cfg config.Config, state *tls.ConnectionState) error {
	if state == nil || len(state.PeerCertificates) == 0 {
		return nil
	}
	leaf := state.PeerCertificates[0]
	daysLeft := int(time.Until(leaf.NotAfter).Hours() / 24)
	cfg.Debugf("TLS certificate %q valid until %s (%d days left)", leaf.Subject.CommonName, leaf.NotAfter.Format(time.RFC3339), daysLeft)
	if cfg.TLS.CertMinDays > 0 && time.Until(leaf.NotAfter) < time.Duration(cfg.TLS.CertMinDays)*24*time.Hour {
		return fmt.Errorf("TLS certificate %q expires on %s (%d days left, minimum is %d)",
			leaf.Subject.CommonName, leaf.NotAfter.Format(time.RFC3339), daysLeft, cfg.TLS.CertMinDays)
	}
	return nil
}
