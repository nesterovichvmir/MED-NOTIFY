#define MyAppName "MED-NOTIFY"
#define MyAppVersion "1.0.0"
#define MyAppPublisher "MED-NOTIFY"

[Setup]
AppId={{A7C91D32-6F84-4E2A-9B51-82D4E7C16A30}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\MED-NOTIFY
DefaultGroupName=MED-NOTIFY
DisableProgramGroupPage=yes
PrivilegesRequired=admin
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=dist
OutputBaseFilename=MED-NOTIFY-Setup
UninstallDisplayIcon={app}\med-notify.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes

[Languages]
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"

[Files]
Source: "dist\med-notify.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "dist\certs\ca.crt"; DestDir: "{app}\certs"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\MED-NOTIFY"; Filename: "{app}\med-notify.exe"; WorkingDir: "{app}"

[Code]
procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
  CertPath: String;
begin
  if CurStep = ssPostInstall then
  begin
    CertPath := ExpandConstant('{app}\certs\ca.crt');

    if not Exec(
      ExpandConstant('{sys}\certutil.exe'),
      '-addstore -f Root "' + CertPath + '"',
      '',
      SW_HIDE,
      ewWaitUntilTerminated,
      ResultCode
    ) then
    begin
      RaiseException('Could not start certutil to install the certificate.');
    end;

    if ResultCode <> 0 then
    begin
      RaiseException('Could not install MED-NOTIFY root certificate. Error code: ' + IntToStr(ResultCode));
    end;
  end;
end;
