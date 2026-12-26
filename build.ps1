param(
    [ValidateSet('All','Web','Windows','Android','Test')][string]$Target = 'All',
    [string]$AndroidSdk = '',
[string]$Mingw = '',
    [string]$Gradle = '',
    [switch]$SkipWeb,
    [switch]$Emulator,
        [int]$VersionCode = 0,
    [string]$VersionName = '',
    [string]$WindowsOutput = '',
    [switch]$Public,
    [string]$LocalConfig = ''
)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
. (Join-Path $PSScriptRoot 'scripts/Build-Config.ps1')
$localSettings = Read-LocalBuildConfig $PSScriptRoot $LocalConfig $Public.IsPresent
$AndroidSdk = Resolve-BuildTool $AndroidSdk $localSettings 'androidSdk' 'ANDROID_HOME'
if (!$AndroidSdk) { $AndroidSdk = $env:ANDROID_SDK_ROOT }
if (!$AndroidSdk -and $env:LOCALAPPDATA) { $AndroidSdk = Join-Path $env:LOCALAPPDATA 'Android/Sdk' }
$Mingw = Resolve-BuildTool $Mingw $localSettings 'mingw' 'MINGW' 'gcc'
if ($Mingw -and (Test-Path -LiteralPath $Mingw -PathType Leaf)) { $Mingw = Split-Path $Mingw -Parent }
$Gradle = Resolve-BuildTool $Gradle $localSettings 'gradle' 'GRADLE' ''
if ($Public -and $SkipWeb) { throw '-Public requires a fresh WebUI build; remove -SkipWeb.' }
Write-BuildNetwork $PSScriptRoot $localSettings
if ($VersionCode -le 0) { $VersionCode = [int][DateTimeOffset]::UtcNow.ToUnixTimeSeconds() }
if (!$VersionName) {
    # Номер версии релиза хранится в файле VERSION (например, 2.0.0).
    $versionFile = Join-Path $PSScriptRoot 'VERSION'
    $VersionName = if (Test-Path -LiteralPath $versionFile) { (Get-Content -LiteralPath $versionFile -Raw).Trim() } else { "0.1.$VersionCode" }
}
function Check { if ($LASTEXITCODE -ne 0) { throw "Команда завершилась с кодом $LASTEXITCODE" } }
New-Item -ItemType Directory -Force .build,dist | Out-Null
if (!$SkipWeb -and $Target -in @('All','Web','Windows','Android')) {
    Push-Location web
    try { $env:PREFERANS_VERSION = $VersionName; & npm.cmd ci; Check; & npm.cmd run build; Check } finally { Remove-Item Env:PREFERANS_VERSION -ErrorAction SilentlyContinue; Pop-Location }
}
if ($Target -in @('All','Test')) {
    & go test ./internal/...; Check
}
if ($Target -in @('All','Windows')) {
    # MinGW-w64 (WinLibs/MSYS2): -Mingw or tools.mingw names the directory with gcc.exe/g++.exe,
    # its parent or the mingw64 directory; without them gcc is taken from PATH.
    if (!$Mingw) { throw 'Нужен MinGW-w64: укажите -Mingw, tools.mingw в project.local.json, MINGW или добавьте gcc в PATH.' }
    $mingwBin = ''
    foreach ($candidate in @($Mingw, (Join-Path $Mingw 'bin'), (Join-Path $Mingw 'mingw64\bin'))) {
        if (Test-Path -LiteralPath (Join-Path $candidate 'g++.exe')) { $mingwBin = $candidate; break }
    }
    if (!$mingwBin) { throw "В '$Mingw' не найден g++.exe (укажите каталог bin компилятора MinGW-w64)" }
    $cc = Join-Path $mingwBin 'gcc.exe'
    $cxx = Join-Path $mingwBin 'g++.exe'
    $oldCC=$env:CC; $oldCXX=$env:CXX; $oldCGO=$env:CGO_ENABLED; $oldFlags=$env:CGO_CXXFLAGS; $oldPath=$env:PATH
    $windowsName = 'dist/Preferans.exe'
    if ($WindowsOutput) { $windowsName = $WindowsOutput }
    # GCC adds -mwindows for windowsgui itself; -static links libstdc++, libgcc and winpthread into the exe.
    $linkFlags = '-H windowsgui -extldflags=-static -X preferans/internal/app.Version=' + $VersionName
    $env:PATH = $mingwBin + ';' + $env:PATH
    try { $env:CC=$cc; $env:CXX=$cxx; $env:CGO_ENABLED='1'; $env:CGO_CXXFLAGS='-O2 -g -I'+(Join-Path $PSScriptRoot 'native/include'); & go build -buildvcs=false -trimpath -ldflags $linkFlags -o $windowsName ./cmd/preferans; Check }
    finally { $env:CC=$oldCC; $env:CXX=$oldCXX; $env:CGO_ENABLED=$oldCGO; $env:CGO_CXXFLAGS=$oldFlags; $env:PATH=$oldPath }
    [ordered]@{sha256=(Get-FileHash -LiteralPath $windowsName -Algorithm SHA256).Hash.ToLowerInvariant()} |
        ConvertTo-Json | Set-Content -LiteralPath ([IO.Path]::ChangeExtension($windowsName, '.build.json')) -Encoding utf8NoBOM
}
if ($Target -in @('All','Android')) {
    if (!$AndroidSdk -or !(Test-Path -LiteralPath (Join-Path $AndroidSdk 'ndk'))) { throw 'Set -AndroidSdk, ANDROID_HOME or tools.androidSdk in project.local.json; SDK with NDK is required.' }
    $oldSDK=$env:ANDROID_HOME; $oldNDK=$env:ANDROID_NDK_HOME; $oldPath=$env:PATH
    try {
        $env:ANDROID_HOME=$AndroidSdk
        $env:ANDROID_NDK_HOME=(Get-ChildItem (Join-Path $AndroidSdk 'ndk') -Directory | Sort-Object Name -Descending | Select-Object -First 1).FullName
        New-Item -ItemType Directory -Force android/app/libs | Out-Null
        & go build -buildvcs=false -o .build/gobind.exe golang.org/x/mobile/cmd/gobind; Check
        $env:PATH=(Join-Path $PSScriptRoot '.build')+';'+$env:PATH
        # anet v0.0.5 (Pion's Android interface discovery) uses net.zoneCache.
        $mobileTarget='android/arm64'; $androidAbi='arm64-v8a'; $apkName='Preferans.apk'
        if ($Emulator) { $mobileTarget='android/amd64'; $androidAbi='x86_64'; $apkName='Preferans-emulator.apk' }
        & go tool gomobile bind -target $mobileTarget -androidapi 26 -ldflags ("-checklinkname=0 -s -w -X preferans/internal/app.Version=$VersionName") -o android/app/libs/preferans.aar ./mobile; Check
        if (!$Gradle) { $Gradle = Join-Path $PSScriptRoot 'android/gradlew.bat' }
        & $Gradle -p android "-PpreferansAbi=$androidAbi" "-PpreferansVersionCode=$VersionCode" "-PpreferansVersionName=$VersionName" assembleDebug --console=plain; Check
        Copy-Item -LiteralPath android/app/build/outputs/apk/debug/app-debug.apk -Destination (Join-Path 'dist' $apkName)
    } finally { $env:ANDROID_HOME=$oldSDK; $env:ANDROID_NDK_HOME=$oldNDK; $env:PATH=$oldPath }
}
