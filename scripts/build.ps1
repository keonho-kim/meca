# Purpose: Build the source checkout on native Windows and optionally exercise native integrations.
# Pattern: PowerShell adapter over the same Go generator and Bun build as Unix.
# Usage: .\scripts\build.ps1 [-Test] [-Desktop]
# Related: docs/development.md, scripts/build-ui.sh, scripts/test/check.sh.
[CmdletBinding()]
param([switch] $Test, [switch] $Desktop)

$ErrorActionPreference = 'Stop'
function Invoke-MecaBuildStep {
    param([string] $Program, [string[]] $Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) {
        throw "$Program $($Arguments -join ' ') exited with code $LASTEXITCODE"
    }
}

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    if ((go env GOHOSTOS) -ne 'windows' -or (go env GOOS) -ne 'windows' -or
        (go env GOARCH) -ne 'amd64' -or (go env GOHOSTARCH) -ne 'amd64') {
        throw 'Run this build with Go for Windows AMD64.'
    }
    Invoke-MecaBuildStep go @('-C', 'devtools', 'run', './cmd/tsbundle')
    Invoke-MecaBuildStep bun @('run', '--cwd', 'webui', 'deps')
    Invoke-MecaBuildStep bun @('run', '--cwd', 'webui', 'build')
    New-Item -ItemType Directory -Force -Path bin | Out-Null
    Invoke-MecaBuildStep go @('build', '-trimpath', '-tags=godbus_no_tcp', '-o', 'bin/meca.exe', './cmd/meca')
    Invoke-MecaBuildStep '.\bin\meca.exe' @('--help')
    if ($Desktop) {
        Invoke-MecaBuildStep go @('build', '-trimpath', '-tags=godbus_no_tcp,desktop,production', '-ldflags=-H=windowsgui -s -w', '-o', 'bin/meca-desktop.exe', './cmd/meca')
    }
    if ($Test) {
        Invoke-MecaBuildStep go @('vet', '-tags=godbus_no_tcp', './...')
        # Run workers under an isolated profile. The system PATH and registry stay unchanged.
        $profileDir = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
        $saved = @{}
        $cache = @{ GOPATH = (go env GOPATH); GOCACHE = (go env GOCACHE); GOMODCACHE = (go env GOMODCACHE) }
        try {
            New-Item -ItemType Directory -Path $profileDir | Out-Null
            foreach ($key in $cache.Keys) {
                $saved[$key] = [Environment]::GetEnvironmentVariable($key, 'Process')
                [Environment]::SetEnvironmentVariable($key, $cache[$key], 'Process')
            }
            foreach ($key in 'USERPROFILE', 'HOME', 'LOCALAPPDATA', 'APPDATA') {
                $saved[$key] = [Environment]::GetEnvironmentVariable($key, 'Process')
                [Environment]::SetEnvironmentVariable($key, $profileDir, 'Process')
            }
            $cases = @(
                '^Test(Windows|ResidentBytes|RowsRecoverableText)',
                '^Test(OfflineCompiler|TypeScriptComposes|UnicodeInIsolatedWorker|RuntimeHasNoAmbient)',
                '^Test(WorkspaceEntryMutations|IncrementalFilePublication|PreparedEdit|ProjectSearch)',
                '^Test(ClipboardProcessCancellation|ImageSnapshotAndLocal|ComposerReturn|HistoryModifiers|EventLoopPaste)',
                '^Test(ImmutablePrivateKey|RejectsUnsafeOrDamaged|KeyDatabaseCrashRecovery|PublicationRecovery)',
                '^Test(SessionHistorySurvives|SessionFilesAre|DocumentOwnsPrivate|TokenPrivateAtomic|TokenFileLease)'
            )
            Invoke-MecaBuildStep go @('test', '-short', '-p', '2', '-count=1', '-tags=godbus_no_tcp', '-run', ($cases -join '|'),
                './internal/platform', './internal/processmemory', './internal/mcp', './internal/commands/install', './internal/tools/local',
                './internal/tools/local/process', './internal/tools/rtk', './internal/tools/team', './internal/tools/codemode', './internal/tools/codemode/tscompiler',
                './internal/tools/browser/runtime', './internal/tui/clipboard', './internal/tui/session',
                './internal/storage/credentialkeys', './internal/storage/privatedb', './internal/storage/content',
                './internal/storage/sqlite', './internal/serverapi')
            Invoke-MecaBuildStep go @('test', '-count=1', '-tags=godbus_no_tcp', '-run', '^TestHeadlessExecutable$', './cmd/meca')
        } finally {
            foreach ($key in $saved.Keys) {
                [Environment]::SetEnvironmentVariable($key, $saved[$key], 'Process')
            }
            if (Test-Path -LiteralPath $profileDir) {
                Remove-Item -LiteralPath $profileDir -Recurse -Force
            }
        }
    }
} finally {
    Pop-Location
}
