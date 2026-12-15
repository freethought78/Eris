#!/usr/bin/env bash
# Builds an Eris release: the app (Windows installer, Linux AppImage), the
# server (Linux and Windows) and the helper, all at one version, plus
# SHA256SUMS. With --publish it also tags the commit and creates the GitHub
# release, which is what running apps and `eris-server -update` look for.
#
# Branches (as in FT Assistant): master is released code, next is
# development. Publishing from next merges next into master, releases from
# master, and brings next level with it again. Bring README.md (the user
# manual) up to date with every user-visible change before publishing.
#
#   SDL2_DIR=... FFMPEG_DIR=... tools/release.sh 0.1.1            # build only, into dist/release-0.1.1/
#   SDL2_DIR=... FFMPEG_DIR=... tools/release.sh 0.1.1 --publish  # and publish
#
# Two tracks (DESIGN.md 16.37). Work goes out first as a release candidate,
# X.Y.Z-rc.N, published from next only: Eris Test (app/builder-test.cjs),
# the server and the helper go on the rolling "test" pre-release (its old
# files replaced), the candidate's commit is tagged vX.Y.Z-rc.N, the test
# web client goes to test-app.erischat.net and the test server on the VPS
# comes up on it (tools/test-server.sh). Nothing stable sees any of it.
# Publishing X.Y.Z then promotes the newest X.Y.Z-rc.N: it refuses if the
# code has changed since that candidate (NO_CANDIDATE=1 skips the check, for
# an urgent fix), and takes the test server down afterwards.
#
# SDL2_DIR and FFMPEG_DIR are the Windows libraries for the helper (see
# helper/build-windows.sh). Publishing needs a clean, committed tree and the
# gh CLI logged in as freethought78.
set -euo pipefail
R=$(cd "$(dirname "$0")/.." && pwd)
V="${1:?usage: tools/release.sh VERSION [--publish]}"
PUBLISH="${2:-}"
[[ "$V" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]] || { echo "version must be like 0.1.1, or 0.1.1-rc.1 for a candidate" >&2; exit 1; }
RC=""; [[ "$V" == *-rc.* ]] && RC=1
: "${SDL2_DIR:?set SDL2_DIR (see helper/build-windows.sh)}" "${FFMPEG_DIR:?set FFMPEG_DIR}"
OUT="$R/dist/release-$V"
rm -rf "$OUT"; mkdir -p "$OUT"

# The server's own tests first, before anything is merged or built. A
# failure stops the release.
# The Windows installer has no FFmpeg: the app downloads the one ffmpeg.json
# names, published once (tools/ffmpeg-release.sh). It must be there.
FFTAG=$(python3 -I -c "import json,sys; print(json.load(open(sys.argv[1]))['tag'])" "$R/app/main/ffmpeg.json")
[ -n "$FFTAG" ] && gh release view "$FFTAG" --repo freethought78/Eris >/dev/null 2>&1 || { echo "app/main/ffmpeg.json names no published FFmpeg (${FFTAG:-none}): run tools/ffmpeg-release.sh first" >&2; exit 1; }
echo "== server tests"
GATE0=$SECONDS
(cd "$R/server" && go test ./... >/dev/null) || { echo "the server's tests fail: no release (cd server && go test ./...)" >&2; exit 1; }

# gate NAME LOG CMD...: one release test, timed; a failure stops the release.
gate() {
  local name=$1 log=$2 t0=$SECONDS; shift 2
  "$@" > "$R/dist/release-$log.log" 2>&1 || { echo "the $name test fails: no release (see dist/release-$log.log)" >&2; exit 1; }
  echo "   $name: $((SECONDS - t0)) s"
}

# The app must build, and a real call must work end to end on this PC
# (silent, its own ports, never the live server's): 0.7.0 broke calls while
# every server test passed. About two minutes.
echo "== app build and the call test"
(cd "$R/app" && npx vite build >/dev/null 2>&1) || { echo "the app doesn't build: no release (cd app && npx vite build)" >&2; exit 1; }
(cd "$R/server" && go build -o bin/eris-server . ) || { echo "the server doesn't build: no release" >&2; exit 1; }
(cd "$R/helper" && go build -o bin/ ./cmd/...) || { echo "the helper doesn't build: no release" >&2; exit 1; }
gate "call" calls "$R/app/test-calls.sh"
gate "network-change" netchange "$R/app/test-netchange.sh"
gate "mute key" keys "$R/app/test-keys.sh"
gate "introducer" link "$R/app/test-link.sh"
gate "restart" restart "$R/app/test-restart.sh"
gate "direct voice" direct-voice "$R/app/test-direct-voice.sh"
gate "lossy share" share-loss env GATE=1 "$R/app/test-share-loss.sh"
gate "paced share" share-pace env GATE=1 PACE=1 "$R/app/test-share-loss.sh"
# Files through real outside storage, when its details are at hand (ERIS_R2=FILE).
if [ -n "${ERIS_R2:-}" ]; then
  gate "outside storage files" files env ERIS_R2="$ERIS_R2" "$R/app/test-files.sh"
fi
echo "   all tests: $((SECONDS - GATE0)) s"

START=$(git -C "$R" branch --show-current)
if [ "$PUBLISH" = "--publish" ]; then
  git -C "$R" diff --quiet && git -C "$R" diff --cached --quiet || { echo "commit your changes first" >&2; exit 1; }
  if [ -n "$RC" ]; then
    [ "$START" = next ] || { echo "candidates are published from next, not $START" >&2; exit 1; }
  elif [ -z "${NO_CANDIDATE:-}" ]; then
    # Promotion: exactly the newest candidate's code (only the version differs).
    CAND=$(git -C "$R" tag -l "v$V-rc.*" --sort=-v:refname | head -1)
    [ -n "$CAND" ] || { echo "no candidate for $V: publish $V-rc.1 first and test it (NO_CANDIDATE=1 for an urgent fix)" >&2; exit 1; }
    git -C "$R" diff --quiet "$CAND" HEAD -- . ':!app/package.json' ':!app/package-lock.json' ||
      { echo "the code changed since $CAND: publish another candidate first" >&2; exit 1; }
    echo "== promoting $CAND to $V"
  fi
  if [ -z "$RC" ]; then case "$START" in
    next)
      git -C "$R" switch -q master
      git -C "$R" merge -q --no-edit next || { echo "merging next into master failed; sort it out by hand" >&2; exit 1; }
      echo "== merged next into master" ;;
    master) ;;
    *) echo "publish from next (or master for a fix to released code), not $START" >&2; exit 1 ;;
  esac; fi
  gh auth status 2>&1 | grep -A1 "account freethought78" | grep -q "Active account: true" || { echo "gh isn't on freethought78" >&2; exit 1; }
fi

echo "== app version $V"
(cd "$R/app" && npm version --no-git-tag-version --allow-same-version "$V" >/dev/null)

echo "== server"
for t in linux/amd64 windows/amd64; do
  os=${t%/*}; arch=${t#*/}; ext=""; [ "$os" = windows ] && ext=.exe
  (cd "$R/server" && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$V" \
    -o "$OUT/eris-server-$os-$arch$ext" .)
done

# The Linux AppImage carries the server too (its dashboard: Eris --server).
# (copied in beside it and renamed over it: a dev server may be running from it)
mkdir -p "$R/server/bin" && cp "$OUT/eris-server-linux-amd64" "$R/server/bin/eris-server.new" &&
  mv -f "$R/server/bin/eris-server.new" "$R/server/bin/eris-server"
# The Windows installer carries the server too, for hosting from the Windows
# app (server/bin-windows, beside the Linux ones).
mkdir -p "$R/server/bin-windows"
cp "$OUT/eris-server-windows-amd64.exe" "$R/server/bin-windows/eris-server.exe"
echo "== helper"
(cd "$R/helper" && go build -trimpath -ldflags "-s -w" -o bin/ ./cmd/... && ./build-windows.sh >/dev/null)

if [ -n "$RC" ]; then
  echo "== Eris Test (Windows installer, Linux AppImage)"
  (cd "$R/app" && rm -rf out && VITE_ERIS_TRACK=test npx vite build >/dev/null &&
    npx electron-builder --config builder-test.cjs --win nsis --x64 --linux AppImage --publish never >/dev/null)
  cp "$R/app/out/Eris-Test-Setup-$V.exe" "$R/app/out/Eris-Test-Setup-$V.exe.blockmap" "$R/app/out/test.yml" \
     "$R/app/out/Eris-Test-$V.AppImage" "$R/app/out/test-linux.yml" "$OUT/"
else
  echo "== app (Windows installer, Linux AppImage)"
  (cd "$R/app" && rm -rf out && VITE_ERIS_TRACK= npx vite build >/dev/null && npx electron-builder --win nsis --x64 --linux AppImage --publish never >/dev/null)
  cp "$R/app/out/Eris-Setup-$V.exe" "$R/app/out/Eris-Setup-$V.exe.blockmap" "$R/app/out/latest.yml" \
     "$R/app/out/Eris-$V.AppImage" "$R/app/out/latest-linux.yml" "$OUT/"
fi

(cd "$OUT" && sha256sum -- * > SHA256SUMS)
echo "== built in $OUT"; ls -l "$OUT"

if [ "$PUBLISH" = "--publish" ] && [ -n "$RC" ]; then
  git -C "$R" add app/package.json app/package-lock.json
  git -C "$R" diff --cached --quiet || git -C "$R" commit -q -m "Candidate $V"
  git -C "$R" tag -a "v$V" -m "Eris $V (release candidate)"
  git -C "$R" push -q origin next "v$V"
  # The rolling "test" pre-release: made once, never "latest"; each
  # candidate's files replace the last one's.
  NOTES="Eris Test $V: the release candidate being tested (DESIGN.md 16.37). Not for everyday use: it joins only the Eris test server. Windows: Eris-Test-Setup-$V.exe. Linux: Eris-Test-$V.AppImage."
  if ! gh release view test --repo freethought78/Eris >/dev/null 2>&1; then
    gh release create test --repo freethought78/Eris --prerelease --latest=false --target next --title "Eris Test $V" --notes "$NOTES"
  fi
  gh release edit test --repo freethought78/Eris --prerelease --latest=false --title "Eris Test $V" --notes "$NOTES" >/dev/null
  for a in $(gh release view test --repo freethought78/Eris --json assets --jq '.assets[].name'); do
    gh release delete-asset test "$a" --repo freethought78/Eris -y >/dev/null
  done
  gh release upload test --repo freethought78/Eris "$OUT"/*
  echo "== published candidate $V (the \"test\" pre-release)"
  "$R/tools/pages-deploy.sh" test || echo "the test web client wasn't deployed (tools/pages-deploy.sh test): do it by hand" >&2
  "$R/tools/test-server.sh" up || echo "the test server didn't come up (tools/test-server.sh up): do it by hand" >&2
elif [ "$PUBLISH" = "--publish" ]; then
  git -C "$R" add app/package.json app/package-lock.json
  git -C "$R" diff --cached --quiet || git -C "$R" commit -q -m "Release $V"
  git -C "$R" tag -a "v$V" -m "Eris $V"
  git -C "$R" push -q origin master "v$V"
  gh release create "v$V" --repo freethought78/Eris --title "Eris $V" \
    --notes "Windows: download Eris-Setup-$V.exe and run it. Linux: Eris-$V.AppImage. Servers on their own: eris-server-<os>-amd64, or \`eris-server -update\`." \
    "$OUT"/*
  echo "== published v$V"
  # The web client, the same release, on Cloudflare Pages (app.erischat.net).
  "$R/tools/pages-deploy.sh" app || echo "the web client wasn't deployed (tools/pages-deploy.sh app): do it by hand" >&2
  if [ "$START" = next ]; then
    git -C "$R" switch -q next
    git -C "$R" merge -q --ff-only master
    git -C "$R" push -q origin next
    echo "== next is level with master again ($((SECONDS / 60)) min $((SECONDS % 60)) s in all)"
  fi
  # Nothing left to test: the test server goes down (its data kept).
  "$R/tools/test-server.sh" down || echo "the test server is still up (tools/test-server.sh down)" >&2
fi
