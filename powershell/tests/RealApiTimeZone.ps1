param([Parameter(Mandatory)][string] $Endpoint)
$ErrorActionPreference = 'Stop'
Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'module/ZSVirt.PowerCLI.psd1')
$secret = ConvertTo-SecureString 'synthetic-timezone-secret' -AsPlainText -Force
$connections = [System.Collections.Generic.List[object]]::new()
try {
    try {
        $null = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-utc' -AccessKeySecret $secret -ApiTimeZone 'invalid/example-zone'
        throw 'An invalid time zone was accepted.'
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
    }
    $utc = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-utc' -AccessKeySecret $secret -ApiTimeZone UTC
    $connections.Add($utc)
    $regional = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-berlin' -AccessKeySecret $secret -ApiTimeZone 'Europe/Berlin'
    $connections.Add($regional)
    $default = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-default' -AccessKeySecret $secret
    $connections.Add($default)
    foreach ($connection in @($regional,$utc,$default,$regional,$utc)) {
        if (@(Get-ZSVirtZone -Server $connection).Count -ne 0) { throw 'Expected an empty synthetic zone list.' }
    }
    if ($env:ZSVIRT_API_TIMEZONE -cne 'invalid/example-zone') { throw 'The parent PowerShell environment was changed.' }
} finally {
    foreach ($connection in $connections) { Disconnect-ZSVirtServer -Server $connection }
}
