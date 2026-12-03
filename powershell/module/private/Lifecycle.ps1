function Get-ZSVirtRemainingTime {
    param([System.Diagnostics.Stopwatch] $Clock, [int] $Seconds, [object] $Target)
    $remaining = $Seconds - $Clock.Elapsed.TotalSeconds
    if ($remaining -lt 0.001) {
        throw (New-ZSVirtError timeout 'The VM operation exceeded its deadline.' $Target)
    }
    return $remaining
}

function ConvertTo-ZSVirtGiBBytes {
    param([decimal] $GiB, [string] $Parameter)
    if ($GiB -le 0 -or $GiB -gt ([decimal] [long]::MaxValue / 1GB)) {
        throw (New-ZSVirtError invalid_arguments "-$Parameter must be positive and fit in a signed 64-bit byte count.")
    }
    $bytes = $GiB * 1GB
    if ($bytes -ne [decimal]::Truncate($bytes) -or $bytes -gt [long]::MaxValue) {
        throw (New-ZSVirtError invalid_arguments "-$Parameter must convert to an exact whole number of bytes.")
    }
    return [long] $bytes
}

function Resolve-ZSVirtVMTarget {
    param([object] $Selector, [string] $Mode, [object] $Server, [double] $TimeoutSeconds, [switch] $ConfirmInventory)
    if ($Mode -eq 'VM') {
        $connection = Get-ZSVirtObjectConnection $Selector VM $Server
        if (!$ConfirmInventory) { return @{ Connection=$connection; Id=$Selector.Id } }
        $Selector = $Selector.Id
        $Mode = 'Id'
    } else {
        $connection = Get-ZSVirtConnection $Server
    }
    $field = if ($Mode -eq 'Id') { 'uuid' } else { 'name' }
    $extraFields = if ($ConfirmInventory) { @('rootVolumeUuid') }
    $rows = Read-ZSVirtRows $connection VM @("$field=$Selector") -TimeoutSeconds $TimeoutSeconds -AdditionalFields $extraFields
    $matches = @($rows | Where-Object {
        if ($Mode -eq 'Id') { $_[$field] -ieq $Selector } else { $_[$field] -ceq $Selector }
    })
    if ($matches.Count -gt 1) {
        throw (New-ZSVirtError conflict 'Multiple VMs share that name. Select an exact UUID.')
    }
    if ($matches.Count -eq 0) {
        throw (New-ZSVirtError not_found 'The selected VM was not found.')
    }
    $row = $matches[0]
    $target = @{ Connection=$connection; Id=$row['uuid'] }
    if ($ConfirmInventory) {
        $state = $row['state']
        $root = $row['rootVolumeUuid']
        if ($state -isnot [string] -or [string]::IsNullOrWhiteSpace($state) -or
            ($root -and ($root -isnot [string] -or $root -notmatch $script:UUIDPattern))) {
            throw (New-ZSVirtError protocol 'zsvirt returned an invalid VM confirmation identity.' $target.Id)
        }
        $target.Confirmation = "${state}:$root"
        $target.ConfirmationTarget = "VM $($target.Id) ($state) on $($connection.Endpoint)"
        if ($root) { $target.ConfirmationTarget += " with root volume $root" }
    }
    return $target
}

function Resolve-ZSVirtResourceId {
    param([object] $Reference, [string] $Type, [object] $Server)
    if ($Reference -is [string]) {
        if ($Reference -notmatch $script:UUIDPattern) {
            throw (New-ZSVirtError invalid_arguments "Provide an exact $Type UUID or a live $Type object.")
        }
        return $Reference
    }
    $null = Get-ZSVirtObjectConnection $Reference $Type $Server
    return $Reference.Id
}

function Resolve-ZSVirtVMDeploymentNetworkId {
    param([object] $Reference, [object] $Connection)
    if ($null -eq $Reference -or $Reference -is [string] -or
        $Reference.PSObject.TypeNames[0] -cne 'ZSVirt.PowerCLI.L3Network') {
        return (Resolve-ZSVirtResourceId $Reference PortGroup $Connection.Public)
    }
    return (Resolve-ZSVirtPortGroupReference $Reference $Connection).Id
}

function Resolve-ZSVirtPortGroupReference {
    param([object] $Reference, [object] $Connection, [double] $TimeoutSeconds=30)
    $generic = $Reference -isnot [string] -and $Reference.PSObject.TypeNames[0] -ceq 'ZSVirt.PowerCLI.L3Network'
    if ($generic) {
        $null = Get-ZSVirtObjectConnection $Reference L3Network $Connection.Public
        if ($Reference.Type -ine 'portGroup') {
            throw (New-ZSVirtError invalid_arguments 'Select a native port group.' $Reference.Id)
        }
        $id = $Reference.Id
    } else {
        $id = Resolve-ZSVirtResourceId $Reference PortGroup $Connection.Public
    }
    $groups = Read-ZSVirtRows $Connection PortGroup @("uuid=$id") -TimeoutSeconds $TimeoutSeconds
    if ($groups.Count -eq 0) {
        throw (New-ZSVirtError not_found 'The selected network has no readable native port group.' $id)
    }
    $group = $groups[0]
    if ($groups.Count -ne 1 -or $group['uuid'] -ine $id -or $group['type'] -ine 'portGroup' -or
        $group['l2NetworkUuid'] -notmatch $script:UUIDPattern -or $group['zoneUuid'] -notmatch $script:UUIDPattern -or
        $group['vSwitchUuid'] -notmatch $script:UUIDPattern -or
        ($generic -and ($group['l2NetworkUuid'] -ine $Reference.L2NetworkId -or $group['zoneUuid'] -ine $Reference.ZoneId))) {
        throw (New-ZSVirtError conflict 'The native port group disagrees with the selected network.' $id)
    }
    return (Convert-ZSVirtInventory $group $Connection PortGroup)
}

function Resolve-ZSVirtVMNetworkReference {
    param([object] $Reference, [object] $Connection, [double] $TimeoutSeconds=30)
    $generic = $Reference -isnot [string] -and $Reference.PSObject.TypeNames[0] -ceq 'ZSVirt.PowerCLI.L3Network'
    if ($Reference -is [string]) {
        try {
            return (Resolve-ZSVirtPortGroupReference $Reference $Connection $TimeoutSeconds)
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.not_found*') { throw }
        }
    } elseif (!$generic -or $Reference.Type -ine 'L3BasicNetwork') {
        return (Resolve-ZSVirtPortGroupReference $Reference $Connection $TimeoutSeconds)
    }
    $id = Resolve-ZSVirtResourceId $Reference L3Network $Connection.Public
    $rows = Read-ZSVirtRows $Connection L3Network @("uuid=$id") -TimeoutSeconds $TimeoutSeconds
    if ($rows.Count -eq 0) {
        throw (New-ZSVirtError not_found 'The selected L3 network was not found.' $id)
    }
    $row = $rows[0]
    if ($rows.Count -ne 1 -or $row['uuid'] -ine $id -or $row['type'] -ine 'L3BasicNetwork' -or
        $row['zoneUuid'] -notmatch $script:UUIDPattern -or $row['l2NetworkUuid'] -notmatch $script:UUIDPattern -or
        ($generic -and ($row['l2NetworkUuid'] -ine $Reference.L2NetworkId -or $row['zoneUuid'] -ine $Reference.ZoneId))) {
        throw (New-ZSVirtError conflict 'The L3 inventory did not confirm the selected basic network and backing.' $id)
    }
    return (Convert-ZSVirtInventory $row $Connection L3Network)
}

function Wait-ZSVirtVMInventory {
    param([object] $Connection, [string] $Id, [string] $State,
        [System.Diagnostics.Stopwatch] $Clock, [int] $TimeoutSeconds, [int] $PollSeconds)
    $remaining = Get-ZSVirtRemainingTime $Clock $TimeoutSeconds $Id
    $milliseconds = [long] [Math]::Floor($remaining * 1000)
    $arguments = @(
        'wait','instance',$Id,'--uuid-only','--for',$State,'--timeout',"${milliseconds}ms"
    )
    if ($PollSeconds) { $arguments += @('--interval',"${PollSeconds}s") }
    $observed = Invoke-ZSVirtConnected $Connection $arguments Object $remaining $Id
    if ($observed['resourceType'] -cne 'instance' -or $observed['uuid'] -ine $Id -or $observed['state'] -ine $State) {
        throw (New-ZSVirtError protocol "zsvirt did not confirm $State for the expected VM." $Id)
    }
    $remaining = Get-ZSVirtRemainingTime $Clock $TimeoutSeconds $Id
    $rows = Read-ZSVirtRows $Connection VM @("uuid=$Id") -TimeoutSeconds $remaining
    if ($rows.Count -ne 1 -or $rows[0]['uuid'] -ine $Id -or $rows[0]['state'] -ine $State) {
        throw (New-ZSVirtError conflict "The queried VM did not retain its expected $State state." $Id)
    }
    Convert-ZSVirtInventory $rows[0] $Connection VM
}

function Read-ZSVirtVMWriteResult {
    param([object] $Result, [string] $Operation, [string] $Id)
    if ($Result['operation'] -cne $Operation -or $Result['items'] -isnot [array] -or
        $Result['items'].Count -ne 1 -or $Result['items'][0]['uuid'] -ine $Id -or
        $Result['items'][0]['status'] -cnotin 'succeeded','skipped') {
        throw (New-ZSVirtError protocol "zsvirt did not confirm the expected VM $Operation operation." $Id)
    }
    return $Result['items'][0]
}

function Invoke-ZSVirtVMIdentityChange {
    param($Connection, [string[]] $Arguments, [double] $TimeoutSeconds, [string] $Id, [string] $Operation)
    $refresh = $false
    try {
        $result = Invoke-ZSVirtConnected $Connection $Arguments Object $TimeoutSeconds $Id -MutationOperation $Operation
        $refresh = $true
        $null = Read-ZSVirtVMWriteResult $result $Operation $Id
    } catch {
        if ($_.Exception.Data['ZSVirt.OutcomeUnknown']) { $refresh = $true }
        if ($refresh) { $_.Exception.Data['ZSVirt.OutcomeUnknown'] = $true }
        throw
    } finally {
        if ($refresh) { $Connection.VMEpochs[$Id] = 1L + [long] $Connection.VMEpochs[$Id] }
    }
}

function Invoke-ZSVirtVMAction {
    param([System.Management.Automation.PSCmdlet] $Caller, [object[]] $Selectors, [object] $Server,
        [int] $TimeoutSeconds, [string] $Operation, [string] $Action, [string] $State,
        [int] $PollSeconds, [string[]] $Options=@())
    foreach ($selector in $Selectors) {
        $clock = [System.Diagnostics.Stopwatch]::StartNew()
        $operationMayHaveStarted = $false
        try {
            $recovering = $Operation -ceq 'recover'
            $target = Resolve-ZSVirtVMTarget $selector $Caller.ParameterSetName $Server $TimeoutSeconds -ConfirmInventory:$recovering
            $uuid = $target.Id
            $connection = $target.Connection
            $confirmationTarget = if ($recovering) { $target.ConfirmationTarget } else { "VM $uuid on $($connection.Endpoint)" }
            if (-not $Caller.ShouldProcess($confirmationTarget, $Action)) { continue }

            $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
            $milliseconds = [long] [Math]::Floor($remaining * 1000)
            $operationMayHaveStarted = $true
            $arguments = @(
                'instance',$Operation,$uuid,'--uuid-only','--yes','--request-timeout',"${milliseconds}ms"
            ) + $Options
            if ($recovering) {
                $arguments += @('--confirmed-vm', $target.Confirmation)
                Invoke-ZSVirtVMIdentityChange $connection $arguments $remaining $uuid $Operation
            } else {
                $result = Invoke-ZSVirtConnected $connection $arguments Object $remaining $uuid
                $null = Read-ZSVirtVMWriteResult $result $Operation $uuid
            }

            Wait-ZSVirtVMInventory $connection $uuid $State $clock $TimeoutSeconds $PollSeconds
        } catch {
            if ($operationMayHaveStarted) {
                $_.ErrorDetails = [System.Management.Automation.ErrorDetails]::new($_.Exception.Message)
                $_.ErrorDetails.RecommendedAction = 'Read back this VM ID on the same connection before retrying.'
            }
            $Caller.WriteError($_)
        }
    }
}

function Start-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300
    )
    process {
        Invoke-ZSVirtVMAction $PSCmdlet $PSBoundParameters[$PSCmdlet.ParameterSetName] $Server $TimeoutSeconds 'start' 'Start VM' 'Running'
    }
}

function Stop-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateRange(1,60)] [int] $PollSeconds,
        [switch] $StopHA
    )
    process {
        $options = @()
        $action = 'Stop VM'
        if ($PSBoundParameters.ContainsKey('StopHA')) {
            $value = $StopHA.IsPresent.ToString().ToLowerInvariant()
            $options += "--stop-ha=$value"
            $action += " with stop-ha=$value"
        }
        Invoke-ZSVirtVMAction $PSCmdlet $PSBoundParameters[$PSCmdlet.ParameterSetName] $Server $TimeoutSeconds 'stop' $action 'Stopped' -PollSeconds $PollSeconds -Options $options
    }
}

function Restart-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateRange(1,60)] [int] $PollSeconds
    )
    process {
        Invoke-ZSVirtVMAction $PSCmdlet $PSBoundParameters[$PSCmdlet.ParameterSetName] $Server $TimeoutSeconds 'restart' 'Restart VM' 'Running' -PollSeconds $PollSeconds
    }
}

function Suspend-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateRange(1,60)] [int] $PollSeconds
    )
    process {
        Invoke-ZSVirtVMAction $PSCmdlet $PSBoundParameters[$PSCmdlet.ParameterSetName] $Server $TimeoutSeconds 'pause' 'Suspend VM' 'Paused' -PollSeconds $PollSeconds
    }
}

function Resume-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateRange(1,60)] [int] $PollSeconds
    )
    process {
        Invoke-ZSVirtVMAction $PSCmdlet $PSBoundParameters[$PSCmdlet.ParameterSetName] $Server $TimeoutSeconds 'resume' 'Resume VM' 'Running' -PollSeconds $PollSeconds
    }
}

function Wait-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [ValidateNotNullOrEmpty()] [string] $State = 'Running',
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateRange(1,60)] [int] $PollSeconds = 2
    )
    process {
        $mode = $PSCmdlet.ParameterSetName
        foreach ($selector in $PSBoundParameters[$mode]) {
            $clock = [System.Diagnostics.Stopwatch]::StartNew()
            try {
                $target = Resolve-ZSVirtVMTarget $selector $mode $Server $TimeoutSeconds
                Wait-ZSVirtVMInventory $target.Connection $target.Id $State $clock $TimeoutSeconds $PollSeconds
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
}

function Restore-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateRange(1,60)] [int] $PollSeconds
    )
    process {
        Invoke-ZSVirtVMAction $PSCmdlet $PSBoundParameters[$PSCmdlet.ParameterSetName] $Server $TimeoutSeconds 'recover' 'Restore VM' 'Stopped' -PollSeconds $PollSeconds
    }
}

function New-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='PortGroup', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0)] [ValidateNotNullOrEmpty()] [string] $Name,
        [Alias('ResourceId')] [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $Id=[guid]::NewGuid().ToString('N'),
        [Parameter(Mandatory)] [ValidateNotNullOrEmpty()] [object] $Image,
        [ValidateNotNullOrEmpty()] [object[]] $DataDiskTemplate,
        [ValidateNotNullOrEmpty()] [object] $InstanceOffering,
        [ValidateRange(1,2147483647)] [int] $NumCpu,
        [decimal] $MemoryGB,
        [Parameter(Mandatory, ParameterSetName='PortGroup')]
        [ValidateNotNullOrEmpty()] [object[]] $PortGroup,
        [Parameter(Mandatory, ParameterSetName='L3Network')]
        [ValidateNotNullOrEmpty()] [object[]] $L3Network,
        [Parameter(Mandatory, ParameterSetName='NoNetwork')] [switch] $NoNetwork,
        [Parameter(Mandatory, ParameterSetName='NoNetwork')]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $ClusterId,
        [Parameter(Mandatory, ParameterSetName='NoNetwork')]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $PrimaryStorageId,
        [ValidateSet('InstantStart','CreateStopped', IgnoreCase=$false)] [string] $Strategy='InstantStart',
        [ValidateSet('Running','Stopped')] [string] $State,
        [AllowEmptyString()] [string] $Description,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateRange(1,60)] [int] $PollSeconds
    )
    if ($PSCmdlet.ParameterSetName -ceq 'NoNetwork' -and !$NoNetwork) {
        throw (New-ZSVirtError invalid_arguments 'Select -NoNetwork for isolated VM creation.' $Id)
    }
    if ($PSBoundParameters.ContainsKey('State')) {
        $stateStrategy = if ($State -ieq 'Stopped') { 'CreateStopped' } else { 'InstantStart' }
        if ($PSBoundParameters.ContainsKey('Strategy') -and $Strategy -cne $stateStrategy) {
            throw (New-ZSVirtError invalid_arguments '-State and -Strategy select different VM creation states.' $Id)
        }
        $Strategy = $stateStrategy
    }
    $useOffering = $PSBoundParameters.ContainsKey('InstanceOffering')
    $hasCpu = $PSBoundParameters.ContainsKey('NumCpu')
    $hasMemory = $PSBoundParameters.ContainsKey('MemoryGB')
    if (($useOffering -and ($hasCpu -or $hasMemory)) -or
        (-not $useOffering -and (-not $hasCpu -or -not $hasMemory))) {
        throw (New-ZSVirtError invalid_arguments 'Specify -InstanceOffering or the pair -NumCpu and -MemoryGB.' $Id)
    }
    $action = "Create VM ($Strategy)"
    if (-not $useOffering) {
        $memoryBytes = ConvertTo-ZSVirtGiBBytes $MemoryGB MemoryGB
        $action += " with $NumCpu vCPU and $memoryBytes bytes of memory"
    }
    $connection = Get-ZSVirtConnection $Server
    $imageId = Resolve-ZSVirtResourceId $Image Image $connection.Public
    $templateIds = foreach ($template in $DataDiskTemplate) {
        Resolve-ZSVirtResourceId $template Image $connection.Public
    }
    if ($useOffering) {
        $offeringId = Resolve-ZSVirtResourceId $InstanceOffering InstanceOffering $connection.Public
    }
    $networkFlag = '--port-group'
    if ($PSCmdlet.ParameterSetName -ceq 'L3Network') {
        $networks = @(foreach ($selector in $L3Network) {
            Resolve-ZSVirtVMNetworkReference $selector $connection $TimeoutSeconds
        })
        $groupIds = $networks.Id
        if ($networks.Type -icontains 'L3BasicNetwork') { $networkFlag = '--l3-network' }
    } elseif (-not $NoNetwork) {
        $groupIds = foreach ($group in $PortGroup) {
            Resolve-ZSVirtVMDeploymentNetworkId $group $connection
        }
    }
    if (-not $PSCmdlet.ShouldProcess("VM $Id on $($connection.Endpoint)", $action)) { return }
    $clock = [System.Diagnostics.Stopwatch]::StartNew()
    $cliArguments = @('create','instance','--resource-uuid',$Id,'--image',$imageId,
        '--strategy',$Strategy,'--yes','--request-timeout',"${TimeoutSeconds}s")
    if ($templateIds) { $cliArguments += @('--data-disk-template',($templateIds -join ',')) }
    if ($useOffering) {
        $cliArguments += @('--instance-offering',$offeringId)
    } else {
        $cliArguments += @('--cpu',[string] $NumCpu,'--memory',$memoryBytes.ToString([cultureinfo]::InvariantCulture))
    }
    if ($NoNetwork) {
        $cliArguments += @('--no-network','--cluster',$ClusterId,'--primary-storage',$PrimaryStorageId)
    } else {
        $cliArguments += @($networkFlag,($groupIds -join ','))
    }
    if ($PSBoundParameters.ContainsKey('Description')) { $cliArguments += "--description=$Description" }
    $cliArguments += @('--',$Name)
    $result = Invoke-ZSVirtConnected $connection $cliArguments Object $TimeoutSeconds $Id
    $null = Read-ZSVirtVMWriteResult $result create $Id
    $wantedState = if ($Strategy -ceq 'CreateStopped') { 'Stopped' } else { 'Running' }
    $inventory = Wait-ZSVirtVMInventory $connection $Id $wantedState $clock $TimeoutSeconds $PollSeconds
    if (-not $useOffering -and ($inventory.NumCpu -ne $NumCpu -or $inventory.MemoryBytes -ne $memoryBytes)) {
        throw (New-ZSVirtError conflict 'The queried VM did not retain the requested sizing. Read back this ID before retrying.' $Id)
    }
    $inventory
}

function Read-ZSVirtPlacementVM {
    param($Connection, $Result, [string] $Operation, [string] $SourceId,
          [System.Diagnostics.Stopwatch] $Clock, [int] $TimeoutSeconds)
    $instance = $Result['instance']
    $id = if ($instance -is [System.Collections.IDictionary]) { $instance['uuid'] }
    if ($Result['operation'] -cne $Operation -or $Result['sourceUuid'] -ine $SourceId -or
        $Result['status'] -cnotin 'succeeded','skipped' -or $id -notmatch $script:UUIDPattern -or
        ($Operation -ceq 'clone' -and ($id -ieq $SourceId -or $Result['status'] -cne 'succeeded')) -or
        ($Operation -cne 'clone' -and $id -ine $SourceId)) {
        throw (New-ZSVirtError protocol 'zsvirt did not confirm the requested VM placement.' $SourceId)
    }
    $remaining = Get-ZSVirtRemainingTime $Clock $TimeoutSeconds $id
    $rows = Read-ZSVirtRows $Connection VM @("uuid=$id") -TimeoutSeconds $remaining
    if ($rows.Count -ne 1 -or $rows[0]['uuid'] -ine $id -or $rows[0]['state'] -cne $instance['state']) {
        throw (New-ZSVirtError conflict 'The VM did not retain its identity and state after placement.' $id)
    }
    Convert-ZSVirtInventory $rows[0] $Connection VM
}

function Copy-ZSVirtVM {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object] $VM,
        [Parameter(Mandatory)] [ValidateNotNullOrEmpty()] [string] $Name,
        [switch] $Full,
        [ValidateSet('InstantStart','CreateStopped', IgnoreCase=$false)] [string] $Strategy='InstantStart',
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=1800
    )
    process {
        try {
            $connection = Get-ZSVirtObjectConnection $VM VM $Server
            if ($PSCmdlet.ShouldProcess("VM $($VM.Id) on $($connection.Endpoint)", "Clone as $Name ($Strategy, full=$($Full.IsPresent))")) {
                $clock = [System.Diagnostics.Stopwatch]::StartNew()
                $arguments = @('instance','clone',$VM.Id,"--name=$Name",'--strategy',$Strategy,
                    "--full=$($Full.IsPresent.ToString().ToLowerInvariant())",'--uuid-only','--yes',
                    '--request-timeout',"${TimeoutSeconds}s")
                $result = Invoke-ZSVirtConnected $connection $arguments Object $TimeoutSeconds $VM.Id
                Read-ZSVirtPlacementVM $connection $result clone $VM.Id $clock $TimeoutSeconds
            }
        } catch { $PSCmdlet.WriteError($_) }
    }
}

function Move-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='Host', SupportsShouldProcess, ConfirmImpact='High')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Host')] [Parameter(ParameterSetName='Storage')]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $DestinationHostId,
        [Parameter(Mandatory, ParameterSetName='Storage')]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $PrimaryStorageId,
        [Parameter(ParameterSetName='Storage')] [bool] $WithDataVolumes=$true,
        [Parameter(ParameterSetName='Storage')] [bool] $WithSnapshots=$true,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=1800
    )
    process {
        foreach ($target in $VM) {
            try {
                $connection = Get-ZSVirtObjectConnection $target VM $Server
                $operation = if ($PSCmdlet.ParameterSetName -ceq 'Storage') { 'migrate-storage' } else { 'migrate' }
                $arguments = @('instance',$operation,$target.Id,'--uuid-only','--yes','--request-timeout',"${TimeoutSeconds}s")
                if ($DestinationHostId) { $arguments += @('--host',$DestinationHostId) }
                $action = "Migrate to host $DestinationHostId"
                if ($operation -ceq 'migrate-storage') {
                    $arguments += @('--primary-storage',$PrimaryStorageId,
                        "--with-data-volumes=$($WithDataVolumes.ToString().ToLowerInvariant())",
                        "--with-snapshots=$($WithSnapshots.ToString().ToLowerInvariant())")
                    $action = "Migrate to storage $PrimaryStorageId (host=$DestinationHostId, data volumes=$WithDataVolumes, snapshots=$WithSnapshots)"
                }
                if ($PSCmdlet.ShouldProcess("VM $($target.Id) on $($connection.Endpoint)", $action)) {
                    $clock = [System.Diagnostics.Stopwatch]::StartNew()
                    $result = Invoke-ZSVirtConnected $connection $arguments Object $TimeoutSeconds $target.Id
                    Read-ZSVirtPlacementVM $connection $result $operation $target.Id $clock $TimeoutSeconds
                }
            } catch { $PSCmdlet.WriteError($_) }
        }
    }
}

function Set-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [ValidateNotNullOrEmpty()] [string] $Name,
        [AllowEmptyString()] [string] $Description,
        [ValidateRange(1,1024)] [int] $NumCpu,
        [decimal] $MemoryGB,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300
    )
    begin {
        $change = @()
        if ($PSBoundParameters.ContainsKey('Name')) { $change += "--name=$Name" }
        if ($PSBoundParameters.ContainsKey('Description')) { $change += "--description=$Description" }
        $sizing = @()
        $hasCpu = $PSBoundParameters.ContainsKey('NumCpu')
        $hasMemory = $PSBoundParameters.ContainsKey('MemoryGB')
        if ($hasCpu) {
            $change += @('--cpu',[string] $NumCpu)
            $sizing += "$NumCpu vCPU"
        }
        if ($hasMemory) {
            $memoryBytes = ConvertTo-ZSVirtGiBBytes $MemoryGB MemoryGB
            $change += @('--memory',$memoryBytes.ToString([cultureinfo]::InvariantCulture))
            $sizing += "$memoryBytes bytes of memory"
        }
        if ($change.Count -eq 0) {
            throw (New-ZSVirtError invalid_arguments 'Specify at least one of -Name, -Description, -NumCpu, or -MemoryGB.')
        }
        $action = if ($sizing.Count) { 'Update VM with ' + ($sizing -join ' and ') } else { 'Update VM' }
    }
    process {
        $mode = $PSCmdlet.ParameterSetName
        foreach ($selector in $PSBoundParameters[$mode]) {
            $clock = [System.Diagnostics.Stopwatch]::StartNew()
            try {
                $target = Resolve-ZSVirtVMTarget $selector $mode $Server $TimeoutSeconds
                $uuid = $target.Id
                $connection = $target.Connection
                if (-not $PSCmdlet.ShouldProcess("VM $uuid on $($connection.Endpoint)", $action)) { continue }
                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $milliseconds = [long] [Math]::Floor($remaining * 1000)
                $result = Invoke-ZSVirtConnected $connection (@(
                    'instance','update',$uuid,'--uuid-only','--yes','--request-timeout',"${milliseconds}ms"
                ) + $change) Object $remaining $uuid
                $item = Read-ZSVirtVMWriteResult $result update $uuid
                if ($item['inventory']['uuid'] -ine $uuid) {
                    throw (New-ZSVirtError protocol 'zsvirt did not return the expected updated VM.' $uuid)
                }
                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $rows = Read-ZSVirtRows $connection VM @("uuid=$uuid") -TimeoutSeconds $remaining
                if ($rows.Count -ne 1 -or $rows[0]['uuid'] -ine $uuid -or
                    ($PSBoundParameters.ContainsKey('Name') -and $rows[0]['name'] -cne $Name) -or
                    ($PSBoundParameters.ContainsKey('Description') -and [string] $rows[0]['description'] -cne $Description) -or
                    ($hasCpu -and $rows[0]['cpuNum'] -ne $NumCpu) -or
                    ($hasMemory -and $rows[0]['memorySizeBytes'] -ne $memoryBytes)) {
                    throw (New-ZSVirtError conflict 'The queried VM did not retain the requested properties. Read back this ID before retrying.' $uuid)
                }
                Convert-ZSVirtInventory $rows[0] $connection VM
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
}

function Remove-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM', SupportsShouldProcess, ConfirmImpact='High')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [switch] $Permanent,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateRange(1,60)] [int] $PollSeconds
    )
    process {
        $mode = $PSCmdlet.ParameterSetName
        foreach ($selector in $PSBoundParameters[$mode]) {
            $clock = [System.Diagnostics.Stopwatch]::StartNew()
            try {
                $target = Resolve-ZSVirtVMTarget $selector $mode $Server $TimeoutSeconds -ConfirmInventory
                $uuid = $target.Id
                $connection = $target.Connection
                $operation = if ($Permanent) { 'expunge' } else { 'delete' }
                $action = if ($Permanent) { 'Permanently remove VM' } else { 'Delete VM according to server policy' }
                if (-not $PSCmdlet.ShouldProcess($target.ConfirmationTarget, $action)) { continue }
                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $milliseconds = [long] [Math]::Floor($remaining * 1000)
                $arguments = @(
                    $operation,'instance',$uuid,'--uuid-only','--yes','--request-timeout',"${milliseconds}ms",
                    '--confirmed-vm',$target.Confirmation
                )
                if ($PollSeconds) { $arguments += @('--interval',"${PollSeconds}s") }
                Invoke-ZSVirtVMIdentityChange $connection $arguments $remaining $uuid $operation
            } catch {
                if ($_.Exception.Data['ZSVirt.OutcomeUnknown']) {
                    $_.ErrorDetails = [System.Management.Automation.ErrorDetails]::new($_.Exception.Message)
                    $_.ErrorDetails.RecommendedAction = 'Read back this VM ID on the same connection before retrying.'
                }
                $PSCmdlet.WriteError($_)
            }
        }
    }
}
