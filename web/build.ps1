$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$env:CGO_ENABLED = "0"
tinygo build -o web/contin.wasm -target wasm -no-debug ./cmd/contin-wasm
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$tiny = (Get-Command tinygo).Source
$tgRoot = Split-Path (Split-Path $tiny)
$wasmExec = Join-Path $tgRoot "targets/wasm_exec.js"
if (-not (Test-Path $wasmExec)) { throw "TinyGo wasm_exec.js not found at $wasmExec" }
Copy-Item $wasmExec (Join-Path $root "web/wasm_exec.js") -Force
Copy-Item (Join-Path $root "examples/55_paint.cont") (Join-Path $root "web/paint.cont") -Force
Write-Host "built web/contin.wasm (tinygo)"
