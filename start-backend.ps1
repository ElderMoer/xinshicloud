param(
  [int]$Port = 8080,
  [string]$HostName = "0.0.0.0",
  [string]$DatabaseHost = "localhost",
  [int]$DatabasePort = 5432,
  [string]$DatabaseUser = "postgres",
  [string]$DatabasePassword = "postgres",
  [string]$DatabaseName = "sub2api",
  [string]$RedisHost = "localhost",
  [int]$RedisPort = 6379,
  [switch]$SimpleMode,
  [switch]$NoConfig
)

$ErrorActionPreference = "Stop"

function Test-TcpPort {
  param(
    [string]$TargetHost,
    [int]$Port
  )

  try {
    $client = [System.Net.Sockets.TcpClient]::new()
    $task = $client.ConnectAsync($TargetHost, $Port)
    if (-not $task.Wait(700)) {
      $client.Dispose()
      return $false
    }
    $client.Dispose()
    return $true
  } catch {
    return $false
  }
}

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$BackendDir = Join-Path $Root "backend"
$ExampleConfig = Join-Path $Root "deploy\config.example.yaml"
$BackendConfig = Join-Path $BackendDir "config.yaml"

if (-not (Test-Path (Join-Path $BackendDir "go.mod"))) {
  throw "backend/go.mod not found. Please run this script from the project root."
}

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
  throw "go not found. Please install Go first."
}

if (-not $NoConfig -and -not (Test-Path $BackendConfig)) {
  if (-not (Test-Path $ExampleConfig)) {
    throw "deploy/config.example.yaml not found. Cannot create backend/config.yaml."
  }
  Copy-Item -LiteralPath $ExampleConfig -Destination $BackendConfig
  Write-Host "Created backend/config.yaml from deploy/config.example.yaml"
}

$env:SERVER_HOST = $HostName
$env:SERVER_PORT = "$Port"
$env:SERVER_MODE = "debug"
$env:RUN_MODE = $(if ($SimpleMode) { "simple" } else { "standard" })
$env:DATABASE_HOST = $DatabaseHost
$env:DATABASE_PORT = "$DatabasePort"
$env:DATABASE_USER = $DatabaseUser
$env:DATABASE_PASSWORD = $DatabasePassword
$env:DATABASE_DBNAME = $DatabaseName
$env:DATABASE_SSLMODE = "disable"
$env:REDIS_HOST = $RedisHost
$env:REDIS_PORT = "$RedisPort"

Write-Host ""
Write-Host "Backend dev server: http://localhost:$Port"
Write-Host "Run mode: $env:RUN_MODE"
Write-Host "Database: $DatabaseUser@$DatabaseHost`:$DatabasePort/$DatabaseName"
Write-Host "Redis: $RedisHost`:$RedisPort"

if (-not (Test-TcpPort -TargetHost $DatabaseHost -Port $DatabasePort)) {
  Write-Warning "PostgreSQL is not reachable at $DatabaseHost`:$DatabasePort. Backend startup may fail."
}

if (-not (Test-TcpPort -TargetHost $RedisHost -Port $RedisPort)) {
  Write-Warning "Redis is not reachable at $RedisHost`:$RedisPort. Backend startup may fail."
}

Write-Host "Stop server: Ctrl+C"
Write-Host ""

Set-Location $BackendDir
go run ./cmd/server
