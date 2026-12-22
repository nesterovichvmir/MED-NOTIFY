#define AppName "MED-NOTIFY — консилиумы"
#define AppVersion "1.0.1"
#define AppPublisher "MED-NOTIFY"
#define AppExeName "med-notify-conference.exe"
#define SourceRoot "..\.."

[Setup]
AppId={{B1A2C3D4-E5F6-47A8-9012-3456789ABCDE}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher={#AppPublisher}
DefaultDirName={localappdata}\Programs\MED-NOTIFY Conference
DefaultGroupName=MED-NOTIFY
UninstallDisplayName={#AppName}
UninstallDisplayIcon={app}\{#AppExeName}
OutputDir=..\..\dist
OutputBaseFilename=MED-NOTIFY-Conference-Setup
SetupIconFile=
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64
PrivilegesRequired=lowest
DisableProgramGroupPage=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
Compression=lzma2
SolidCompression=yes
Uninstallable=yes

[Languages]
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"

[Tasks]
Name: "startmenuicon"; Description: "Создать ярлык в меню «Пуск»"; GroupDescription: "Дополнительные ярлыки:"; Flags: checkedonce

[Files]
Source: "{#SourceRoot}\dist\{#AppExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceRoot}\conference.sql"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceRoot}\unsigned_semd.sql"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExeName}"; Tasks: startmenuicon
Name: "{group}\Удалить {#AppName}"; Filename: "{uninstallexe}"; Tasks: startmenuicon

[Run]
Filename: "{app}\{#AppExeName}"; Description: "Запустить MED-NOTIFY"; Flags: postinstall nowait skipifsilent

[UninstallDelete]
; Пользовательская конфигурация находится вне каталога установки и не удаляется.
