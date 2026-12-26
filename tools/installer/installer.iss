; The installer for Hunt Recorder, made with Inno Setup (https://jrsoftware.org).
; It copies the app into the player's own profile, so it needs no administrator
; rights, and adds a Start menu entry. It never adds the app to Windows startup;
; the player can switch that on in Settings, and the uninstaller removes it again.
; Called from build.ps1, with the unpacked HuntRecorder.zip in ..\..\out\HuntRecorder.

#define Name "Hunt Recorder"
; build.ps1 passes the version of the code
#ifndef Version
  #define Version "0.0.0"
#endif
#define Package "..\..\out\HuntRecorder"

[Setup]
AppId={{6C1B7F0E-3B52-4D0B-9C57-2B1E5A6D8F41}
AppName={#Name}
; Without a version number: the app updates itself, so one written here would soon be wrong.
AppVerName={#Name}
AppPublisher=Hunt Recorder, a fan-made tool
DefaultDirName={localappdata}\Programs\{#Name}
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0.19041
AppMutex=Local\HuntRecorderSingleInstance
CloseApplications=no
UninstallDisplayIcon={app}\HuntRecorder.exe
UninstallDisplayName={#Name}
VersionInfoProductName={#Name}
VersionInfoDescription={#Name} installer
VersionInfoVersion={#Version}
SetupIconFile=..\..\internal\platform\icon_rec.ico
WizardStyle=modern
OutputDir=..\..\out
OutputBaseFilename=HuntRecorder-Setup

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"
Name: "ja"; MessagesFile: "compiler:Languages\Japanese.isl"
Name: "zh"; MessagesFile: "compiler:Default.isl,ChineseTraditional.isl"

[Messages]
en.SetupAppRunningError=Hunt Recorder is open.%n%nQuit it first: right-click its icon next to the clock and choose Quit. Then click OK.
ja.SetupAppRunningError=Hunt Recorder が起動しています。%n%n時計の横のアイコンを右クリックして終了してから、「OK」を押してください。
zh.SetupAppRunningError=Hunt Recorder 正在執行。%n%n請先在時鐘旁的圖示上按右鍵並結束程式，再按「確定」。
en.UninstallAppRunningError=Hunt Recorder is open.%n%nQuit it first: right-click its icon next to the clock and choose Quit. Then click OK.
ja.UninstallAppRunningError=Hunt Recorder が起動しています。%n%n時計の横のアイコンを右クリックして終了してから、「OK」を押してください。
zh.UninstallAppRunningError=Hunt Recorder 正在執行。%n%n請先在時鐘旁的圖示上按右鍵並結束程式，再按「確定」。

[CustomMessages]
en.DesktopIcon=Put an icon on the desktop
ja.DesktopIcon=デスクトップにアイコンを作成する
zh.DesktopIcon=在桌面建立圖示
en.OpenApp=Open Hunt Recorder
ja.OpenApp=Hunt Recorder を開く
zh.OpenApp=開啟 Hunt Recorder
en.OpenGuide=Open the picture guide
ja.OpenGuide=図解ガイドを開く
zh.OpenGuide=開啟圖解說明
en.AlsoData=Also remove the settings, quest names, automatic backups and FFmpeg?%n%nYour recordings and clips stay in their folder either way. Choose No if you may install Hunt Recorder again.
ja.AlsoData=設定、クエスト名、自動バックアップ、FFmpeg も削除しますか？%n%n録画とクリップはどちらの場合もフォルダーに残ります。もう一度インストールする可能性がある場合は「いいえ」を選んでください。
zh.AlsoData=要一併移除設定、任務名稱、自動備份和 FFmpeg 嗎？%n%n無論選擇哪一項，錄影和片段都會保留在原本的資料夾。若之後可能重新安裝，請選「否」。

[Tasks]
Name: "desktop"; Description: "{cm:DesktopIcon}"; Flags: unchecked

[Files]
Source: "{#Package}\HuntRecorder.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Package}\LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Package}\LICENSES.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Package}\Read me.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Package}\Guide English.pdf"; DestDir: "{app}"; DestName: "Guide.pdf"; Languages: en; Flags: ignoreversion
Source: "{#Package}\Guide Japanese.pdf"; DestDir: "{app}"; DestName: "Guide.pdf"; Languages: ja; Flags: ignoreversion
Source: "{#Package}\Guide Traditional Chinese.pdf"; DestDir: "{app}"; DestName: "Guide.pdf"; Languages: zh; Flags: ignoreversion

[Registry]
; Creates nothing. Only makes sure that the entry from Settings goes with the app.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: none; ValueName: "Hunt Recorder"; Flags: dontcreatekey uninsdeletevalue

[Icons]
Name: "{userprograms}\{#Name}"; Filename: "{app}\HuntRecorder.exe"
Name: "{userdesktop}\{#Name}"; Filename: "{app}\HuntRecorder.exe"; Tasks: desktop

[Run]
Filename: "{app}\HuntRecorder.exe"; Description: "{cm:OpenApp}"; Flags: nowait postinstall skipifsilent
Filename: "{app}\Guide.pdf"; Description: "{cm:OpenGuide}"; Flags: nowait postinstall skipifsilent shellexec unchecked

[UninstallDelete]
; What the app itself puts next to its program when it updates.
Type: files; Name: "{app}\HuntRecorder.old.exe"
Type: files; Name: "{app}\HuntRecorder.new.exe"

[Code]
{ Removes only what the app is known to keep there, never the whole folder: a
  player may have chosen a folder inside it for the recordings. }
procedure RemoveData(Dir: String);
begin
  DeleteFile(Dir + '\settings.json');
  DeleteFile(Dir + '\quests.json');
  DeleteFile(Dir + '\running.json');
  DeleteFile(Dir + '\previous.json');
  DeleteFile(Dir + '\test.mkv');
  DeleteFile(Dir + '\app.log');
  DeleteFile(Dir + '\app.log.old');
  DelTree(Dir + '\backups', True, True, True);
  DelTree(Dir + '\bin', True, True, True);
  DelTree(Dir + '\window', True, True, True);
  RemoveDir(Dir);
end;

procedure CurUninstallStepChanged(Step: TUninstallStep);
var
  Dir: String;
begin
  Dir := ExpandConstant('{localappdata}\HuntRecorder');
  if (Step = usPostUninstall) and DirExists(Dir) then
    if SuppressibleMsgBox(CustomMessage('AlsoData'), mbConfirmation, MB_YESNO or MB_DEFBUTTON2, IDNO) = IDYES then
      RemoveData(Dir);
end;
