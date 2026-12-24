Unicode true
RequestExecutionLevel user
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"
!define PRODUCT "רושם – מקורות מאוצריא"
!define UN "Software\Microsoft\Windows\CurrentVersion\Uninstall\KtavyaPluginOtzaria"
!define SUPPORT "$LOCALAPPDATA\Ktavya\Otzaria-backups"
Name "${PRODUCT}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Ktavya\plugins\otzaria"
Icon "ktavya.ico"
UninstallIcon "ktavya.ico"
SetCompressor /SOLID lzma
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "רושם • מקורות מאוצריא ${VERSION}"
!define MUI_WELCOMEPAGE_TEXT "סגרו את רושם לפני ההתקנה. התוסף מותקן עבור המשתמש הנוכחי ומשתמש בספריית אוצריא המקומית לקריאה בלבד.$\r$\n$\r$\nאם מותקן תוסף קודם, קבציו יישמרו לגיבוי. לאחר ההתקנה פתחו את רושם ואשרו את התוסף אם תתבקשו."
!define MUI_FINISHPAGE_TEXT "פתחו את רושם ובחרו במקורות. בדקו את חיווי החיבור לספרייה ולחצו על גלגל השיניים אם ברצונכם לקבוע את מיקומה.$\r$\n$\r$\nתוכנה חופשית ברישיון GNU AGPL 3.$\r$\nPowered by the technologies that drive Zayit — https://zayitapp.com/"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Hebrew"
Var Stage
Var Backup
Var PrevVersion
Var Archive
Var Restoring
Var NewVersion

Section "install"
 SetShellVarContext current
 StrCpy $INSTDIR "$LOCALAPPDATA\Ktavya\plugins\otzaria"
 CreateDirectory "$LOCALAPPDATA\Ktavya\plugins"
 CreateDirectory "${SUPPORT}"
 SetOutPath "${SUPPORT}"
 StrCpy $Restoring 0
 StrCpy $NewVersion "${VERSION}"
 ReadRegStr $PrevVersion HKCU "${UN}" "DisplayVersion"
 ReadINIStr $0 "${SUPPORT}\previous.ini" "Backup" "Folder"
 StrCmp $0 "" prepare
 StrCmp $PrevVersion "${VERSION}" 0 prepare
 IfFileExists "${SUPPORT}\$0\plugin.json" 0 prepare
 IfSilent prepare
 MessageBox MB_YESNOCANCEL|MB_ICONQUESTION "נמצא גיבוי של התוסף הקודם. לשחזר אותו? בחרו ׳לא׳ להתקנה חוזרת של גרסה ${VERSION}." IDYES restore IDNO prepare
 Abort
 restore:
 StrCpy $Restoring 1
 StrCpy $Stage "${SUPPORT}\$0"
 ReadINIStr $NewVersion "${SUPPORT}\previous.ini" "Backup" "Version"
 Goto swap
 prepare:
 ClearErrors
 GetTempFileName $Stage "${SUPPORT}"
 IfErrors failed
 Delete "$Stage"
 IfErrors failed
 SetOutPath "$Stage"
 IfErrors failed
 File "files\plugin.json"
 File "files\index.html"
 File "files\logic.js"
 File "files\lookup.js"
 File "files\comments.js"
 File "files\pane.js"
 File "files\scan.js"
 File "files\sanitize.js"
 File "files\style.css"
 File "files\icon.svg"
 File "files\helper.exe"
 File "files\THIRD-PARTY.txt"
 File "files\LICENSE.txt"
 File "files\NOTICE.txt"
 WriteUninstaller "$Stage\uninstall.exe"
 IfErrors failed
 swap:
 SetOutPath "${SUPPORT}"
 StrCpy $Backup ""
 RMDir "$INSTDIR"
 IfFileExists "$INSTDIR\*.*" 0 activate
 IfFileExists "$INSTDIR\plugin.json" 0 failed
 ClearErrors
 GetTempFileName $Backup "${SUPPORT}"
 IfErrors failed
 Delete "$Backup"
 IfErrors failed
 retry:
 ClearErrors
 Rename "$INSTDIR" "$Backup"
 IfErrors 0 activate
 MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "לא ניתן להעביר את התוסף הקיים לגיבוי. סגרו את רושם ונסו שוב." /SD IDCANCEL IDRETRY retry
 Abort
 activate:
 ClearErrors
 Rename "$Stage" "$INSTDIR"
 IfErrors 0 installed
 StrCmp $Backup "" failed
 Rename "$Backup" "$INSTDIR"
 failed:
 MessageBox MB_OK|MB_ICONSTOP "העדכון לא הושלם. בדקו את תיקיית התוספים והגיבויים." /SD IDOK
 Abort
 installed:
 StrCmp $Restoring 1 restored
 StrCmp $Backup "" registry
 ${GetFileName} "$Backup" $Archive
 WriteINIStr "${SUPPORT}\previous.ini" "Backup" "Folder" "$Archive"
 WriteINIStr "${SUPPORT}\previous.ini" "Backup" "Version" "$PrevVersion"
 Goto registry
 restored:
 Delete "${SUPPORT}\previous.ini"
 registry:
 WriteRegStr HKCU "${UN}" "DisplayName" "${PRODUCT}"
 WriteRegStr HKCU "${UN}" "DisplayVersion" "$NewVersion"
 WriteRegStr HKCU "${UN}" "Publisher" "רושם"
 WriteRegStr HKCU "${UN}" "UninstallString" '"$INSTDIR\uninstall.exe"'
 WriteRegStr HKCU "${UN}" "InstallLocation" "$INSTDIR"
 WriteRegDWORD HKCU "${UN}" "NoModify" 1
 WriteRegDWORD HKCU "${UN}" "NoRepair" 1
SectionEnd

Section "uninstall"
 Delete "$INSTDIR\helper.exe"
 ${If} ${FileExists} "$INSTDIR\helper.exe"
  MessageBox MB_OK|MB_ICONSTOP "סגרו את רושם לפני הסרת התוסף." /SD IDOK
  Abort
 ${EndIf}
 Delete "$INSTDIR\plugin.json"
 Delete "$INSTDIR\index.html"
 Delete "$INSTDIR\logic.js"
 Delete "$INSTDIR\lookup.js"
 Delete "$INSTDIR\comments.js"
 Delete "$INSTDIR\scan.js"
 Delete "$INSTDIR\pane.js"
 Delete "$INSTDIR\sanitize.js"
 Delete "$INSTDIR\style.css"
 Delete "$INSTDIR\icon.svg"
 Delete "$INSTDIR\THIRD-PARTY.txt"
 Delete "$INSTDIR\LICENSE.txt"
 Delete "$INSTDIR\NOTICE.txt"
 Delete "$INSTDIR\uninstall.exe"
 RMDir "$INSTDIR"
 DeleteRegKey HKCU "${UN}"
SectionEnd
