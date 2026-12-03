param(
    [Parameter(Mandatory)] [string] $BaselinePackage,
    [Parameter(Mandatory)] [string] $UpgradePackage
)

$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSVersion -lt [version]'7.4' -or -not $IsWindows -or
    [System.Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture -ne 'X64') {
    throw 'The repository lifecycle check requires native Windows x64 PowerShell 7.4 or later.'
}
$name = 'ZSVirt.PowerCLI'
if (@(Get-Module -ListAvailable -Name $name).Count -ne 0 -or
    @(Get-InstalledPSResource -Name $name -ErrorAction SilentlyContinue).Count -ne 0) {
    throw 'Use a test machine without a pre-existing ZSVirt.PowerCLI installation.'
}

function Read-BuildIdentity([string] $Package) {
    $archive = [System.IO.Compression.ZipFile]::OpenRead((Resolve-Path -LiteralPath $Package).Path)
    try {
        $identity = $archive.GetEntry('cli-build.json')
        if (-not $identity) { throw 'Missing CLI build identity in repository package.' }
        $reader = [System.IO.StreamReader]::new($identity.Open())
        try { return $reader.ReadToEnd() | ConvertFrom-Json }
        finally { $reader.Dispose() }
    } finally {
        $archive.Dispose()
    }
}

$baseline = Read-BuildIdentity $BaselinePackage
$upgrade = Read-BuildIdentity $UpgradePackage
if ($baseline.version -cnotmatch '^\d+\.\d+\.\d+$' -or $upgrade.version -cnotmatch '^\d+\.\d+\.\d+$' -or
    [version]$baseline.version -ge [version]$upgrade.version) {
    throw 'Provide two stable repository packages in ascending version order.'
}

$temporary = [System.IO.Directory]::CreateTempSubdirectory('zsvirt-repository-lifecycle-')
$repository = 'ZSVirtLifecycle-' + [guid]::NewGuid().ToString('N')
$registered = $false
$ownedVersions = [System.Collections.Generic.List[string]]::new()
$pwsh = Join-Path $PSHOME 'pwsh.exe'
try {
    $feed = [System.IO.Directory]::CreateDirectory((Join-Path $temporary.FullName 'feed')).FullName
    Copy-Item -LiteralPath $BaselinePackage -Destination (Join-Path $feed "$name.$($baseline.version).nupkg")
    Copy-Item -LiteralPath $UpgradePackage -Destination (Join-Path $feed "$name.$($upgrade.version).nupkg")
    Register-PSResourceRepository -Name $repository -Uri ([uri]::new($feed).AbsoluteUri)
    $registered = $true

    $check = Join-Path $temporary.FullName 'Verify-InstalledVersion.ps1'
    Set-Content -LiteralPath $check -Encoding utf8 -Value @'
param([string] $ExpectedVersion, [string] $ExpectedCommit, [string] $ExpectedHash)
$ErrorActionPreference = 'Stop'
Remove-Item Env:ZSVIRT_CLI_PATH -ErrorAction SilentlyContinue
$module = Import-Module ZSVirt.PowerCLI -RequiredVersion $ExpectedVersion -PassThru
$build = & $module { Resolve-ZSVirtBuild }
if ($module.Version.ToString() -cne $ExpectedVersion -or $build.Version -cne $ExpectedVersion -or
    $build.Commit -cne $ExpectedCommit -or (Get-FileHash -LiteralPath $build.Path -Algorithm SHA256).Hash -ine $ExpectedHash) {
    throw 'The selected module version did not use its own expected CLI.'
}
& $build.Path --help | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Installed CLI help failed.' }
'@
    function Check-InstalledVersion($Identity) {
        & $pwsh -NoLogo -NoProfile -NonInteractive -File $check -ExpectedVersion $Identity.version -ExpectedCommit $Identity.commit -ExpectedHash $Identity.sha256
        if ($LASTEXITCODE -ne 0) { throw 'Installed version verification failed.' }
    }

    $ownedVersions.Add($baseline.version)
    Install-PSResource -Name $name -Version $baseline.version -Repository $repository -Scope CurrentUser -TrustRepository
    Check-InstalledVersion $baseline
    Write-Output 'Initial installation and embedded CLI verification passed.'

    $ownedVersions.Add($upgrade.version)
    Update-PSResource -Name $name -Version $upgrade.version -Repository $repository -Scope CurrentUser -TrustRepository
    $installed = @(Get-InstalledPSResource -Name $name -Scope CurrentUser)
    $versions = @($installed | ForEach-Object { $_.Version.ToString() })
    if ($versions.Count -ne 2 -or $baseline.version -cnotin $versions -or $upgrade.version -cnotin $versions) {
        throw 'The update did not keep both expected versions installed.'
    }
    Check-InstalledVersion $upgrade
    Write-Output 'Side-by-side update and upgraded CLI verification passed.'

    Check-InstalledVersion $baseline
    Write-Output 'Rollback to the previous module and CLI passed.'
} finally {
    try {
        foreach ($version in $ownedVersions) {
            $resource = @(Get-InstalledPSResource -Name $name -Version $version -Scope CurrentUser -ErrorAction SilentlyContinue)
            if ($resource.Count -gt 0) {
                if ($resource.Count -ne 1 -or $resource[0].Repository -cne $repository) {
                    throw 'Installed resource ownership changed during the test.'
                }
                Uninstall-PSResource -InputObject $resource[0] -Scope CurrentUser -Confirm:$false
            }
        }
        if (@(Get-Module -ListAvailable -Name $name).Count -ne 0 -or
            @(Get-InstalledPSResource -Name $name -Scope CurrentUser -ErrorAction SilentlyContinue).Count -ne 0) {
            throw 'The test installation remains visible.'
        }
        Write-Output 'Uninstall and absence readback passed.'
    } finally {
        try {
            if ($registered) {
                Unregister-PSResourceRepository -Name $repository
                if (@(Get-PSResourceRepository | Where-Object Name -ceq $repository).Count -ne 0) {
                    throw 'The test package repository remains registered.'
                }
            }
        } finally {
            $temporary.Delete($true)
        }
    }
}
