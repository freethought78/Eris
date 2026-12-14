#!/usr/bin/env bash
# Publishes LiveKit once per version, in its own release of this repository
# (tag livekit-VERSION, never marked latest, so updates never look at it):
# members' apps will download it from there once and keep it, when they
# relay calls (DESIGN.md 16.27; servers never do). Eris's own releases never
# carry it. Does nothing when that release is already there; not run yet.
#
#   tools/livekit-release.sh
set -euo pipefail
R=$(cd "$(dirname "$0")/.." && pwd)
V=$(cat "$R/tools/livekit-version")
TAG="livekit-$V"
if gh release view "$TAG" --repo freethought78/Eris >/dev/null 2>&1; then
  echo "== LiveKit $V is already published ($TAG)"; exit 0
fi
D=$(mktemp -d); trap 'rm -rf "$D"' EXIT
cp "$("$R/tools/livekit.sh" linux)" "$D/livekit-server-linux-amd64"
cp "$("$R/tools/livekit.sh" windows)" "$D/livekit-server-windows-amd64.exe"
(cd "$D" && sha256sum -- livekit-server-* > SHA256SUMS)
gh release create "$TAG" --repo freethought78/Eris --title "LiveKit $V (for Eris)" --prerelease --latest=false \
  --notes "LiveKit $V, unchanged from LiveKit's own release, published once for Eris to download when it needs it. Not an Eris release." \
  "$D"/*
echo "== published LiveKit $V ($TAG)"
