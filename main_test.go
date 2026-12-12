package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// runCLI calls run like the binary would be called and returns exit code, stdout and stderr.
func runCLI(t *testing.T, args []string, envVars map[string]string) (int, string, string) {
	t.Helper()
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var stdout, stderr bytes.Buffer
	getenv := func(key string) string { return envVars[key] }
	code := run(args, getenv, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// statusServer responds with the given status code.
func statusServer(t *testing.T, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRunVersion(t *testing.T) {
	code, stdout, stderr := runCLI(t, []string{"--version"}, nil)
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if want := "healthcheck version " + version + " (commit " + gitCommit + ", built " + buildDate + ")\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunHelp(t *testing.T) {
	for _, arg := range []string{"--help", "-h", "help"} {
		t.Run(arg, func(t *testing.T) {
			code, stdout, _ := runCLI(t, []string{arg}, nil)
			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if !strings.HasPrefix(stdout, "Usage: healthcheck [OPTIONS]") || !strings.Contains(stdout, "HEALTHCHECK_URL") {
				t.Errorf("stdout does not contain the help: %q", stdout)
			}
		})
	}
}

func TestRunInvalidArgument(t *testing.T) {
	for _, args := range [][]string{{"--unknown"}, {"--port"}, {"--skip-tls-verify=yes"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			code, stdout, stderr := runCLI(t, args, nil)
			if code != 1 {
				t.Errorf("exit code = %d, want 1 (Docker reserves 2)", code)
			}
			if !strings.Contains(stderr, "[healthcheck] ERROR:") || !strings.Contains(stderr, "Run 'healthcheck --help' for usage.") {
				t.Errorf("stderr = %q, want error and usage hint", stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
		})
	}
}

func TestRunHealthy(t *testing.T) {
	srv := statusServer(t, http.StatusOK)

	code, stdout, stderr := runCLI(t, []string{"--url", srv.URL}, nil)
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stderr, "[healthcheck] INFO: Healthcheck passed") {
		t.Errorf("stderr = %q, want 'Healthcheck passed'", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
}

func TestRunUnhealthy(t *testing.T) {
	srv := statusServer(t, http.StatusInternalServerError)

	code, _, stderr := runCLI(t, []string{"--url", srv.URL}, nil)
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr, "[healthcheck] ERROR: unexpected status code 500") {
		t.Errorf("stderr = %q, want error with status code", stderr)
	}
	if strings.Contains(stderr, "Healthcheck passed") {
		t.Errorf("stderr = %q, must not contain 'Healthcheck passed'", stderr)
	}
}

func TestRunQuiet(t *testing.T) {
	ok := statusServer(t, http.StatusOK)
	code, _, stderr := runCLI(t, []string{"--url", ok.URL, "--quiet"}, nil)
	if code != 0 || stderr != "" {
		t.Errorf("healthy with --quiet: exit code = %d, stderr = %q, want 0 and empty", code, stderr)
	}

	// errors are still logged
	failing := statusServer(t, http.StatusServiceUnavailable)
	code, _, stderr = runCLI(t, []string{"--url", failing.URL, "--quiet"}, nil)
	if code != 1 || !strings.Contains(stderr, "unexpected status code 503") {
		t.Errorf("unhealthy with --quiet: exit code = %d, stderr = %q, want 1 and error", code, stderr)
	}
}

func TestRunEnvironment(t *testing.T) {
	ok := statusServer(t, http.StatusOK)
	failing := statusServer(t, http.StatusInternalServerError)

	// environment variable only
	if code, _, stderr := runCLI(t, nil, map[string]string{"HEALTHCHECK_URL": ok.URL}); code != 0 {
		t.Errorf("env only: exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	// argument overrides environment variable
	if code, _, _ := runCLI(t, []string{"--url", failing.URL}, map[string]string{"HEALTHCHECK_URL": ok.URL}); code != 1 {
		t.Errorf("argument over env: exit code = %d, want 1", code)
	}
	// warnings for invalid environment values go to stderr, the check still runs
	code, _, stderr := runCLI(t, nil, map[string]string{"HEALTHCHECK_URL": ok.URL, "HEALTHCHECK_TIMEOUT": "abc"})
	if code != 0 || !strings.Contains(stderr, "WARN: Invalid value for --timeout / HEALTHCHECK_TIMEOUT") {
		t.Errorf("invalid env value: exit code = %d, stderr = %q, want 0 and warning", code, stderr)
	}
}
