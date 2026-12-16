[CmdletBinding()]
param(
    [string] $ConfigDir
)

$ErrorActionPreference = 'Stop'

if ([string]::IsNullOrWhiteSpace($ConfigDir)) {
    if ([string]::IsNullOrWhiteSpace($env:APPDATA)) {
        throw 'APPDATA is not set; pass -ConfigDir explicitly.'
    }
    $ConfigDir = Join-Path $env:APPDATA 'ofiles'
}

$sourceDir = Join-Path (Split-Path -Parent $PSScriptRoot) 'config'
$sourceInit = Join-Path $sourceDir 'init.lua'
$sourceThemes = Join-Path $sourceDir 'themes'
$sourceProfiles = Join-Path $sourceDir 'profiles'
$themeDest = Join-Path $ConfigDir 'themes'
$profileDest = Join-Path $ConfigDir 'profiles'

function Test-EntryExists([string] $Path) {
    if (Test-Path -LiteralPath $Path) {
        return $true
    }

    # Test-Path follows symlinks and reports false for a dangling link. Check
    # the parent directory so seeding never replaces an existing user entry.
    $parent = [System.IO.Path]::GetDirectoryName($Path)
    $leaf = [System.IO.Path]::GetFileName($Path)
    if ([string]::IsNullOrWhiteSpace($parent) -or [string]::IsNullOrEmpty($leaf)) {
        return $false
    }
    try {
        foreach ($entry in [System.IO.Directory]::EnumerateFileSystemEntries($parent)) {
            if ([System.IO.Path]::GetFileName($entry).Equals($leaf, [System.StringComparison]::OrdinalIgnoreCase)) {
                return $true
            }
        }
    } catch {
        return $false
    }
    return $false
}

if (-not (Test-Path -LiteralPath $sourceInit -PathType Leaf)) {
    throw "Lua starter not found: $sourceInit"
}
if (-not (Test-Path -LiteralPath $sourceThemes -PathType Container)) {
    throw "Lua theme directory not found: $sourceThemes"
}
if (-not (Test-Path -LiteralPath $sourceProfiles -PathType Container)) {
    throw "Lua profile directory not found: $sourceProfiles"
}

New-Item -ItemType Directory -Path $themeDest -Force | Out-Null
New-Item -ItemType Directory -Path $profileDest -Force | Out-Null

$installed = 0
if (-not (Test-EntryExists (Join-Path $ConfigDir 'init.lua'))) {
    Copy-Item -LiteralPath $sourceInit -Destination (Join-Path $ConfigDir 'init.lua')
    $installed++
}

Get-ChildItem -LiteralPath $sourceThemes -Filter '*.lua' -File | ForEach-Object {
    $destination = Join-Path $themeDest $_.Name
    if (-not (Test-EntryExists $destination)) {
        Copy-Item -LiteralPath $_.FullName -Destination $destination
        $installed++
    }
}
Get-ChildItem -LiteralPath $sourceProfiles -Filter '*.lua' -File | ForEach-Object {
    $destination = Join-Path $profileDest $_.Name
    if (-not (Test-EntryExists $destination)) {
        Copy-Item -LiteralPath $_.FullName -Destination $destination
        $installed++
    }
}

Write-Output "Seeded $installed missing OFiles Lua config file(s) in $ConfigDir. Existing files were preserved."
