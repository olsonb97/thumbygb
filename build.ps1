param(
    [string]$PicoSdk = $env:PICO_SDK_PATH,
    [string]$ArmBin,
    [string]$BuildDir = "$PSScriptRoot\build",
    [switch]$ClientOnly
)

$ErrorActionPreference = 'Stop'
$BuildDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($BuildDir)
$firmware = Join-Path $BuildDir 'ThumbyGB.bin'

if (!$ClientOnly) {
    if (!$PicoSdk) { throw 'Supply -PicoSdk or set PICO_SDK_PATH.' }
    $oldPath = $env:Path
    $oldSdk = $env:PICO_SDK_PATH
    try {
        $env:PICO_SDK_PATH = (Resolve-Path -LiteralPath $PicoSdk).Path
        if ($ArmBin) { $env:Path = "$ArmBin;$oldPath" }
        cmake -S $PSScriptRoot -B $BuildDir -G Ninja -DCMAKE_BUILD_TYPE=Release -DTHUMBY_PROFILE=yellow
        if ($LASTEXITCODE) { throw 'CMake configuration failed.' }
        cmake --build $BuildDir --parallel
        if ($LASTEXITCODE) { throw 'Firmware build failed.' }
    } finally {
        $env:Path = $oldPath
        $env:PICO_SDK_PATH = $oldSdk
    }
}

if (!(Test-Path -LiteralPath $firmware -PathType Leaf)) {
    throw 'Build the firmware before using -ClientOnly.'
}

$project = Join-Path $PSScriptRoot 'client\ThumbyGB.csproj'
dotnet build $project -c Release -o "$BuildDir\client" "-p:FirmwarePath=$firmware" `
    "-p:BaseIntermediateOutputPath=$BuildDir\obj/" --nologo
if ($LASTEXITCODE) { throw 'Windows app build failed.' }
Copy-Item -LiteralPath "$BuildDir\client\ThumbyGB.exe" -Destination $BuildDir -Force
Copy-Item -LiteralPath "$PSScriptRoot\NOTICES.txt" -Destination $BuildDir -Force
Write-Host "Built $BuildDir\ThumbyGB.exe"
