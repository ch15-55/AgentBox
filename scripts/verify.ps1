param([switch]$WithIntegration)
$ErrorActionPreference = 'Stop'
$oldPath = $env:Path
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    if (Test-Path .tools/go/bin/go.exe) {
        $env:Path = "$PWD\.tools\go\bin;$env:Path"
    }
    go version
    if ($LASTEXITCODE) { throw 'Go unavailable' }
    go vet ./...
    if ($LASTEXITCODE) { throw 'go vet failed' }
    go test -race -count=10 ./...
    if ($LASTEXITCODE) { throw 'Windows Race failed' }
    if ($WithIntegration) {
        python scripts/coverage.py
        if ($LASTEXITCODE) { throw 'Integration or coverage failed' }
    }
} finally {
    $env:Path = $oldPath
    Pop-Location
}
