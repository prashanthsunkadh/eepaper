param(
    [switch]$LinuxCrossCompile = $true
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path

Write-Host "==> [1/3] Building code-split React + Vite frontend..." -ForegroundColor Cyan
Push-Location "$Root\web"
if (-not (Test-Path "node_modules")) {
    npm install
}
npm run build
Pop-Location

Write-Host "==> [2/3] Compiling Windows single-binary monolith (ee-paper.exe)..." -ForegroundColor Cyan
Push-Location "$Root\backend"
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go build -ldflags="-s -w" -o "$Root\ee-paper.exe" .\cmd\eepaper

if ($LinuxCrossCompile) {
    Write-Host "==> [3/3] Cross-compiling Free-Tier Cloud VM Linux binaries (amd64 & arm64)..." -ForegroundColor Cyan
    $env:GOOS = "linux"
    $env:GOARCH = "amd64"
    go build -ldflags="-s -w" -o "$Root\ee-paper-linux-amd64" .\cmd\eepaper

    $env:GOOS = "linux"
    $env:GOARCH = "arm64"
    go build -ldflags="-s -w" -o "$Root\ee-paper-linux-arm64" .\cmd\eepaper
}
Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue
Pop-Location

Write-Host "`nBuild Complete!" -ForegroundColor Green
Get-ChildItem "$Root\ee-paper*" | Select-Object Name, @{Name="SizeMB";Expression={[math]::Round($_.Length / 1MB, 2)}} | Format-Table -AutoSize
