param(
    [Parameter(Mandatory)][ValidatePattern('^[a-zA-Z0-9+._-]+@[a-zA-Z0-9.-]+$')][string]$Email,
    [ValidateRange(0, 99)][int]$UserIndex = 0,
    [ValidatePattern('^https://[a-zA-Z0-9.-]+(:[0-9]+)?$')][string]$Site = 'https://huantu.xyz',
    [switch]$Video,
    [switch]$References,
    [switch]$Enable2K
)

$ErrorActionPreference = 'Stop'
$scriptUrl = ([Uri](Resolve-Path -LiteralPath (Join-Path $PSScriptRoot 'googleflow-worker.mjs')).Path).AbsoluteUri.Replace("'", "%27")
$settings = @{
    email = $Email.ToLowerInvariant()
    index = $UserIndex
    site = $Site
    video = $Video.IsPresent
    references = $References.IsPresent
    supports2K = $Enable2K.IsPresent
} | ConvertTo-Json -Compress
$encoded = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($settings))
ego-browser nodejs -e "await import('$scriptUrl').then(m=>m.run(JSON.parse(Buffer.from('$encoded','base64').toString())))"
exit $LASTEXITCODE
