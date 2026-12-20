; The Windows installer's one page (DESIGN.md 16.51): the privacy policy, and
; whether Eris may use its introducer. On a first install only: never for an
; update, over an Eris that's installed, or with /S (then it's on, and
; Settings, Network changes it). The choice waits in installer.json for the
; app's first start (main/main.js).
;
; electron-builder puts the macro "licensePage" before the installing page.
!include nsDialogs.nsh
!include LogicLib.nsh
!include WinMessages.nsh

!macro licensePage
  ; The template sets a "skip it on updates" function for the page after this
  ; macro, meant for its own license page. Ours calls it itself; left set, it
  ; would skip the installing.
  !define ERIS_SKIP_UPDATED "${MUI_PAGE_CUSTOMFUNCTION_PRE}"
  !undef MUI_PAGE_CUSTOMFUNCTION_PRE

  Var erisBox
  Var erisCheck

  Page custom erisPrivacyShow erisPrivacyLeave

  Function erisPrivacyShow
    Call ${ERIS_SKIP_UPDATED}
    ReadRegStr $0 HKCU "${INSTALL_REGISTRY_KEY}" InstallLocation
    ${If} $0 != ""
      Abort
    ${EndIf}
    InitPluginsDir
    File "/oname=$PLUGINSDIR\privacy.txt" "${BUILD_RESOURCES_DIR}\privacy.txt"

    !insertmacro MUI_HEADER_TEXT "Your privacy" "What Eris sends, and to whom."
    nsDialogs::Create 1018
    Pop $0
    ${If} $0 == error
      Abort
    ${EndIf}
    ${NSD_CreateLabel} 0 0 100% 18u "Eris sends what you do only to the servers you join and the people you talk with there. No ads, no analytics. The whole policy:"
    Pop $0
    nsDialogs::CreateControl EDIT ${DEFAULT_STYLES}|${WS_TABSTOP}|${WS_VSCROLL}|${ES_MULTILINE}|${ES_READONLY}|${ES_AUTOVSCROLL} ${WS_EX_CLIENTEDGE} 0 20u 100% 78u ""
    Pop $erisBox
    SendMessage $erisBox ${EM_LIMITTEXT} 0 0
    FileOpen $1 "$PLUGINSDIR\privacy.txt" r
    ${Do}
      ClearErrors
      FileRead $1 $2
      ${If} ${Errors}
      ${OrIf} $2 == "" ; (the end: a blank line still has its line break)
        ${ExitDo}
      ${EndIf}
      SendMessage $erisBox ${EM_REPLACESEL} 0 "STR:$2"
    ${Loop}
    FileClose $1
    SendMessage $erisBox ${EM_SETSEL} 0 0
    SendMessage $erisBox ${EM_SCROLLCARET} 0 0
    ${NSD_CreateCheckbox} 0 102u 100% 10u "Use Eris's introducer to reach servers behind home routers"
    Pop $erisCheck
    ${NSD_Check} $erisCheck
    ${NSD_CreateLabel} 12u 113u -12u 26u "It learns your internet address and which server you're looking for, nothing else. Change it any time in Settings, Network. Updates always come from GitHub: servers need everyone on the newest Eris."
    Pop $0
    nsDialogs::Show
  FunctionEnd

  Function erisPrivacyLeave
    ${NSD_GetState} $erisCheck $0
    CreateDirectory "$APPDATA\${PRODUCT_NAME}"
    FileOpen $1 "$APPDATA\${PRODUCT_NAME}\installer.json" w
    ${If} $0 == ${BST_CHECKED}
      FileWrite $1 '{"introducer":true}'
    ${Else}
      FileWrite $1 '{"introducer":false}'
    ${EndIf}
    FileClose $1
  FunctionEnd
!macroend
