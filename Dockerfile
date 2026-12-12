# The binaries are built beforehand with the Makefile or build.ps1 into build/
# (named healthcheck-<os>-<arch><variant>, e.g. healthcheck-linux-amd64, healthcheck-linux-armv7).
#
# Local (current platform, builds only the matching binary if missing):
#   make docker-build
#   or: .\build.ps1 -Target docker
# Multi-platform (binaries for all linux platforms must exist, e.g. "make build-linux"):
#   docker buildx build --platform linux/amd64,linux/arm64,linux/arm/v7,linux/arm/v6,linux/ppc64le,linux/riscv64,linux/s390x,linux/386 -t tobi312/tools:healthcheck .

# hadolint ignore=DL3006,DL3007
FROM scratch AS production

# Set automatically by BuildKit/buildx for each platform.
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT

ARG VCS_REF
ARG BUILD_DATE
ARG VERSION=$VCS_REF

LABEL org.opencontainers.image.title="Healthcheck" \
      org.opencontainers.image.authors="Tobias Hargesheimer <docker@ison.ws>" \
      #org.opencontainers.image.vendor="" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.revision="${VCS_REF}" \
      org.opencontainers.image.description="Simple Healthcheck for Container Images with Webserver written in GO!" \
      org.opencontainers.image.documentation="https://github.com/Tob1as/docker-healthcheck" \
      org.opencontainers.image.base.name="scratch" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.url="https://hub.docker.com/r/tobi312/tools" \
      org.opencontainers.image.source="https://github.com/Tob1as/docker-healthcheck"

# HEALTHCHECK Settings
# Arguments (preferred, only visible to the healthcheck) or environment variables, see "healthcheck --help".
# Priority: argument > environment variable > default.
# e.g.: HEALTHCHECK CMD ["/usr/local/bin/healthcheck", "--port", "80", "--path", "/healthz", "--expect", "ok"]
#        HEALTHCHECK CMD ["/usr/local/bin/healthcheck", "--protocol", "tcp", "--port", "5432"]
#        HEALTHCHECK CMD ["/usr/local/bin/healthcheck", "--protocol", "tcp", "--port", "6379", "--send", "PING\\r\\n", "--expect", "+PONG"]
# use full URL (--url), e.g. http://localhost:8080/, https://app/, tcp://db:5432, tls://app:443, udp://[::1]:9999:
#ENV HEALTHCHECK_URL="http://localhost:8080/"
# or use one or more of (protocol: http, https, tcp, tls or udp; host: name, IPv4 or IPv6; port required for tcp/udp):
#ENV HEALTHCHECK_PROTOCOL="http" \
#    HEALTHCHECK_HOST="localhost" \
#    HEALTHCHECK_PORT="8080" \
#    HEALTHCHECK_PATH="/"
# timeout for the whole check (e.g. 5s, 500ms or 5 for seconds; keep it below the Docker HEALTHCHECK --timeout)
#ENV HEALTHCHECK_TIMEOUT="3s"
# response must contain this text (http: body, tcp/tls/udp: received data; escape sequences like \n or \x00)
#ENV HEALTHCHECK_EXPECT="ok"
# accepted http status codes (e.g. 200, 200-399 or 200,204,401)
#ENV HEALTHCHECK_EXPECT_STATUS="200-299"
# additional http headers (multiple separated by \n; for secrets prefer HEALTHCHECK_HEADER_FILE)
#ENV HEALTHCHECK_HEADER="X-Api-Key: abc" \
#    HEALTHCHECK_HEADER_FILE="/run/secrets/healthcheck_headers"
# Basic Auth (prefer the password file, e.g. a Docker secret; HEALTHCHECK_PASSWORD is visible in docker inspect)
#ENV HEALTHCHECK_USERNAME="admin" \
#    HEALTHCHECK_PASSWORD_FILE="/run/secrets/healthcheck_password"
# TLS (https/tls): SSL verify (use false/true or 0/1), own CA, client certificate (mTLS), min. days until the certificate expires
# (scratch images contain no CA certificates: use HEALTHCHECK_CA_CERT or copy the CA bundle into your image)
#ENV HEALTHCHECK_SKIP_TLS_VERIFY="false" \
#    HEALTHCHECK_CA_CERT="/certs/ca.pem" \
#    HEALTHCHECK_CERT="/certs/client.pem" \
#    HEALTHCHECK_KEY="/certs/client.key" \
#    HEALTHCHECK_CERT_MIN_DAYS="14"
# tcp/tls/udp: data to send after connecting (required for udp; escape sequences like \n or \x00)
#ENV HEALTHCHECK_SEND="PING\n"
# logging: only warnings/errors or more details
#ENV HEALTHCHECK_QUIET="false" \
#    HEALTHCHECK_VERBOSE="false"

# --chmod: file modes get lost in CI artifacts and on Windows build contexts.
COPY --chmod=0755 build/healthcheck-${TARGETOS}-${TARGETARCH}${TARGETVARIANT} /usr/local/bin/healthcheck

# user: nobody
USER 65534

ENTRYPOINT ["healthcheck"]
#CMD ["--help"]

# healthcheck without shell: https://stackoverflow.com/a/77075724  (check with: docker inspect --format='{{json .State.Health}}' <container-id>)
#HEALTHCHECK --interval=10s --timeout=5s --retries=3 CMD ["/usr/local/bin/healthcheck"]