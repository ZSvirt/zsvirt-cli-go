param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $Query
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $sets = @(Invoke-ZSVirtZql -Server $server -Query $Query)
    if ($sets.Count -ne 2 -or $sets[0].Index -ne 0 -or $sets[1].Index -ne 1 -or
        $sets[0].ConnectionId -ne $server.Id -or $sets[0].Name -cne 'example' -or
        $sets[0].Records[0]['size'] -ne 9007199254740993L -or $sets[1].Total -ne 1 -or $sets[1].Counts['example'] -ne 1 -or
        $null -eq $sets[0].ReturnWith['exact'] -or $sets[0].Data['inventories'][0]['name'] -cne 'example-vm') {
        throw 'ZQL did not preserve the result sets.'
    }
    try {
        $null = Invoke-ZSVirtZql -Server $server -Query 'query denied'
        throw 'Expected a ZQL permission error.'
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.authentication_failed*' -or "$_" -like '*synthetic private*') { throw }
    }
    if (@(Invoke-ZSVirtZql -Server $server -Query 'query empty').Count -ne 0) { throw 'Empty results produced an object.' }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
