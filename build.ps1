# Build tstest for Windows into dist\tstest.exe.
# Usage: .\build.ps1

$ErrorActionPreference = 'Stop'

$repoRoot = $PSScriptRoot
$outputFile = Join-Path 'dist' 'tstest.exe'

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    [Console]::Error.WriteLine('build failed: Go was not found on PATH. Install Go 1.24 or newer.')
    exit 1
}

Push-Location $repoRoot
try {
    New-Item -ItemType Directory -Force -Path 'dist' | Out-Null

    # tstest is a Windows program, so always target Windows.
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    go build -o $outputFile ./src
    if ($LASTEXITCODE -ne 0) {
        [Console]::Error.WriteLine('build failed: go build returned an error. See the messages above.')
        exit 1
    }

    Write-Host "built $(Join-Path $repoRoot $outputFile)"
}
finally {
    Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
    Pop-Location
}
