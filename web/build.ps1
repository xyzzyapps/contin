$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$env:GOOS = "js"
$env:GOARCH = "wasm"
$env:CGO_ENABLED = "0"
go build -o web/contin.wasm ./cmd/contin-wasm
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$goroot = go env GOROOT
$candidates = @(
  (Join-Path $goroot "lib/wasm/wasm_exec.js"),
  (Join-Path $goroot "misc/wasm/wasm_exec.js")
)
$src = $candidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $src) { throw "wasm_exec.js not found under $goroot" }
Copy-Item $src (Join-Path $root "web/wasm_exec.js") -Force
Copy-Item (Join-Path $root "examples/55_paint.cont") (Join-Path $root "web/paint.cont") -Force
Write-Host "built web/contin.wasm"
