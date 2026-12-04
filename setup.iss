; ==================================================
#define AppVersion "3.3.0"
#define BuildNumber "144"
; ==================================================

#define FullVersion AppVersion + "." + BuildNumber

[Setup]
AppName=Solian
AppVersion={#AppVersion}
AppPublisher=Solsynth
AppPublisherURL=https://solsynth.dev
AppSupportURL=https://kb.solsynth.dev/zh/solar-network
AppUpdatesURL=https://github.com/Solsynth/Solian/releases
AppCopyright=Copyright © 2025 Solsynth
VersionInfoVersion={#FullVersion}
UninstallDisplayName=Solian
UninstallDisplayIcon={app}\Solian.exe

DefaultDirName={commonpf}\Solian
; Reuse the directory of an existing installation so an unattended update
; (/SILENT) replaces the same files the running build came from.
UsePreviousAppDir=yes

OutputDir=.\Installer
OutputBaseFilename=windows-x86_64-setup
SetupIconFile=.\assets\icons\icon.ico  

Compression=lzma2/ultra64
SolidCompression=yes
LZMAUseSeparateProcess=yes
LZMANumBlockThreads=4

; Force-close a still-running Solian through the Restart Manager instead of
; pausing for confirmation: the in-app updater spawns Setup detached and
; force-exits right after, so an unattended upgrade must never stall on the
; tearing-down instance, and manual upgrades must not ask about an instance
; parked in the tray.
CloseApplications=force

ArchitecturesAllowed=x64compatible
PrivilegesRequired=admin

[Files]
Source: ".\build\windows\x64\runner\Release\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\Solian"; Filename: "{app}\Solian.exe";IconFilename: "{app}\Solian.exe"
Name: "{group}\{cm:UninstallProgram,Solian}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\Solian"; Filename: "{app}\Solian.exe"; Tasks: desktopicon

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Run]
Filename: "{app}\Solian.exe"; Description: "Launch Solian"; Flags: nowait postinstall skipifsilent
; The updater spawns Setup detached and force-exits immediately, and the
; PrepareToInstall hook below guarantees Solian.exe is fully gone before
; [Files] runs, so relaunch the freshly written build here with the original,
; non-elevated user token (RestartApplications never brings it back: the
; Flutter Windows runner never calls RegisterApplicationRestart).
Filename: "{app}\Solian.exe"; Flags: nowait runasoriginaluser skipifnotsilent

[Code]
const
  AppImageName = 'Solian.exe';

/// Returns True when a process named Solian.exe is running. tasklist's
/// filtered output is piped through find so the exit code reports the match:
/// find returns 0 when the image name appears and 1 when it does not.
function IsAppRunning: Boolean;
var
  ResultCode: Integer;
begin
  Result :=
    Exec(
      'cmd.exe',
      '/C tasklist /FI "IMAGENAME eq ' + AppImageName + '" /NH | find /I "' +
        AppImageName + '" > NUL',
      '',
      SW_HIDE,
      ewWaitUntilTerminated,
      ResultCode,
    ) and (ResultCode = 0);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  I: Integer;
  ResultCode: Integer;
begin
  Result := '';
  if not IsAppRunning then
    Exit;

  // The updater may have spawned Setup while its instance was still tearing
  // down, and a manual upgrade can start while the app sits in the tray (the
  // Restart Manager covers the windowed instance; this covers the rest).
  // Wait a few seconds for a graceful exit so the executable is unlocked by
  // the time [Files] runs, then fall back to a hard kill of the whole tree
  // so no helper keeps a DLL locked.
  Log(AppImageName + ' is still running; waiting for it to exit');
  for I := 1 to 10 do
  begin
    Sleep(500);
    if not IsAppRunning then
      Exit;
  end;

  Log(AppImageName + ' did not exit in time; force terminating it');
  Exec(
    ExpandConstant('{sys}\taskkill.exe'),
    '/F /T /IM ' + AppImageName,
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode,
  );
end;

[UninstallDelete]
Type: files; Name: "{group}\Solian.lnk" ;
Type: files; Name: "{autodesktop}\Solian.lnk" ;
