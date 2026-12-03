param(
    [Parameter(Mandatory)] [string] $Repository,
    [Parameter(Mandatory)] [ValidatePattern('\A(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)\z')] [string] $Version,
    [Parameter(Mandatory)] [ValidatePattern('\A[0-9a-f]{40}\z')] [string] $Commit,
    [Parameter(Mandatory)] [ValidatePattern('\A[0-9a-f]{64}\z')] [string] $PackageSha256
)

$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSVersion -lt [version]'7.4' -or -not $IsWindows -or
    [System.Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture -ne 'X64') {
    throw 'Installation verification requires native Windows x64 PowerShell 7.4 or later.'
}
Import-Module Microsoft.PowerShell.PSResourceGet -MinimumVersion 1.1.1

$name = 'ZSVirt.PowerCLI'
if ((Get-Module -Name $name) -or (Get-Module -ListAvailable -Name $name) -or
    (Get-InstalledPSResource -Name $name -ErrorAction SilentlyContinue)) {
    throw 'Use a test machine without a pre-existing ZSVirt.PowerCLI installation.'
}

$temporary = [System.IO.Directory]::CreateTempSubdirectory('zsvirt-repository-installation-')
$installAttempted = $false
try {
    Save-PSResource -Name $name -Version $Version -Repository $Repository -AsNupkg -TrustRepository -SkipDependencyCheck -Path $temporary.FullName
    $packages = @(Get-ChildItem -LiteralPath $temporary.FullName -File -Filter '*.nupkg')
    if ($packages.Count -ne 1 -or $packages[0].Name -ine "$name.$Version.nupkg" -or
        (Get-FileHash -LiteralPath $packages[0].FullName -Algorithm SHA256).Hash -ine $PackageSha256) {
        throw 'The repository download does not match the verified package.'
    }

    $installAttempted = $true
    Install-PSResource -Name $name -Version $Version -Repository $Repository -Scope CurrentUser -TrustRepository -SkipDependencyCheck
    $installed = @(Get-InstalledPSResource -Name $name -Version $Version -Scope CurrentUser)
    $available = @(Get-Module -ListAvailable -Name $name)
    if ($installed.Count -ne 1 -or $installed[0].Repository -ine $Repository -or
        $available.Count -ne 1 -or $available[0].Version.ToString() -cne $Version) {
        throw 'The expected module version from the selected repository is unavailable.'
    }

    $moduleRoot = $available[0].ModuleBase
    $archive = [System.IO.Compression.ZipFile]::OpenRead($packages[0].FullName)
    try {
        $installedFiles = @(Get-ChildItem -LiteralPath $moduleRoot -File -Recurse -Force | ForEach-Object {
            [System.IO.Path]::GetRelativePath($moduleRoot, $_.FullName).Replace('\', '/')
        } | Where-Object { $_ -cne 'PSGetModuleInfo.xml' })
        $payload = @($archive.Entries | Where-Object {
            $_.FullName -cnotin @('_rels/.rels', '[Content_Types].xml', "$name.nuspec") -and
            $_.FullName -cnotmatch '\Apackage/services/metadata/core-properties/[A-Za-z0-9_-]+\.psmdcp\z'
        })
        if (Compare-Object -ReferenceObject @($payload.FullName) -DifferenceObject $installedFiles -CaseSensitive) {
            throw 'The installed files differ from the verified package.'
        }
        foreach ($entry in $payload) {
            $stream = $entry.Open()
            try { $expected = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($stream)) }
            finally { $stream.Dispose() }
            $path = Join-Path $moduleRoot $entry.FullName
            if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -cne $expected) {
                throw "An installed file differs from the verified package: $($entry.FullName)"
            }
        }
    } finally {
        $archive.Dispose()
    }

    $module = Import-Module -Name $available[0].Path -PassThru
    $build = & $module { Resolve-ZSVirtBuild }
    if ($build.Version -cne $Version -or $build.Commit -cne $Commit) {
        throw 'The installed bundled CLI did not report the expected version and commit.'
    }
    & $build.Path --help | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Installed CLI help failed.' }
    Write-Output 'Installed files, module import, bundled CLI identity and help passed.'
} finally {
    try {
        if ($installAttempted) {
            Remove-Module -Name $name -ErrorAction SilentlyContinue
            $installed = @(Get-InstalledPSResource -Name $name -Version $Version -Scope CurrentUser -ErrorAction SilentlyContinue)
            if ($installed.Count -gt 0) {
                if ($installed.Count -ne 1 -or $installed[0].Repository -ine $Repository) {
                    throw 'Installed resource ownership changed during the test.'
                }
                Uninstall-PSResource -InputObject $installed[0] -Scope CurrentUser -Confirm:$false
            }
            if ((Get-Module -ListAvailable -Name $name) -or
                (Get-InstalledPSResource -Name $name -Scope CurrentUser -ErrorAction SilentlyContinue)) {
                throw 'The test installation remains visible.'
            }
            Write-Output 'Uninstall and absence readback passed.'
        }
    } finally {
        $temporary.Delete($true)
    }
}
