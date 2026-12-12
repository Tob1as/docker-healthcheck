package check

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

func TestCheckTLS(t *testing.T) {
	// httptest uses a self-signed certificate.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout}); err == nil {
		t.Error("Run() with TLS verification expected certificate error, got nil")
	}
	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, TLS: config.TLSOptions{SkipVerify: true}}); err != nil {
		t.Errorf("Run() with HEALTHCHECK_SKIP_TLS_VERIFY expected success, got %v", err)
	}
}

func TestCheckCACert(t *testing.T) {
	ca := newTestCert(t, "test-ca", time.Now().Add(365*24*time.Hour), true, nil)
	server := newTestCert(t, "server", time.Now().Add(365*24*time.Hour), false, ca)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{server.tlsCert}}
	srv.StartTLS()
	defer srv.Close()

	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout}); err == nil {
		t.Error("Run() without --ca-cert expected certificate error, got nil")
	}
	cfg := config.Load(env(map[string]string{"HEALTHCHECK_URL": srv.URL, "HEALTHCHECK_CA_CERT": ca.certFile}))
	if err := run(cfg); err != nil {
		t.Errorf("Run() with --ca-cert error = %v", err)
	}

	// invalid CA files
	missing := config.TLSOptions{CACert: filepath.Join(t.TempDir(), "missing")}
	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, TLS: missing}); err == nil || !strings.Contains(err.Error(), "--ca-cert") {
		t.Errorf("Run() with missing --ca-cert error = %v", err)
	}
	noCert := config.TLSOptions{CACert: server.keyFile}
	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, TLS: noCert}); err == nil || !strings.Contains(err.Error(), "no PEM certificate") {
		t.Errorf("Run() with --ca-cert without certificate error = %v", err)
	}
}

func TestCheckMTLS(t *testing.T) {
	ca := newTestCert(t, "test-ca", time.Now().Add(365*24*time.Hour), true, nil)
	server := newTestCert(t, "server", time.Now().Add(365*24*time.Hour), false, ca)
	client := newTestCert(t, "client", time.Now().Add(365*24*time.Hour), false, ca)
	pool := x509.NewCertPool()
	pool.AddCert(ca.cert)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{
		Certificates: []tls.Certificate{server.tlsCert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
	}
	srv.StartTLS()
	defer srv.Close()

	base := config.TLSOptions{CACert: ca.certFile}
	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, TLS: base}); err == nil {
		t.Error("Run() without client certificate expected error, got nil")
	}
	withClient := base
	withClient.Cert, withClient.Key = client.certFile, client.keyFile
	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, TLS: withClient}); err != nil {
		t.Errorf("Run() with client certificate error = %v", err)
	}
	onlyCert := base
	onlyCert.Cert = client.certFile
	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, TLS: onlyCert}); err == nil || !strings.Contains(err.Error(), "must be used together") {
		t.Errorf("Run() with --cert only error = %v, want 'must be used together'", err)
	}
}

func TestCheckCertMinDays(t *testing.T) {
	ca := newTestCert(t, "test-ca", time.Now().Add(365*24*time.Hour), true, nil)
	shortLived := newTestCert(t, "short-lived", time.Now().Add(5*24*time.Hour), false, ca)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{shortLived.tlsCert}}
	srv.StartTLS()
	defer srv.Close()

	tests := []struct {
		days    int
		wantErr bool
	}{
		{0, false}, // disabled
		{3, false},
		{14, true},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.days), func(t *testing.T) {
			opts := config.TLSOptions{CACert: ca.certFile, CertMinDays: tt.days}
			err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, TLS: opts})
			if (err != nil) != tt.wantErr {
				t.Errorf("Run() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), "expires") {
				t.Errorf("Run() error = %v, want 'expires'", err)
			}
		})
	}

	// also with --skip-tls-verify (certificate is not trusted, but its expiry is still checked)
	opts := config.TLSOptions{SkipVerify: true, CertMinDays: 14}
	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, TLS: opts}); err == nil {
		t.Error("Run() with skip-tls-verify and cert-min-days expected error, got nil")
	}
}
