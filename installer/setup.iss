; ClashMyGo Inno Setup 脚本
;
; 由 CI 在 Windows runner 上编译，版本号通过命令行注入：
;   ISCC.exe /DMyAppVersion=0.0.5 setup.iss
; 本地手动编译同上（需先装 Inno Setup 6）。
;
; 设计要点：
;   - 装到 %LOCALAPPDATA%\ClashMyGo，用户级安装，不弹 UAC、不需要管理员。
;   - 订阅数据存在 %APPDATA%\MeowGo（profiles.json + profiles/），卸载时保留，
;     这样重装/升级不丢订阅。
;   - 开机自启注册表项（HKCU\...\Run\MeowGo）在卸载时清理。
;   - 源文件来自 CI 解压后的 release zip（含干净配置），不含任何订阅凭证。

#ifndef MyAppVersion
  #define MyAppVersion "0.0.0"
#endif

#define MyAppName "ClashMyGo"
#define MyExeName "clash-mygo.exe"
#define MyAppPublisher "ClashMyGo"
#define MyAppURL "https://github.com/zhhzhfya/clash-mygo"
#define MyAppExeName "clash-mygo.exe"

; SourceDir 由 CI 通过 /D 传入，指向 release zip 解压后的目录。
; 里面是干净配置 + 内核 + exe，绝无订阅数据。
#ifndef SourceDir
  #define SourceDir "..\staging"
#endif

[Setup]
AppId={{8F3C2A1E-6D4B-4C7E-9A52-1B0E5D8F7C30}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppUpdatesURL={#MyAppURL}
; 用户级安装：装到 %LOCALAPPDATA%\Programs\ClashMyGo，无需管理员权限。
DefaultDirName={autopf}\{#MyAppName}
DefaultGroupName={#MyAppName}
AllowNoIcons=yes
LicenseFile=
; 用已 embed 到 exe 的同一份图标（深色圆角 + 白色猫头，255,255,255）。
SetupIconFile=..\resources\app.ico
UninstallDisplayIcon={app}\{#MyAppExeName}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=lowest
OutputDir=..\installer-output
OutputBaseFilename=clash-mygo-setup-{#MyAppVersion}
; 升级安装时静默关闭正在运行的旧版进程，避免 exe 被占用。
CloseApplications=yes
RestartApplications=no

[Languages]
; 只用英文：Inno Setup 6 官方安装包不含简体中文语言文件（中文是第三方翻译），
; CI 里 choco 装的 6.x 同样没有，引用外部 isl 会导致编译失败。
; 安装向导是英文不影响功能；应用本身仍完整支持中文界面。
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
; 从 CI 解压后的 release zip 取文件（config.yaml 是 dist-staging 的干净默认配置）。
Source: "{#SourceDir}\clash-mygo.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\runtime\meow\meow.exe"; DestDir: "{app}\runtime\meow"; Flags: ignoreversion
Source: "{#SourceDir}\runtime\meow\wintun.dll"; DestDir: "{app}\runtime\meow"; Flags: ignoreversion
Source: "{#SourceDir}\runtime\meow\config.yaml"; DestDir: "{app}\runtime\meow"; Flags: ignoreversion
Source: "{#SourceDir}\runtime\meow\meow\Country.mmdb"; DestDir: "{app}\runtime\meow\meow"; Flags: ignoreversion

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{group}\{cm:UninstallProgram,{#MyAppName}}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "{cm:LaunchProgram,{#StringChange(MyAppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent

; 卸载清理：只删开机自启注册表项；订阅数据（%APPDATA%\MeowGo）刻意保留，
; 用户下次重装无需重新导入订阅。
[Registry]
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "MeowGo"; Flags: deletevalue uninsdeletevalue
