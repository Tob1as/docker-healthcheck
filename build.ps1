<#
.SYNOPSIS
    Build script for healthcheck on Windows (PowerShell equivalent of the Makefile).

.DESCRIPTION
    Compiles the Go binary with the same flags as the Makefile.
    By default, Windows binaries (amd64 + arm64) are built.

.PARAMETER Target
    What to build:
      windows        -> windows/amd64 + windows/arm64 (default)
      windows-amd64  -> windows/amd64 only
      windows-arm64  -> windows/arm64 only
      linux          -> linux/amd64, arm64, arm/v7, arm/v6, 386, ppc64le, riscv64, s390x
      all            -> Windows + Linux
      docker         -> Docker image for the Docker daemon platform (builds only that linux binary, if missing)
      test           -> 'go test ./...' only
      clean          -> delete build directory

.PARAMETER Version
    Overrides the version. Default: "<UTC date>.<git commit>".

.EXAMPLE
    .\build.ps1
    Builds Windows amd64 + arm64.

.EXAMPLE
    .\build.ps1 -Target windows-amd64

.EXAMPLE
    .\build.ps1 -Target all -Version 1.0.0

.EXAMPLE
    .\build.ps1 -Target docker
#>
[CmdletBinding()]
param(
    [ValidateSet('windows', 'windows-amd64', 'windows-arm64', 'linux', 'all', 'docker', 'test', 'clean')]
    [string]$Target = 'windows',

    [string]$Version
)

$ErrorActionPreference = 'Stop'

# --- Configuration (mirrors the Makefile) ---
$BinaryName = 'healthcheck'
$BuildDir   = 'build'
$ImageName  = 'tobi312/tools'
$ImageTag   = 'healthcheck'

# Change to the script directory so relative paths are correct.
Set-Location -Path $PSScriptRoot

$BuildDate = (Get-Date).ToUniversalTime().ToString('yyyyMMdd-HHmmss')

try {
    $GitCommit = (git rev-parse --short=7 HEAD 2>$null)
    if ([string]::IsNullOrWhiteSpace($GitCommit)) { $GitCommit = 'unknown' }
} catch {
    $GitCommit = 'unknown'
}

if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = "$BuildDate.$GitCommit"
}

$LdFlags = "-s -w -X main.version=$Version -X main.buildDate=$BuildDate -X main.gitCommit=$GitCommit"
$GoFlags = '-trimpath'

function Assert-Go {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "Go not found. Please install Go and make it available in PATH (https://go.dev/dl/)."
    }
}

function Invoke-Build {
    param(
        [Parameter(Mandatory)][string]$Goos,
        [Parameter(Mandatory)][string]$Goarch,
        [string]$Goarm
    )

    New-Item -ItemType Directory -Force -Path $BuildDir | Out-Null

    # Name follows Docker's <os>-<arch><variant> (e.g. linux-armv7) so the Dockerfile can pick the binary per platform.
    $ext = if ($Goos -eq 'windows') { '.exe' } else { '' }
    $variant = if ($Goarm) { "v$Goarm" } else { '' }
    $outName = "$BinaryName-$Goos-$Goarch$variant$ext"
    $outPath = Join-Path $BuildDir $outName

    Write-Host "==> Building $outName (version $Version)" -ForegroundColor Cyan

    # Set env variables for the go call (restored at the end of the script).
    $env:CGO_ENABLED = '0'
    $env:GOOS        = $Goos
    $env:GOARCH      = $Goarch
    if ($Goarm) { $env:GOARM = $Goarm } else { Remove-Item Env:\GOARM -ErrorAction SilentlyContinue }

    & go build $GoFlags "-ldflags=$LdFlags" -o $outPath .
    if ($LASTEXITCODE -ne 0) { throw "go build failed for $Goos/$Goarch (exit $LASTEXITCODE)." }

    # Create SHA256 checksum (PowerShell built-in, no sha256sum required).
    $hash = (Get-FileHash -Algorithm SHA256 -Path $outPath).Hash.ToLower()
    "$hash  $outName" | Set-Content -Path "$outPath.sha256sum.txt" -Encoding ascii
    Write-Host "    $hash" -ForegroundColor DarkGray
}

function Invoke-BuildWindows {
    Invoke-Build -Goos windows -Goarch amd64
    Invoke-Build -Goos windows -Goarch arm64
}

# All platforms of the Docker image.
function Invoke-BuildLinux {
    Invoke-Build -Goos linux -Goarch amd64
    Invoke-Build -Goos linux -Goarch arm64
    Invoke-Build -Goos linux -Goarch arm -Goarm 7
    Invoke-Build -Goos linux -Goarch arm -Goarm 6
    Invoke-Build -Goos linux -Goarch 386
    Invoke-Build -Goos linux -Goarch ppc64le
    Invoke-Build -Goos linux -Goarch riscv64
    Invoke-Build -Goos linux -Goarch s390x
}

# Builds the image for the platform of the Docker daemon (e.g. linux/amd64).
# Only the matching linux binary is needed; it is built if it does not exist yet.
# Use "-Target clean" first to force a rebuild.
function Invoke-DockerBuild {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        throw "Docker not found. Please install Docker and make it available in PATH."
    }
    # docker writes its progress to stderr; with 'Stop' PowerShell 5.1 would treat that as an error.
    $ErrorActionPreference = 'Continue'

    $platform = (& docker version --format '{{.Server.Os}}/{{.Server.Arch}}' 2>$null)
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($platform)) {
        throw "Could not determine the Docker daemon platform. Is Docker running?"
    }
    $os, $arch = $platform.Trim().Split('/')
    if ($os -ne 'linux') {
        throw "Docker daemon platform '$platform' is not supported (linux only). Switch Docker Desktop to Linux containers."
    }
    $goarm = if ($arch -eq 'arm') { '7' } else { '' }

    $binary = Join-Path $BuildDir "$BinaryName-linux-$arch$(if ($goarm) { "v$goarm" })"
    if (Test-Path $binary) {
        Write-Host "==> $binary exists, skipping build (use '-Target clean' first to force)" -ForegroundColor Yellow
    } else {
        Assert-Go
        Invoke-Build -Goos linux -Goarch $arch -Goarm $goarm
    }

    Write-Host "==> Docker image ${ImageName}:${ImageTag} for $platform (version $Version)" -ForegroundColor Cyan
    & docker build `
        --build-arg "VCS_REF=$GitCommit" `
        --build-arg "BUILD_DATE=$BuildDate" `
        --build-arg "VERSION=$Version" `
        -t "${ImageName}:${ImageTag}" `
        -f Dockerfile `
        .
    if ($LASTEXITCODE -ne 0) { throw "docker build failed (exit $LASTEXITCODE)." }
}

function Clear-BuildDir {
    if (Test-Path $BuildDir) {
        Remove-Item -Recurse -Force $BuildDir
        Write-Host "==> $BuildDir deleted." -ForegroundColor Yellow
    } else {
        Write-Host "==> Nothing to delete ($BuildDir does not exist)." -ForegroundColor Yellow
    }
}

function Invoke-Tests {
    Assert-Go
    Write-Host '==> Tests: go test ./...' -ForegroundColor Cyan
    & go test ./...
    if ($LASTEXITCODE -ne 0) { throw "Tests failed (exit $LASTEXITCODE)." }
}

# Save env variables so the calling PowerShell session stays unchanged.
$SavedEnv = @{}
foreach ($name in 'CGO_ENABLED', 'GOOS', 'GOARCH', 'GOARM') {
    $SavedEnv[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}

try {
    switch ($Target) {
        'clean'  { Clear-BuildDir; break }
        'test'   { Invoke-Tests; break }
        'docker' { Invoke-DockerBuild; break }
        default {
            Assert-Go
            switch ($Target) {
                'windows-amd64' { Invoke-Build -Goos windows -Goarch amd64 }
                'windows-arm64' { Invoke-Build -Goos windows -Goarch arm64 }
                'windows'       { Invoke-BuildWindows }
                'linux'         { Invoke-BuildLinux }
                'all' {
                    Invoke-BuildWindows
                    Invoke-BuildLinux
                }
            }
            Write-Host ''
            Write-Host "Done. Artifacts in '$BuildDir\'." -ForegroundColor Green
        }
    }
} finally {
    foreach ($name in $SavedEnv.Keys) {
        [Environment]::SetEnvironmentVariable($name, $SavedEnv[$name], 'Process')
    }
}
