# SPDX-License-Identifier: Apache-2.0
# Adapted from zstack-cli-go at 9d6c7175. This version delegates to the ZSVirt source module.

Set-StrictMode -Version Latest

$legacyNames = @('Connect-VIServer', 'Disconnect-VIServer', 'Get-VM', 'Get-VMHost', 'Get-Cluster', 'Get-HardDisk', 'Get-NetworkAdapter', 'Start-VM')
# An exact-name lookup can autoload a module even with -ListImported.
foreach ($command in (Get-Command -All -ListImported)) {
    if ($command.Name -in $legacyNames) {
        throw "ZSVirt.CompatibilityConflict: '$($command.Name)' is already loaded. Use a separate PowerShell session."
    }
}
$packageRoot = Split-Path -Parent $PSScriptRoot
$nativeManifest = Join-Path $packageRoot 'ZSVirt.PowerCLI.psd1'
if (-not (Test-Path -LiteralPath $nativeManifest -PathType Leaf)) {
    $nativeManifest = Join-Path $packageRoot 'module/ZSVirt.PowerCLI.psd1'
}
Import-Module -Name $nativeManifest -Scope Local -ErrorAction Stop

function Connect-VIServer {
    [CmdletBinding()]
    param([Parameter(Mandatory, Position = 0)] [string] $Server, [Parameter(Mandatory)] [pscredential] $Credential)
    & 'ZSVirt.PowerCLI\Connect-ZSVirtServer' @PSBoundParameters
}

function Disconnect-VIServer {
    [CmdletBinding()]
    param([Parameter(Mandatory, Position = 0, ValueFromPipeline)] [object[]] $Server)
    process { & 'ZSVirt.PowerCLI\Disconnect-ZSVirtServer' @PSBoundParameters }
}

function Get-VM {
    [CmdletBinding(DefaultParameterSetName = 'Name')]
    param(
        [Parameter(Position = 0, ParameterSetName = 'Name')] [ValidateNotNullOrEmpty()] [string[]] $Name,
        [Parameter(Mandatory, ParameterSetName = 'Id')] [string[]] $Id,
        [object] $Server
    )
    & 'ZSVirt.PowerCLI\Get-ZSVirtVM' @PSBoundParameters
}

function Get-HardDisk {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory, Position = 0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $VM,
        [string[]] $Name,
        [string[]] $Id,
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { $targets.AddRange($VM) }
    end {
        if ($targets.Count) {
            $PSBoundParameters['VM'] = $targets.ToArray()
            & 'ZSVirt.PowerCLI\Get-ZSVirtHardDisk' @PSBoundParameters
        }
    }
}

function Get-NetworkAdapter {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $VM,
        [string[]] $Id,
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { $targets.AddRange($VM) }
    end {
        if ($targets.Count) {
            $PSBoundParameters['VM'] = $targets.ToArray()
            & 'ZSVirt.PowerCLI\Get-ZSVirtNetworkAdapter' -IncludeNetworkName @PSBoundParameters
        }
    }
}

function Get-VMHost {
    [CmdletBinding()]
    param(
        [Parameter(Position = 0)] [string[]] $Name,
        [string[]] $Id,
        [object[]] $Location,
        [object] $Server
    )
    if ($PSBoundParameters.ContainsKey('Location')) {
        $PSBoundParameters['Cluster'] = $Location
        $null = $PSBoundParameters.Remove('Location')
    }
    & 'ZSVirt.PowerCLI\Get-ZSVirtVMHost' @PSBoundParameters
}

function Get-Cluster {
    [CmdletBinding()]
    param(
        [Parameter(Position = 0)] [string[]] $Name,
        [string[]] $Id,
        [object] $Server
    )
    & 'ZSVirt.PowerCLI\Get-ZSVirtCluster' @PSBoundParameters
}

function Start-VM {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'Medium')]
    param(
        [Parameter(Mandatory, Position = 0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $VM,
        [object] $Server,
        [ValidateRange(1, 3600)] [int] $TimeoutSeconds = 300
    )
    process {
        $forward = @{}
        foreach ($key in $PSBoundParameters.Keys) { if ($key -ne 'VM') { $forward[$key] = $PSBoundParameters[$key] } }
        foreach ($item in $VM) {
            if ($item -is [string]) { & 'ZSVirt.PowerCLI\Start-ZSVirtVM' -Name $item @forward }
            else { & 'ZSVirt.PowerCLI\Start-ZSVirtVM' -VM $item @forward }
        }
    }
}

Export-ModuleMember -Function $legacyNames
