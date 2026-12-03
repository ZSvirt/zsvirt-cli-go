[CmdletBinding(DefaultParameterSetName='PortGroup')]
param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $Id,
    [Parameter(Mandatory)] [string] $Image,
    [Parameter(Mandatory)] [string] $InstanceOffering,
    [switch] $ExplicitSizing,
    [switch] $DeploymentObjects,
    [string] $DataDiskTemplate,
    [string] $OrdinaryL3,
    [string] $StalePortGroup,
    [switch] $AutomaticId,
    [switch] $CheckUncertainRemoval,
    [ValidateRange(1,60)] [int] $PollSeconds,
    [Parameter(Mandatory, ParameterSetName='PortGroup')] [string] $PortGroup,
    [Parameter(Mandatory, ParameterSetName='NoNetwork')] [string] $ClusterId,
    [Parameter(Mandatory, ParameterSetName='NoNetwork')] [string] $PrimaryStorageId
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
function Assert-StaleVM($Object) {
    try {
        $Object | Set-ZSVirtVM -Description 'stale fixture' -WhatIf -ErrorAction Stop
        throw 'A retired VM object remained valid.'
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*' -or $_.Exception.Message -notlike '*stale*') { throw }
    }
}
try {
    $request = @{
        Name='synthetic-new'; Id=$Id; Image=$Image; InstanceOffering=$InstanceOffering
        Strategy='CreateStopped'; Server=$server
    }
    if ($PSCmdlet.ParameterSetName -ceq 'NoNetwork') {
        $request.NoNetwork = $true
        $request.ClusterId = $ClusterId
        $request.PrimaryStorageId = $PrimaryStorageId
        try {
            $null = New-ZSVirtVM @request -PortGroup ('9' * 32) -Confirm:$false
            throw 'The command accepted both network modes.'
        } catch [System.Management.Automation.ParameterBindingException] {}
        $disabled = $request.Clone()
        $disabled.NoNetwork = $false
        try {
            $null = New-ZSVirtVM @disabled -Confirm:$false
            throw 'The command accepted a disabled no-network switch.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
        }
    } else {
        $request.PortGroup = $PortGroup
    }
    if ($DeploymentObjects) {
        $request.Remove('Id')
        $request.Remove('PortGroup')
        $request.Remove('Strategy')
        $request.ResourceId = $Id
        $request.Image = Get-ZSVirtImage -Id $Image -Server $server
        if ($DataDiskTemplate) { $request.DataDiskTemplate = Get-ZSVirtImage -Id $DataDiskTemplate -Server $server }
        $request.InstanceOffering = Get-ZSVirtInstanceOffering -Id $InstanceOffering -Server $server
        $request.L3Network = Get-ZSVirtPortGroup -Id $PortGroup -Server $server
        $request.State = 'Stopped'
        $request.PollSeconds = 1
        New-ZSVirtVM @request -WhatIf
        $request.L3Network = Get-ZSVirtL3Network -Id $PortGroup -Server $server
        New-ZSVirtVM @request -WhatIf
        $other = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'other-access' -AccessKeySecret $secret
        try {
            $bad = @(
                @{ DataDiskTemplate=(Get-ZSVirtImage -Id $Image -Server $other); Error='conflict' }
                @{ Image=(Get-ZSVirtImage -Id $Image -Server $other); Error='conflict' }
                @{ Image=($request.Image | Select-Object *); Error='conflict' }
                @{ Image=$request.InstanceOffering; Error='conflict' }
                @{ L3Network=@($request.L3Network,(Get-ZSVirtPortGroup -Id $PortGroup -Server $other)); Error='conflict' }
                @{ L3Network=(Get-ZSVirtL3Network -Id $PortGroup -Server $other); Error='conflict' }
                @{ L3Network=($request.L3Network | Select-Object *); Error='conflict' }
                @{ L3Network=(Get-ZSVirtL3Network -Id $OrdinaryL3 -Server $server); Error='invalid_arguments' }
                @{ L3Network=(Get-ZSVirtL3Network -Id $StalePortGroup -Server $server); Error='conflict' }
                @{ Image='image-name'; Error='invalid_arguments' }
                @{ Strategy='InstantStart'; Error='invalid_arguments' }
            )
            foreach ($test in $bad) {
                $altered = $request.Clone()
                foreach ($key in $test.Keys) {
                    if ($key -ne 'Error') { $altered[$key] = $test[$key] }
                }
                try {
                    $null = New-ZSVirtVM @altered -Confirm:$false
                    throw 'Creation accepted an invalid deployment target.'
                } catch {
                    if ($_.FullyQualifiedErrorId -notlike "ZSVirt.$($test.Error)*") { throw }
                }
            }
        } finally {
            Disconnect-ZSVirtServer -Server $other
        }
    }
    if ($ExplicitSizing) {
        $request.NumCpu = 2
        $request.MemoryGB = 1.5
        try {
            $null = New-ZSVirtVM @request -Confirm:$false
            throw 'Creation accepted explicit sizing together with an offering.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
        }
        $request.Remove('InstanceOffering')
        $missingCpu = $request.Clone()
        $missingCpu.Remove('NumCpu')
        try {
            $null = New-ZSVirtVM @missingCpu -WhatIf
            throw 'Creation accepted memory without a CPU count.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
        }
    }
    if ($AutomaticId) { $request.Remove('Id') }
    New-ZSVirtVM @request -WhatIf
    $vm = New-ZSVirtVM @request -Confirm:$false
    if ($AutomaticId) {
        if ($vm.Id -ceq $Id -or $vm.Id -cnotmatch '\A[a-f0-9]{32}\z') { throw 'Expected a fresh generated VM UUID.' }
        $Id = $vm.Id
    }
    if ($vm.Id -cne $Id -or $vm.RawState -cne 'Stopped') { throw 'Expected one stopped VM after creation.' }
    if ($DataDiskTemplate) {
        $data = @($vm | Get-ZSVirtHardDisk | Where-Object Type -ceq 'Data')
        if ($data.Count -ne 1 -or $data[0].VMId -cne $vm.Id -or $data[0].RootImageId -cne $DataDiskTemplate -or
            $data[0].ConnectionId -cne $vm.ConnectionId -or $data[0].CapacityBytes -ne 1GB) {
            throw 'The data disk did not expose its source template and owning VM.'
        }
    }
    $change = @{ Name='synthetic-updated'; Description='synthetic-description' }
    if ($ExplicitSizing) {
        if ($vm.NumCpu -ne 2 -or $vm.MemoryBytes -ne 1610612736 -or $vm.MemoryGB -ne 1.5 -or
            $vm.ConnectionId -ne $server.Id) {
            throw 'The provisioned VM did not retain its exact sizing and connection.'
        }
        foreach ($invalid in 0,0.1,8589934592) {
            try {
                $null = $vm | Set-ZSVirtVM -MemoryGB $invalid -WhatIf
                throw 'Update accepted an invalid byte count.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
            }
        }
        $change.NumCpu = 4
        $change.MemoryGB = 2.25
    }
    $vm | Set-ZSVirtVM @change -WhatIf
    $updated = $vm | Set-ZSVirtVM @change -Confirm:$false
    if ($updated.Name -cne 'synthetic-updated' -or $updated.Description -cne 'synthetic-description') { throw 'VM metadata did not read back.' }
    if ($ExplicitSizing -and ($updated.Id -cne $Id -or $updated.ConnectionId -ne $server.Id -or
        $updated.NumCpu -ne 4 -or $updated.MemoryBytes -ne 2415919104 -or $updated.MemoryGB -ne 2.25)) {
        throw 'Updated sizing did not read back from the original VM and connection.'
    }
    $updated | Remove-ZSVirtVM -WhatIf
    $updated | Set-ZSVirtVM -Description 'preview only' -WhatIf
    if ($CheckUncertainRemoval) {
        $other = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'other-access' -AccessKeySecret $secret
        try {
            $otherVM = Get-ZSVirtVM -Id $Id -Server $other
            try {
                $updated | Remove-ZSVirtVM -Confirm:$false -ErrorAction Stop
                throw 'Expected a definite permission rejection.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.authentication_failed*' -or $_.Exception.Data['ZSVirt.OutcomeUnknown']) { throw }
            }
            $updated | Set-ZSVirtVM -Description 'still valid' -WhatIf
            try {
                $updated | Remove-ZSVirtVM -Confirm:$false -ErrorAction Stop
                throw 'Expected an unconfirmed removal result.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*' -or -not $_.Exception.Data['ZSVirt.OutcomeUnknown'] -or
                    $_.TargetObject -cne $Id -or $_.ErrorDetails.RecommendedAction -notlike '*Read back this VM ID*') { throw }
            }
            Assert-StaleVM $updated
            $otherVM | Set-ZSVirtVM -Description 'other connection' -WhatIf
            $updated = Get-ZSVirtVM -Id $Id -Server $server
            if ($updated.RawState -cne 'Stopped') { throw 'The uncertain deletion was never observed.' }
        } finally {
            Disconnect-ZSVirtServer -Server $other
        }
    }
    $poll = @{}
    if ($PollSeconds) { $poll.PollSeconds = $PollSeconds }
    $updated | Remove-ZSVirtVM @poll -Confirm:$false
    Assert-StaleVM $updated
    $destroyed = Get-ZSVirtVM -Id $Id -Server $server
    if ($destroyed.RawState -cne 'Destroyed') { throw 'Expected a fresh destroyed VM object.' }
    $destroyed | Restore-ZSVirtVM -WhatIf
    $restored = $destroyed | Restore-ZSVirtVM @poll -Confirm:$false
    if ($restored.Id -cne $Id -or $restored.RawState -cne 'Stopped') { throw 'VM recovery did not read back as Stopped.' }
    Assert-StaleVM $destroyed
    $restored | Remove-ZSVirtVM @poll -Confirm:$false
    $destroyed = Get-ZSVirtVM -Id $Id -Server $server
    $destroyed | Remove-ZSVirtVM -Permanent -WhatIf
    $destroyed | Remove-ZSVirtVM -Permanent @poll -Confirm:$false
    Assert-StaleVM $destroyed
    if (@(Get-ZSVirtVM -Id $Id -Server $server).Count -ne 0) { throw 'The VM remains visible after expunging.' }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
