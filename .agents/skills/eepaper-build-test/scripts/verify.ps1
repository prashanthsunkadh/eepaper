$ErrorActionPreference = "Stop"
$repoRoot = Resolve-Path (Join-Path $PSScriptRoot "..\..\..\..")
Set-Location $repoRoot

Write-Host "==> [1/2] Running Go unit & end-to-end tests..." -ForegroundColor Cyan
Push-Location "backend"
go test -v ./...
if ($LASTEXITCODE -ne 0) {
    Pop-Location
    throw "Backend tests failed with exit code $LASTEXITCODE"
}
Pop-Location

Write-Host "==> [2/2] Building frontend + multi-platform monolith binaries..." -ForegroundColor Cyan
powershell -ExecutionPolicy Bypass -File .\build.ps1
if ($LASTEXITCODE -ne 0) {
    throw "Monolith build failed with exit code $LASTEXITCODE"
}
