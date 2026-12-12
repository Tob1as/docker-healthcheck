# docker-healthcheck
Simple Healthcheck for Container Images with Webserver written in GO!

## Why Use This Healthcheck Tool?

This healthcheck tool provides a lightweight and secure alternative to using traditional tools like curl or wget for monitoring containerized web servers. By being a standalone Go binary, it reduces the need for additional Linux packages, minimizing the attack surface and potential vulnerabilities (CVE) in the container. Unlike other utilities, it avoids the risk of executing unwanted external downloads within the container, ensuring a more controlled and predictable runtime environment.  
Additionally, it works seamlessly in minimal container images, such as those based on `scratch` or "[Distroless](https://github.com/GoogleContainerTools/distroless)", that lack a shell.

## Configuration

The healthcheck is configured via arguments or environment variables.  
Priority: **argument > environment variable > default**. Run `healthcheck --help` for the full list.

**General**

| Argument | Environment variable | Default | Description |
|---|---|---|---|
| `--url` | `HEALTHCHECK_URL` | | Full URL, e.g. `http://app:8080/healthz`, `https://app/`, `tcp://db:5432`, `tls://app:443` or `udp://app:9999`. Overrides protocol, host, port and path. |
| `--protocol` | `HEALTHCHECK_PROTOCOL` | `http` | `http`, `https`, `tcp`, `tls` or `udp` |
| `--host` | `HEALTHCHECK_HOST` | `localhost` | Hostname, IPv4 or IPv6 address of the server (or container name) |
| `--port` | `HEALTHCHECK_PORT` | `8080` (`443` for `https`/`tls`) | Port of the server, **required** for `tcp`/`udp` |
| `--timeout` | `HEALTHCHECK_TIMEOUT` | `3s` | Timeout for the whole check, e.g. `5s`, `500ms` or `5` (seconds) |
| `--expect` | `HEALTHCHECK_EXPECT` | | Text the response must contain (http/https: body, tcp/tls/udp: received data) ¹ |
| `--quiet` | `HEALTHCHECK_QUIET` | `false` | Only log warnings and errors (no `Healthcheck passed`) |
| `--verbose` | `HEALTHCHECK_VERBOSE` | `false` | Log details: target, status, duration, TLS certificate and the start of the response |

**HTTP/HTTPS**

| Argument | Environment variable | Default | Description |
|---|---|---|---|
| `--path` | `HEALTHCHECK_PATH` | `/` | Path on the server, e.g. `/healthz` |
| `--expect-status` | `HEALTHCHECK_EXPECT_STATUS` | `200-299` | Accepted status codes, e.g. `200`, `200-399` or `200,204,401` |
| `--header` (repeatable) | `HEALTHCHECK_HEADER` | | Additional header `Name: Value`, e.g. `X-Api-Key: abc` or `Host: app.example`. In the environment variable separate multiple headers with `\n` |
| `--header-file` | `HEALTHCHECK_HEADER_FILE` | | File with headers, one `Name: Value` per line (e.g. a Docker secret with `Authorization: Bearer <token>`) |
| `--username` | `HEALTHCHECK_USERNAME` | | Username for HTTP Basic Auth |
| `--password` | `HEALTHCHECK_PASSWORD` | | Password for HTTP Basic Auth |
| `--password-file` | `HEALTHCHECK_PASSWORD_FILE` | | File containing the password (e.g. a Docker secret), used if no password is set |

**TLS** (for `https` and `tls`)

| Argument | Environment variable | Default | Description |
|---|---|---|---|
| `--skip-tls-verify` | `HEALTHCHECK_SKIP_TLS_VERIFY` | `false` | Disable TLS certificate verification (`true`/`false` or `1`/`0`) |
| `--ca-cert` | `HEALTHCHECK_CA_CERT` | | PEM file with additional trusted CA certificates, e.g. of a private CA |
| `--cert` | `HEALTHCHECK_CERT` | | PEM file with a client certificate for mTLS (requires `--key`) |
| `--key` | `HEALTHCHECK_KEY` | | PEM file with the private key of the client certificate (requires `--cert`) |
| `--cert-min-days` | `HEALTHCHECK_CERT_MIN_DAYS` | `0` (disabled) | Unhealthy if the server certificate expires within this number of days (also checked with `--skip-tls-verify`) |

**TCP/TLS/UDP**

| Argument | Environment variable | Default | Description |
|---|---|---|---|
| `--send` | `HEALTHCHECK_SEND` | | Data to send after connecting, **required** for `udp` ¹ |

¹ Supports escape sequences like `\n`, `\r`, `\t`, `\\` and `\x00`.

Arguments can be written as `--port 80`, `--port=80` or `-port 80`. Boolean options alone (e.g. `--verbose`) mean `true`.

IPv6 addresses can be given as host directly (`--host ::1`); in a URL they need brackets (`--url tcp://[::1]:5432`).

> **Secrets:** Passwords and headers given as argument or environment variable are visible via `docker inspect` (and arguments also in the process list). Prefer `--password-file` / `--header-file` with a [Docker secret](https://docs.docker.com/engine/swarm/secrets/) or a mounted file. Credentials in the URL (`http://user:pass@host/`) also work, but have the same visibility issue. Passwords and header values are never written to the log output, not even with `--verbose`.

> **Certificates in `scratch` images:** A `scratch` image contains no CA certificates, so `https`/`tls` checks against certificates of public CAs fail unless you copy CA certificates into the image (e.g. `/etc/ssl/certs/ca-certificates.crt`) or use `--ca-cert`. For a self-signed certificate use `--ca-cert` with that certificate instead of `--skip-tls-verify`.

Behavior:

| Protocol | Check | Healthy (exit code `0`) |
|---|---|---|
| `http` / `https` | `GET` request with the User-Agent `healthcheck`, redirects are followed | Status code matches `--expect-status` and body contains `--expect` (if set) |
| `tcp` | Opens a TCP connection (like `nc -z host port`), sends `--send` (if set) | Connection established and received data contains `--expect` (if set) |
| `tls` | Like `tcp`, plus TLS handshake (like `openssl s_client`) | Handshake successful and received data contains `--expect` (if set) |
| `udp` | Sends `--send` data | Response received within the timeout and it contains `--expect` (if set) |

Otherwise (and for invalid arguments) the exit code is `1`. The default timeout is 3 seconds (see `--timeout`).

> **tcp/udp:** A TCP check without `--expect` only shows that the port accepts connections, not that the application works. Use `--send`/`--expect` for services that respond (e.g. Redis `PING` → `+PONG`) or send a greeting (e.g. SMTP `220`, SSH `SSH-2.0`). UDP has no handshake, so the check needs a response: a service that does not reply to the sent data (or a closed port without an ICMP message) is reported as unhealthy.

More:

```sh
healthcheck --help     # show all options incl. environment variables and defaults (also: -h, help)
healthcheck --version  # show version, commit and build date
healthcheck --port 80 --path /healthz --expect '"status":"UP"'
healthcheck --header 'X-Api-Key: abc' --expect-status 200-399
healthcheck --url https://app:8443/ --ca-cert /certs/ca.pem --cert-min-days 14
healthcheck --url https://app:8443/ --ca-cert /certs/ca.pem --cert /certs/client.pem --key /certs/client.key
healthcheck --username admin --password-file /run/secrets/healthcheck_password
healthcheck --protocol tcp --host db --port 5432
healthcheck --protocol tcp --port 6379 --send 'PING\r\n' --expect +PONG
healthcheck --protocol tcp --port 25 --expect 220
healthcheck --url tls://ldap:636 --ca-cert /certs/ca.pem
healthcheck --protocol udp --host 127.0.0.1 --port 9999 --send 'PING\n'
healthcheck --url tcp://[::1]:6379 --verbose
HEALTHCHECK_PROTOCOL=tcp HEALTHCHECK_PORT=5432 healthcheck
```

### Coming from curl, wget or nc

| Before | With healthcheck |
|---|---|
| `curl -fsS http://localhost:8080/health` | `healthcheck --path /health` |
| `wget -q --spider http://localhost/` | `healthcheck --port 80` |
| `curl -fsS http://localhost:8080/health \| grep -q UP` | `healthcheck --path /health --expect UP` |
| `curl -fsS -H 'X-Api-Key: abc' http://localhost:8080/` | `healthcheck --header 'X-Api-Key: abc'` |
| `curl -fsS -u admin:secret http://localhost:8080/` | `healthcheck --username admin --password-file /run/secrets/pw` |
| `curl -fsS --cacert ca.pem https://localhost:8443/` | `healthcheck --url https://localhost:8443/ --ca-cert ca.pem` |
| `curl -fsSk https://localhost:8443/` | `healthcheck --url https://localhost:8443/ --skip-tls-verify` |
| `nc -z localhost 5432` | `healthcheck --protocol tcp --port 5432` |
| `printf 'PING\r\n' \| nc localhost 6379 \| grep -q PONG` | `healthcheck --protocol tcp --port 6379 --send 'PING\r\n' --expect PONG` |
| `echo PING \| nc -u -w1 localhost 9999` | `healthcheck --protocol udp --port 9999 --send 'PING\n'` |

## Using

### Docker

... to use in your Dockerfile.  

More examples also in: [https://github.com/Tob1as/docker-build-example](https://github.com/Tob1as/docker-build-example)   

> **Note:** The tool waits up to 3 seconds for a response (`--timeout` / `HEALTHCHECK_TIMEOUT`). Set the Docker `HEALTHCHECK --timeout` higher (e.g. `5s`), otherwise Docker may abort the check before the tool reports an error.

> **Tip:** Prefer arguments in `HEALTHCHECK CMD [...]` over `ENV`: environment variables are also visible to your application, arguments only to the healthcheck.

> **Tip:** For reproducible builds use a version tag (e.g. `tobi312/tools:healthcheck-1`) instead of `tobi312/tools:healthcheck`, see [Image tags](#image-tags).

#### Example 1

```dockerfile
#FROM alpine:latest
FROM scratch

# HEALTHCHECK Settings
# use full URL:
#ENV HEALTHCHECK_URL="http://localhost:8080/"
# or use one or more of:
#ENV HEALTHCHECK_PROTOCOL="http" \
#    HEALTHCHECK_HOST="localhost" \
#    HEALTHCHECK_PORT="8080" \
#    HEALTHCHECK_PATH="/"
# SSL verify (use false/true or 0/1)
#ENV HEALTHCHECK_SKIP_TLS_VERIFY="false"
# request timeout (e.g. 5s, 500ms or 5 for seconds; keep it below the Docker HEALTHCHECK --timeout)
#ENV HEALTHCHECK_TIMEOUT="3s"
# Basic Auth (prefer the password file, e.g. a Docker secret)
#ENV HEALTHCHECK_USERNAME="admin" \
#    HEALTHCHECK_PASSWORD_FILE="/run/secrets/healthcheck_password"

# copy your (webserver-)app
COPY --from=builder --chown=65534:65534 /go/app/myapp /usr/local/bin/myapp

# copy HEALTHCHECK
COPY --from=docker.io/tobi312/tools:healthcheck --chown=65534:65534 /usr/local/bin/healthcheck /usr/local/bin/healthcheck

# user: nobody
USER 65534

EXPOSE 8080/tcp
ENTRYPOINT ["myapp"]
#CMD [""]

HEALTHCHECK --interval=10s --timeout=5s --retries=3 CMD ["/usr/local/bin/healthcheck", "--url", "http://localhost:8080/"]
```

#### Example 2

```dockerfile
FROM nginx:latest

# HEALTHCHECK
COPY --from=docker.io/tobi312/tools:healthcheck /usr/local/bin/healthcheck /usr/local/bin/healthcheck
HEALTHCHECK --interval=10s --timeout=5s --retries=3 CMD ["healthcheck", "--port", "80"]
```

#### Example 3 (TCP)

```dockerfile
FROM postgres:latest

# HEALTHCHECK
COPY --from=docker.io/tobi312/tools:healthcheck /usr/local/bin/healthcheck /usr/local/bin/healthcheck
HEALTHCHECK --interval=10s --timeout=5s --retries=3 CMD ["healthcheck", "--protocol", "tcp", "--port", "5432"]
```

#### Example 4 (scratch based image without shell)

[traefik/whoami](https://github.com/traefik/whoami) is based on `scratch`, so curl or wget are not available there:

```dockerfile
FROM traefik/whoami:latest

# HEALTHCHECK
COPY --from=docker.io/tobi312/tools:healthcheck /usr/local/bin/healthcheck /usr/local/bin/healthcheck
HEALTHCHECK --interval=10s --timeout=5s --retries=3 CMD ["/usr/local/bin/healthcheck", "--port", "80", "--expect", "Hostname:"]
```

#### Docker Compose

```yaml
services:
  app:
    image: my-app:latest  # contains /usr/local/bin/healthcheck, see the examples above
    healthcheck:
      test: ["CMD", "/usr/local/bin/healthcheck", "--port", "8080", "--path", "/healthz", "--expect", "ok"]
      interval: 10s
      timeout: 5s
      retries: 3
      start_period: 10s
```

> **Important for `scratch` and Distroless images:** Always use the exec form (`["CMD", ...]` in Compose, `CMD ["..."]` in the Dockerfile). The shell form (`test: "healthcheck --port 8080"`, `["CMD-SHELL", ...]`, `HEALTHCHECK CMD healthcheck ...` and `docker run --health-cmd "..."`) runs via `/bin/sh`, which does not exist in these images, so the container never becomes healthy. With `docker run` define the `HEALTHCHECK` in the Dockerfile and only adjust the timing if needed (`--health-interval`, `--health-timeout`, `--health-retries`).

#### Healthcheck Logs

When your container is running check (for logs) with:
```sh
docker inspect --format='{{json .State.Health}}' <container-id>
# or (requirements packages: jq)
docker inspect --format='{{json .State.Health}}' <container-id> | jq
```

Use `--verbose` in the `HEALTHCHECK` to see more details there (target, redirects, status code, duration, TLS certificate and the start of the response).

### Binary download

Prebuilt binaries (Linux and Windows) incl. SHA256 checksums are available on the [GitHub Releases](https://github.com/Tob1as/docker-healthcheck/releases) page.

```sh
# example: linux/amd64
sha256sum -c healthcheck-linux-amd64.sha256sum.txt
chmod +x healthcheck-linux-amd64
./healthcheck-linux-amd64 --version
```

### go install

```sh
go install github.com/Tob1as/docker-healthcheck@latest
$(go env GOPATH)/bin/docker-healthcheck --help
```

Note: The binary is named *docker-healthcheck* and contains no version information (`--version` shows `dev`). Use a release binary or [build it yourself](#build) for that.

## Image tags

| Registry | Image |
|---|---|
| Docker Hub | `docker.io/tobi312/tools` |
| Quay.io | `quay.io/tobi312/tools` |
| GitHub | `ghcr.io/tob1as/docker-healthcheck` |

| Build | Docker Hub / Quay.io | GitHub (ghcr.io) |
|---|---|---|
| Latest release | `healthcheck` | `latest` |
| Release `v1.2.3` | `healthcheck-1.2.3`, `healthcheck-1.2`, `healthcheck-1` | `1.2.3`, `1.2`, `1` |
| Pre-release `v1.2.3-rc1` | `healthcheck-1.2.3-rc1` | `1.2.3-rc1` |
| Dev build | `healthcheck-dev` | `dev` |
| Every build | `healthcheck-<commit>` | `<commit>` |

## Supported platforms

| OS | Architectures | Docker image | Release binary |
|---|---|---|---|
| Linux | `amd64`, `arm64`, `arm/v7`, `arm/v6`, `386`, `ppc64le`, `riscv64`, `s390x` | yes | yes |
| Windows | `amd64`, `arm64` | no (`scratch` is Linux only) | yes |

## Build

Requirements: [Go](https://go.dev/dl/) (version see `go.mod`), optionally Docker.  
All binaries are written to `build/` as `healthcheck-<os>-<arch><variant>` incl. a `.sha256sum.txt` file. The version can be set with `VERSION=1.2.3` (make) or `-Version 1.2.3` (PowerShell), default is `<build date>.<commit>`.

| Linux/macOS (make) | Windows (PowerShell) | Description |
|---|---|---|
| `make build` | | Binary `healthcheck` for the current platform |
| `make build-linux` | `.\build.ps1 -Target linux` | All Linux binaries |
| `make build-windows` | `.\build.ps1 -Target windows` | Windows binaries (amd64, arm64) |
| `make build-all` | `.\build.ps1 -Target all` | Linux + Windows binaries |
| `make docker-build` | `.\build.ps1 -Target docker` | Docker image for the current platform (builds only the matching Linux binary, if missing) |
| `make test` | `.\build.ps1 -Target test` | Run tests |
| `make clean` | `.\build.ps1 -Target clean` | Delete build output |

The `Dockerfile` does not compile the code, it copies the prebuilt binary matching the target platform from `build/`. So build the Linux binaries first, e.g. for a multi-platform image:

```sh
make build-linux
docker buildx build --platform linux/amd64,linux/arm64,linux/arm/v7,linux/arm/v6,linux/ppc64le,linux/riscv64,linux/s390x,linux/386 -t tobi312/tools:healthcheck .
```

## Release

Releases are created by the GitHub Actions workflow `.github/workflows/build_docker_images-healthcheck.yaml`:

* **Release:** push a version tag, e.g. `git tag v1.0.0 && git push origin v1.0.0`.  
  This runs the tests, builds all binaries, pushes the Docker images to all registries and creates a GitHub release with the binaries and checksums. Tags with a `-` (e.g. `v1.0.0-rc1`) are marked as pre-release.
* **Dev build:** start the workflow manually (Actions -> Run workflow) or wait for the monthly schedule. This only pushes the `dev` images, no release.

Required repository secrets: `DOCKER_USERNAME`, `DOCKER_PASSWORD`, `REDHAT_QUAY_USERNAME`, `REDHAT_QUAY_PASSWORD` (ghcr.io uses the built-in `GITHUB_TOKEN`).

Dependency updates (Go version in `go.mod`, GitHub Actions) are proposed as pull requests by [Renovate](https://docs.renovatebot.com/), see `renovate.json5`.

## This Image on
* [DockerHub](https://hub.docker.com/r/tobi312/tools)
* [Quay.io](https://quay.io/repository/tobi312/tools)
* [GitHub Container Registry](https://github.com/Tob1as/docker-healthcheck/pkgs/container/docker-healthcheck)
* [GitHub](https://github.com/Tob1as/docker-healthcheck)