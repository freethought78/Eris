#!/usr/bin/env bash
# Puts Eris's name and version in a Windows program's details (Properties,
# Details), as SignPath asks of everything it signs (DESIGN.md 16.32): writes
# the resource file go build picks up by itself from the program's folder.
# The same input gives the same bytes. Not committed (.gitignore): made for
# each Windows build.
#
#   tools/winres.sh VERSION FOLDER FILE.exe "What it is"
set -euo pipefail
V=$1 DIR=$2 FILE=$3 WHAT=$4
IFS=. read -r a b c d <<<"$(sed -E 's/-rc\./\./' <<<"$V")"
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
cat > "$T/v.rc" <<RC
1 VERSIONINFO
FILEVERSION $a,$b,$c,${d:-0}
PRODUCTVERSION $a,$b,$c,${d:-0}
FILEOS 0x40004
FILETYPE 0x1
{
  BLOCK "StringFileInfo"
  {
    BLOCK "040904B0"
    {
      VALUE "CompanyName", "Eris"
      VALUE "ProductName", "Eris"
      VALUE "ProductVersion", "$V"
      VALUE "FileVersion", "$V"
      VALUE "FileDescription", "$WHAT"
      VALUE "InternalName", "${FILE%.exe}"
      VALUE "OriginalFilename", "$FILE"
      VALUE "LegalCopyright", "AGPL-3.0-or-later, github.com/freethought78/Eris"
    }
  }
  BLOCK "VarFileInfo" { VALUE "Translation", 0x409, 1200 }
}
RC
# (nothing in it to preprocess, and that would need the whole C compiler)
(cd "$T" && x86_64-w64-mingw32-windres --preprocessor=cat -O coff -i v.rc -o v.syso)
cp "$T/v.syso" "$DIR/version_windows_amd64.syso"
