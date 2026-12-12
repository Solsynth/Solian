; ==================================================
; Installer version, taken from pubspec.yaml -- the same file Flutter uses to
; stamp the version into Solian.exe -- so the two can never drift and there is
; nothing to bump by hand here.
;
; A build may still override it with
;   ISCC /DAppVersion=<x.y.z> /DBuildNumber=<n> setup.iss
; as an escape hatch when pubspec.yaml cannot be read. ISPP's #define deletes an
; existing variable before assigning it, so a command-line define only survives
; if the script's #defines stay inside #ifndef.
;
; ISPP cannot read a whole file at once (FileRead returns one line), hence the
; loop. It walks to EOF and keeps the single top-level `version:` line.
#ifndef AppVersion
#define PubspecHandle FileOpen('pubspec.yaml')
#if PubspecHandle == 0
#error setup.iss could not open pubspec.yaml. Run ISCC from the repository root, or pass /DAppVersion=x.y.z /DBuildNumber=n.
#endif
#define LineText ''
#define VersionLine ''
#define LineIndex 0
#for {LineIndex = 0; !FileEof(PubspecHandle); LineIndex = LineIndex + 1} LineText = Trim(FileRead(PubspecHandle)), VersionLine = VersionLine + (Pos('version:', LineText) == 1 ? LineText : '')
#if VersionLine == ''
#error No top-level 'version:' line found in pubspec.yaml.
#endif
#define VersionText Trim(Copy(VersionLine, Len('version:') + 1, Len(VersionLine)))
#if Pos('+', VersionText) == 0
#error The version in pubspec.yaml must be written as 'version: 1.2.3+4'.
#endif
#define AppVersion Copy(VersionText, 1, Pos('+', VersionText) - 1)
#ifndef BuildNumber
#define BuildNumber Copy(VersionText, Pos('+', VersionText) + 1, Len(VersionText))
#endif
#endif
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
; Without this, Inno Setup leaves DefaultGroupName empty and drops the
; shortcuts straight into the Programs folder, which Windows renders as an
; unnamed "(Default)" group in the Start menu.
DefaultGroupName=Solian
; Keep the group name above but skip the extra wizard page so interactive
; installs stay one click; /SILENT never shows it anyway.
DisableProgramGroupPage=yes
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

[InstallDelete]
; Builds from before DefaultGroupName existed left a loose Solian.lnk in the
; Programs folder root. Drop it on upgrade so the Start menu only shows the
; Solian group instead of both.
Type: files; Name: "{commonprograms}\Solian.lnk"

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
      ResultCode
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
    ResultCode
  );
end;

[UninstallDelete]
Type: files; Name: "{group}\Solian.lnk" ;
Type: files; Name: "{autodesktop}\Solian.lnk" ;
