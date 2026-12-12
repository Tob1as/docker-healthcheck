package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DefaultTimeout is used if no (valid) --timeout is given.
const DefaultTimeout = 3 * time.Second

// Config is the complete configuration of a check.
type Config struct {
	URL          string
	Timeout      time.Duration
	Expect       []byte
	Quiet        bool
	Verbose      bool
	ExpectStatus StatusRanges
	Headers      [][2]string
	Username     string
	Password     string
	TLS          TLSOptions
	Send         []byte
}

// TLSOptions are used for https and tls checks.
type TLSOptions struct {
	SkipVerify  bool
	CACert      string
	Cert        string
	Key         string
	CertMinDays int
}

// StatusRange is an inclusive range of HTTP status codes.
type StatusRange struct{ Min, Max int }

// StatusRanges is a list of accepted HTTP status codes.
type StatusRanges []StatusRange

// DefaultExpectStatus accepts all 2xx status codes.
var DefaultExpectStatus = StatusRanges{{200, 299}}

// Contains reports whether code is in one of the ranges.
func (r StatusRanges) Contains(code int) bool {
	for _, sr := range r {
		if code >= sr.Min && code <= sr.Max {
			return true
		}
	}
	return false
}

// String returns the ranges in the same format as --expect-status, e.g. "200-299,401".
func (r StatusRanges) String() string {
	parts := make([]string, len(r))
	for i, sr := range r {
		if sr.Min == sr.Max {
			parts[i] = strconv.Itoa(sr.Min)
		} else {
			parts[i] = fmt.Sprintf("%d-%d", sr.Min, sr.Max)
		}
	}
	return strings.Join(parts, ",")
}

// Debugf logs only with --verbose.
func (c Config) Debugf(format string, args ...any) {
	if c.Verbose {
		log.Printf("[healthcheck] DEBUG: "+format, args...)
	}
}

// Load reads the configuration via lookup (environment variable name -> value),
// see WithArgs. Invalid values are logged and replaced by their defaults.
func Load(getenv func(string) string) Config {
	cfg := Config{
		URL:          buildURL(getenv),
		Timeout:      DefaultTimeout,
		ExpectStatus: DefaultExpectStatus,
		Quiet:        boolOption(getenv, "quiet", "HEALTHCHECK_QUIET"),
		Verbose:      boolOption(getenv, "verbose", "HEALTHCHECK_VERBOSE"),
		Username:     getenv("HEALTHCHECK_USERNAME"),
		Password:     getenv("HEALTHCHECK_PASSWORD"),
		TLS: TLSOptions{
			SkipVerify: boolOption(getenv, "skip-tls-verify", "HEALTHCHECK_SKIP_TLS_VERIFY"),
			CACert:     getenv("HEALTHCHECK_CA_CERT"),
			Cert:       getenv("HEALTHCHECK_CERT"),
			Key:        getenv("HEALTHCHECK_KEY"),
		},
	}

	if val := getenv("HEALTHCHECK_TIMEOUT"); val != "" {
		parsed, err := parseTimeout(val)
		if err == nil {
			cfg.Timeout = parsed
		} else {
			log.Printf("[healthcheck] WARN: Invalid value for --timeout / HEALTHCHECK_TIMEOUT: %s (using %s)", val, DefaultTimeout)
		}
	}

	if val := getenv("HEALTHCHECK_EXPECT_STATUS"); val != "" {
		parsed, err := parseStatusRanges(val)
		if err == nil {
			cfg.ExpectStatus = parsed
		} else {
			log.Printf("[healthcheck] WARN: Invalid value for --expect-status / HEALTHCHECK_EXPECT_STATUS: %s (using 200-299)", val)
		}
	}

	if val := getenv("HEALTHCHECK_CERT_MIN_DAYS"); val != "" {
		days, err := strconv.Atoi(val)
		if err == nil && days >= 0 {
			cfg.TLS.CertMinDays = days
		} else {
			log.Printf("[healthcheck] WARN: Invalid value for --cert-min-days / HEALTHCHECK_CERT_MIN_DAYS: %s (check disabled)", val)
		}
	}

	if cfg.Password == "" {
		if file := getenv("HEALTHCHECK_PASSWORD_FILE"); file != "" {
			data, err := os.ReadFile(file)
			if err == nil {
				// Files usually end with a newline, which is not part of the password.
				cfg.Password = strings.TrimRight(string(data), "\r\n")
			} else {
				log.Printf("[healthcheck] WARN: Could not read --password-file / HEALTHCHECK_PASSWORD_FILE: %v", err)
			}
		}
	}

	// Headers: argument(s) or environment variable (separated by \n), plus the header file.
	// Values are never logged, they may contain secrets.
	cfg.Headers = parseHeaders(strings.ReplaceAll(getenv("HEALTHCHECK_HEADER"), `\n`, "\n"), "--header / HEALTHCHECK_HEADER")
	if file := getenv("HEALTHCHECK_HEADER_FILE"); file != "" {
		data, err := os.ReadFile(file)
		if err == nil {
			cfg.Headers = append(cfg.Headers, parseHeaders(string(data), "--header-file / HEALTHCHECK_HEADER_FILE")...)
		} else {
			log.Printf("[healthcheck] WARN: Could not read --header-file / HEALTHCHECK_HEADER_FILE: %v", err)
		}
	}

	cfg.Send = escapedOption(getenv, "send", "HEALTHCHECK_SEND")
	cfg.Expect = escapedOption(getenv, "expect", "HEALTHCHECK_EXPECT")

	return cfg
}

// boolOption parses a boolean option; invalid values are logged and treated as false.
func boolOption(getenv func(string) string, name, env string) bool {
	val := getenv(env)
	if val == "" {
		return false
	}
	parsed, err := strconv.ParseBool(val)
	if err != nil {
		log.Printf("[healthcheck] WARN: Invalid value for --%s / %s: %s", name, env, val)
		return false
	}
	return parsed
}

// escapedOption returns the option with escape sequences resolved; invalid values are logged and ignored.
func escapedOption(getenv func(string) string, name, env string) []byte {
	val := getenv(env)
	if val == "" {
		return nil
	}
	parsed, err := unescape(val)
	if err != nil {
		log.Printf("[healthcheck] WARN: Invalid escape sequence in --%s / %s: %s", name, env, val)
		return nil
	}
	return parsed
}

// parseHeaders parses "Name: Value" lines; invalid lines are logged (without value) and skipped.
func parseHeaders(s, source string) [][2]string {
	var headers [][2]string
	for i, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" || strings.ContainsAny(name, " \t") {
			log.Printf("[healthcheck] WARN: Invalid header in %s (line %d), expected \"Name: Value\"", source, i+1)
			continue
		}
		headers = append(headers, [2]string{name, strings.TrimSpace(value)})
	}
	return headers
}

// parseStatusRanges parses e.g. "200", "200-399" or "200,204,401".
func parseStatusRanges(s string) (StatusRanges, error) {
	var ranges StatusRanges
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		lo, hi, isRange := strings.Cut(part, "-")
		from, err := strconv.Atoi(strings.TrimSpace(lo))
		if err != nil {
			return nil, err
		}
		to := from
		if isRange {
			if to, err = strconv.Atoi(strings.TrimSpace(hi)); err != nil {
				return nil, err
			}
		}
		if from < 100 || to > 599 || from > to {
			return nil, fmt.Errorf("invalid status range %q", part)
		}
		ranges = append(ranges, StatusRange{from, to})
	}
	return ranges, nil
}

// unescape converts escape sequences like \n, \r, \t, \\ and \x00 into bytes (Go string literal syntax).
func unescape(s string) ([]byte, error) {
	var out []byte
	for len(s) > 0 {
		r, multibyte, tail, err := strconv.UnquoteChar(s, 0)
		if err != nil {
			return nil, err
		}
		if multibyte {
			out = utf8.AppendRune(out, r)
		} else {
			out = append(out, byte(r)) // single byte, incl. \xHH
		}
		s = tail
	}
	return out, nil
}

func buildURL(getenv func(string) string) string {
	if fullURL := getenv("HEALTHCHECK_URL"); fullURL != "" {
		return fullURL
	}
	protocol := strings.ToLower(getenv("HEALTHCHECK_PROTOCOL"))
	if protocol == "" {
		protocol = "http" // http, https, tcp, tls or udp
	}
	host := getenv("HEALTHCHECK_HOST")
	if host == "" {
		host = "localhost" // or container name
	}
	// IPv6 addresses need brackets in a URL (e.g. [::1]:8080); IPv4 and DNS names contain no colon.
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	port := getenv("HEALTHCHECK_PORT")
	if port == "" {
		switch protocol {
		case "https", "tls":
			port = "443"
		case "http":
			port = "8080"
		}
		// tcp/udp: no default port, the check reports the missing port
	}
	if protocol == "tcp" || protocol == "tls" || protocol == "udp" {
		return protocol + "://" + host + ":" + port
	}
	path := getenv("HEALTHCHECK_PATH")
	if path == "" {
		path = "/" // or /healthz
	}
	return protocol + "://" + host + ":" + port + path
}

// parseTimeout accepts a Go duration (e.g. "5s", "500ms") or a plain number of seconds (e.g. "5").
func parseTimeout(val string) (time.Duration, error) {
	d, err := time.ParseDuration(val)
	if err != nil {
		secs, convErr := strconv.Atoi(val)
		if convErr != nil {
			return 0, err
		}
		d = time.Duration(secs) * time.Second
	}
	if d <= 0 {
		return 0, fmt.Errorf("timeout must be greater than 0")
	}
	return d, nil
}
