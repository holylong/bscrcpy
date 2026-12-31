Target amd64-unicode
Unicode true
ManifestSupportedOS all
!include MUI2.nsh
!include x64.nsh
!include LogicLib.nsh
!include WinVer.nsh
!include FileFunc.nsh

!define PRODUCT "Bscrcpy"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Bscrcpy"
Name "${PRODUCT} 安卓投屏"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Bscrcpy"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "Bscrcpy ${VERSION}"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${PRODUCT}"
VIAddVersionKey "FileDescription" "Bscrcpy 安卓投屏安装程序"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Bscrcpy contributors · Apache-2.0"
!define MUI_ICON "${WORK}/icon.ico"
!define MUI_UNICON "${WORK}/icon.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "${WORK}/wizard.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "${WORK}/wizard.bmp"
!define MUI_WELCOMEPAGE_TITLE "安装 Bscrcpy 安卓投屏"
!define MUI_WELCOMEPAGE_TEXT "本向导将为当前用户安装 Bscrcpy，包括 scrcpy 5.2 和 ADB。$\r$\n$\r$\n请先关闭已有的 Bscrcpy 和投屏窗口。首次启动如缺少 Microsoft Edge WebView2，将提示您联网安装。"
!define MUI_FINISHPAGE_RUN "$INSTDIR\Bscrcpy.exe"
!define MUI_FINISHPAGE_RUN_TEXT "启动 Bscrcpy"
!define MUI_FINISHPAGE_SHOWREADME ""
!define MUI_FINISHPAGE_SHOWREADME_TEXT "创建桌面快捷方式"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION makeShortcut
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP "需要 64 位 Windows 10 或更高版本。"
    Abort
  ${EndIf}
FunctionEnd

Function makeShortcut
  CreateShortCut "$DESKTOP\Bscrcpy.lnk" "$INSTDIR\Bscrcpy.exe"
FunctionEnd

Section "Bscrcpy"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  File /r "${WORK}/app/*"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortCut "$SMPROGRAMS\Bscrcpy.lnk" "$INSTDIR\Bscrcpy.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "Bscrcpy 安卓投屏"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "Bscrcpy"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\Bscrcpy.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "EstimatedSize" $0
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  Delete "$SMPROGRAMS\Bscrcpy.lnk"
  Delete "$DESKTOP\Bscrcpy.lnk"
  !include "${WORK}/remove.nsh"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
SectionEnd
