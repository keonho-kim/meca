# Purpose: Verify a native x64 desktop and installation on a disposable Windows runner.
# Pattern: Runner-only integration checks in a fresh user session.
# Usage: The Windows workflow calls this script after scripts/build.ps1.
# Related: .github/workflows/windows.yml, internal/tools/browser/native_test.go.
param([ValidateSet('Install', 'Browser')][string] $Suite)
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or !$IsWindows) {
    throw 'This suite needs a disposable GitHub-hosted Windows desktop.'
}

function Invoke-MecaCheck {
    param([string] $Program, [string[]] $Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program exited with $LASTEXITCODE" }
}

if ($Suite -eq 'Install') {
    $source = (Resolve-Path '.\bin\meca.exe').Path
    $installed = Join-Path $env:USERPROFILE '.local\bin\meca.exe'
    $state = Join-Path $env:USERPROFILE '.meca'
    if ((Test-Path $state) -or (Test-Path $installed)) { throw 'Expected a fresh runner profile.' }
    $before = [Environment]::GetEnvironmentVariable('Path', 'User')
    Invoke-MecaCheck $source @('install')
    Invoke-MecaCheck $source @('install')
    $paths = [Environment]::GetEnvironmentVariable('Path', 'User') -split ';'
    if (@($paths | Where-Object { $_ -eq (Split-Path $installed) }).Count -ne 1) { throw 'Invalid user PATH entry.' }
    foreach ($iteration in 1..120) {
        $output = & $installed --help
        if ($LASTEXITCODE -ne 0 -or $output[0] -ne 'MECA') { throw "Startup failed at $iteration" }
    }
    Invoke-MecaCheck $source @('uninstall')
    if ((Test-Path $installed) -or (Test-Path $state) -or [Environment]::GetEnvironmentVariable('Path','User') -cne $before) {
        throw 'Uninstall did not restore the original state.'
    }
    Write-Host 'Install, reinstall, 120 process exits and removal passed.'
} else {
    $env:MECA_BROWSER_RUNTIME_STATE = Join-Path $env:RUNNER_TEMP 'native-browser'
    $env:MECA_BROWSER_RUNTIME_DESCRIPTOR = Join-Path $env:RUNNER_TEMP 'browser.json'
    Invoke-MecaCheck go @('test', '-tags=godbus_no_tcp', '-count=1', '-run', '^TestNativeRuntime$', './internal/tools/browser/runtime')
    $binary = Get-Content -Raw $env:MECA_BROWSER_RUNTIME_DESCRIPTOR | ConvertFrom-Json
    $env:MECA_BROWSER_NATIVE_AGENT = $binary.Agent
    $env:MECA_BROWSER_EXECUTABLE = $binary.Browser
    Invoke-MecaCheck go @('test', '-tags=godbus_no_tcp', '-count=1', '-run', '^Test(NativeBrowser|WindowsChromium)$',
        './internal/tools/browser', './internal/tools/browser/chromium')
}
