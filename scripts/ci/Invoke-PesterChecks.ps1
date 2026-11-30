param(
    [Parameter(Mandatory)] [string] $PesterManifest,
    [Parameter(Mandatory)] [string] $FixtureCli,
    [switch] $RequireWindowsX64
)

$ErrorActionPreference = 'Stop'
if ($RequireWindowsX64 -and (-not $IsWindows -or [System.Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture -ne 'X64')) {
    throw 'These contract tests require native Windows x64 PowerShell.'
}
$env:ZSVIRT_CLI_PATH = (Resolve-Path -LiteralPath $FixtureCli).Path
Import-Module -Name $PesterManifest
$root = Join-Path $PSScriptRoot '../..'
$config = New-PesterConfiguration @{
    Run = @{ Path = (Join-Path $root 'powershell/tests/PowerCLI.Tests.ps1'); PassThru = $true }
    Output = @{ Verbosity = 'Detailed' }
}
$result = Invoke-Pester -Configuration $config
if ($result.Result -ne 'Passed' -or $result.PassedCount -eq 0 -or $result.SkippedCount -ne 0 -or $result.NotRunCount -ne 0) {
    throw 'PowerShell contracts did not all pass.'
}
