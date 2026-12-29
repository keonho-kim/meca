# Purpose: Verify a native x64 desktop and installation on a disposable Windows runner.
# Pattern: Runner-only integration checks in a fresh user session.
# Usage: The Windows workflow calls this script after scripts/build.ps1.
# Related: .github/workflows/windows.yml, internal/tools/browser/native_test.go.
param([ValidateSet('Install', 'Browser', 'Project', 'Win32')][string] $Suite)
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or !$IsWindows) {
    throw 'This suite needs a disposable GitHub-hosted Windows desktop.'
}

function Invoke-MecaCheck {
    param([string] $Program, [string[]] $Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program exited with $LASTEXITCODE" }
}

function New-DesktopFixture {
    $env:MECA_TEST_DESKTOP_APP = Join-Path $env:RUNNER_TEMP 'MecaDesktopFixture.exe'
    $env:MECA_DESKTOP_CURSOR = 'off'
    $compiler = Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
    Invoke-MecaCheck $compiler @('/nologo', '/target:winexe', '/platform:x64',
        '/reference:System.Windows.Forms.dll', '/reference:System.Drawing.dll',
        "/out:$env:MECA_TEST_DESKTOP_APP", (Join-Path $PSScriptRoot 'desktop-window.cs'))
    Write-Host "Mode=$env:MECA_DESKTOP Interactive=$([Environment]::UserInteractive) Session=$((Get-Process -Id $PID).SessionId)"
}

function Confirm-DesktopCleanup {
    if (Get-Process -Name 'MecaDesktopFixture' -ErrorAction SilentlyContinue) {
        throw 'A fixture outlived its desktop session.'
    }
    Write-Host 'No test application remained after shutdown.'
}

# Exercise drive translation, stdio and worker lifetime across a real Linux
# process boundary. The hosted image supports WSL 1 without a virtual machine.
function Test-WslDesktop {
    $name = 'MECA-' + [guid]::NewGuid().ToString('N')
    $tmp = Join-Path $env:RUNNER_TEMP $name
    New-Item -Type Directory -Path $tmp | Out-Null
    $archive = Join-Path $tmp 'rootfs.tar.gz'
    $registered = $false
    $saved = @{}
    foreach ($key in 'GOOS', 'CGO_ENABLED', 'WSLENV', 'MECA_LINUX_TEST') {
        $saved[$key] = [Environment]::GetEnvironmentVariable($key,'Process')
    }
    try {
        $env:GOOS = 'linux'
        $env:CGO_ENABLED = '0'
        $env:MECA_LINUX_TEST = Join-Path $tmp 'desktop.test'
        Invoke-MecaCheck go @('test', '-c', '-o', $env:MECA_LINUX_TEST, './internal/tools/desktop')
        $url = 'https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz'
        Invoke-MecaCheck curl.exe @('-fsSL', '--retry', '2', '-o', $archive, $url)
        if ((Get-FileHash $archive -Algorithm SHA256).Hash -ne 'b1382140c8e6c1b83d2aa7a1e2f1ea96d049110e9e75f79ea64af63ec0fa5a53') {
            throw 'Unexpected WSL test image.'
        }
        Invoke-MecaCheck wsl.exe @('--import', $name, (Join-Path $tmp 'linux'), $archive, '--version', '1')
        $registered = $true
        $env:WSLENV = 'MECA_LINUX_TEST/p:MECA_TEST_DESKTOP_APP/p:MECA_TEST_DESKTOP_RELAY/p'
        $script = 'set -eu; uname -r; test -f "$MECA_TEST_DESKTOP_RELAY"; test -f "$MECA_TEST_DESKTOP_APP"; cp "$MECA_LINUX_TEST" /tmp/check; chmod +x /tmp/check; exec /tmp/check -test.v -test.parallel=2 -test.timeout=3m -test.run "^TestWindowsDisplayWorker$"'
        Write-Host 'Running two Linux clients against the installed Windows worker under WSL 1.'
        Invoke-MecaCheck wsl.exe @('-d', $name, '--exec', '/bin/sh', '-c', $script)
        Confirm-DesktopCleanup
    } finally {
        foreach ($key in $saved.Keys) {
            [Environment]::SetEnvironmentVariable($key, $saved[$key], 'Process')
        }
        if ($registered) { Invoke-MecaCheck wsl.exe @('--unregister', $name) }
        Remove-Item -LiteralPath $tmp -Recurse -Force
    }
}

if ($Suite -in 'Project', 'Win32') {
    if ((go env GOHOSTARCH) -ne 'amd64') { throw 'Expected native Windows x64.' }
    if ($Suite -eq 'Win32') {
        Remove-Item Env:MECA_DESKTOP -ErrorAction SilentlyContinue
        Write-Host 'Checking the Windows default (win32).'
    } else {
        $env:MECA_DESKTOP = 'project'
    }
    $env:MECA_TEST_DESKTOP = 'install'
    New-DesktopFixture
    Invoke-MecaCheck go @('test', '-v', '-parallel=2', '-count=1', '-timeout=3m', '-run', '^Test(IndependentDisplays|ApplicationLease|InvalidInstallation)', './internal/tools/desktop')
    Confirm-DesktopCleanup
} elseif ($Suite -eq 'Install') {
    $source = (Resolve-Path '.\bin\meca.exe').Path
    $installed = Join-Path $env:USERPROFILE '.local\bin\meca.exe'
    $state = Join-Path $env:USERPROFILE '.meca'
    if ((Test-Path $state) -or (Test-Path $installed)) { throw 'Expected a fresh runner profile.' }
    $before = [Environment]::GetEnvironmentVariable('Path', 'User')
    Invoke-MecaCheck $source @('install')
    Invoke-MecaCheck $source @('install', '--ext', 'desktop')
    New-DesktopFixture
    $env:MECA_TEST_DESKTOP_RELAY = $installed
    Invoke-MecaCheck go @('test', '-count=1', '-v', '-parallel=2', '-run', '^TestWindowsDisplayWorker$', './internal/tools/desktop')
    Confirm-DesktopCleanup
    Test-WslDesktop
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
    Invoke-MecaCheck go @('test', '-tags=godbus_no_tcp', '-count=2', '-v', '-run', '^Test(NativeBrowser|NativeGroup|WindowsChromium)$',
        './internal/tools/browser', './internal/tools/browser/chromium')
}
