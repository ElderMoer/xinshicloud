param(
  [int]$Port = 3000,
  [string]$BackendUrl = "http://localhost:8080",
  [switch]$NoInstall,
  [switch]$Open
)

$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$FrontendDir = Join-Path $Root "frontend"

if (-not (Test-Path (Join-Path $FrontendDir "package.json"))) {
  throw "frontend/package.json not found. Please run this script from the project root."
}

Set-Location $FrontendDir

if (-not (Get-Command pnpm -ErrorAction SilentlyContinue)) {
  if (Get-Command corepack -ErrorAction SilentlyContinue) {
    Write-Host "pnpm not found. Enabling pnpm with corepack..."
    corepack enable
    corepack prepare pnpm@9 --activate
  }
}

if (-not (Get-Command pnpm -ErrorAction SilentlyContinue)) {
  throw "pnpm not found. Please run first: npm install -g pnpm"
}

if (-not $NoInstall -and -not (Test-Path (Join-Path $FrontendDir "node_modules"))) {
  Write-Host "frontend/node_modules not found. Installing frontend dependencies..."
  pnpm install --frozen-lockfile
}

$env:VITE_DEV_PORT = "$Port"
$env:VITE_DEV_PROXY_TARGET = $BackendUrl

$Url = "http://localhost:$Port"
Write-Host ""
Write-Host "Frontend dev server only: $Url"
Write-Host "Backend proxy target: $BackendUrl (backend will not be started)"
Write-Host "Stop server: Ctrl+C"
Write-Host ""

if ($Open) {
  Start-Process $Url
}

pnpm run dev
