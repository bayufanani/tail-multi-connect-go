$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$arch = go env GOARCH
if ($arch -ne 'amd64' -and $arch -ne 'arm64') { throw "Unsupported architecture: $arch" }
New-Item -ItemType Directory -Force bin | Out-Null
$tmp = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))
try {
    $zip = Join-Path $tmp 'wintun.zip'
    Invoke-WebRequest -UseBasicParsing https://www.wintun.net/builds/wintun-0.14.1.zip -OutFile $zip
    if ((Get-FileHash $zip).Hash -ne '07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51') { throw 'Wintun SHA256 mismatch' }
    Expand-Archive $zip -DestinationPath $tmp
    Copy-Item "$tmp\wintun\bin\$arch\wintun.dll" bin
    Copy-Item "$tmp\wintun\LICENSE.txt" bin\Wintun-LICENSE.txt
} finally {
    Remove-Item -Recurse -Force $tmp
}
go build -trimpath -ldflags '-H=windowsgui' -o bin\TailMultiConnect.exe ./cmd/tail-multi-connect
if ($LASTEXITCODE) { throw 'Go build failed' }