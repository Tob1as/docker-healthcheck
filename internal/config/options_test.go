package config

import (
	"strings"
	"testing"
	"time"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantValues  map[string]string
		wantHelp    bool
		wantVersion bool
		wantErr     bool
	}{
		{name: "no args", args: nil, wantValues: map[string]string{}},
		{name: "double dash", args: []string{"--port", "80", "--path=/healthz"},
			wantValues: map[string]string{"HEALTHCHECK_PORT": "80", "HEALTHCHECK_PATH": "/healthz"}},
		{name: "single dash", args: []string{"-host", "app"},
			wantValues: map[string]string{"HEALTHCHECK_HOST": "app"}},
		{name: "all options", args: []string{
			"--url", "http://x:1/", "--protocol", "https", "--host", "h", "--port", "1",
			"--path", "/p", "--skip-tls-verify", "--timeout", "5s"},
			wantValues: map[string]string{
				"HEALTHCHECK_URL": "http://x:1/", "HEALTHCHECK_PROTOCOL": "https", "HEALTHCHECK_HOST": "h",
				"HEALTHCHECK_PORT": "1", "HEALTHCHECK_PATH": "/p", "HEALTHCHECK_SKIP_TLS_VERIFY": "true",
				"HEALTHCHECK_TIMEOUT": "5s"}},
		{name: "bool explicit false", args: []string{"--skip-tls-verify=false"},
			wantValues: map[string]string{"HEALTHCHECK_SKIP_TLS_VERIFY": "false"}},
		{name: "tcp/udp options", args: []string{"--protocol", "udp", "--port", "53", "--send", `PING\n`},
			wantValues: map[string]string{"HEALTHCHECK_PROTOCOL": "udp", "HEALTHCHECK_PORT": "53", "HEALTHCHECK_SEND": `PING\n`}},
		{name: "repeatable header", args: []string{"--header", "X-A: 1", "--header=X-B: 2"},
			wantValues: map[string]string{"HEALTHCHECK_HEADER": "X-A: 1\nX-B: 2"}},
		{name: "new options", args: []string{"--expect", "ok", "--expect-status", "200-399", "--quiet", "--verbose",
			"--ca-cert", "ca.pem", "--cert", "c.pem", "--key", "k.pem", "--cert-min-days", "14", "--header-file", "h"},
			wantValues: map[string]string{"HEALTHCHECK_EXPECT": "ok", "HEALTHCHECK_EXPECT_STATUS": "200-399",
				"HEALTHCHECK_QUIET": "true", "HEALTHCHECK_VERBOSE": "true", "HEALTHCHECK_CA_CERT": "ca.pem",
				"HEALTHCHECK_CERT": "c.pem", "HEALTHCHECK_KEY": "k.pem", "HEALTHCHECK_CERT_MIN_DAYS": "14",
				"HEALTHCHECK_HEADER_FILE": "h"}},
		{name: "--help", args: []string{"--help"}, wantValues: map[string]string{}, wantHelp: true},
		{name: "-h", args: []string{"-h"}, wantValues: map[string]string{}, wantHelp: true},
		{name: "help", args: []string{"help"}, wantValues: map[string]string{}, wantHelp: true},
		{name: "--version", args: []string{"--version"}, wantValues: map[string]string{}, wantVersion: true},
		{name: "unknown flag", args: []string{"--unknown"}, wantErr: true},
		{name: "missing value", args: []string{"--port"}, wantErr: true},
		{name: "invalid bool", args: []string{"--skip-tls-verify=yes"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseArgs(tt.args)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseArgs() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got.Help != tt.wantHelp || got.ShowVersion != tt.wantVersion {
				t.Errorf("help = %v, version = %v, want %v, %v", got.Help, got.ShowVersion, tt.wantHelp, tt.wantVersion)
			}
			if len(got.Values) != len(tt.wantValues) {
				t.Errorf("values = %v, want %v", got.Values, tt.wantValues)
			}
			for k, v := range tt.wantValues {
				if got.Values[k] != v {
					t.Errorf("values[%s] = %q, want %q", k, got.Values[k], v)
				}
			}
		})
	}
}

func TestPrecedence(t *testing.T) {
	environment := env(map[string]string{
		"HEALTHCHECK_HOST":            "from-env",
		"HEALTHCHECK_PORT":            "9000",
		"HEALTHCHECK_SKIP_TLS_VERIFY": "true",
		"HEALTHCHECK_TIMEOUT":         "10s",
	})

	// argument > environment variable > default
	args, err := ParseArgs([]string{"--port", "80", "--skip-tls-verify=false"})
	if err != nil {
		t.Fatal(err)
	}
	cfg := Load(WithArgs(args.Values, environment))

	if want := "http://from-env:80/"; cfg.URL != want {
		t.Errorf("url = %q, want %q", cfg.URL, want)
	}
	if cfg.TLS.SkipVerify {
		t.Error("SkipVerify = true, want false (argument overrides environment variable)")
	}
	if cfg.Timeout != 10*time.Second {
		t.Errorf("timeout = %v, want 10s (from environment variable)", cfg.Timeout)
	}

	// url argument overrides url parts from the environment
	args, _ = ParseArgs([]string{"--url", "http://arg:1/x"})
	if got := Load(WithArgs(args.Values, environment)).URL; got != "http://arg:1/x" {
		t.Errorf("url = %q, want http://arg:1/x", got)
	}
}

func TestPrintUsage(t *testing.T) {
	var buf strings.Builder
	PrintUsage(&buf)
	out := buf.String()
	for _, o := range options {
		for _, want := range []string{"--" + o.name, o.env, o.desc} {
			if !strings.Contains(out, want) {
				t.Errorf("help output is missing %q", want)
			}
		}
	}
}
