$ErrorActionPreference = 'Stop'
$dir = Join-Path $PSScriptRoot '../server'
$dest = Join-Path $dir '.env'
if (Test-Path $dest) { throw 'server/.env already exists. Edit locally if needed.' }
function Read-LocalPassword([string]$label) {
    $secure = Read-Host $label -AsSecureString
    return [System.Net.NetworkCredential]::new('', $secure).Password
}
$db = Read-LocalPassword 'MySQL password (hidden)'
$cache = Read-LocalPassword 'Redis password (Enter = same as MySQL)'
if (-not $cache) { $cache = $db }
if (-not $db -or $db.Contains("'") -or $cache.Contains("'") -or $db.Contains('\') -or $cache.Contains('\')) { throw 'For empty or complex passwords edit server/.env manually.' }
$lines = Get-Content (Join-Path $dir '.env.example')
$lines = foreach ($line in $lines) {
    if ($line -eq 'MYSQL_PASSWORD=') { "MYSQL_PASSWORD='$db'" }
    elseif ($line -eq 'REDIS_PASSWORD=') { "REDIS_PASSWORD='$cache'" }
    else { $line }
}
[IO.File]::WriteAllLines($dest, [string[]]$lines, [Text.UTF8Encoding]::new($false))
Write-Host 'Local server/.env created. Run npm run check.'
