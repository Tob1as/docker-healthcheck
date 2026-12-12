package check

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

func TestCheckStatusCodes(t *testing.T) {
	tests := []struct {
		status  int
		wantErr bool
	}{
		{http.StatusOK, false},
		{http.StatusNoContent, false},
		{http.StatusNotFound, true},
		{http.StatusInternalServerError, true},
		{http.StatusServiceUnavailable, true},
	}
	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()

			err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout})
			if (err != nil) != tt.wantErr {
				t.Errorf("Run() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckExpectStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout}); err == nil || !strings.Contains(err.Error(), "expected 200-299") {
		t.Errorf("Run() default status error = %v, want 'expected 200-299'", err)
	}
	cfg := config.Load(env(map[string]string{"HEALTHCHECK_URL": srv.URL, "HEALTHCHECK_EXPECT_STATUS": "200,401"}))
	if err := run(cfg); err != nil {
		t.Errorf("Run() with expect-status 200,401 error = %v", err)
	}
	cfg = config.Load(env(map[string]string{"HEALTHCHECK_URL": srv.URL, "HEALTHCHECK_EXPECT_STATUS": "invalid"}))
	if err := run(cfg); err == nil {
		t.Error("Run() with invalid expect-status (falls back to 200-299) expected error, got nil")
	}
}

func TestCheckExpectBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"status":"UP"}`)
	}))
	defer srv.Close()

	if err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, Expect: []byte(`"UP"`)}); err != nil {
		t.Errorf("Run() expect matching body error = %v", err)
	}
	err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, Expect: []byte("DOWN")})
	if err == nil || !strings.Contains(err.Error(), "does not contain") {
		t.Errorf("Run() expect not in body error = %v, want 'does not contain'", err)
	}
}

func TestCheckRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if ua := r.Header.Get("User-Agent"); ua != "healthcheck" {
			t.Errorf("User-Agent = %q, want %q", ua, "healthcheck")
		}
		if r.URL.Path != "/healthz" {
			t.Errorf("path = %q, want /healthz", r.URL.Path)
		}
	}))
	defer srv.Close()

	if err := run(config.Config{URL: srv.URL + "/healthz", Timeout: config.DefaultTimeout}); err != nil {
		t.Errorf("Run() error = %v", err)
	}
}

func TestCheckHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checks := map[string]string{
			"X-Api-Key":     r.Header.Get("X-Api-Key"),
			"Authorization": r.Header.Get("Authorization"),
			"User-Agent":    r.Header.Get("User-Agent"),
			"Host":          r.Host,
			"X-Multi":       strings.Join(r.Header.Values("X-Multi"), ","),
		}
		want := map[string]string{
			"X-Api-Key":     "abc",
			"Authorization": "Bearer secret-token",
			"User-Agent":    "custom-agent",
			"Host":          "app.example",
			"X-Multi":       "1,2",
		}
		for k, v := range want {
			if checks[k] != v {
				t.Errorf("header %s = %q, want %q", k, checks[k], v)
				w.WriteHeader(http.StatusBadRequest)
			}
		}
	}))
	defer srv.Close()

	file := filepath.Join(t.TempDir(), "headers")
	if err := os.WriteFile(file, []byte("Authorization: Bearer secret-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// arguments (repeatable) + header file
	args, err := config.ParseArgs([]string{"--url", srv.URL, "--header", "X-Api-Key: abc", "--header", "User-Agent: custom-agent",
		"--header", "Host: app.example", "--header", "X-Multi: 1", "--header", "X-Multi: 2", "--header-file", file})
	if err != nil {
		t.Fatal(err)
	}
	if err := run(config.Load(config.WithArgs(args.Values, env(nil)))); err != nil {
		t.Errorf("Run() with header arguments error = %v", err)
	}

	// environment variable with \n as separator
	cfg := config.Load(env(map[string]string{
		"HEALTHCHECK_URL":         srv.URL,
		"HEALTHCHECK_HEADER":      `X-Api-Key: abc\nUser-Agent: custom-agent\nHost: app.example\nX-Multi: 1\nX-Multi: 2`,
		"HEALTHCHECK_HEADER_FILE": file,
	}))
	if err := run(cfg); err != nil {
		t.Errorf("Run() with header environment variable error = %v", err)
	}
}

func TestCheckBasicAuth(t *testing.T) {
	srv := basicAuthServer(t, "admin", "s3cr3t")

	tests := []struct {
		name     string
		user     string
		pass     string
		wantErr  bool
		wantText string
	}{
		{name: "correct credentials", user: "admin", pass: "s3cr3t"},
		{name: "wrong password", user: "admin", pass: "wrong", wantErr: true, wantText: "401"},
		{name: "no credentials", wantErr: true, wantText: "401"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(config.Config{URL: srv.URL, Timeout: config.DefaultTimeout, Username: tt.user, Password: tt.pass})
			if (err != nil) != tt.wantErr {
				t.Fatalf("Run() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("Run() error = %v, want it to contain %q", err, tt.wantText)
			}
			if err != nil && strings.Contains(err.Error(), "s3cr3t") {
				t.Errorf("Run() error leaks the password: %v", err)
			}
		})
	}
}

func TestCheckBasicAuthInURL(t *testing.T) {
	srv := basicAuthServer(t, "admin", "s3cr3t")
	url := strings.Replace(srv.URL, "http://", "http://admin:s3cr3t@", 1)

	if err := run(config.Config{URL: url, Timeout: config.DefaultTimeout}); err != nil {
		t.Errorf("Run() with credentials in URL error = %v", err)
	}
}

func TestCheckBasicAuthPasswordFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// username as argument, password from file via environment variable
	srv := basicAuthServer(t, "admin", "from-file")
	args, err := config.ParseArgs([]string{"--url", srv.URL, "--username", "admin"})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Load(config.WithArgs(args.Values, env(map[string]string{"HEALTHCHECK_PASSWORD_FILE": file})))
	if err := run(cfg); err != nil {
		t.Errorf("Run() error = %v", err)
	}
}

func TestCheckFollowsRedirect(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new", http.StatusFound)
	})
	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if err := run(config.Config{URL: srv.URL + "/old", Timeout: config.DefaultTimeout}); err != nil {
		t.Errorf("Run() error = %v", err)
	}

	// --verbose shows the redirect target
	out := captureLog(t, func() {
		if err := run(config.Config{URL: srv.URL + "/old", Timeout: config.DefaultTimeout, Verbose: true}); err != nil {
			t.Errorf("Run() error = %v", err)
		}
	})
	if want := "redirect 302 -> " + srv.URL + "/new"; !strings.Contains(out, want) {
		t.Errorf("verbose output %q is missing %q", out, want)
	}
}

func TestCheckRedirectLoop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Path, http.StatusFound)
	}))
	defer srv.Close()

	err := run(config.Config{URL: srv.URL + "/loop", Timeout: config.DefaultTimeout})
	if err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Errorf("Run() error = %v, want 'stopped after 10 redirects'", err)
	}
}

func TestCheckTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	start := time.Now()
	err := run(config.Config{URL: srv.URL, Timeout: 100 * time.Millisecond})
	if err == nil {
		t.Fatal("Run() expected timeout error, got nil")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Run() took %v, timeout was not applied", elapsed)
	}
}

func TestCheckConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	if err := run(config.Config{URL: url, Timeout: config.DefaultTimeout}); err == nil {
		t.Error("Run() expected error for closed server, got nil")
	}
}

func TestCheckHTTPIPv6(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	l, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 not available: %v", err)
	}
	srv.Listener = l
	srv.Start()
	defer srv.Close()

	cfg := config.Load(env(map[string]string{"HEALTHCHECK_HOST": "::1", "HEALTHCHECK_PORT": portOf(t, l.Addr())}))
	if err := run(cfg); err != nil {
		t.Errorf("Run() IPv6 host error = %v", err)
	}
}

func TestVerbose(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "all good")
	}))
	defer srv.Close()

	cfg := config.Load(env(map[string]string{
		"HEALTHCHECK_URL":      strings.Replace(srv.URL, "http://", "http://admin:s3cr3t@", 1),
		"HEALTHCHECK_VERBOSE":  "true",
		"HEALTHCHECK_HEADER":   "X-Api-Key: top-secret",
		"HEALTHCHECK_PASSWORD": "pw-secret",
	}))
	out := captureLog(t, func() {
		if err := run(cfg); err != nil {
			t.Errorf("Run() error = %v", err)
		}
	})
	for _, want := range []string{"DEBUG", "200 OK", "all good"} {
		if !strings.Contains(out, want) {
			t.Errorf("verbose output %q is missing %q", out, want)
		}
	}
	for _, secret := range []string{"s3cr3t", "top-secret", "pw-secret"} {
		if strings.Contains(out, secret) {
			t.Errorf("verbose output leaks %q: %s", secret, out)
		}
	}

	// without --verbose no debug output
	cfg.Verbose = false
	if out := captureLog(t, func() { run(cfg) }); strings.Contains(out, "DEBUG") {
		t.Errorf("output without --verbose contains debug lines: %s", out)
	}
}
