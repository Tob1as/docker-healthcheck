package check

import (
	"strings"
	"testing"
	"time"

	"github.com/Tob1as/docker-healthcheck/internal/config"
)

func TestCheckUDP(t *testing.T) {
	echo := listenUDP(t, "127.0.0.1:0", true)
	echoPort := portOf(t, echo.LocalAddr())
	silent := listenUDP(t, "127.0.0.1:0", false)
	silentPort := portOf(t, silent.LocalAddr())

	tests := []struct {
		name     string
		url      string
		send     []byte
		wantErr  bool
		wantText string
	}{
		{name: "response", url: "udp://127.0.0.1:" + echoPort, send: []byte("PING\n")},
		{name: "no response", url: "udp://127.0.0.1:" + silentPort, send: []byte("PING"), wantErr: true, wantText: "no response"},
		{name: "no data to send", url: "udp://127.0.0.1:" + echoPort, wantErr: true, wantText: "requires data to send"},
		{name: "missing port", url: "udp://127.0.0.1", send: []byte("PING"), wantErr: true, wantText: "port is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(config.Config{URL: tt.url, Send: tt.send, Timeout: 300 * time.Millisecond})
			if (err != nil) != tt.wantErr {
				t.Fatalf("Run() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("Run() error = %v, want it to contain %q", err, tt.wantText)
			}
		})
	}
}

func TestCheckUDPIPv6(t *testing.T) {
	echo := listenUDP(t, "[::1]:0", true)
	port := portOf(t, echo.LocalAddr())

	// via arguments, like on the command line
	args, err := config.ParseArgs([]string{"--protocol", "udp", "--host", "::1", "--port", port, "--send", `\x00PING`})
	if err != nil {
		t.Fatal(err)
	}
	if err := run(config.Load(config.WithArgs(args.Values, env(nil)))); err != nil {
		t.Errorf("Run() error = %v", err)
	}
}

func TestCheckUDPExpect(t *testing.T) {
	echo := listenUDP(t, "127.0.0.1:0", true)
	url := "udp://" + echo.LocalAddr().String()

	if err := run(config.Config{URL: url, Timeout: time.Second, Send: []byte("PING"), Expect: []byte("PING")}); err != nil {
		t.Errorf("Run() matching udp response error = %v", err)
	}
	if err := run(config.Config{URL: url, Timeout: time.Second, Send: []byte("PING"), Expect: []byte("PONG")}); err == nil {
		t.Error("Run() udp response without expected text expected error, got nil")
	}
}
