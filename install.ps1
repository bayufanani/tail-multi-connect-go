[CmdletBinding()]
param([switch]$Uninstall)
$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSEdition -ne 'Desktop') {
    $opts = @()
    if ($Uninstall) { $opts += '-Uninstall' }
    & "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File $PSCommandPath @opts
    if ($LASTEXITCODE) { throw 'Windows PowerShell setup failed.' }
    return
}
$me = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
if (!$me.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    $argsList = "-NoProfile -ExecutionPolicy Bypass -File `"$PSCommandPath`""
    if ($Uninstall) { $argsList += ' -Uninstall' }
    $process = Start-Process "$PSHOME\powershell.exe" -ArgumentList $argsList -Verb RunAs -Wait -PassThru
    if ($process.ExitCode) { throw "Setup failed ($($process.ExitCode)). Run from an administrator PowerShell for details." }
    return
}
if (![Environment]::Is64BitProcess) { throw 'Use 64-bit Windows PowerShell.' }

$name = 'TailMultiConnect'
$dest = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'Tail Multi Connect'
$data = Join-Path $dest 'Data'
$gui = Join-Path $dest 'TailMultiConnect.exe'
$binary = '"' + (Join-Path $dest 'TailMultiConnectService.exe') + '"'
$files = 'TailMultiConnectService.exe','TailMultiConnect.exe','wintun.dll','Wintun-LICENSE.txt','install.ps1','uninstall.ps1'
$sc = "$env:SystemRoot\System32\sc.exe"
$reg = "$env:SystemRoot\System32\reg.exe"

function Protect-Folder($path, [bool]$public) {
    $acl = New-Object Security.AccessControl.DirectorySecurity
    $sddl = 'O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)'
    if ($public) { $sddl += '(A;OICI;0x1200a9;;;BU)' }
    $acl.SetSecurityDescriptorSddlForm($sddl)
    if (Test-Path -LiteralPath $path) {
        $item = Get-Item -LiteralPath $path -Force
        $old = Get-Acl -LiteralPath $path
        $trusted = 'S-1-5-18','S-1-5-32-544','S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464'
        if (!$item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -or
            $old.GetOwner([Security.Principal.SecurityIdentifier]).Value -notin $trusted) {
            throw "Untrusted directory: $path. Move it aside and inspect it first."
        }
        foreach ($rule in $old.GetAccessRules($true,$true,[Security.Principal.SecurityIdentifier])) {
            if ($rule.AccessControlType -eq 'Allow' -and $rule.IdentityReference.Value -notin $trusted -and
                $rule.IdentityReference.Value -ne 'S-1-3-0' -and ($rule.FileSystemRights -band 0x500d0156)) {
                throw "Unsafe write access on $path. Inspect it before continuing."
            }
        }
        Set-Acl -LiteralPath $path -AclObject $acl
    } else {
        [IO.Directory]::CreateDirectory($path,$acl) | Out-Null
    }
}

function Stop-Tmc {
    $service = Get-Service -Name $name -ErrorAction SilentlyContinue
    if ($service -and $service.Status -ne 'Stopped') {
        if ($service.Status -ne 'StopPending') { $service.Stop() }
        $service.WaitForStatus('Stopped',[timespan]::FromMinutes(3))
    }
}

function Remove-Tmc {
    & $sc delete $name
    if ($LASTEXITCODE) { throw 'Cannot remove service.' }
}

# Use the SID from each old task, including when UAC used a different admin.
function Set-StartupForProfile($profile, [bool]$enable) {
    $hive = $profile.SID
    $mounted = $false
    if (![Microsoft.Win32.Registry]::Users.GetSubKeyNames().Contains($hive)) {
        $file = Join-Path $profile.LocalPath 'NTUSER.DAT'
        if (!(Test-Path -LiteralPath $file)) { throw "Cannot find profile for $hive" }
        $hive = 'TMC-' + [guid]::NewGuid().ToString()
        & $reg load "HKU\$hive" $file | Out-Null
        if ($LASTEXITCODE) { throw "Cannot load profile for $($profile.SID)" }
        $mounted = $true
    }
    try {
        $path = "$hive\Software\Microsoft\Windows\CurrentVersion\Run"
        if ($enable) { $key = [Microsoft.Win32.Registry]::Users.CreateSubKey($path) }
        else { $key = [Microsoft.Win32.Registry]::Users.OpenSubKey($path,$true) }
        if ($key) {
            try {
                if ($enable) { $key.SetValue($name,('"' + $gui + '"')) }
                else { $key.DeleteValue($name,$false) }
            } finally { $key.Dispose() }
        }
    } finally {
        if ($mounted) {
            & $reg unload "HKU\$hive" | Out-Null
            if ($LASTEXITCODE) { throw "Cannot unload $hive" }
        }
    }
}

function Update-Startup {
    $profiles = Get-CimInstance Win32_UserProfile | Where-Object { !$_.Special -and $_.LocalPath -and $_.SID -match '^S-1-[0-9-]+$' }
    $tasks = Get-ScheduledTask | Where-Object { $_.TaskPath -eq '\' -and $_.TaskName -match '^Tail Multi Connect - S-1-[0-9-]+$' }
    foreach ($task in $tasks) {
        $sid = $task.TaskName.Substring('Tail Multi Connect - '.Length)
        if (!$Uninstall -and $task.State -ne 'Disabled') {
            $profile = $profiles | Where-Object SID -eq $sid
            if (!$profile) { throw "Cannot migrate startup for $sid" }
            Disable-ScheduledTask -InputObject $task | Out-Null
            try { Set-StartupForProfile $profile $true }
            catch { Enable-ScheduledTask -InputObject $task | Out-Null; throw }
        }
        Unregister-ScheduledTask -TaskName $task.TaskName -TaskPath '\' -Confirm:$false
    }
    if ($Uninstall) {
        foreach ($profile in $profiles) { Set-StartupForProfile $profile $false }
    }
}

if (Get-Process -Name TailMultiConnect -ErrorAction SilentlyContinue) {
    throw 'Use Quit in the tray in all sessions before running setup.'
}
$old = Get-CimInstance Win32_Service -Filter "Name='$name'"
if ($old -and ($old.PathName -ne $binary -or $old.StartName -ne 'LocalSystem')) {
    throw 'Another service uses the TailMultiConnect name. Check its configuration.'
}
if ($Uninstall) {
    Stop-Tmc
    Update-Startup
    if ($old) { Remove-Tmc }
    if (Test-Path -LiteralPath $dest) {
        Protect-Folder $dest $true
        foreach ($file in $files) {
            $path = Join-Path $dest $file
            if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Force }
        }
    }
    Write-Host "Uninstalled. Account data retained in $data"
    return
}

Protect-Folder $dest $true
Protect-Folder $data $false
$stage = Join-Path $dest ([guid]::NewGuid().ToString())
$backup = Join-Path $stage 'previous'
New-Item -ItemType Directory -Path $backup -Force | Out-Null
$installed = @()
$created = $false
$keep = $false
try {
    foreach ($file in $files) { Copy-Item -LiteralPath (Join-Path $PSScriptRoot $file) -Destination $stage }
    Stop-Tmc
    try {
        foreach ($file in $files) {
            $path = Join-Path $dest $file
            if (Test-Path -LiteralPath $path) { Move-Item -LiteralPath $path -Destination $backup }
            $installed += $file
            Move-Item -LiteralPath (Join-Path $stage $file) -Destination $dest
        }
        if (!$old) {
            New-Service -Name $name -DisplayName 'Tail Multi Connect' -BinaryPathName $binary -StartupType Automatic | Out-Null
            $created = $true
        } else { Set-Service -Name $name -StartupType Automatic }
        Start-Service -Name $name
        (Get-Service $name).WaitForStatus('Running',[timespan]::FromSeconds(30))
    } catch {
        $failure = $_
        $keep = $true
        Stop-Tmc
        if ($created) { Remove-Tmc }
        foreach ($file in $installed) {
            $path = Join-Path $dest $file
            if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Force }
            $previous = Join-Path $backup $file
            if (Test-Path -LiteralPath $previous) { Move-Item -LiteralPath $previous -Destination $dest }
        }
        if ($old -and $old.State -eq 'Running') { Start-Service $name }
        $keep = $false
        throw $failure
    }
} finally {
    if ($keep) { Write-Warning "Check backup in $backup" }
    else { Remove-Item -LiteralPath $stage -Recurse -Force }
}
Update-Startup
Write-Host "Installed. Start $gui as your normal user."