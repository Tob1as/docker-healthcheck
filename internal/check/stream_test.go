package check

import (
	"crypto/tls"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

func TestCheckTCP(t *testing.T) {
	ln := listenTCP(t, "127.0.0.1:0")
	port := portOf(t, ln.Addr())

	if err := run(config.Config{URL: "tcp://127.0.0.1:" + port, Timeout: config.DefaultTimeout}); err != nil {
		t.Errorf("Run() open port error = %v", err)
	}
	if err := run(config.Config{URL: "tcp://:" + port, Timeout: config.DefaultTimeout}); err != nil {
		t.Errorf("Run() without host (localhost) error = %v", err)
	}

	// closed port
	ln2 := listenTCP(t, "127.0.0.1:0")
	closed := portOf(t, ln2.Addr())
	ln2.Close()
	if err := run(config.Config{URL: "tcp://127.0.0.1:" + closed, Timeout: time.Second}); err == nil {
		t.Error("Run() closed port expected error, got nil")
	}

	// missing port
	err := run(config.Config{URL: "tcp://127.0.0.1", Timeout: config.DefaultTimeout})
	if err == nil || !strings.Contains(err.Error(), "port is required") {
		t.Errorf("Run() without port error = %v, want 'port is required'", err)
	}
}

func TestCheckTCPIPv6(t *testing.T) {
	ln := listenTCP(t, "[::1]:0")
	port := portOf(t, ln.Addr())

	// host as plain IPv6 address (brackets are added automatically)
	cfg := config.Load(env(map[string]string{"HEALTHCHECK_PROTOCOL": "tcp", "HEALTHCHECK_HOST": "::1", "HEALTHCHECK_PORT": port}))
	if err := run(cfg); err != nil {
		t.Errorf("Run() IPv6 host error = %v", err)
	}
	// URL with brackets
	if err := run(config.Config{URL: "tcp://[::1]:" + port, Timeout: config.DefaultTimeout}); err != nil {
		t.Errorf("Run() IPv6 URL error = %v", err)
	}
}

func TestCheckTCPSendExpect(t *testing.T) {
	redis := tcpServer(t, redisLike)
	banner := tcpServer(t, func(conn net.Conn) { conn.Write([]byte("220 mail.example ESMTP ready\r\n")) })

	tests := []struct {
		name    string
		addr    string
		send    string
		expect  string
		wantErr bool
	}{
		{name: "send and expect", addr: redis, send: "PING\r\n", expect: "+PONG"},
		{name: "wrong response", addr: redis, send: "FOO\r\n", expect: "+PONG", wantErr: true},
		{name: "banner without send", addr: banner, expect: "220 "},
		{name: "banner mismatch", addr: banner, expect: "SSH-2.0", wantErr: true},
		{name: "send without expect", addr: redis, send: "PING\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(config.Config{URL: "tcp://" + tt.addr, Timeout: time.Second, Send: []byte(tt.send), Expect: []byte(tt.expect)})
			if (err != nil) != tt.wantErr {
				t.Errorf("Run() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	// via arguments with escape sequences
	args, _ := config.ParseArgs([]string{"--url", "tcp://" + redis, "--send", `PING\r\n`, "--expect", "+PONG"})
	if err := run(config.Load(config.WithArgs(args.Values, env(nil)))); err != nil {
		t.Errorf("Run() via arguments error = %v", err)
	}
}

func TestCheckTLSProtocol(t *testing.T) {
	ca := newTestCert(t, "test-ca", time.Now().Add(365*24*time.Hour), true, nil)
	server := newTestCert(t, "server", time.Now().Add(5*24*time.Hour), false, ca)
	addr := tlsServer(t, &tls.Config{Certificates: []tls.Certificate{server.tlsCert}}, redisLike)
	url := "tls://" + addr

	tests := []struct {
		name    string
		cfg     config.Config
		wantErr bool
	}{
		{name: "untrusted", cfg: config.Config{URL: url}, wantErr: true},
		{name: "ca-cert", cfg: config.Config{URL: url, TLS: config.TLSOptions{CACert: ca.certFile}}},
		{name: "skip-tls-verify", cfg: config.Config{URL: url, TLS: config.TLSOptions{SkipVerify: true}}},
		{name: "send and expect", cfg: config.Config{URL: url, TLS: config.TLSOptions{CACert: ca.certFile}, Send: []byte("PING\r\n"), Expect: []byte("+PONG")}},
		{name: "cert-min-days", cfg: config.Config{URL: url, TLS: config.TLSOptions{CACert: ca.certFile, CertMinDays: 14}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.cfg.Timeout = time.Second
			err := run(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("Run() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	// via environment variables, IP host from the URL parts
	_, port, _ := net.SplitHostPort(addr)
	cfg := config.Load(env(map[string]string{
		"HEALTHCHECK_PROTOCOL": "tls", "HEALTHCHECK_HOST": "127.0.0.1", "HEALTHCHECK_PORT": port,
		"HEALTHCHECK_CA_CERT": ca.certFile, "HEALTHCHECK_SEND": `PING\r\n`, "HEALTHCHECK_EXPECT": "+PONG",
	}))
	if err := run(cfg); err != nil {
		t.Errorf("Run() via environment variables error = %v", err)
	}
}
