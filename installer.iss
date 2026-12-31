#define AppName "Tail Multi Connect"
#define ReleaseVersion "1.1.0"
#if GetEnv("TMC_BUILD_NUMBER") != ""
  #define Version ReleaseVersion + "." + GetEnv("TMC_BUILD_NUMBER")
#else
  #define Version ReleaseVersion
#endif
#define Icon "cmd\tail-multi-connect\tray.ico"
#if Arch == "amd64"
  #define Platform "x64"
  #define Target "x64os"
#else
  #define Platform "arm64"
  #define Target "arm64"
#endif

[Setup]
AppId=TailMultiConnect
AppName={#AppName}
AppVersion={#Version}
VersionInfoVersion={#Version}
DefaultDirName={commonpf64}\{#AppName}
DisableDirPage=yes
UsePreviousAppDir=no
DisableProgramGroupPage=yes
PrivilegesRequired=admin
ArchitecturesAllowed={#Target}
ArchitecturesInstallIn64BitMode={#Target}
WizardStyle=modern
SetupIconFile={#Icon}
UninstallDisplayIcon={app}\tray.ico
OutputDir={#Package}
OutputBaseFilename=TailMultiConnect-Setup-{#Version}-{#Platform}
Compression=lzma2
SolidCompression=yes
CloseApplications=no

[Tasks]
Name: desktopicon; Description: "{cm:CreateDesktopIcon}"; Flags: unchecked

[Files]
Source: "{#Package}\install.ps1"; Flags: dontcopy
Source: "{#Package}\uninstall.ps1"; Flags: dontcopy
Source: "{#Package}\Wintun-LICENSE.txt"; Flags: dontcopy
Source: "{#Package}\wintun.dll"; Flags: dontcopy
Source: "{#Package}\TailMultiConnect.exe"; Flags: dontcopy
Source: "{#Package}\TailMultiConnectService.exe"; Flags: dontcopy
Source: "{#Icon}"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{commonprograms}\{#AppName}"; Filename: "{app}\TailMultiConnect.exe"; IconFilename: "{app}\tray.ico"
Name: "{commondesktop}\{#AppName}"; Filename: "{app}\TailMultiConnect.exe"; IconFilename: "{app}\tray.ico"; Tasks: desktopicon

[Messages]
ReadyLabel1=Setup will install or update [name] and its automatic Windows service. Choose Quit from the tray in all Windows sessions before continuing. Active connections will be interrupted.
FinishedLabel=Setup has finished installing [name]. Open it from the Start menu as your regular Windows user.
ConfirmUninstall=Remove %1 and its Windows service? Account data will be kept. Choose Quit from the tray in all Windows sessions first.

[Code]
function RunScript(Script: String): String;
var
  Code: Integer;
  Output: TExecOutput;
begin
  Result := '';
  if not ExecAndCaptureOutput(ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
    '-NoProfile -NonInteractive -ExecutionPolicy Bypass -File "' + Script + '"',
    ExpandConstant('{sys}'), SW_HIDE, ewWaitUntilTerminated, Code, Output) then
    Result := SysErrorMessage(Code)
  else if Code <> 0 then begin
    Result := 'Tail Multi Connect setup failed. Quit the app in all sessions and retry.';
    if GetArrayLength(Output.StdErr) > 0 then
      Result := Result + #13#10 + Output.StdErr[0];
  end;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  if CompareText(ExpandConstant('{app}'), ExpandConstant('{commonpf64}\{#AppName}')) <> 0 then begin
    Result := 'Setup requires the default Program Files directory.';
    exit;
  end;
  ExtractTemporaryFiles('{tmp}\*');
  Result := RunScript(ExpandConstant('{tmp}\install.ps1'));
end;

procedure CurUninstallStepChanged(Step: TUninstallStep);
var
  Error: String;
begin
  if Step = usUninstall then begin
    Error := RunScript(ExpandConstant('{app}\uninstall.ps1'));
    if Error <> '' then
      RaiseException(Error);
  end;
end;
