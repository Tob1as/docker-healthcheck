package config

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// option describes a setting that can be given as argument (--name) or environment variable (env).
// def is only used for the help output, the actual defaults are applied in Load/buildURL.
type option struct {
	group  string
	name   string
	env    string
	def    string
	desc   string
	isBool bool
	multi  bool // argument can be repeated, values are joined with a newline
}

const escapes = `Supports escape sequences like \n, \r, \t, \\ and \x00.`

var options = []option{
	{group: "General", name: "url", env: "HEALTHCHECK_URL", desc: "Full URL, e.g. http://app:8080/healthz, https://app/, tcp://db:5432, tls://app:443 or udp://app:9999 (overrides protocol, host, port and path)."},
	{group: "General", name: "protocol", env: "HEALTHCHECK_PROTOCOL", def: "http", desc: "Protocol to use: http, https, tcp, tls or udp."},
	{group: "General", name: "host", env: "HEALTHCHECK_HOST", def: "localhost", desc: "Hostname, IPv4 or IPv6 address of the server (or container name)."},
	{group: "General", name: "port", env: "HEALTHCHECK_PORT", def: "8080 (443 for https/tls, required for tcp/udp)", desc: "Port of the server."},
	{group: "General", name: "timeout", env: "HEALTHCHECK_TIMEOUT", def: "3s", desc: "Timeout for the whole check, e.g. 5s, 500ms or 5 (seconds)."},
	{group: "General", name: "expect", env: "HEALTHCHECK_EXPECT", desc: "Text the response must contain (http/https: body, tcp/tls/udp: received data). " + escapes},
	{group: "General", name: "quiet", env: "HEALTHCHECK_QUIET", def: "false", desc: "Only log warnings and errors (no 'Healthcheck passed').", isBool: true},
	{group: "General", name: "verbose", env: "HEALTHCHECK_VERBOSE", def: "false", desc: "Log details: target, status, duration and the start of the response.", isBool: true},

	{group: "HTTP/HTTPS", name: "path", env: "HEALTHCHECK_PATH", def: "/", desc: "Path on the server, e.g. /healthz."},
	{group: "HTTP/HTTPS", name: "expect-status", env: "HEALTHCHECK_EXPECT_STATUS", def: "200-299", desc: "Accepted status codes, e.g. 200, 200-399 or 200,204,401."},
	{group: "HTTP/HTTPS", name: "header", env: "HEALTHCHECK_HEADER", desc: `Additional request header "Name: Value", can be repeated. In the environment variable separate multiple headers with \n.`, multi: true},
	{group: "HTTP/HTTPS", name: "header-file", env: "HEALTHCHECK_HEADER_FILE", desc: `File with additional headers, one "Name: Value" per line, e.g. a Docker secret with "Authorization: Bearer <token>".`},
	{group: "HTTP/HTTPS", name: "username", env: "HEALTHCHECK_USERNAME", desc: "Username for HTTP Basic Auth."},
	{group: "HTTP/HTTPS", name: "password", env: "HEALTHCHECK_PASSWORD", desc: "Password for HTTP Basic Auth (visible in docker inspect, prefer --password-file)."},
	{group: "HTTP/HTTPS", name: "password-file", env: "HEALTHCHECK_PASSWORD_FILE", desc: "File containing the password for HTTP Basic Auth, e.g. a Docker secret (used if no password is set)."},

	{group: "TLS (https and tls)", name: "skip-tls-verify", env: "HEALTHCHECK_SKIP_TLS_VERIFY", def: "false", desc: "Disable TLS certificate verification.", isBool: true},
	{group: "TLS (https and tls)", name: "ca-cert", env: "HEALTHCHECK_CA_CERT", desc: "PEM file with additional trusted CA certificates, e.g. a private CA (scratch images contain no CA certificates)."},
	{group: "TLS (https and tls)", name: "cert", env: "HEALTHCHECK_CERT", desc: "PEM file with a client certificate for mTLS (requires --key)."},
	{group: "TLS (https and tls)", name: "key", env: "HEALTHCHECK_KEY", desc: "PEM file with the private key of the client certificate (requires --cert)."},
	{group: "TLS (https and tls)", name: "cert-min-days", env: "HEALTHCHECK_CERT_MIN_DAYS", def: "0 (disabled)", desc: "Unhealthy if the server certificate expires within this number of days."},

	{group: "TCP/TLS/UDP", name: "send", env: "HEALTHCHECK_SEND", desc: "Data to send after connecting (required for udp, any response counts as healthy unless --expect is set). " + escapes},
}

// Args is the result of ParseArgs.
type Args struct {
	Values      map[string]string // options given as argument, keyed by environment variable name
	Help        bool
	ShowVersion bool
}

// multiFlag collects a repeatable argument.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, "\n") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// ParseArgs parses the command line arguments (without the program name).
func ParseArgs(args []string) (Args, error) {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // errors are printed by main, help by PrintUsage
	help := fs.Bool("help", false, "")
	fs.BoolVar(help, "h", false, "")
	showVersion := fs.Bool("version", false, "")
	for _, o := range options {
		switch {
		case o.isBool:
			fs.Bool(o.name, false, o.desc)
		case o.multi:
			fs.Var(new(multiFlag), o.name, o.desc)
		default:
			fs.String(o.name, "", o.desc)
		}
	}

	if err := fs.Parse(args); err != nil {
		return Args{}, err
	}

	res := Args{
		Values:      map[string]string{},
		Help:        *help || fs.Arg(0) == "help",
		ShowVersion: *showVersion,
	}
	// Only options that were actually given, so unset ones fall back to the environment variable.
	fs.Visit(func(f *flag.Flag) {
		for _, o := range options {
			if o.name == f.Name {
				res.Values[o.env] = f.Value.String()
			}
		}
	})
	return res, nil
}

// WithArgs returns a lookup function: argument value if given, otherwise the environment variable.
func WithArgs(values map[string]string, getenv func(string) string) func(string) string {
	return func(key string) string {
		if v, ok := values[key]; ok && v != "" {
			return v
		}
		return getenv(key)
	}
}

// PrintUsage writes the help message.
func PrintUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: healthcheck [OPTIONS]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Simple Healthcheck for Container Images with Webserver written in GO! <https://github.com/Tob1as/docker-healthcheck>")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Options (priority: argument > environment variable > default):")
	group := ""
	for _, o := range options {
		if o.group != group {
			group = o.group
			fmt.Fprintf(w, "\n %s:\n", group)
		}
		arg := "--" + o.name + " <value>"
		if o.isBool {
			arg = "--" + o.name + "[=true|false]"
		} else if o.multi {
			arg += " (repeatable)"
		}
		def := o.def
		if def == "" {
			def = "-"
		}
		fmt.Fprintf(w, "  %s\n", arg)
		fmt.Fprintf(w, "        %s\n", o.desc)
		fmt.Fprintf(w, "        env: %s, default: %s\n", o.env, def)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, " Other:")
	fmt.Fprintln(w, "  --help, -h, help")
	fmt.Fprintln(w, "        Show this help message.")
	fmt.Fprintln(w, "  --version")
	fmt.Fprintln(w, "        Show version information.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Healthy (exit code 0):")
	fmt.Fprintln(w, "  http/https: accepted status code (--expect-status) and body contains --expect (if set)")
	fmt.Fprintln(w, "  tcp/tls:    connection (and TLS handshake) established and response contains --expect (if set)")
	fmt.Fprintln(w, "  udp:        response received to --send and contains --expect (if set)")
	fmt.Fprintln(w, "Otherwise and for invalid arguments the exit code is 1.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Example Usage:")
	fmt.Fprintln(w, "  healthcheck")
	fmt.Fprintln(w, "  healthcheck --port 80 --path /healthz --expect ok")
	fmt.Fprintln(w, "  healthcheck --url https://app:8443/ --ca-cert /certs/ca.pem --cert-min-days 14")
	fmt.Fprintln(w, "  healthcheck --header 'X-Api-Key: abc' --expect-status 200-399")
	fmt.Fprintln(w, "  healthcheck --username admin --password-file /run/secrets/healthcheck_password")
	fmt.Fprintln(w, "  healthcheck --protocol tcp --host db --port 5432")
	fmt.Fprintln(w, "  healthcheck --protocol tcp --port 6379 --send 'PING\\r\\n' --expect +PONG")
	fmt.Fprintln(w, "  healthcheck --url udp://localhost:9999 --send 'PING\\n'")
	fmt.Fprintln(w, "  HEALTHCHECK_URL=http://localhost:8080/ healthcheck")
	fmt.Fprintln(w, "  Dockerfile: HEALTHCHECK CMD [\"healthcheck\", \"--port\", \"80\"]")
}
