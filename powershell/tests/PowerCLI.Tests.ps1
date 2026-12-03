BeforeAll {
    $root = Split-Path -Parent $PSScriptRoot
    $script:native = Join-Path $root 'module/ZSVirt.PowerCLI.psd1'
    $script:compat = Join-Path $root 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1'
    $script:log = Join-Path $TestDrive 'processes.jsonl'
    $env:EPIC5_FIXTURE_LOG = $script:log
    $env:ZSVIRT_ACCESS_KEY_SECRET = 'synthetic-environment-sentinel'
    $script:credential = [pscredential]::new('operator', (ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force))
    $script:firstVM = '10000000000000000000000000000001'
    $script:secondVM = '10000000000000000000000000000002'

    function Get-Calls([string] $Verb) {
        if (Test-Path -LiteralPath $script:log) {
            Get-Content -LiteralPath $script:log | ForEach-Object { ConvertFrom-Json $_ } |
                Where-Object { -not $Verb -or $_.args -ccontains $Verb }
        }
    }
    function Open-TestConnection([string] $Name = 'manager.example.test') {
        Connect-ZSVirtServer -Server $Name -Credential $script:credential
    }
}

AfterAll {
    Remove-Module ZSVirt.PowerCLI.Compatibility,ZSVirt.PowerCLI -ErrorAction SilentlyContinue
    $env:EPIC5_FIXTURE_LOG = $null
    $env:EPIC5_FIXTURE_FAULT = $null
    $env:ZSVIRT_ACCESS_KEY_SECRET = $null
}

Describe 'ZSVirt PowerCLI source modules' {
    It 'imports native commands without launching a process and keeps compatibility opt-in' {
        Import-Module $script:native -ErrorAction Stop
        @(Get-Calls).Count | Should -Be 0
        $commands = @(Get-Command -Module ZSVirt.PowerCLI)
        $commands.Count | Should -Be 59
        $commands.Name | Should -Contain 'Get-ZSVirtAccountGroup'
        $commands.Name | Should -Contain 'Get-ZSVirtL2Network'
        $commands.Name | Should -Contain 'Get-ZSVirtL3Network'
        Get-Command -ListImported | Where-Object Name -eq 'Get-VM' | Should -BeNullOrEmpty
    }

    It 'rejects conflicting PowerCLI names and preserves the existing binding' {
        Set-Item -LiteralPath Function:global:Get-VM -Value { 'original-command' }
        try {
            { Import-Module $script:compat -ErrorAction Stop } | Should -Throw '*CompatibilityConflict*'
            Get-VM | Should -Be 'original-command'
            @(Get-Calls).Count | Should -Be 0
        } finally {
            Remove-Item -LiteralPath Function:Get-VM
        }
    }

    It 'returns the requested monitoring section with its connection identity' {
        $connection = Open-TestConnection
        try {
            $result = Get-ZSVirtUsage -Section Load -Server $connection -ErrorAction Stop
            $result.ConnectionId | Should -Be $connection.Id
            $result.Load['connectedHosts'] | Should -Be 1
            $result.Load['cpuPercent'] | Should -BeNullOrEmpty
            $result.Capacity | Should -BeNullOrEmpty
            $call = Get-Calls monitor | Select-Object -Last 1
            $call.args | Should -Contain '--context'
            $call.args | Should -Contain 'load'
        } finally {
            Disconnect-ZSVirtServer $connection
        }
    }
}

Describe 'PowerCLI compatibility behavior' {
    BeforeAll {
        Import-Module $script:native -ErrorAction Stop
        Import-Module $script:compat -ErrorAction Stop
    }

    It 'exports the eight opted-in compatibility commands' {
        @(Get-Command -Module ZSVirt.PowerCLI.Compatibility).Count | Should -Be 8
    }

    It 'uses separate contexts, preserves capacity semantics and exports normal CSV rows' {
        $a = Connect-VIServer -Server a.example.test -Credential $script:credential
        $b = Open-TestConnection b.example.test
        try {
            $a.ConnectionId | Should -Not -Be $b.ConnectionId
            $a.CliVersion | Should -Be '0.1.0'
            { Get-VM -ErrorAction Stop } | Should -Throw '*live connection*'
            $vms = @(Get-VM -Server $a -Name @('a*','beta','literal*'))
            $vms.Count | Should -Be 3
            $vms[0].MemoryGB | Should -BeNullOrEmpty
            $vms[1].MemoryGB | Should -Be 0
            $vms[2].MemoryGB | Should -Be 2
            $vms[2].MemoryBytes | Should -Be 2147483648
            @($vms | Select-Object -ExpandProperty ConnectionId -Unique).Count | Should -Be 1
            $csv = $vms | Select-Object Name,NumCpu,MemoryGB,PowerState,Id | ConvertTo-Csv | ConvertFrom-Csv
            $csv[0].MemoryGB | Should -BeNullOrEmpty
            $csv[1].MemoryGB | Should -Be '0'
            $csv[2].MemoryGB | Should -Be '2'
            $csv[2].PowerState | Should -Be 'PoweredOff'
            @(Get-VM -Name no-match -Server $a).Count | Should -Be 0
            @(Get-ZSVirtVM -Name 'literal*' -Exact -Server $a).Count | Should -Be 1
            (Get-VM -Id $script:firstVM -Server $b).ConnectionId | Should -Be $b.Id
            $logins = @(Get-Calls login | Select-Object -Last 2)
            $logins[0].config | Should -Not -Be $logins[1].config
            foreach ($login in $logins) {
                $login.stdinValid | Should -BeTrue
                $login.scrubbed | Should -BeTrue
                $login.args | Should -Contain '--password-stdin'
                $login.args | Should -Not -Contain 'synthetic-credential'
                Test-Path -LiteralPath $login.config | Should -BeTrue
            }
            $a | Disconnect-VIServer -ErrorAction Stop
            $a.IsConnected | Should -BeFalse
            Test-Path -LiteralPath $logins[0].config | Should -BeFalse
            $b.IsConnected | Should -BeTrue
            (Get-VM -Id $script:firstVM).ConnectionId | Should -Be $b.Id
            { Get-VM -Server $a -ErrorAction Stop } | Should -Throw '*disconnected*'
        } finally {
            foreach ($server in $a,$b) { if ($server.IsConnected) { Disconnect-ZSVirtServer $server } }
        }
    }

    It 'uses stdin for the native Access Key and probes the private context' {
        $before = @(Get-Calls get).Count
        $key = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
        $server = Connect-ZSVirtServer manager.example.test -AccessKeyId synthetic-key-id -AccessKeySecret $key
        try {
            $server.IsConnected | Should -BeTrue
            $login = Get-Calls login | Select-Object -Last 1
            $login.stdinValid | Should -BeTrue
            $login.args | Should -Contain '--access-key-secret-stdin'
            @(Get-Calls get).Count | Should -Be ($before+1)
        } finally { Disconnect-ZSVirtServer $server }
    }

    It 'follows cluster, disk and adapter objects in their original connection' {
        $a = Open-TestConnection
        $b = Open-TestConnection secondary.example.test
        try {
            $cluster = Get-Cluster -Name 'comp*' -Server $a
            $hostObject = Get-VMHost -Location $cluster
            $hostObject.ClusterId | Should -Be $cluster.Id
            $hostObject.ConnectionId | Should -Be $a.Id
            $vm = Get-VM -Id $script:firstVM -Server $a
            $disk = $vm | Get-HardDisk -Name 'r*'
            $disk.CapacityGB | Should -Be 8
            $disk.CapacityBytes | Should -Be 8589934592
            $disk.VMId | Should -Be $vm.Id
            $adapter = $vm | Get-NetworkAdapter
            $adapter.NetworkName | Should -Be 'tenant-network'
            $adapter.NetworkName.GetType() | Should -Be ([string])
            $adapter.BindingStatus | Should -Be 'resolved'
            $adapter.ConnectionId | Should -Be $a.Id
            $before = @(Get-Calls).Count
            { $vm | Get-HardDisk -Server $b -ErrorAction Stop } | Should -Throw
            { Get-VMHost -Location $cluster -Server $b -ErrorAction Stop } | Should -Throw
            @(Get-Calls).Count | Should -Be $before
        } finally { Disconnect-ZSVirtServer ($a,$b) }
    }

    It 'performs zero writes for WhatIf, foreign objects and unsupported parameters' {
        $a = Open-TestConnection
        $b = Open-TestConnection secondary.example.test
        try {
            $vm = Get-VM -Id $script:firstVM -Server $a
            $before = @(Get-Calls start).Count
            $vm | Start-VM -WhatIf
            { $vm | Start-VM -Server $b -Confirm:$false -ErrorAction Stop } | Should -Throw
            { Start-VM -VM $vm -RunAsync -ErrorAction Stop } | Should -Throw
            $copy = [pscustomobject]@{ Id=$vm.Id; ConnectionId=$vm.ConnectionId }
            { $copy | Start-VM -Confirm:$false -ErrorAction Stop } | Should -Throw
            @(Get-Calls start).Count | Should -Be $before
        } finally { Disconnect-ZSVirtServer ($a,$b) }
    }

    It 'sends <StartCount> writes when the console user answers <Answer> to Confirm' -ForEach @(
        @{ Answer = 'N'; StartCount = 0 }
        @{ Answer = 'Y'; StartCount = 1 }
    ) {
        $scriptFile = Join-Path $TestDrive 'decline.ps1'
        @'
param([string] $Manifest)
$ErrorActionPreference = 'Stop'
Import-Module $Manifest
$credential = [pscredential]::new('operator', (ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force))
$server = Connect-VIServer manager.example.test -Credential $credential
try { Get-VM -Name alpha -Server $server | Start-VM -Confirm }
finally { Disconnect-VIServer $server }
'@ | Set-Content -LiteralPath $scriptFile
        $info = [System.Diagnostics.ProcessStartInfo]::new((Get-Process -Id $PID).Path)
        $info.UseShellExecute = $false
        $info.RedirectStandardInput = $true
        $info.RedirectStandardOutput = $true
        $info.RedirectStandardError = $true
        foreach ($argument in '-NoLogo','-NoProfile','-File',$scriptFile,$script:compat) {
            $info.ArgumentList.Add($argument)
        }
        $before = @(Get-Calls start).Count
        $child = [System.Diagnostics.Process]::Start($info)
        try {
            $out = $child.StandardOutput.ReadToEndAsync()
            $err = $child.StandardError.ReadToEndAsync()
            $child.StandardInput.WriteLine($Answer)
            $child.StandardInput.Close()
            $child.WaitForExit(8000) | Should -BeTrue
            $child.ExitCode | Should -Be 0 -Because $err.GetAwaiter().GetResult()
            $null = $out.GetAwaiter().GetResult()
            @(Get-Calls start).Count | Should -Be ($before + $StartCount)
        } finally {
            if (-not $child.HasExited) { $child.Kill($true) }
            $child.Dispose()
        }
    }

    It 'waits for the requested VM and aborts following objects on ErrorAction Stop' {
        $a = Open-TestConnection
        try {
            $vms = @(Get-VM -Id $script:firstVM,$script:secondVM -Server $a)
            $before = @(Get-Calls start).Count
            $env:EPIC5_FIXTURE_FAULT = 'start-denied'
            $record = try {
                $vms | Start-VM -Confirm:$false -ErrorAction Stop
            } catch { $_ }
            $record.FullyQualifiedErrorId | Should -BeLike 'ZSVirt.authentication_failed*'
            $record.Exception.Message | Should -Not -Match 'synthetic secret'
            @(Get-Calls start).Count | Should -Be ($before+1)
            $env:EPIC5_FIXTURE_FAULT = ''
            $started = $vms[0] | Start-VM -Confirm:$false
            $started.Id | Should -Be $script:firstVM
            $started.RawState | Should -Be 'Running'
            $started.PowerState | Should -Be 'PoweredOn'
            @(Get-Calls start).Count | Should -Be ($before+2)
            $wait = Get-Calls wait | Select-Object -Last 1
            $wait.args | Should -Contain 'Running'
            $wait.args | Should -Contain '--uuid-only'
            ($started | Wait-ZSVirtVM).Id | Should -Be $script:firstVM
            $wait = Get-Calls wait | Select-Object -Last 1
            $wait.args | Should -Contain '--interval'
            $wait.args | Should -Contain '2s'
        } finally {
            $env:EPIC5_FIXTURE_FAULT = ''
            Disconnect-ZSVirtServer $a
        }
    }

    It 'reads back unknown outcomes without another start and bounds waits' {
        $a = Open-TestConnection
        try {
            $vm = Get-VM -Id $script:firstVM -Server $a
            $env:EPIC5_FIXTURE_FAULT = 'start-unknown'
            $before = @(Get-Calls start).Count
            $record = try { $vm | Start-VM -Confirm:$false -ErrorAction Stop } catch { $_ }
            $record.FullyQualifiedErrorId | Should -BeLike 'ZSVirt.timeout*'
            $record.ErrorDetails.RecommendedAction | Should -Match 'Read back'
            (Get-VM -Id $vm.Id -Server $a).RawState | Should -Be 'Running'
            @(Get-Calls start).Count | Should -Be ($before+1)
            $env:EPIC5_FIXTURE_FAULT = 'wait-slow'
            $clock = [System.Diagnostics.Stopwatch]::StartNew()
            { $vm | Start-VM -Confirm:$false -TimeoutSeconds 1 -ErrorAction Stop } | Should -Throw '*deadline*'
            $clock.Elapsed.TotalSeconds | Should -BeLessThan 3
            @(Get-Calls start).Count | Should -Be ($before+2)
        } finally {
            $env:EPIC5_FIXTURE_FAULT = ''
            Disconnect-ZSVirtServer $a
        }
    }

    It 'rejects a terminal job observation with an invalid identity' {
        $module = Import-Module $script:native -PassThru
        $checked = & $module {
            param($expected, $other)
            foreach ($invalidId in $other, (,$expected)) {
                $receipt = @{resourceType='long-job'; uuid=$invalidId; state='Failed'}
                $result = [pscustomobject] @{
                    ExitCode=5; Stdout=($receipt | ConvertTo-Json -Compress); TimedOut=$false; Failure=$null; Canceled=$false
                }
                try { Read-ZSVirtLongJobWaitResult $result $expected 'Succeeded' } catch { $_ }
            }
        } $script:firstVM $script:secondVM
        @($checked).Count | Should -Be 2
        foreach ($record in $checked) {
            $record.FullyQualifiedErrorId | Should -BeLike 'ZSVirt.protocol*'
            $record.TargetObject | Should -Be $script:firstVM
            $record.Exception.Data['ZSVirt.JobState'] | Should -BeNullOrEmpty
        }
    }

    It 'uses the pinned CLI and rejects a replaced binary before a command' {
        $original = $env:ZSVIRT_CLI_PATH
        $copyDir = New-Item -Path (Join-Path $TestDrive 'replacement') -ItemType Directory
        $copy = Join-Path $copyDir.FullName ([System.IO.Path]::GetFileName($original))
        Copy-Item -LiteralPath $original -Destination $copy
        $env:ZSVIRT_CLI_PATH = $copy
        $a = Open-TestConnection
        try {
            Add-Content -LiteralPath $copy -Value 'synthetic replacement'
            $before = @(Get-Calls).Count
            { Get-VM -Server $a -ErrorAction Stop } | Should -Throw '*executable changed*'
            @(Get-Calls).Count | Should -Be $before
        } finally {
            Copy-Item -LiteralPath $original -Destination $copy -Force
            Disconnect-ZSVirtServer $a
            $env:ZSVIRT_CLI_PATH = $original
        }
    }
}
