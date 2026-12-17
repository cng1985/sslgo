#requires -Version 5.1
[CmdletBinding()]
param(
    [ValidatePattern('^[a-zA-Z0-9][a-zA-Z0-9._+-]{0,95}$')]
    [string]$Version,
    [string[]]$Platform = @('windows/amd64', 'linux/amd64', 'linux/arm64'),
    [string]$Output = 'release',
    [switch]$SkipZip
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$app = 'sslplatform'
$encoding = [Text.UTF8Encoding]::new($false)

function Invoke-Checked([string]$Tool, [string[]]$Arguments) {
    & $Tool @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Tool exited with status $LASTEXITCODE" }
}

function Write-Lines([string]$File, [string[]]$Lines) {
    [IO.File]::WriteAllText($File, ($Lines -join "`n") + "`n", $encoding)
}

function Get-Checksum([string]$File, [string]$Name) {
    $hash = (Get-FileHash -LiteralPath $File -Algorithm SHA256).Hash.ToLowerInvariant()
    return "$hash  $Name"
}

function Build-Frontend([string]$Dir) {
    Push-Location -LiteralPath $Dir
    try {
        if (!(Test-Path -LiteralPath 'package-lock.json' -PathType Leaf)) {
            throw "Missing npm lockfile in $Dir"
        }
        $manifest = Get-Content -LiteralPath package.json -Raw -Encoding UTF8 | ConvertFrom-Json
        $npm = if ($env:OS -eq 'Windows_NT') { 'npm.cmd' } else { 'npm' }
        Invoke-Checked $npm @('ci', '--no-audit', '--no-fund')
        foreach ($check in @('lint', 'typecheck', 'type-check', 'test')) {
            if ($manifest.scripts.PSObject.Properties.Name -contains $check) {
                Invoke-Checked $npm @('run', $check)
            }
        }
        if (Test-Path -LiteralPath 'dist/index.html') { Remove-Item -LiteralPath 'dist/index.html' }
        Invoke-Checked $npm @('run', 'build')
        if (!(Test-Path -LiteralPath 'dist/index.html' -PathType Leaf) -or
            (Get-Item -LiteralPath 'dist/index.html').Length -eq 0) {
            throw "$Dir did not generate dist/index.html"
        }
    } finally { Pop-Location }
}

function Copy-Templates([string]$Stage) {
    $configs = Join-Path $Stage 'configs'
    [void][IO.Directory]::CreateDirectory($configs)
    # Use only tracked templates. Never copy the developer's working configs or .env.
    foreach ($file in @('application.yaml', 'application-dev.yaml', 'application-pro.yaml')) {
        $lines = Invoke-Checked git @('show', "HEAD:configs/$file")
        $safe = @($lines | Where-Object { $_ -notmatch '^\s*(jwt_secret|admin_password)\s*:' })
        if (!$safe.Count -or ($safe -match '(?i)(password|secret|private_key|token|dsn)\s*:')) {
            throw "Review credential fields in $file"
        }
        Write-Lines (Join-Path $configs $file) $safe
    }
}

function New-Archive([string]$Stage, [string]$Zip) {
    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [IO.Compression.ZipFile]::Open($Zip, [IO.Compression.ZipArchiveMode]::Create)
    try {
        foreach ($file in (Get-ChildItem -LiteralPath $Stage -File -Recurse)) {
            $relative = $file.FullName.Substring($Stage.Length + 1).Replace('\','/')
            $entry = [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $file.FullName, $relative)
            if ($relative -eq $app -or $relative.EndsWith('.sh')) {
                $entry.ExternalAttributes = 0x81ed0000
            } else { $entry.ExternalAttributes = 0x81a40000 }
        }
    } finally { $archive.Dispose() }
}

$targets = @($Platform -split ',' | ForEach-Object { $_.Trim() } | Select-Object -Unique)
if (!$targets.Count) { throw 'No platforms specified' }
foreach ($target in $targets) {
    if ($target -cnotmatch '^(linux/(amd64|arm64|386|arm/[567])|windows/(amd64|arm64|386)|darwin/(amd64|arm64))$') {
        throw "Unsupported target: $target"
    }
}
$original = @{}
foreach ($name in 'GOOS','GOARCH','GOARM','CGO_ENABLED') {
    $original[$name] = [Environment]::GetEnvironmentVariable($name)
}
$work = $null
Push-Location -LiteralPath $root
try {
    $commit = Invoke-Checked git @('rev-parse','--verify','HEAD')
    if ($commit -notmatch '^[0-9a-f]{40,64}$') { throw 'Invalid Git commit' }
    if (!$Version) { $Version = $commit.Substring(0,12) }
    $stamp = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')
    $info = "$app/internal/appinfo"
    $flags = "-s -w -X $info.Version=$Version -X $info.Commit=$commit -X $info.BuildTime=$stamp"
    $out = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
    [void][IO.Directory]::CreateDirectory($out)
    $work = Join-Path $out ('.build-' + [Guid]::NewGuid().ToString('N'))
    [void][IO.Directory]::CreateDirectory($work)

    Build-Frontend 'web'
    if (Test-Path -LiteralPath 'web-admin' -PathType Container) { Build-Frontend 'web-admin' }
    $env:CGO_ENABLED = '0'
    $sums = @()
    foreach ($target in $targets) {
        $parts = $target.Split('/')
        $env:GOOS = $parts[0]
        $env:GOARCH = $parts[1]
        $env:GOARM = if ($parts.Length -eq 3) { $parts[2] } else { $null }
        $name = "$app-" + $target.Replace('/arm/','/armv').Replace('/','-')
        $stage = Join-Path $work $name
        $exe = if ($env:GOOS -eq 'windows') { "$app.exe" } else { $app }
        Copy-Templates $stage
        Write-Host "Building $target"
        Invoke-Checked go @('build','-trimpath','-ldflags',$flags,'-o',(Join-Path $stage $exe),'./cmd/server')
        if ($env:GOOS -eq 'linux') {
            foreach ($script in 'install-linux.sh', "$app.sh") {
                $src = Join-Path $PSScriptRoot $script
                if ([IO.File]::ReadAllText($src).Contains("`r")) { throw "LF required: $src" }
                Copy-Item -LiteralPath $src -Destination $stage
            }
        } elseif ($env:GOOS -eq 'windows') {
            [IO.File]::WriteAllText((Join-Path $stage 'start.cmd'), "@echo off`r`ncd /d `"%~dp0`" || exit /b 1`r`nsslplatform.exe`r`n", $encoding)
        }
        # Schema creation and migrations are compiled into cmd/server (app.Bootstrap).
        Write-Lines (Join-Path $stage 'VERSION.txt') @("version=$Version","commit=$commit","built=$stamp","platform=$target",'migrations=embedded')
        $files = @(Get-ChildItem -LiteralPath $stage -Recurse -File | Sort-Object FullName)
        $manifest = foreach ($file in $files) {
            $relative = $file.FullName.Substring($stage.Length + 1).Replace('\','/')
            Get-Checksum $file.FullName $relative
        }
        Write-Lines (Join-Path $stage 'SHA256SUMS.txt') $manifest
        if ($SkipZip) {
            $sums += Get-Checksum (Join-Path $stage 'SHA256SUMS.txt') "$name/SHA256SUMS.txt"
            if (Test-Path -LiteralPath (Join-Path $out $name)) { throw "Output already exists: $name" }
        } else {
            $zip = Join-Path $work "$name.zip"
            New-Archive $stage $zip
            $sums += Get-Checksum $zip "$name.zip"
            Remove-Item -LiteralPath $stage -Recurse -Force
        }
    }
    Write-Lines (Join-Path $work 'SHA256SUMS.txt') $sums
    Get-ChildItem -LiteralPath $work | ForEach-Object {
        Move-Item -LiteralPath $_.FullName -Destination (Join-Path $out $_.Name) -Force
    }
    Write-Host "Released $Version ($commit) to $out"
} finally {
    Pop-Location
    foreach ($name in $original.Keys) { [Environment]::SetEnvironmentVariable($name, $original[$name]) }
    if ($work -and (Test-Path -LiteralPath $work)) { Remove-Item -LiteralPath $work -Recurse -Force }
}
