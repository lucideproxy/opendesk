Unicode true
ManifestDPIAware true
ManifestSupportedOS Win10
RequestExecutionLevel user
SetCompressor /SOLID lzma

!include FileFunc.nsh
!include LogicLib.nsh
!include WinMessages.nsh
!include WinVer.nsh
!include x64.nsh

!define PROGRAM "$INSTDIR\OpenDesk.exe"
!define SHORTCUT "$SMPROGRAMS\OpenDesk.lnk"
!define CURRENT_VERSION "Software\Microsoft\Windows\CurrentVersion"
!define UNINSTALL_KEY "${CURRENT_VERSION}\Uninstall\OpenDesk"
!define KEPT_KEY "Software\OpenDesk"
!define WINDOW_CLASS "OpenDesk.Host"

Name "OpenDesk"
Caption "OpenDesk"
OutFile "${OUTPUT}"
Icon "${ICON}"
UninstallIcon "${ICON}"
InstallDir "$LOCALAPPDATA\Programs\OpenDesk"
BrandingText " "
XPStyle on
AutoCloseWindow true
ShowInstDetails nevershow
ShowUninstDetails nevershow

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "OpenDesk"
VIAddVersionKey "CompanyName" "OpenDesk"
VIAddVersionKey "FileDescription" "OpenDesk setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "OpenDesk contributors, Apache-2.0"

Var WasRunning
Var Updating
Var Payload
Var Backup

Page instfiles
UninstPage uninstConfirm
UninstPage instfiles

Function .onInit
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} "$0" "/UPDATE" $1
  ${IfNot} ${Errors}
    StrCpy $Updating yes
  ${EndIf}
  ClearErrors
  ${IfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONSTOP "OpenDesk needs Windows 10 or newer." /SD IDOK
    Abort
  ${EndIf}
  ${IfNot} ${IsNativeAMD64}
  ${AndIfNot} ${IsNativeARM64}
    MessageBox MB_OK|MB_ICONSTOP "OpenDesk needs a 64-bit PC." /SD IDOK
    Abort
  ${EndIf}
FunctionEnd

!macro CloseProgram prefix
  Function ${prefix}CloseProgram
    StrCpy $WasRunning no
    StrCpy $3 50
    ${If} $Updating == yes
      StrCpy $3 300
    ${EndIf}
    ${Do}
      ${For} $1 1 $3
        FindWindow $0 "${WINDOW_CLASS}"
        ${If} $0 != 0
          StrCpy $WasRunning yes
          ${If} $Updating != yes
            ClearErrors
            SendMessage $0 ${WM_CLOSE} 0 0 /TIMEOUT=2000
            ${If} ${Errors}
              IntOp $1 $1 + 10
            ${EndIf}
          ${EndIf}
        ${ElseIf} ${FileExists} "${PROGRAM}"
          ClearErrors
          FileOpen $2 "${PROGRAM}" a
          ${IfNot} ${Errors}
            FileClose $2
            Return
          ${EndIf}
        ${Else}
          Return
        ${EndIf}
        Sleep 200
      ${Next}
      ${If} $Updating == yes
        Abort
      ${EndIf}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Quit OpenDesk, or end it in Task Manager if it does not respond, then try again." /SD IDCANCEL IDRETRY retry
      Abort
      retry:
    ${Loop}
  FunctionEnd
!macroend
!insertmacro CloseProgram ""
!insertmacro CloseProgram "un."

Function .onInstFailed
  ${If} $Updating == yes
  ${AndIf} $Payload != ""
    Delete "$Payload"
    ${If} ${FileExists} "$Backup"
      StrCpy $0 "${PROGRAM}"
      StrCpy $1 "$Backup"
      System::Call 'kernel32::MoveFileExW(w r1, w r0, i 9) i.r2'
    ${EndIf}
    Exec '"${PROGRAM}"'
  ${EndIf}
FunctionEnd

Section
  Call CloseProgram
  SetOutPath "$INSTDIR"
  ${If} $Updating == yes
    ClearErrors
    GetTempFileName $Payload "$INSTDIR"
    ${If} ${Errors}
      Exec '"${PROGRAM}"'
      Abort
    ${EndIf}
    ${If} ${FileExists} "$Payload.previous"
      Abort
    ${EndIf}
    StrCpy $Backup "$Payload.previous"
  ${Else}
    StrCpy $Payload "${PROGRAM}"
  ${EndIf}
  ${If} ${IsNativeARM64}
    File /oname=$Payload "${BUILD}\arm64\OpenDesk.exe"
  ${Else}
    File /oname=$Payload "${BUILD}\amd64\OpenDesk.exe"
  ${EndIf}
  ${If} $Updating == yes
    StrCpy $0 "${PROGRAM}"
    StrCpy $1 "$Payload"
    StrCpy $2 "$Backup"
    System::Call 'kernel32::ReplaceFileW(w r0, w r1, w r2, i 0, p 0, p 0) i.r3'
    ${If} $3 == 0
      Abort
    ${EndIf}
    ClearErrors
    Exec '"${PROGRAM}"'
    ${If} ${Errors}
      Abort
    ${EndIf}
    Delete "$Backup"
  ${EndIf}
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "${SHORTCUT}" "${PROGRAM}"

  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "OpenDesk"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "${PROGRAM}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "OpenDesk"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLInfoAbout" "https://github.com/lucideproxy/opendesk"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "EstimatedSize" $0

  ReadRegStr $0 HKCU "${KEPT_KEY}" "StartAtLogin"
  ${If} $0 == yes
    WriteRegStr HKCU "${CURRENT_VERSION}\Run" "OpenDesk" '"${PROGRAM}" --at-login'
  ${EndIf}
  DeleteRegKey HKCU "${KEPT_KEY}"

  ${If} $Updating == yes
    Return
  ${EndIf}
  ${IfNot} ${Silent}
    Exec '"${PROGRAM}"'
  ${ElseIf} $WasRunning == yes
    Exec '"${PROGRAM}" --at-login'
  ${EndIf}
SectionEnd

Section Uninstall
  Call un.CloseProgram
  ReadRegStr $3 HKCU "${CURRENT_VERSION}\Run" "OpenDesk"
  DeleteRegValue HKCU "${CURRENT_VERSION}\Run" "OpenDesk"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  Delete "${SHORTCUT}"
  Delete "${PROGRAM}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  MessageBox MB_YESNO|MB_DEFBUTTON2 "Also forget this PC's pairing and settings?" /SD IDNO IDNO keep
  RMDir /r "$LOCALAPPDATA\OpenDesk"
  DeleteRegValue HKCU "${CURRENT_VERSION}\Explorer\StartupApproved\Run" "OpenDesk"
  Return
  keep:
  ${If} $3 != ""
    WriteRegStr HKCU "${KEPT_KEY}" "StartAtLogin" "yes"
  ${EndIf}
SectionEnd
