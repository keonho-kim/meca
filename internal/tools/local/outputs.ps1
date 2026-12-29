# Purpose: Resolve literal Windows write targets using the installed PowerShell parser and parameter binder.
# Pattern: Parse-only batch, no evaluation or invocation of the supplied commands.
# Usage: redirects_windows.go writes JSON on stdin and reads one bounded result per script.
# Related: internal/tools/local/redirects_windows.go, internal/tools/team/command_admission.go.
$ErrorActionPreference = 'Stop'
[Console]::InputEncoding = [Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
Import-Module (Join-Path $PSHOME 'Modules/Microsoft.PowerShell.Management')
Import-Module (Join-Path $PSHOME 'Modules/Microsoft.PowerShell.Utility')
$PSModuleAutoLoadingPreference = 'None'
$requests = ConvertFrom-Json -InputObject ([Console]::In.ReadToEnd())

function Add-OutputPath($result, $expression, $literal) {
    if ($expression -is [System.Management.Automation.Language.ArrayLiteralAst]) {
        foreach ($item in $expression.Elements) { Add-OutputPath $result $item $literal }
        return
    }
    if ($expression -isnot [System.Management.Automation.Language.StringConstantExpressionAst]) {
        $result.Unknown = $true
        return
    }
    $path = $expression.Value
    if (!$path -or (!$literal -and [System.Management.Automation.WildcardPattern]::ContainsWildcardCharacters($path))) {
        $result.Unknown = $true
    } else {
        $result.Paths.Add($path)
    }
}

function Get-OutputTargets([string] $source) {
    $result = @{ Paths = [Collections.Generic.List[string]]::new(); Unknown = $false }
    $errorsFound = $null
    $tree = [System.Management.Automation.Language.Parser]::ParseInput($source, [ref]$null, [ref]$errorsFound)
    if ($errorsFound.Count) { $result.Unknown = $true; return $result }
    $moves = $false
    $nodes = $tree.FindAll({ param($node)
        $node -is [System.Management.Automation.Language.FileRedirectionAst] -or
        $node -is [System.Management.Automation.Language.CommandAst]
    }, $true)
    foreach ($node in $nodes) {
        if ($node -is [System.Management.Automation.Language.FileRedirectionAst]) {
            if ($node.Location -is [System.Management.Automation.Language.VariableExpressionAst] -and
                $node.Location.VariablePath.UserPath -eq 'null') { continue }
            Add-OutputPath $result $node.Location $false
            continue
        }
        $name = $node.GetCommandName()
        if (!$name) { $result.Unknown = $true; continue }
        # Only bind already-loaded system cmdlets. No discovery in the working copy.
        if ($name.Contains('\')) {
            $module, $short = $name.Split('\', 2)
            if ($module -notin 'Microsoft.PowerShell.Management','Microsoft.PowerShell.Utility') { continue }
            $name = $short
        }
        if ($name.IndexOfAny([char[]]'/:*?[]') -ge 0) { continue }
        $info = Get-Command -Name $name -CommandType Cmdlet,Alias -ListImported -ErrorAction Ignore
        if ($info -is [System.Management.Automation.AliasInfo]) { $info = $info.ResolvedCommand }
        if (!$info -or $info.ModuleName -notin 'Microsoft.PowerShell.Management','Microsoft.PowerShell.Utility') { continue }
        if ($info.Noun -eq 'Location') { if ($info.Verb -ne 'Get') { $moves = $true }; continue }
        if ($info.Verb -notin 'Set','Add','Clear','Remove','New','Rename','Move','Copy','Out','Tee','Export','Convert','Expand') { continue }
        $names = switch ($info.Verb) {
            'Copy' { 'Destination' }
            'Export' { 'Path','LiteralPath','FilePath' }
            default { 'Path','LiteralPath','FilePath','Destination','DestinationPath' }
        }
        if (!($names | Where-Object { $info.Parameters.ContainsKey($_) })) { continue }
        $bound = [System.Management.Automation.Language.StaticParameterBinder]::BindCommand($node, $true)
        $found = $false
        foreach ($key in $names) {
            $arg = $bound.BoundParameters[$key]
            if (!$arg) { continue }
            $found = $true
            Add-OutputPath $result $arg.Value ($key -eq 'LiteralPath')
        }
        if (!$found -or $bound.BindingExceptions.Count -or $bound.BoundParameters.ContainsKey('NewName') -or
            $bound.BoundParameters.ContainsKey('Name')) { $result.Unknown = $true }
    }
    if ($moves -and $result.Paths.Count) { $result.Unknown = $true; $result.Paths.Clear() }
    return $result
}

foreach ($source in $requests.commands) {
    $result = Get-OutputTargets $source
    [Console]::WriteLine((ConvertTo-Json -InputObject $result -Compress -Depth 4))
}
