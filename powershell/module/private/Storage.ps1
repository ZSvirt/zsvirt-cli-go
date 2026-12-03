function Get-ZSVirtVolume {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [switch] $Exact,
        [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server,
        [switch] $Attached,
        [switch] $Unattached
    )
    if ($Attached -and $Unattached) {
        throw (New-ZSVirtError invalid_arguments 'Specify either -Attached or -Unattached.')
    }
    $connection = Get-ZSVirtConnection $Server
    foreach ($row in (Select-ZSVirtRows $connection HardDisk $Name $Id $Exact.IsPresent)) {
        $volume = Convert-ZSVirtInventory $row $connection HardDisk
        if (($Attached -and !$volume.Attached) -or ($Unattached -and $volume.Attached)) { continue }
        $volume
    }
}

function Invoke-ZSVirtVolumeChange {
    param($Connection, [string] $Operation, [string] $Id, [string[]] $Arguments, [int] $TimeoutSeconds)
    $clock = [System.Diagnostics.Stopwatch]::StartNew()
    $result = Invoke-ZSVirtConnected $Connection $Arguments Object $TimeoutSeconds $Id
    if ($result['operation'] -cne $Operation -or $result['uuid'] -ine $Id -or
        $result['status'] -cnotin 'succeeded','skipped') {
        throw (New-ZSVirtError protocol 'zsvirt did not confirm the expected volume operation.' $Id)
    }
    if ($Operation -cin 'detach', 'delete') { return }
    $row = $result['volume']
    if ($result['status'] -ceq 'skipped') {
        $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $Id
        $rows = Read-ZSVirtRows $Connection HardDisk @("uuid=$Id") -TimeoutSeconds $remaining
        if ($rows.Count -eq 1) { $row = $rows[0] }
    }
    if ($null -eq $row -or $row['uuid'] -ine $Id) {
        throw (New-ZSVirtError conflict 'The selected volume was not returned after the operation.' $Id)
    }
    if (($Operation -ceq 'attach' -or ($Operation -ceq 'resize' -and $result['vmUuid'])) -and
        $row['vmInstanceUuid'] -ine $result['vmUuid']) {
        throw (New-ZSVirtError conflict 'The volume did not read back with the selected VM.' $Id)
    }
    Convert-ZSVirtInventory $row $Connection HardDisk
}

function New-ZSVirtVolume {
    [CmdletBinding(DefaultParameterSetName='Size', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0)] [ValidateNotNullOrEmpty()] [string] $Name,
        [Alias('ResourceId')] [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $Id=[guid]::NewGuid().ToString('N'),
        [Parameter(Mandatory, ParameterSetName='Size')] [decimal] $CapacityGB,
        [Parameter(Mandatory, ParameterSetName='Offering')] [Alias('DiskOfferingId')]
        [ValidateNotNullOrEmpty()] [object] $DiskOffering,
        [Alias('PrimaryStorageId')] [ValidateNotNullOrEmpty()] [object] $PrimaryStorage,
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $HostId,
        [AllowEmptyString()] [string] $Description,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $TagId,
        [ValidateNotNullOrEmpty()] [ValidateScript({ -not [string]::IsNullOrWhiteSpace($_) })] [string[]] $UserTag,
        [ValidateNotNullOrEmpty()] [ValidateScript({ -not [string]::IsNullOrWhiteSpace($_) })] [string[]] $SystemTag
    )
    if ($HostId -and !$PSBoundParameters.ContainsKey('PrimaryStorage')) {
        throw (New-ZSVirtError invalid_arguments 'Specify -PrimaryStorage when using -HostId.' $Id)
    }
    $connection = Get-ZSVirtConnection $Server
    $cliArguments = @('create','volume','--resource-uuid',$Id,'--yes','--request-timeout',"${TimeoutSeconds}s")
    if ($PSCmdlet.ParameterSetName -eq 'Size') {
        $bytes = ConvertTo-ZSVirtGiBBytes $CapacityGB CapacityGB
        $cliArguments += @('--size',$bytes.ToString([cultureinfo]::InvariantCulture))
    } else {
        $cliArguments += @('--disk-offering',(Resolve-ZSVirtResourceId $DiskOffering DiskOffering $connection.Public))
    }
    if ($PSBoundParameters.ContainsKey('PrimaryStorage')) {
        $cliArguments += @('--primary-storage',(Resolve-ZSVirtResourceId $PrimaryStorage PrimaryStorage $connection.Public))
    }
    if (-not $PSCmdlet.ShouldProcess("Volume $Id on $($connection.Endpoint)", 'Create data volume')) { return }
    if ($HostId) { $cliArguments += @('--host',$HostId) }
    if ($PSBoundParameters.ContainsKey('Description')) { $cliArguments += "--description=$Description" }
    foreach ($tag in $TagId) { $cliArguments += @('--tag',$tag) }
    foreach ($tag in $UserTag) { $cliArguments += @('--user-tag',('"' + $tag.Replace('"','""') + '"')) }
    foreach ($tag in $SystemTag) { $cliArguments += @('--system-tag',('"' + $tag.Replace('"','""') + '"')) }
    $cliArguments += @('--',$Name)
    Invoke-ZSVirtVolumeChange $connection create $Id $cliArguments $TimeoutSeconds
}

function Remove-ZSVirtVolume {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='High')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $Volume,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [object] $Server
    )
    process {
        foreach ($target in $Volume) {
            try {
                $selection = Resolve-ZSVirtInventoryTarget $target HardDisk $Server $TimeoutSeconds
                $connection = $selection.Connection
                $id = $selection.Resource.Id
                if ($PSCmdlet.ShouldProcess("Data volume $id on $($connection.Endpoint)", 'Delete under the server policy')) {
                    $arguments = @('delete','volume',$id,'--uuid-only','--yes','--request-timeout',"${TimeoutSeconds}s")
                    Invoke-ZSVirtVolumeChange $connection delete $id $arguments $TimeoutSeconds
                }
            } catch { $PSCmdlet.WriteError($_) }
        }
    }
}

function Restore-ZSVirtVolume {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $Volume,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [object] $Server
    )
    process {
        foreach ($target in $Volume) {
            try {
                $selection = Resolve-ZSVirtInventoryTarget $target HardDisk $Server $TimeoutSeconds
                $connection = $selection.Connection
                $id = $selection.Resource.Id
                if ($PSCmdlet.ShouldProcess("Data volume $id on $($connection.Endpoint)", 'Recover deleted data volume')) {
                    $arguments = @('volume','recover',$id,'--uuid-only','--yes','--request-timeout',"${TimeoutSeconds}s")
                    Invoke-ZSVirtVolumeChange $connection recover $id $arguments $TimeoutSeconds
                }
            } catch { $PSCmdlet.WriteError($_) }
        }
    }
}

function Add-ZSVirtHardDisk {
    [CmdletBinding(DefaultParameterSetName='ById', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='ById')]
        [Parameter(Mandatory, ParameterSetName='ByVolume')] [ValidateNotNullOrEmpty()] [object] $VM,
        [Parameter(Mandatory, Position=1, ParameterSetName='ById')] [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $VolumeId,
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='ByVolume')]
        [ValidateNotNullOrEmpty()] [object[]] $Volume,
        [Parameter(Position=2, ParameterSetName='ById')] [Parameter(ParameterSetName='ByVolume')] [object] $Server,
        [Parameter(Position=3, ParameterSetName='ById')] [Parameter(ParameterSetName='ByVolume')]
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300
    )
    process {
        $selectors = if ($PSCmdlet.ParameterSetName -ceq 'ByVolume') { $Volume } else { $VolumeId }
        foreach ($selector in $selectors) {
            try {
                $selectedServer = $Server
                if ($VM -is [string] -and $selector -isnot [string]) {
                    $selectedServer = (Get-ZSVirtObjectConnection $selector HardDisk $Server).Public
                }
                $selection = Resolve-ZSVirtInventoryTarget $VM VM $selectedServer $TimeoutSeconds
                $connection = $selection.Connection
                $vmId = $selection.Resource.Id
                $id = Resolve-ZSVirtResourceId $selector HardDisk $connection.Public
                if ($PSCmdlet.ShouldProcess("Volume $id on $($connection.Endpoint)", "Attach to VM $vmId")) {
                    $cliArguments = @('volume','attach',$id,'--instance',$vmId,'--uuid-only','--yes','--request-timeout',"${TimeoutSeconds}s")
                    Invoke-ZSVirtVolumeChange $connection attach $id $cliArguments $TimeoutSeconds
                }
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
}

function Remove-ZSVirtHardDisk {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='High')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $HardDisk,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateNotNullOrEmpty()] [object] $VM
    )
    process {
        foreach ($target in $HardDisk) {
            try {
                $selection = Resolve-ZSVirtInventoryTarget $target HardDisk $Server $TimeoutSeconds
                $connection = $selection.Connection
                $disk = $selection.Resource
                if ($disk.VMId -notmatch $script:UUIDPattern) {
                    throw (New-ZSVirtError conflict 'A live volume attachment is required.' $disk.Id)
                }
                if ($PSBoundParameters.ContainsKey('VM')) {
                    $vmId = Resolve-ZSVirtResourceId $VM VM $connection.Public
                    if ($vmId -ine $disk.VMId) {
                        throw (New-ZSVirtError conflict 'The volume does not belong to the selected VM.' $disk.Id)
                    }
                }
                if ($PSCmdlet.ShouldProcess("Volume $($disk.Id) on $($connection.Endpoint)", "Detach from VM $($disk.VMId)")) {
                    $cliArguments = @('volume','detach',$disk.Id,'--instance',$disk.VMId,'--uuid-only','--yes','--request-timeout',"${TimeoutSeconds}s")
                    Invoke-ZSVirtVolumeChange $connection detach $disk.Id $cliArguments $TimeoutSeconds
                }
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
}

function Set-ZSVirtHardDisk {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $HardDisk,
        [Parameter(Mandatory)] [decimal] $CapacityGB,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300
    )
    begin {
        $bytes = ConvertTo-ZSVirtGiBBytes $CapacityGB CapacityGB
        $size = $bytes.ToString([cultureinfo]::InvariantCulture)
    }
    process {
        foreach ($target in $HardDisk) {
            try {
                $selection = Resolve-ZSVirtInventoryTarget $target HardDisk $Server $TimeoutSeconds
                $connection = $selection.Connection
                $disk = $selection.Resource
                if ($disk.Type -ceq 'Root' -and $disk.VMId -notmatch $script:UUIDPattern) {
                    throw (New-ZSVirtError conflict 'A live root volume with its owning VM is required.' $disk.Id)
                }
                if ($PSCmdlet.ShouldProcess("Volume $($disk.Id) on $($connection.Endpoint)", "Grow to $CapacityGB GiB")) {
                    $cliArguments = @('volume','resize',$disk.Id,'--size',$size,'--uuid-only','--yes','--request-timeout',"${TimeoutSeconds}s")
                    if ($disk.Type -ceq 'Root') { $cliArguments += @('--instance',$disk.VMId) }
                    Invoke-ZSVirtVolumeChange $connection resize $disk.Id $cliArguments $TimeoutSeconds
                }
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
}

function Get-ZSVirtVolumeSnapshot {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByVolume', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $Volume,
        [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process {
        if ($PSCmdlet.ParameterSetName -eq 'ByVolume') { $targets.AddRange($Volume) }
    }
    end {
        if ($PSCmdlet.ParameterSetName -eq 'Inventory') {
            $connection = Get-ZSVirtConnection $Server
            foreach ($row in (Select-ZSVirtRows $connection VolumeSnapshot $Name $Id $false)) {
                Convert-ZSVirtInventory $row $connection VolumeSnapshot
            }
            return
        }
        $queried = @{}
        foreach ($volumeTarget in $targets) {
            $connection = Get-ZSVirtObjectConnection $volumeTarget HardDisk $Server
            $volumeId = $volumeTarget.Id
            $key = "$($connection.Id)/$volumeId"
            if ($queried.ContainsKey($key)) { continue }
            $queried[$key] = $true
            foreach ($row in (Select-ZSVirtRows $connection VolumeSnapshot $Name $Id $false -Conditions @("volumeUuid=$volumeId"))) {
                if ($row['volumeUuid'] -ine $volumeId) {
                    throw (New-ZSVirtError conflict 'zsvirt returned a snapshot from a different volume.' $volumeId)
                }
                Convert-ZSVirtInventory $row $connection VolumeSnapshot
            }
        }
    }
}

function Invoke-ZSVirtSnapshotChange {
    param($Connection, [string] $Operation, [string] $Id, [string] $VolumeId, [string[]] $Arguments, [int] $TimeoutSeconds)
    $Arguments += @('--uuid-only','--yes','--request-timeout',"${TimeoutSeconds}s")
    $result = Invoke-ZSVirtConnected $Connection $Arguments Object $TimeoutSeconds $Id
    if ($result['operation'] -cne $Operation -or $result['uuid'] -ine $Id -or $result['volumeUuid'] -ine $VolumeId -or
        $result['status'] -cne 'succeeded') {
        throw (New-ZSVirtError protocol 'zsvirt did not confirm the snapshot operation for the expected volume.' $Id)
    }
    if ($Operation -cne 'delete') {
        $row = $result['snapshot']
        if ($null -eq $row -or $row['uuid'] -ine $Id -or $row['volumeUuid'] -ine $VolumeId) {
            throw (New-ZSVirtError protocol 'zsvirt did not return the snapshot for the expected volume.' $Id)
        }
        Convert-ZSVirtInventory $row $Connection VolumeSnapshot
    }
}

function New-ZSVirtVolumeSnapshot {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $Volume,
        [Parameter(Mandatory)] [ValidateNotNullOrEmpty()] [string] $Name,
        [AllowEmptyString()] [string] $Description,
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $ResourceId,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { $targets.AddRange($Volume) }
    end {
        if ($ResourceId -and $targets.Count -ne 1) {
            throw (New-ZSVirtError invalid_arguments 'A supplied snapshot UUID requires exactly one volume.' $ResourceId)
        }
        foreach ($target in $targets) {
            try {
                $selection = Resolve-ZSVirtInventoryTarget $target HardDisk $Server $TimeoutSeconds
                $connection = $selection.Connection
                $volumeId = $selection.Resource.Id
                $id = if ($ResourceId) { $ResourceId } else { [guid]::NewGuid().ToString('N') }
                if ($PSCmdlet.ShouldProcess("Snapshot $id of volume $volumeId on $($connection.Endpoint)", 'Create snapshot')) {
                    $cliArguments = @('snapshot','create',$volumeId,"--name=$Name",'--resource-uuid',$id)
                    if ($PSBoundParameters.ContainsKey('Description')) { $cliArguments += "--description=$Description" }
                    Invoke-ZSVirtSnapshotChange $connection create $id $volumeId $cliArguments $TimeoutSeconds
                }
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
}

function Invoke-ZSVirtSnapshotTarget {
    param($Caller, [object[]] $Snapshot, $Volume, $Server, [string] $Operation, [int] $TimeoutSeconds)
    foreach ($target in $Snapshot) {
        try {
            $selection = Resolve-ZSVirtInventoryTarget $target VolumeSnapshot $Server $TimeoutSeconds
            $connection = $selection.Connection
            $id = $selection.Resource.Id
            $volumeId = $selection.Resource.VolumeId
            if ($volumeId -notmatch $script:UUIDPattern) {
                throw (New-ZSVirtError conflict 'The snapshot has no identified parent volume.' $id)
            }
            if ($null -ne $Volume) {
                $selectedVolume = Resolve-ZSVirtResourceId $Volume HardDisk $connection.Public
                if ($selectedVolume -ine $volumeId) {
                    throw (New-ZSVirtError conflict 'The snapshot does not belong to the selected volume.' $id)
                }
            }
            $operationArguments = if ($Operation -ceq 'delete') { @('delete','snapshot') } else { @('snapshot','revert') }
            if ($Caller.ShouldProcess("Snapshot $id of volume $volumeId on $($connection.Endpoint)", "$Operation snapshot")) {
                Invoke-ZSVirtSnapshotChange $connection $Operation $id $volumeId ($operationArguments + @($id,'--volume',$volumeId)) $TimeoutSeconds
            }
        } catch {
            $Caller.WriteError($_)
        }
    }
}

function Restore-ZSVirtVolumeSnapshot {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='High')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $Snapshot,
        [object] $Volume,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [object] $Server
    )
    process { Invoke-ZSVirtSnapshotTarget $PSCmdlet $Snapshot $Volume $Server revert $TimeoutSeconds }
}

function Remove-ZSVirtVolumeSnapshot {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='High')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $Snapshot,
        [object] $Volume,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [object] $Server
    )
    process { Invoke-ZSVirtSnapshotTarget $PSCmdlet $Snapshot $Volume $Server delete $TimeoutSeconds }
}

function Get-ZSVirtImage {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server,
        [ValidateNotNullOrEmpty()] [string[]] $MediaType=@()
    )
    $connection = Get-ZSVirtConnection $Server
    foreach ($row in (Select-ZSVirtRows $connection Image $Name $Id $false)) {
        if ($MediaType.Count -and $row['mediaType'] -notin $MediaType) { continue }
        Convert-ZSVirtInventory $row $connection Image
    }
}

function Get-ZSVirtCDDrive {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $VM,
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { $targets.AddRange($VM) }
    end { Get-ZSVirtDeviceInventory $targets.ToArray() CDDrive @() $Id $Server }
}

function Set-ZSVirtCDDrive {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $CD,
        [Parameter(Mandatory, ParameterSetName='Insert')] [ValidateNotNullOrEmpty()] [object] $IsoImage,
        [Parameter(Mandatory, ParameterSetName='Eject')] [switch] $NoMedia,
        [object] $VM,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [object] $Server
    )
    process {
        foreach ($target in $CD) {
            try {
                $selection = Resolve-ZSVirtDeviceTarget $target CDDrive $VM $Server $TimeoutSeconds
                $connection = $selection.Connection
                $drive = $selection.Resource
                $vmId, $driveId = $drive.VMId, $drive.Id
                if ($PSCmdlet.ParameterSetName -eq 'Insert') {
                    $isoId = Resolve-ZSVirtResourceId $IsoImage Image $connection.Public
                    $operation = 'attach-iso'
                    $action = "Insert ISO $isoId"
                    $isoArgument = @('--iso',$isoId)
                } else {
                    if (-not $NoMedia) { throw (New-ZSVirtError invalid_arguments 'Specify -NoMedia to eject the ISO.' $driveId) }
                    $operation = 'detach-iso'
                    $action = 'Eject ISO'
                    $isoId = $null
                    $isoArgument = if ($drive.IsoId) { @('--iso',$drive.IsoId) } else { @() }
                }
                if (-not $PSCmdlet.ShouldProcess("CD-ROM $driveId of VM $vmId on $($connection.Endpoint)", $action)) { continue }
                $argsForCLI = @('instance',$operation,$vmId,'--cdrom',$driveId,'--uuid-only','--yes','--request-timeout',"${TimeoutSeconds}s") + $isoArgument
                $result = Invoke-ZSVirtConnected $connection $argsForCLI Object $TimeoutSeconds $driveId
                $row = $result['cdrom']
                if ($result['operation'] -cne $operation -or $result['status'] -cnotin 'succeeded','skipped' -or
                    $result['vmUuid'] -ine $vmId -or $result['cdromUuid'] -ine $driveId -or
                    $null -eq $row -or $row['vmInstanceUuid'] -ine $vmId -or $row['uuid'] -ine $driveId -or
                    [string] $row['isoUuid'] -ine [string] $isoId) {
                    throw (New-ZSVirtError protocol 'zsvirt did not confirm the selected CD-ROM and media state.' $driveId)
                }
                Convert-ZSVirtInventory $row $connection CDDrive
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
}
