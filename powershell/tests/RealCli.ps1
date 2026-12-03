param([Parameter(Mandatory)] [string] $Endpoint, [switch] $LifecycleOptions)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')
Import-Module (Join-Path $root 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1')

$credential = [pscredential]::new('synthetic-operator', (ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force))
$server = Connect-VIServer -Server $Endpoint -Credential $credential
try {
    $vm = Get-VM -Name 'integration-*' -Server $server
    if ($vm.MemoryGB -ne 2 -or $vm.PowerState -ne 'PoweredOff') { throw 'Unexpected VM projection.' }
    $detail = Get-ZSVirtVM -Id $vm.Id -Detail -Server $server
    if ($detail.Id -cne $vm.Id -or $detail.ConnectionId -cne $server.Id -or $detail.MemoryBytes -ne 2GB -or
        $detail.Description -cne 'integration fixture' -or $detail.HostId -notmatch '^[a-f0-9]{32}$' -or
        $detail.HostName -cne 'integration-host' -or $detail.InstanceOfferingId -cne '90000000000000000000000000000004' -or
        $detail.InstanceOfferingName -cne 'integration-offering' -or $detail.ImageId -cne '90000000000000000000000000000003' -or
        $null -ne $detail.ImageName -or $detail.L3NetworkIds.Count -ne 2 -or $detail.L3NetworkIds[0] -cge $detail.L3NetworkIds[1] -or
        $detail.Warnings.Count -ne 1 -or $detail.Warnings[0] -cne 'image unavailable: authentication_failed') {
        throw 'Unexpected detailed VM relationships, connection, or sanitized warning.'
    }
    $wrongId = '10000000000000000000000000000002'
    $missingId = '10000000000000000000000000000003'
    foreach ($case in @(
        @{Args=@{Name=$vm.Name}; Error='invalid_arguments'},
        @{Args=@{Id=@($vm.Id,$wrongId)}; Error='invalid_arguments'},
        @{Args=@{Id=$wrongId}; Error='api_failed'},
        @{Args=@{Id=$missingId}; Error='not_found'}
    )) {
        $selection = $case.Args
        try {
            $null = Get-ZSVirtVM @selection -Detail -Server $server
            throw 'An invalid VM detail request returned an object.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike "ZSVirt.$($case.Error)*") { throw }
        }
    }
    $disk = $detail | Get-HardDisk
    if ($disk.CapacityGB -ne 8 -or $disk.VMId -ne $vm.Id) { throw 'Unexpected disk projection.' }
    $adapter = $vm | Get-NetworkAdapter
    if ($adapter.NetworkName -cne 'integration-network' -or $adapter.BindingStatus -cne 'resolved') {
        throw 'Unexpected network relationship.'
    }
    $cluster = Get-Cluster -Server $server
    $hypervisor = Get-VMHost -Location $cluster
    if ($hypervisor.ClusterId -ne $cluster.Id -or $hypervisor.ConnectionState -cne 'Connected') {
        throw 'Unexpected host projection or cluster relationship.'
    }
    $vm | Start-VM -WhatIf
    (Get-VM -Id $vm.Id -Server $server).RawState | ForEach-Object {
        if ($_ -cne 'Stopped') { throw 'WhatIf changed the VM.' }
    }
    $running = Start-VM -VM $vm.Name -Server $server -Confirm:$false -TimeoutSeconds 15
    if ($running.Id -ne $vm.Id -or $running.PowerState -cne 'PoweredOn') { throw 'The selected VM was not read back as Running.' }
    $poll = @{}
    $stop = @{}
    if ($LifecycleOptions) {
        $defaultWaits = @(
            $running | Wait-ZSVirtVM -TimeoutSeconds 5
            Wait-ZSVirtVM -Id $vm.Id -Server $server -TimeoutSeconds 5
        )
        if ($defaultWaits.Count -ne 2) { throw 'Both default wait calls must observe the VM.' }
        foreach ($observed in $defaultWaits) {
            if ($observed.Id -cne $vm.Id -or $observed.ConnectionId -cne $server.Id -or $observed.RawState -cne 'Running') {
                throw 'The default wait did not read back Running for the selected VM and connection.'
            }
        }
        $poll.PollSeconds = 1
        $stop.StopHA = $false
        $running | Stop-ZSVirtVM -StopHA -PollSeconds 1 -WhatIf
    }
    $running | Stop-ZSVirtVM @stop @poll -WhatIf
    $running | Restart-ZSVirtVM -WhatIf
    $running | Suspend-ZSVirtVM -WhatIf
    $paused = $running | Suspend-ZSVirtVM @poll -Confirm:$false
    if ($paused.Id -ne $vm.Id -or $paused.RawState -cne 'Paused') { throw 'The selected VM was not read back as Paused.' }
    $paused | Resume-ZSVirtVM -WhatIf
    $running = $paused | Resume-ZSVirtVM @poll -Confirm:$false
    $running = $running | Restart-ZSVirtVM @poll -TimeoutSeconds 4 -Confirm:$false
    if ($running.RawState -cne 'Running') { throw 'The selected VM was not read back as Running after restart.' }
    $stopped = Stop-ZSVirtVM -Id $vm.Id -Server $server @stop @poll -Confirm:$false
    if ($stopped.RawState -cne 'Stopped') { throw 'The selected VM was not read back as Stopped.' }
    $observed = $stopped | Wait-ZSVirtVM -State Stopped -TimeoutSeconds 5 @poll
    if ($observed.Id -ne $vm.Id -or $observed.RawState -cne 'Stopped') { throw 'The requested VM state was not observed.' }
    if ($LifecycleOptions) {
        $running = $stopped | Start-ZSVirtVM -Confirm:$false
        $stopped = $running | Stop-ZSVirtVM -StopHA @poll -Confirm:$false
        if ($stopped.Id -cne $vm.Id -or $stopped.RawState -cne 'Stopped') { throw 'StopHA did not read back the original VM.' }
    }
} finally {
    Disconnect-VIServer -Server $server -ErrorAction Stop
}
