$script:Connections = @{}
$script:UUIDPattern = '\A(?:[0-9a-fA-F]{32}|[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12})\z'

function New-ZSVirtError {
    param([string] $Code, [string] $Message, [object] $Target, [switch] $OutcomeUnknown)
    $category = switch ($Code) {
        'invalid_arguments' { 'InvalidArgument' }
        'authentication_failed' { 'PermissionDenied' }
        'not_found' { 'ObjectNotFound' }
        'conflict' { 'ResourceExists' }
        'timeout' { 'OperationTimeout' }
        'connection_failed' { 'ConnectionError' }
        'protocol' { 'InvalidData' }
        default { 'InvalidOperation' }
    }
    $exception = [System.InvalidOperationException]::new($Message)
    if ($OutcomeUnknown) { $exception.Data['ZSVirt.OutcomeUnknown'] = $true }
    return [System.Management.Automation.ErrorRecord]::new(
        $exception,
        "ZSVirt.$Code", [System.Management.Automation.ErrorCategory]::$category, $Target
    )
}

function Read-ZSVirtResult {
    param($Result, [ValidateSet('Object','Array')] [string] $Shape, [object] $Target, [string] $MutationOperation)
    $tracksMutation = [bool] $MutationOperation
    if ($Result.TimedOut) { throw (New-ZSVirtError timeout 'The zsvirt process exceeded its deadline.' $Target -OutcomeUnknown:$tracksMutation) }
    if ($Result.Failure -or $Result.Canceled) { throw (New-ZSVirtError protocol 'The zsvirt process could not return a usable result.' $Target -OutcomeUnknown:$tracksMutation) }
    if ($Result.ExitCode -ne 0) {
        $code = switch ([int] $Result.ExitCode) {
            2 { 'invalid_arguments' }
            3 { 'authentication_failed' }
            4 { 'not_found' }
            5 { 'conflict' }
            6 { 'timeout' }
            7 { 'connection_failed' }
            8 { 'api_failed' }
            9 { 'output_failed' }
            130 { 'canceled' }
            default { 'operation_failed' }
        }
        $phase = ''
        try {
            $diagnostic = (ConvertFrom-Json -InputObject $Result.Stderr -AsHashtable -ErrorAction Stop)['error']
            if ($diagnostic['phase'] -cin 'submit', 'task', 'resource') { $phase = " ($($diagnostic['phase']))" }
        } catch {
            # Exit codes remain authoritative even when no diagnostic was returned.
        }
        $outcomeUnknown = $false
        if ($tracksMutation) {
            $outcomeUnknown = $Result.ExitCode -in 9,130
            try {
                $receipt = ConvertFrom-Json -InputObject $Result.Stdout -AsHashtable -NoEnumerate -ErrorAction Stop
                if ($receipt -is [System.Collections.IDictionary] -and $receipt['operation'] -ceq $MutationOperation) {
                    $item = if (!$receipt.Contains('items')) { $receipt }
                        elseif ($receipt['items'] -is [array] -and $receipt['items'].Count -eq 1) { $receipt['items'][0] }
                    if ($item -is [System.Collections.IDictionary] -and $item['uuid'] -is [string] -and $item['uuid'] -ieq $Target -and
                        $item['status'] -ceq 'failed' -and $item['outcome'] -ceq 'unknown') {
                        $outcomeUnknown = $true
                    }
                }
            } catch {
                # Preflight failures do not return a mutation receipt.
            }
        }
        throw (New-ZSVirtError $code "zsvirt failed$phase with exit code $($Result.ExitCode)." $Target -OutcomeUnknown:$outcomeUnknown)
    }
    try {
        $data = ConvertFrom-Json -InputObject $Result.Stdout -AsHashtable -NoEnumerate -Depth 64 -ErrorAction Stop
    } catch {
        throw (New-ZSVirtError protocol 'zsvirt returned invalid JSON.' $Target -OutcomeUnknown:$tracksMutation)
    }
    if (($Shape -eq 'Array' -and $data -isnot [array]) -or
        ($Shape -eq 'Object' -and $data -isnot [System.Collections.IDictionary])) {
        throw (New-ZSVirtError protocol 'zsvirt returned an unexpected JSON shape.' $Target -OutcomeUnknown:$tracksMutation)
    }
    return ,$data
}

function New-ZSVirtConfigDirectory {
    if (-not $IsWindows) {
        return [System.IO.Directory]::CreateTempSubdirectory('zsvirt-powershell-').FullName
    }
    $sid = [System.Security.Principal.WindowsIdentity]::GetCurrent().User
    $security = [System.Security.AccessControl.DirectorySecurity]::new()
    $security.SetAccessRuleProtection($true, $false)
    $inheritance = [System.Security.AccessControl.InheritanceFlags]::ContainerInherit -bor [System.Security.AccessControl.InheritanceFlags]::ObjectInherit
    $rule = [System.Security.AccessControl.FileSystemAccessRule]::new($sid, 'FullControl', $inheritance, 'None', 'Allow')
    $security.AddAccessRule($rule)
    $path = Join-Path ([System.IO.Path]::GetTempPath()) "zsvirt-powershell-$([guid]::NewGuid().ToString('N'))"
    [System.IO.FileSystemAclExtensions]::Create([System.IO.DirectoryInfo]::new($path), $security)
    return $path
}

function Get-ZSVirtExecutableHash {
    param([string] $Path)
    try {
        $stream = [System.IO.File]::OpenRead($Path)
        try { return [Convert]::ToHexString([System.Security.Cryptography.SHA256]::HashData($stream)) }
        finally { $stream.Dispose() }
    } catch {
        throw (New-ZSVirtError invalid_arguments 'The configured zsvirt executable could not be opened.')
    }
}

function Resolve-ZSVirtBuild {
    $name = if ($IsWindows) { 'zsvirt.exe' } else { 'zsvirt' }
    $moduleRoot = Split-Path -Parent $PSScriptRoot
    $manifest = Join-Path $moduleRoot 'cli-build.json'
    $bundled = Join-Path $moduleRoot "bin/$name"
    $identity = $null
    if ([System.IO.File]::Exists($manifest)) {
        try {
            $identity = ConvertFrom-Json -InputObject ([System.IO.File]::ReadAllText($manifest)) -AsHashtable -ErrorAction Stop
            if ($identity['version'] -isnot [string] -or $identity['commit'] -cnotmatch '\A[a-f0-9]{40}\z' -or
                $identity['sha256'] -notmatch '\A[a-fA-F0-9]{64}\z') {
                throw 'Invalid CLI build identity.'
            }
        } catch {
            throw (New-ZSVirtError protocol 'The packaged zsvirt build identity is invalid.')
        }
        $path = $bundled
    } else {
        if ([System.IO.File]::Exists($bundled)) {
            throw (New-ZSVirtError protocol 'The packaged zsvirt build identity is missing.')
        }
        $path = $env:ZSVIRT_CLI_PATH
        if (-not $path -or -not [System.IO.Path]::IsPathFullyQualified($path) -or [System.IO.Path]::GetFileName($path) -ine $name) {
            throw (New-ZSVirtError invalid_arguments "Set ZSVIRT_CLI_PATH to the absolute path of $name.")
        }
        $path = [System.IO.Path]::GetFullPath($path)
    }
    $hash = Get-ZSVirtExecutableHash $path
    if ($identity -and $hash -ine $identity['sha256']) {
        throw (New-ZSVirtError protocol 'The packaged zsvirt SHA-256 does not match.')
    }
    $version = Read-ZSVirtResult (Invoke-ZSVirtProcess -Path $path -ArgumentList @('version','-o','json','--error-format','json')) Object
    if ($version['version'] -isnot [string] -or -not $version['version'] -or $version['commit'] -isnot [string] -or
        (Get-ZSVirtExecutableHash $path) -cne $hash) {
        throw (New-ZSVirtError protocol 'The configured CLI did not report a stable build identity.')
    }
    if ($identity -and ($version['version'] -cne $identity['version'] -or $version['commit'] -cne $identity['commit'])) {
        throw (New-ZSVirtError protocol 'The packaged zsvirt version or commit does not match.')
    }
    return @{ Path=$path; Hash=$hash; Version=$version['version']; Commit=$version['commit'] }
}

function Get-ZSVirtConnection {
    param([object] $Server)
    if ($null -eq $Server) {
        if ($script:Connections.Count -eq 1) { return @($script:Connections.Values)[0] }
        if ($script:Connections.Count -gt 1) {
            throw (New-ZSVirtError conflict 'Select one live connection with -Server.')
        }
        throw (New-ZSVirtError authentication_failed 'Connect to ZSVirt first.')
    }
    $id = $Server.PSObject.Properties['ConnectionId']
    if ($id -and $id.Value -is [string] -and $script:Connections.ContainsKey($id.Value)) {
        $connection = $script:Connections[$id.Value]
        if ([object]::ReferenceEquals($Server, $connection.Public) -and
            $Server.Id -ceq $connection.Id -and $Server.Server -ceq $connection.Endpoint -and $Server.IsConnected -eq $true) {
            return $connection
        }
    }
    throw (New-ZSVirtError conflict 'The connection object is invalid or disconnected.')
}

function Get-ZSVirtObjectConnection {
    param([object] $Object, [string[]] $Type, [object] $Server)
    if ($null -eq $Object) {
        throw (New-ZSVirtError conflict 'The resource object is empty.')
    }
    $key = $Object.PSObject.Properties['ConnectionId']
    if ($key -and $key.Value -is [string] -and $script:Connections.ContainsKey($key.Value)) {
        $connection = $script:Connections[$key.Value]
        $identity = $null
        if ($connection.Objects.TryGetValue($Object.PSObject, [ref] $identity) -and
            $identity.Type -cin $Type -and $Object.Id -ceq $identity.Id) {
            if ($null -eq $Server -or (Get-ZSVirtConnection $Server).Id -ceq $connection.Id) {
                if ($identity.Type -ceq 'VM' -and $identity.Epoch -ne [long] $connection.VMEpochs[$identity.Id]) {
                    throw (New-ZSVirtError conflict 'The VM object is stale. Query the VM again on the same connection.' $identity.Id)
                }
                return $connection
            }
        }
    }
    throw (New-ZSVirtError conflict 'The resource object is invalid, disconnected or belongs to a different connection.')
}

function Remove-ZSVirtConnection {
    param($Connection)
    $null = $script:Connections.Remove($Connection.Id)
    $Connection.Public.IsConnected = $false
    if ([System.IO.Directory]::Exists($Connection.Directory)) {
        [System.IO.Directory]::Delete($Connection.Directory, $true)
    }
}

function Invoke-ZSVirtConnectedProcess {
    param($Connection, [string[]] $Arguments, [double] $TimeoutSeconds)
    if ((Get-ZSVirtExecutableHash $Connection.CliPath) -cne $Connection.Hash) {
        throw (New-ZSVirtError conflict 'The zsvirt executable changed. Reconnect using the intended build.' $Connection.Id)
    }
    $arguments = @('--context', $Connection.Id, '--error-format', 'json', '-o', 'json') + $Arguments
    Invoke-ZSVirtProcess -Path $Connection.CliPath -ArgumentList $arguments -ConfigPath $Connection.ConfigPath `
        -CAFile $Connection.CAFile -ApiTimeZone $Connection.ApiTimeZone -TimeoutSeconds $TimeoutSeconds
}

function Invoke-ZSVirtConnected {
    param($Connection, [string[]] $Arguments, [string] $Shape = 'Object', [double] $TimeoutSeconds = 30,
        [object] $Target, [string] $MutationOperation)
    $result = Invoke-ZSVirtConnectedProcess $Connection $Arguments $TimeoutSeconds
    $data = Read-ZSVirtResult $result $Shape $Target $MutationOperation
    return ,$data
}

function Connect-ZSVirtServer {
    [CmdletBinding(DefaultParameterSetName = 'Account')]
    param(
        [Parameter(Mandatory, Position = 0)] [ValidateNotNullOrEmpty()] [string] $Server,
        [Parameter(Mandatory, ParameterSetName = 'Account')] [pscredential] $Credential,
        [Parameter(Mandatory, ParameterSetName = 'AccessKey')] [ValidateNotNullOrEmpty()] [string] $AccessKeyId,
        [Parameter(Mandatory, ParameterSetName = 'AccessKey')] [securestring] $AccessKeySecret,
        [Parameter(ParameterSetName = 'AccessKey')] [ValidateNotNullOrEmpty()] [string] $ApiTimeZone
    )
    $build = Resolve-ZSVirtBuild
    $path = $build.Path

    $directory = New-ZSVirtConfigDirectory
    $registered = $false
    $bytes = $null
    try {
        $id = [guid]::NewGuid().ToString('N')
        $config = Join-Path $directory 'config.yaml'
        $ca = $env:ZSVIRT_CA_FILE
        if ($ca) { $ca = [System.IO.Path]::GetFullPath($ca) }
        $arguments = @('login','--no-switch','--context-name',$id,'--error-format','json','-o','json')
        $keyAuth = $PSCmdlet.ParameterSetName -eq 'AccessKey'
        if ($keyAuth) {
            $secret = [pscredential]::new($AccessKeyId, $AccessKeySecret)
            $arguments += @('--access-key-id',$AccessKeyId,'--access-key-secret-stdin')
        } else {
            $secret = $Credential
            $arguments += @('--username',$Credential.UserName,'--password-stdin','--save-password=false')
        }
        $bytes = [System.Text.UTF8Encoding]::new($false, $true).GetBytes($secret.GetNetworkCredential().Password)
        $result = Invoke-ZSVirtProcess -Path $path -ArgumentList ($arguments + @('--',$Server)) -ConfigPath $config `
            -CAFile $ca -ApiTimeZone $ApiTimeZone -StdinBytes $bytes -TimeoutSeconds 32
        $login = Read-ZSVirtResult $result Object
        if ($login['context'] -cne $id -or -not [System.IO.File]::Exists($config)) {
            throw (New-ZSVirtError protocol 'zsvirt did not create the requested private context.')
        }
        $public = [pscustomobject]@{
            PSTypeName='ZSVirt.PowerCLI.Connection'
            Id=$id; ConnectionId=$id; Server=$Server; IsConnected=$true; CliVersion=$build.Version
        }
        $connection = @{
            Id=$id; Endpoint=$Server; Public=$public; Directory=$directory; ConfigPath=$config
            CliPath=$path; Hash=$build.Hash; CAFile=$ca; ApiTimeZone=$ApiTimeZone
            Objects=[System.Runtime.CompilerServices.ConditionalWeakTable[object,object]]::new()
            VMEpochs=@{}
        }
        if ($keyAuth) {
            $null = Invoke-ZSVirtConnected $connection @('get','instances','--limit','1','--fields','uuid','--request-timeout','25s') Array
        }
        $script:Connections[$id] = $connection
        $registered = $true
        $public
    } finally {
        if ($null -ne $bytes) { [Array]::Clear($bytes) }
        if (-not $registered) { [System.IO.Directory]::Delete($directory, $true) }
    }
}

function Disconnect-ZSVirtServer {
    [CmdletBinding()]
    param([Parameter(Mandatory, Position = 0, ValueFromPipeline)] [object[]] $Server)
    process {
        foreach ($item in $Server) {
            try {
                $connection = Get-ZSVirtConnection $item
                $logout = Invoke-ZSVirtConnected $connection @('logout','--request-timeout','25s')
                if ($logout['context'] -cne $connection.Id) {
                    throw (New-ZSVirtError protocol 'zsvirt returned a different context for logout.' $connection.Id)
                }
                Remove-ZSVirtConnection $connection
            } catch { $PSCmdlet.WriteError($_) }
        }
    }
}
