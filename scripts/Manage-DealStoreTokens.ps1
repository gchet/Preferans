param(
    [Parameter(Mandatory = $true)][ValidateSet('Create', 'List', 'Revoke')][string]$Action,
    [string]$Name = '',
    [string]$Target = '',
    [ValidatePattern('^[a-zA-Z0-9_.@-]*$')][string]$Server = '',
    [ValidatePattern('^/[a-zA-Z0-9/_-]+$')][string]$RemoteBinary = '/usr/local/bin/preferans-dealstore',
    [ValidatePattern('^/[a-zA-Z0-9/_-]+$')][string]$DataDir = '/var/lib/preferans-dealstore',
    [ValidatePattern('^[a-zA-Z0-9_-]+$')][string]$ServiceUser = 'preferans'
)
$ErrorActionPreference = 'Stop'
$project = Split-Path $PSScriptRoot -Parent
. (Join-Path $PSScriptRoot 'Build-Config.ps1')
$localSettings = Read-LocalBuildConfig $project
if (!$Server -and $localSettings.deployment) { $Server = [string]$localSettings.deployment.server }
if (!$Server -or $Server -notmatch '^[a-zA-Z0-9_.@-]+$') { throw 'Specify -Server user@host or deployment.server in project.local.json.' }

function ConvertTo-RemoteArgument([string]$Value) {
    if ($null -eq $Value) { return '' }
    $trimmed = $Value.Trim()
    if ($trimmed.Length -eq 0) { throw 'The value must not be empty.' }
    if ($trimmed.Length -gt 64) { throw 'The value must be at most 64 characters.' }
    foreach ($ch in $trimmed.ToCharArray()) {
        if ([char]::IsControl($ch)) { throw 'Control characters are not allowed.' }
    }
    $bytes = [Text.Encoding]::UTF8.GetBytes($trimmed)
    return [Convert]::ToBase64String($bytes)
}

$base = "sudo -n -u $ServiceUser $RemoteBinary -data $DataDir token"
switch ($Action) {
    'Create' {
        $encoded = ConvertTo-RemoteArgument $Name
        $remote = $base + ' create "$(printf %s ' + [char]39 + $encoded + [char]39 + ' | base64 -d)"'
    }
    'Revoke' {
        $encoded = ConvertTo-RemoteArgument $Target
        $remote = $base + ' revoke "$(printf %s ' + [char]39 + $encoded + [char]39 + ' | base64 -d)"'
    }
    'List' {
        $remote = $base + ' list'
    }
}

& ssh $Server $remote
if ($LASTEXITCODE -ne 0) { throw 'Token management command failed. Check SSH access and passwordless sudo for the service user.' }
