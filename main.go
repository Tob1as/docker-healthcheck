package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/Tob1as/docker-healthcheck/internal/check"
	"github.com/Tob1as/docker-healthcheck/internal/config"
)

// Set at build time via -ldflags "-X main.version=... -X main.gitCommit=... -X main.buildDate=...".
var (
	version   = "dev"
	gitCommit = "unknown"
	buildDate = "unknown"
)

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

// run executes the healthcheck and returns the exit code.
// Docker HEALTHCHECK: 0 = healthy, 1 = unhealthy, 2 = reserved (must not be used).
func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	log.SetOutput(stderr) // warnings, debug output and the result

	parsed, err := config.ParseArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "[healthcheck] ERROR: %v\nRun 'healthcheck --help' for usage.\n", err)
		return 1
	}

	if parsed.ShowVersion {
		fmt.Fprintf(stdout, "healthcheck version %s (commit %s, built %s)\n", version, gitCommit, buildDate)
		return 0
	}

	if parsed.Help {
		config.PrintUsage(stdout)
		return 0
	}

	cfg := config.Load(config.WithArgs(parsed.Values, getenv))

	if err := check.Run(cfg); err != nil {
		log.Printf("[healthcheck] ERROR: %v", err)
		return 1
	}

	if !cfg.Quiet {
		log.Println("[healthcheck] INFO: Healthcheck passed")
	}
	return 0
}
