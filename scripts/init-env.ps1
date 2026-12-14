$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$path = Join-Path $root '.env'
if (!(Test-Path -LiteralPath $path)) { Copy-Item (Join-Path $root '.env.example') $path }
$content = [IO.File]::ReadAllText($path)
if ($content -match '(?m)^JWT_SECRET=[^\r\n]+') { return }
$bytes = New-Object byte[] 32
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
$secret = [BitConverter]::ToString($bytes).Replace('-', '')
$content = $content -replace '(?m)^JWT_SECRET=\r?$', ''
[IO.File]::WriteAllText($path, $content.TrimEnd() + "`nJWT_SECRET=$secret`n", [Text.UTF8Encoding]::new($false))
