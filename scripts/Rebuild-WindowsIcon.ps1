#requires -Version 7.0
# Пересобирает ресурс значка Windows (cmd/preferans/bullet_windows_amd64.syso) из native/windows/bullet.ico.
# Сами картинки рисует scripts/render-icons.mjs из native/windows/icon.svg.
# Компилятор ресурсов: windres из MinGW-w64 (-Mingw, tools.mingw или PATH).
param([string]$Mingw = '')
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
. (Join-Path $PSScriptRoot 'Build-Config.ps1')
$local = Read-LocalBuildConfig $root
$Mingw = Resolve-BuildTool $Mingw $local 'mingw' 'MINGW' ''
$destination = Join-Path $root 'cmd/preferans/bullet_windows_amd64.syso'
Push-Location (Join-Path $root 'native/windows')
try {
    $windres = @($Mingw, (Join-Path $Mingw 'bin'), (Join-Path $Mingw 'mingw64\bin')) | Where-Object { $_ } |
        ForEach-Object { Join-Path $_ 'windres.exe' } | Where-Object { Test-Path -LiteralPath $_ } | Select-Object -First 1
    if (!$windres) { $windres = (Get-Command windres -ErrorAction SilentlyContinue).Source }
    if (!$windres) { throw 'Не найден windres.exe: укажите -Mingw или tools.mingw.' }
    & $windres -O coff -F pe-x86-64 -i bullet.rc -o $destination
    if ($LASTEXITCODE -ne 0) { throw 'Windows resource compilation failed.' }
} finally { Pop-Location }