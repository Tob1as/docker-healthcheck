package check

import (
	"strings"
	"testing"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

func TestCheckInvalidURL(t *testing.T) {
	err := run(config.Config{URL: "http://admin:s3cr3t@[::1", Timeout: config.DefaultTimeout})
	if err == nil || !strings.Contains(err.Error(), "invalid URL") {
		t.Errorf("Run() error = %v, want 'invalid URL'", err)
	}
	if err != nil && strings.Contains(err.Error(), "s3cr3t") {
		t.Errorf("Run() error leaks the password: %v", err)
	}
}

func TestCheckUnsupportedProtocol(t *testing.T) {
	err := run(config.Config{URL: "ftp://localhost:21/", Timeout: config.DefaultTimeout})
	if err == nil || !strings.Contains(err.Error(), "unsupported protocol") {
		t.Errorf("Run() error = %v, want 'unsupported protocol'", err)
	}
}
