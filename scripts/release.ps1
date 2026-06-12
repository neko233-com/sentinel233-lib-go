param(
    [Parameter(Mandatory = $true)]
    [string]$Version
)

$ErrorActionPreference = "Stop"

if ($Version -notmatch '^v\d+\.\d+\.\d+$') {
    throw "Version must look like v0.1.0"
}

& "$PSScriptRoot\test.ps1"

$status = git status --porcelain
if ($status) {
    git status --short
    throw "Working tree is dirty; commit changes before release"
}

git tag -a $Version -m "Release $Version"
git push origin HEAD:main
git push origin $Version
