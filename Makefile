BINARY_NAME := healthcheck
BUILD_DIR   := build
IMAGE_NAME  := tobi312/tools
IMAGE_TAG   := healthcheck

BUILD_DATE := $(shell date -u +%Y%m%d-%H%M%S)
GIT_COMMIT := $(shell git rev-parse --short=7 HEAD 2>/dev/null || echo unknown)
# VERSION can be overridden at build time, e.g. `make build VERSION=1.0.0`.
# Defaults to "<build date>.<git commit>" when not provided.
VERSION    ?= $(BUILD_DATE).$(GIT_COMMIT)

LDFLAGS := -s -w \
  -X main.version=$(VERSION) \
  -X main.buildDate=$(BUILD_DATE) \
  -X main.gitCommit=$(GIT_COMMIT)

GOFLAGS := -trimpath

# Reusable build recipe.
# $(1)=GOOS  $(2)=GOARCH  $(3)=output suffix (e.g. linux-amd64 / linux-armv7 / windows-amd64.exe)  $(4)=GOARM (optional)
# Linux suffixes follow Docker's <os>-<arch><variant> so the Dockerfile can pick the binary per platform.
define go_build
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=$(1) GOARCH=$(2) $(if $(4),GOARM=$(4) )go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME)-$(3) .
	@cd $(BUILD_DIR) && sha256sum $(BINARY_NAME)-$(3) > $(BINARY_NAME)-$(3).sha256sum.txt
endef

LINUX_TARGETS := build-linux-amd64 build-linux-arm64 build-linux-armv7 build-linux-armv6 \
                 build-linux-386 build-linux-ppc64le build-linux-riscv64 build-linux-s390x

.PHONY: all build build-all build-linux $(LINUX_TARGETS) \
        build-windows build-windows-amd64 build-windows-arm64 \
        test clean docker-build

all: test build

build:
	CGO_ENABLED=0 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BINARY_NAME) .

build-all: build-linux build-windows
	@echo "Checksums:"
	@cat $(BUILD_DIR)/*.sha256sum.txt

# Linux builds (all platforms of the Docker image).
build-linux: $(LINUX_TARGETS)

build-linux-amd64:
	$(call go_build,linux,amd64,linux-amd64)

build-linux-arm64:
	$(call go_build,linux,arm64,linux-arm64)

build-linux-armv7:
	$(call go_build,linux,arm,linux-armv7,7)

build-linux-armv6:
	$(call go_build,linux,arm,linux-armv6,6)

build-linux-386:
	$(call go_build,linux,386,linux-386)

build-linux-ppc64le:
	$(call go_build,linux,ppc64le,linux-ppc64le)

build-linux-riscv64:
	$(call go_build,linux,riscv64,linux-riscv64)

build-linux-s390x:
	$(call go_build,linux,s390x,linux-s390x)

# Windows builds (amd64 + arm64).
build-windows: build-windows-amd64 build-windows-arm64

build-windows-amd64:
	$(call go_build,windows,amd64,windows-amd64.exe)

build-windows-arm64:
	$(call go_build,windows,arm64,windows-arm64.exe)

test:
	go test ./...

# Builds the image for the platform of the Docker daemon (e.g. linux/amd64).
# Only the matching linux binary is needed; it is built if it does not exist yet.
# Use "make clean docker-build" to force a rebuild.
docker-build:
	@platform="$$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')" || exit 1; \
	if [ "$${platform%%/*}" != "linux" ]; then echo "Docker daemon platform '$$platform' is not supported (linux only)"; exit 1; fi; \
	arch="$${platform#*/}"; \
	if [ "$$arch" = "arm" ]; then arch=armv7; fi; \
	if [ -f "$(BUILD_DIR)/$(BINARY_NAME)-linux-$$arch" ]; then \
		echo "Binary $(BUILD_DIR)/$(BINARY_NAME)-linux-$$arch exists, skipping build (use 'make clean docker-build' to force)"; \
	else \
		$(MAKE) --no-print-directory build-linux-$$arch VERSION=$(VERSION) BUILD_DATE=$(BUILD_DATE) GIT_COMMIT=$(GIT_COMMIT); \
	fi
	docker build \
		--build-arg VCS_REF=$(GIT_COMMIT) \
		--build-arg BUILD_DATE=$(BUILD_DATE) \
		--build-arg VERSION=$(VERSION) \
		-t $(IMAGE_NAME):$(IMAGE_TAG) \
		-f Dockerfile \
		.

clean:
	rm -rf $(BUILD_DIR) $(BINARY_NAME)
