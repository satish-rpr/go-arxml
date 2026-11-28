<#
.SYNOPSIS
    Build (and optionally test/vet/regenerate) the go-arxml Go workspace.

.DESCRIPTION
    go-arxml is a multi-module Go workspace (go.work) with four modules:
        ecore, artop, arxml, model
    No external dependencies; nothing is downloaded. Requires Go 1.23+.

    Plain `go build ./...` at repo root does NOT work for a multi-module
    workspace; this script passes explicit module patterns.

.EXAMPLE
    .\build.ps1
    Build all four modules.

.EXAMPLE
    .\build.ps1 -Test -Vet
    Build, then `go vet`, then `go test`.

.EXAMPLE
    .\build.ps1 -Regenerate
    Re-run `go generate` in `artop` (XSD -> .ecore via tools/ecoregen), then build.

.EXAMPLE
    .\build.ps1 -GoPath 'C:\Go\bin\go.exe'
    Use a specific `go` binary.
#>
[CmdletBinding()]
param(
    [switch]$Test,
    [switch]$Vet,
    [switch]$Regenerate,
    [switch]$Clean,
    [switch]$SyncWorkspace,
    [string]$GoPath
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Push-Location $root
try {
    # ---- locate go ----
    $go = $GoPath
    if (-not $go) {
        $cmd = Get-Command go -ErrorAction SilentlyContinue
        if ($cmd) { $go = $cmd.Source }
    }
    if (-not $go) {
        $candidates = @(
            'C:\Program Files\Go\bin\go.exe',
            'C:\Go\bin\go.exe',
            "$env:LOCALAPPDATA\Programs\Go\bin\go.exe",
            "$env:USERPROFILE\go\bin\go.exe"
        )
        foreach ($c in $candidates) {
            if (Test-Path $c) { $go = $c; break }
        }
    }
    if (-not $go -or -not (Test-Path $go)) {
        throw "go.exe not found. Install Go 1.23+ or pass -GoPath 'C:\path\to\go.exe'."
    }

    Write-Host "go:     $go" -ForegroundColor Cyan
    Write-Host "root:   $root" -ForegroundColor Cyan

    # go.work at repo root
    $work = Join-Path $root 'go.work'
    if (Test-Path $work) { $env:GOWORK = $work }
    Write-Host "GOWORK: $($env:GOWORK)" -ForegroundColor Cyan

    # module patterns (NOT ./... at root)
    $modules = @('ecore', 'artop', 'arxml', 'model')
    $patterns = $modules | ForEach-Object { "./$_/..." }

    # ---- optional clean ----
    if ($Clean) {
        Write-Host '== go clean ==' -ForegroundColor Yellow
        & $go clean ./... $patterns
        if ($LASTEXITCODE -ne 0) { throw "go clean failed ($LASTEXITCODE)" }
    }

    # ---- optional workspace sync ----
    if ($SyncWorkspace -or $Regenerate) {
        Write-Host '== go work sync ==' -ForegroundColor Yellow
        & $go work sync
        if ($LASTEXITCODE -ne 0) { throw "go work sync failed ($LASTEXITCODE)" }
    }

    # ---- optional regenerate embedded metamodel ----
    if ($Regenerate) {
        Write-Host '== go generate (artop: XSD -> .ecore) ==' -ForegroundColor Yellow
        Push-Location (Join-Path $root 'artop')
        try {
            & $go generate ./...
            if ($LASTEXITCODE -ne 0) { throw "go generate failed ($LASTEXITCODE)" }
        } finally { Pop-Location }
    }

    # ---- build ----
    Write-Host '== go build ==' -ForegroundColor Yellow
    Write-Host ("   " + ($patterns -join ' ')) -ForegroundColor DarkGray
    & $go build @patterns
    if ($LASTEXITCODE -ne 0) { throw "go build failed ($LASTEXITCODE)" }

    # ---- optional vet ----
    if ($Vet) {
        Write-Host '== go vet ==' -ForegroundColor Yellow
        & $go vet @patterns
        if ($LASTEXITCODE -ne 0) { throw "go vet failed ($LASTEXITCODE)" }
    }

    # ---- optional test ----
    if ($Test) {
        Write-Host '== go test ==' -ForegroundColor Yellow
        & $go test @patterns
        if ($LASTEXITCODE -ne 0) { throw "go test failed ($LASTEXITCODE)" }
    }

    Write-Host 'BUILD OK' -ForegroundColor Green
}
finally {
    Pop-Location
}
