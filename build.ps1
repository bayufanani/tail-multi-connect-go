param([string]$OutputDirectory = 'bin', [switch]$Installer)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$arch = go env GOARCH
if ($arch -ne 'amd64' -and $arch -ne 'arm64') { throw "Unsupported architecture: $arch" }
# A running legacy client can hold both the executable and Wintun open.
if ($OutputDirectory -eq 'bin') {
    foreach ($file in 'wintun.dll','TailMultiConnect.exe','TailMultiConnectService.exe') {
        $path = Join-Path $OutputDirectory $file
        if (Test-Path -LiteralPath $path) {
            try { [IO.File]::Open((Resolve-Path $path).Path,'Open','ReadWrite','None').Dispose() }
            catch [IO.IOException] {
                $OutputDirectory = 'bin\package-' + (Get-Date -Format 'yyyyMMdd-HHmmss')
                Write-Warning "Output in use; building in $OutputDirectory"
                break
            }
        }
    }
}
New-Item -ItemType Directory -Force -Path $OutputDirectory | Out-Null
$tmp = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))
try {
    $zip = Join-Path $tmp 'wintun.zip'
    Invoke-WebRequest -UseBasicParsing https://www.wintun.net/builds/wintun-0.14.1.zip -OutFile $zip
    if ((Get-FileHash $zip).Hash -ne '07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51') { throw 'Wintun SHA256 mismatch' }
    Expand-Archive $zip -DestinationPath $tmp
    Copy-Item "$tmp\wintun\bin\$arch\wintun.dll" $OutputDirectory
    Copy-Item "$tmp\wintun\LICENSE.txt" (Join-Path $OutputDirectory 'Wintun-LICENSE.txt')
} finally {
    Remove-Item -Recurse -Force $tmp
}
go build -trimpath -ldflags '-H=windowsgui' -o (Join-Path $OutputDirectory 'TailMultiConnect.exe') ./cmd/tail-multi-connect
if ($LASTEXITCODE) { throw 'Go build failed' }

$define = Select-String -Path installer.iss -Pattern '^#define ReleaseVersion "(\d+\.\d+\.\d+)"$'
if (!$define) { throw 'Missing ReleaseVersion in installer.iss' }
$version = $define.Matches[0].Groups[1].Value
go build -trimpath -tags ts_omit_logtail -ldflags "-X main.releaseVersion=v$version" -o (Join-Path $OutputDirectory 'TailMultiConnectService.exe') ./cmd/tail-multi-connect-service
if ($LASTEXITCODE) { throw 'Service build failed' }
Copy-Item install.ps1,uninstall.ps1 -Destination $OutputDirectory

foreach ($file in 'TailMultiConnect.exe','TailMultiConnectService.exe','wintun.dll') {
    $reader = [IO.BinaryReader]::new([IO.File]::OpenRead((Resolve-Path (Join-Path $OutputDirectory $file)).Path))
    try {
        $reader.BaseStream.Position = 0x3c
        $reader.BaseStream.Position = $reader.ReadInt32() + 4
        $expected = if ($arch -eq 'amd64') { 0x8664 } else { 0xaa64 }
        if ($reader.ReadUInt16() -ne $expected) { throw "Wrong architecture: $file" }
    } finally { $reader.Dispose() }
}
Write-Host "Built $arch package in $((Resolve-Path $OutputDirectory).Path)"

if ($Installer) {
    $compiler = "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
    if (!(Test-Path -LiteralPath $compiler)) { $compiler = (Get-Command ISCC.exe).Source }
    & $compiler /Q "/DPackage=$((Resolve-Path $OutputDirectory).Path)" "/DArch=$arch" installer.iss
    if ($LASTEXITCODE) { throw 'Installer build failed' }
}
