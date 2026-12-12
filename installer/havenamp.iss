; Skrip Inno Setup 6 untuk HavenAMP (mendukung mode Core dan Full lewat /DFullBuild)
; Cara kompilasi:
;   Core: ISCC.exe /DAppVersion="1.4.1" installer\havenamp.iss
;   Full: ISCC.exe /DAppVersion="1.4.1" /DFullBuild installer\havenamp.iss

#ifndef AppVersion
  #define AppVersion "1.4.1"
#endif

#define AppName "HavenAMP"
#define AppPublisher "myubitanfidz"
#define AppURL "https://github.com/myubitanfidz/HavenAMP"
#define AppExeName "HavenAMP.exe"
#define HelperExeName "havenamp-hosts.exe"

#ifdef FullBuild
  #define EditionTag "full"
  #define EditionLabel "Full"
#else
  #define EditionTag "core"
  #define EditionLabel "Core"
#endif

[Setup]
AppId={{8E4F2C91-5B3A-4D7E-9A1C-3F6B8D2E4A10}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion} ({#EditionLabel})
AppPublisher={#AppPublisher}
AppPublisherURL={#AppURL}
AppSupportURL={#AppURL}/issues
AppUpdatesURL={#AppURL}/releases

DefaultDirName=C:\HavenAMP
DisableDirPage=no
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes

OutputDir=..\dist
OutputBaseFilename=HavenAMP-v{#AppVersion}-{#EditionTag}-windows-amd64-setup
SetupIconFile=..\build\windows\icon.ico
UninstallDisplayIcon={app}\{#AppExeName}
UninstallDisplayName={#AppName} {#AppVersion}

ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog

Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern

CloseApplications=force
CloseApplicationsFilter=HavenAMP.exe,havenamp-hosts.exe
RestartApplications=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Dirs]
Name: "{app}\www"
Name: "{app}\runtime\bin"
Name: "{app}\runtime\bin\php"
Name: "{app}\runtime\bin\mysql"
Name: "{app}\runtime\bin\nginx"
Name: "{app}\runtime\bin\adminer"

[Files]
Source: "..\build\bin\{#AppExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\build\bin\{#HelperExeName}"; DestDir: "{app}"; Flags: ignoreversion

#ifdef FullBuild
Source: "..\build\bin\runtime\bin\*"; DestDir: "{app}\runtime\bin"; Excludes: "*.ini,*.conf"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\build\bin\runtime\bin\*.ini"; DestDir: "{app}\runtime\bin"; Flags: onlyifdoesntexist recursesubdirs createallsubdirs
Source: "..\build\bin\runtime\bin\*.conf"; DestDir: "{app}\runtime\bin"; Flags: onlyifdoesntexist recursesubdirs createallsubdirs
#endif

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExeName}"
Name: "{group}\Uninstall {#AppName}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExeName}"; Description: "{cm:LaunchProgram,{#StringChange(AppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: filesandordirs; Name: "{app}\logs"
Type: filesandordirs; Name: "{app}\tmp"
Type: files; Name: "{app}\*.log"
Type: files; Name: "{app}\*.pid"

[Code]
function InitializeSetup(): Boolean;
var
  ResultCode: Integer;
begin
  Exec('taskkill.exe', '/IM HavenAMP.exe /T', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Result := True;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  ResultCode: Integer;
begin
  if CurUninstallStep = usUninstall then
  begin
    Exec('taskkill.exe', '/F /IM HavenAMP.exe /T', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
    Exec('taskkill.exe', '/F /IM nginx.exe /T', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
    Exec('taskkill.exe', '/F /IM php-cgi.exe /T', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
    Exec('taskkill.exe', '/F /IM mysqld.exe /T', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  end;
end;
