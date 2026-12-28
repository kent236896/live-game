param([Parameter(Mandatory=$true)][string] $SpoutRoot)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$env:SPOUT_ROOT = (Resolve-Path $SpoutRoot).Path
if (!(Test-Path "$env:SPOUT_ROOT/SPOUTSDK/SpoutDirectX/SpoutDX/SpoutDX.cpp")) { throw 'Expected the Spout2 source root' }
$version = (Get-Content "$root/node_modules/electron/package.json" -Raw | ConvertFrom-Json).version
Push-Location "$root/client-prod/native"
try {
  npx.cmd --yes node-gyp@11.5.0 rebuild "--target=$version" --arch=x64 --dist-url=https://electronjs.org/headers
  if ($LASTEXITCODE -ne 0) { throw 'sender.node build failed' }
  Get-Item ./build/Release/sender.node
} finally { Pop-Location }
