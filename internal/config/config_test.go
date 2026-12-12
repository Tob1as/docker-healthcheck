package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// env returns a getenv function backed by a map.
func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestBuildURL(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"defaults", nil, "http://localhost:8080/"},
		{"https default port", map[string]string{"HEALTHCHECK_PROTOCOL": "https"}, "https://localhost:443/"},
		{"https explicit port", map[string]string{"HEALTHCHECK_PROTOCOL": "https", "HEALTHCHECK_PORT": "8443"}, "https://localhost:8443/"},
		{"all parts", map[string]string{
			"HEALTHCHECK_PROTOCOL": "http",
			"HEALTHCHECK_HOST":     "app",
			"HEALTHCHECK_PORT":     "80",
			"HEALTHCHECK_PATH":     "/healthz",
		}, "http://app:80/healthz"},
		{"full URL overrides parts", map[string]string{
			"HEALTHCHECK_URL":  "http://example:1234/status",
			"HEALTHCHECK_HOST": "ignored",
			"HEALTHCHECK_PORT": "9999",
		}, "http://example:1234/status"},
		{"protocol is case-insensitive", map[string]string{"HEALTHCHECK_PROTOCOL": "HTTPS"}, "https://localhost:443/"},
		{"IPv4 host", map[string]string{"HEALTHCHECK_HOST": "127.0.0.1"}, "http://127.0.0.1:8080/"},
		{"IPv6 host gets brackets", map[string]string{"HEALTHCHECK_HOST": "::1"}, "http://[::1]:8080/"},
		{"IPv6 host with brackets", map[string]string{"HEALTHCHECK_HOST": "[::1]"}, "http://[::1]:8080/"},
		{"tcp", map[string]string{"HEALTHCHECK_PROTOCOL": "tcp", "HEALTHCHECK_HOST": "db", "HEALTHCHECK_PORT": "5432"}, "tcp://db:5432"},
		{"tcp ignores path", map[string]string{"HEALTHCHECK_PROTOCOL": "tcp", "HEALTHCHECK_PORT": "5432", "HEALTHCHECK_PATH": "/x"}, "tcp://localhost:5432"},
		{"tcp has no default port", map[string]string{"HEALTHCHECK_PROTOCOL": "tcp"}, "tcp://localhost:"},
		{"udp IPv6", map[string]string{"HEALTHCHECK_PROTOCOL": "udp", "HEALTHCHECK_HOST": "2001:db8::1", "HEALTHCHECK_PORT": "53"}, "udp://[2001:db8::1]:53"},
		{"tls default port", map[string]string{"HEALTHCHECK_PROTOCOL": "tls", "HEALTHCHECK_HOST": "app"}, "tls://app:443"},
		{"tls explicit port", map[string]string{"HEALTHCHECK_PROTOCOL": "TLS", "HEALTHCHECK_PORT": "636"}, "tls://localhost:636"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := buildURL(env(tt.vars)); got != tt.want {
				t.Errorf("buildURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseTimeout(t *testing.T) {
	tests := []struct {
		in      string
		want    time.Duration
		wantErr bool
	}{
		{"5s", 5 * time.Second, false},
		{"500ms", 500 * time.Millisecond, false},
		{"1m", time.Minute, false},
		{"5", 5 * time.Second, false},
		{"0", 0, true},
		{"0s", 0, true},
		{"-1s", 0, true},
		{"-1", 0, true},
		{"abc", 0, true},
		{"", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := parseTimeout(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseTimeout(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("parseTimeout(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name        string
		vars        map[string]string
		wantSkipTLS bool
		wantTimeout time.Duration
	}{
		{"defaults", nil, false, DefaultTimeout},
		{"skip tls true", map[string]string{"HEALTHCHECK_SKIP_TLS_VERIFY": "true"}, true, DefaultTimeout},
		{"skip tls 1", map[string]string{"HEALTHCHECK_SKIP_TLS_VERIFY": "1"}, true, DefaultTimeout},
		{"skip tls invalid falls back", map[string]string{"HEALTHCHECK_SKIP_TLS_VERIFY": "yes"}, false, DefaultTimeout},
		{"timeout", map[string]string{"HEALTHCHECK_TIMEOUT": "10s"}, false, 10 * time.Second},
		{"timeout invalid falls back", map[string]string{"HEALTHCHECK_TIMEOUT": "abc"}, false, DefaultTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Load(env(tt.vars))
			if cfg.TLS.SkipVerify != tt.wantSkipTLS {
				t.Errorf("SkipVerify = %v, want %v", cfg.TLS.SkipVerify, tt.wantSkipTLS)
			}
			if cfg.Timeout != tt.wantTimeout {
				t.Errorf("timeout = %v, want %v", cfg.Timeout, tt.wantTimeout)
			}
		})
	}
}

func TestLoadPassword(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "password")
	if err := os.WriteFile(file, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"none", nil, ""},
		{"password", map[string]string{"HEALTHCHECK_PASSWORD": "plain"}, "plain"},
		{"password file, trailing newline removed", map[string]string{"HEALTHCHECK_PASSWORD_FILE": file}, "from-file"},
		{"password wins over file", map[string]string{"HEALTHCHECK_PASSWORD": "plain", "HEALTHCHECK_PASSWORD_FILE": file}, "plain"},
		{"missing file", map[string]string{"HEALTHCHECK_PASSWORD_FILE": filepath.Join(dir, "missing")}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Load(env(tt.vars)).Password; got != tt.want {
				t.Errorf("password = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadSend(t *testing.T) {
	if got := Load(env(map[string]string{"HEALTHCHECK_SEND": `PING\r\n`})).Send; string(got) != "PING\r\n" {
		t.Errorf("send = %q, want %q", got, "PING\r\n")
	}
	if got := Load(env(map[string]string{"HEALTHCHECK_SEND": `\q`})).Send; got != nil {
		t.Errorf("send with invalid escape = %q, want nil", got)
	}
}

func TestLoadQuietVerbose(t *testing.T) {
	cfg := Load(env(map[string]string{"HEALTHCHECK_QUIET": "1", "HEALTHCHECK_VERBOSE": "true"}))
	if !cfg.Quiet || !cfg.Verbose {
		t.Errorf("quiet = %v, verbose = %v, want true, true", cfg.Quiet, cfg.Verbose)
	}
	args, _ := ParseArgs([]string{"--quiet"})
	if cfg := Load(WithArgs(args.Values, env(nil))); !cfg.Quiet {
		t.Error("quiet = false, want true (argument)")
	}
}

func TestUnescape(t *testing.T) {
	tests := []struct {
		in      string
		want    []byte
		wantErr bool
	}{
		{"PING", []byte("PING"), false},
		{`PING\r\n`, []byte("PING\r\n"), false},
		{`\x00\x01\xff`, []byte{0x00, 0x01, 0xff}, false},
		{`a\\b`, []byte(`a\b`), false},
		{`say "hi"`, []byte(`say "hi"`), false},
		{"äö", []byte("äö"), false},
		{`\q`, nil, true},
		{`\x`, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := unescape(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("unescape(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if string(got) != string(tt.want) {
				t.Errorf("unescape(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseStatusRanges(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"200", "200", false},
		{"200-399", "200-399", false},
		{"200, 204 ,401", "200,204,401", false},
		{"200-299,401", "200-299,401", false},
		{"abc", "", true},
		{"399-200", "", true},
		{"99", "", true},
		{"600", "", true},
		{"200-", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := parseStatusRanges(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseStatusRanges(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if !tt.wantErr && got.String() != tt.want {
				t.Errorf("parseStatusRanges(%q) = %s, want %s", tt.in, got, tt.want)
			}
		})
	}
}

func TestStatusRangesContains(t *testing.T) {
	ranges, _ := parseStatusRanges("200-299,401")
	for code, want := range map[int]bool{199: false, 200: true, 250: true, 299: true, 300: false, 401: true, 404: false} {
		if got := ranges.Contains(code); got != want {
			t.Errorf("Contains(%d) = %v, want %v", code, got, want)
		}
	}
}

func TestParseHeaders(t *testing.T) {
	got := parseHeaders("X-A: 1\n\n  X-B:two words  \ninvalid\nBad Name: x\nX-Empty:", "test")
	want := [][2]string{{"X-A", "1"}, {"X-B", "two words"}, {"X-Empty", ""}}
	if len(got) != len(want) {
		t.Fatalf("parseHeaders() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("parseHeaders()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}
