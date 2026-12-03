param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $Id,
    [Parameter(Mandatory)] [string] $ParentId,
    [Parameter(Mandatory)] [string] $MemberId,
    [Parameter(Mandatory)] [string] $RoleId
)

$ErrorActionPreference = 'Stop'
Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'module/ZSVirt.PowerCLI.psd1')
$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $group = Get-ZSVirtAccountGroup -Server $server -Id $Id
    if ($group.Id -cne $Id -or $group.ParentId -cne $ParentId -or $group.ConnectionId -cne $server.Id) {
        throw 'Group metadata did not retain its connection and parent.'
    }
    $access = Get-ZSVirtAccountGroup -Server $server -Id $Id -IncludeInheritedRoles
    if ($access.Members.Count -ne 1 -or $access.Members[0].uuid -cne $MemberId -or
        $access.DirectRoles.Count -ne 1 -or $access.DirectRoles[0].uuid -cne $RoleId -or
        $access.InheritedRoleGroups.Count -ne 1 -or $access.InheritedRoleGroups[0].groupUuid -cne $ParentId -or
        $access.ConnectionId -cne $server.Id) {
        throw 'Account group access did not retain member, role and source identities.'
    }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
