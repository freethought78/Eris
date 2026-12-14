#!/usr/bin/env bash
# Publishes the Windows helper's FFmpeg once, in its own release of this
# repository (tag ffmpeg-<name>, never marked latest, so updates never look
# at it), and points the app at it (app/main/ffmpeg.json: its tag, file,
# checksum and DLLs). The Windows app downloads it once and keeps it until
# ffmpeg.json names another (app/main/ffmpeg.js). Eris's own releases and
# installers never carry it. Does nothing when that release is already there.
#
#   FFMPEG_DIR=~/.cache/eris-build/win/ffmpeg-eris-<commit> tools/ffmpeg-release.sh
set -euo pipefail
R=$(cd "$(dirname "$0")/.." && pwd)
: "${FFMPEG_DIR:?set FFMPEG_DIR (tools/ffmpeg-build.sh makes it)}"
NAME=$(basename "$FFMPEG_DIR" | sed 's/^ffmpeg-//')
TAG="ffmpeg-$NAME"
FILE="ffmpeg-$NAME-windows-x64.zip"
D=$(mktemp -d); trap 'rm -rf "$D"' EXIT
# The DLLs the helper loads (ptsend.exe, ptrecv.exe) and those they load.
cp "$FFMPEG_DIR"/bin/*.dll "$D/"
cp "$FFMPEG_DIR/LICENSE.txt" "$D/FFMPEG-LICENSE.txt"
(cd "$D" && python3 -I -c "import sys, zipfile; z = zipfile.ZipFile(sys.argv[1], 'w', zipfile.ZIP_DEFLATED, compresslevel=9); [z.write(f) for f in sys.argv[2:]]; z.close()" "$FILE" *.dll FFMPEG-LICENSE.txt)
SUM=$(sha256sum "$D/$FILE" | cut -d' ' -f1)
DLLS=$(cd "$D" && ls *.dll | python3 -I -c "import json, sys; print(json.dumps(sys.stdin.read().split()))")
if ! gh release view "$TAG" --repo freethought78/Eris >/dev/null 2>&1; then
  gh release create "$TAG" --repo freethought78/Eris --title "FFmpeg $NAME (for Eris on Windows)" --prerelease --latest=false \
    --notes "The FFmpeg libraries Eris's Windows helper uses (LGPL v3; built by tools/ffmpeg-build.sh from FFmpeg's own source), published once for the app to download when it needs them. Not an Eris release." \
    "$D/$FILE"
  echo "== published $TAG"
else
  echo "== $TAG is already published"
fi
printf '{\n  "tag": "%s",\n  "file": "%s",\n  "sha256": "%s",\n  "dlls": %s\n}\n' "$TAG" "$FILE" "$SUM" "$DLLS" > "$R/app/main/ffmpeg.json"
echo "== app/main/ffmpeg.json points at $TAG"
