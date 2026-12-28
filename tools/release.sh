#!/usr/bin/env bash
# Builds and publishes an Eris release, uploading only what changed (DESIGN.md
# 16.33, 16.38): Eris's code (app.asar, a few MB), the helper's files that
# changed and the server programs (servers update from them), plus each
# platform's code update list. Installed apps update by downloading just those
# (app/main/codeupdate.js). Full installers (mostly Electron) are built and
# uploaded only when Electron, or the app's own starter, changes (the "base").
#
# Two tracks (16.37). Work goes out first as a release candidate, X.Y.Z-rc.N,
# from next only: its files go on the rolling "test" pre-release (the last
# candidate's replaced), the commit is tagged vX.Y.Z-rc.N, the test web client
# goes to test-app.erischat.net and the test server on the VPS comes up on it.
# Publishing X.Y.Z then promotes the newest X.Y.Z-rc.N: it refuses if the code
# changed since (only the version may differ; NO_CANDIDATE=1 for an urgent
# fix), skips the tests (that code was tested as the candidate), releases from
# master as usual and takes the test server down.
#
#   SDL2_DIR=... FFMPEG_DIR=... tools/release.sh 0.1.1-rc.1              # build only, into dist/release-0.1.1-rc.1/
#   SDL2_DIR=... FFMPEG_DIR=... tools/release.sh 0.1.1-rc.1 --publish    # and publish the candidate
#   SDL2_DIR=... FFMPEG_DIR=... tools/release.sh 0.1.1 --publish         # promote it
#
# The Windows programs and installer of everything published are built on
# GitHub's machines (.github/workflows/windows.yml, DESIGN.md 16.32), from
# exactly the code released, while the tests run here. ON_GITHUB=1 does that
# for a build that isn't published too; ON_GITHUB=0 builds them here (only if
# GitHub is down: what's signed has to come from there). NEW_INSTALLERS=1 makes
# installers though Electron didn't change.
#
# SDL2_DIR and FFMPEG_DIR are the Windows libraries for the helper (see
# helper/build-windows.sh), for builds made here. Publishing needs a clean, committed tree and the
# gh CLI logged in as freethought78. Bring README.md (the user manual) up to
# date with every user-visible change first.
set -euo pipefail
R=$(cd "$(dirname "$0")/.." && pwd)
V="${1:?usage: tools/release.sh VERSION [--publish]}"
PUBLISH="${2:-}"
REPO=freethought78/Eris
DL="https://github.com/$REPO/releases/download"
[[ "$V" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]] || { echo "version must be like 0.1.1, or 0.1.1-rc.1 for a candidate" >&2; exit 1; }
RC=""; [[ "$V" == *-rc.* ]] && RC=1
TRACK=stable; [ -n "$RC" ] && TRACK=test
: "${SDL2_DIR:?set SDL2_DIR (see helper/build-windows.sh)}" "${FFMPEG_DIR:?set FFMPEG_DIR}"
OUT="$R/dist/release-$V"
rm -rf "$OUT"; mkdir -p "$OUT"
# The time each part took, shown at the end: they go in DESIGN.md 16.56, and
# the whole should stay under 5 minutes.
TIMES=(); LAST=$SECONDS
took() { TIMES+=("$1 $((SECONDS - LAST)) s"); LAST=$SECONDS; }
times() { local t; t=$(printf ', %s' "${TIMES[@]}"); echo "== start to finish: $((SECONDS / 60)) min $((SECONDS % 60)) s (${t:2})"; }

# The Windows installer has no FFmpeg: the app downloads the build ffmpeg.json
# names, from its builders (DESIGN.md 16.39). It must still be there, and not
# about to be dropped (they keep month-end builds two years).
FFURL=$(python3 -I -c "import json,sys; print(json.load(open(sys.argv[1]))['url'])" "$R/app/main/ffmpeg.json")
FFKEPT=$(python3 -I -c "import json,sys; print(json.load(open(sys.argv[1]))['kept_until'])" "$R/app/main/ffmpeg.json")
curl -fsSIL -o /dev/null "$FFURL" || { echo "the FFmpeg build app/main/ffmpeg.json names isn't there any more: point it at a current month-end build" >&2; exit 1; }
[[ "$(date -d '+3 months' +%Y-%m)" < "$FFKEPT" ]] || echo "note: the FFmpeg build in app/main/ffmpeg.json is kept only until $FFKEPT: move to a newer month-end build soon" >&2

# Promotion: exactly the newest candidate's code (only the version differs).
# (Notes about the work, and this script, are in nothing anyone installs.)
NOTES=(':!DECISIONS.md' ':!PLANNED.md' ':!PAST.md' ':!DESIGN.md' ':!AGENTS.md' ':!audits' ':!tools/release.sh')
START=$(git -C "$R" branch --show-current)
CAND=""
if [ "$PUBLISH" = "--publish" ] && [ -z "$RC" ] && [ -z "${NO_CANDIDATE:-}" ]; then
  CAND=$(git -C "$R" tag -l "v$V-rc.*" --sort=-v:refname | head -1)
  [ -n "$CAND" ] || { echo "no candidate for $V: publish $V-rc.1 first and test it (NO_CANDIDATE=1 for an urgent fix)" >&2; exit 1; }
  git -C "$R" diff --quiet "$CAND" HEAD -- . ':!app/package.json' ':!app/package-lock.json' "${NOTES[@]}" ||
    { echo "the code changed since $CAND: publish another candidate first" >&2; exit 1; }
  echo "== promoting $CAND to $V"
fi

# base: what the installers are for (installed apps update by code as long as
# it stays the same). New installers only when this track's base changed (or
# it has none yet).
BASE="$(python3 -I -c "import json,sys; print(json.load(open(sys.argv[1])).get('erisBase', 1))" "$R/app/package.json")-$(node -p "require('$R/app/node_modules/electron/package.json').version")"
INST_JSON="installers-$TRACK.json"
OLD_BASE=$(curl -fsSL "$DL/eris-installers/$INST_JSON" 2>/dev/null | python3 -I -c "import json,sys; print(json.load(sys.stdin)['base'])" 2>/dev/null || true)
INSTALLERS=""
if [ "$OLD_BASE" != "$BASE" ] || [ "${NEW_INSTALLERS:-0}" = 1 ]; then INSTALLERS=1; fi

# The Windows helper says its version, so it would be a new download every
# time. While its source is the same, the last published one stays (16.38),
# and GitHub builds only the server, which holds the version (16.56).
# Not with new installers: those hold today's.
PREV=""
if [ -z "$INSTALLERS" ]; then
  for u in "$DL/test" "https://github.com/$REPO/releases/latest/download"; do
    curl -fsSL "$u/code-windows-amd64.json" -o "$OUT/prev.json" 2>/dev/null || continue
    PV=$(python3 -I -c "import json,sys; print(json.load(open(sys.argv[1]))['version'])" "$OUT/prev.json")
    git -C "$R" rev-parse -q --verify "v$PV^{commit}" >/dev/null || continue
    if git -C "$R" diff --quiet "v$PV" -- helper; then
      PREV="$OUT/prev.json"; echo "== the Windows helper is unchanged since $PV: kept"; break
    fi
  done
fi

# The Windows build starts on GitHub now, beside the tests: this commit with
# the version set, pushed to the github-build branch (nothing else moves).
ON_GITHUB=${ON_GITHUB:-$([ "$PUBLISH" = "--publish" ] && echo 1 || echo 0)}
GHSHA=""
if [ "$ON_GITHUB" = 1 ]; then
  git -C "$R" diff --quiet HEAD || { echo "commit your changes first" >&2; exit 1; }
  WT=$(mktemp -d)
  git -C "$R" worktree add -q --detach "$WT/eris" HEAD
  (cd "$WT/eris/app" && npm version --no-git-tag-version --allow-same-version "$V" >/dev/null)
  MARK=""; [ -n "$INSTALLERS" ] && MARK=" [installer${RC:+ test}]"
  [ -n "$PREV" ] && MARK=" [server only]"
  git -C "$WT/eris" commit -q --allow-empty -am "Windows build of $V$MARK"
  GHSHA=$(git -C "$WT/eris" rev-parse HEAD)
  git -C "$WT/eris" push -q -f origin "HEAD:refs/heads/github-build" 2>/dev/null || { echo "the code for the Windows build didn't reach GitHub" >&2; exit 1; }
  git -C "$R" worktree remove --force "$WT/eris"; rmdir "$WT"
  echo "== Windows build started on GitHub$MARK"
fi
took "getting ready"

# gate NAME LOG CMD...: one release test, timed; a failure stops the release.
gate() {
  local name=$1 log=$2 t0=$SECONDS; shift 2
  "$@" > "$R/dist/release-$log.log" 2>&1 || { echo "the $name test fails: no release (see dist/release-$log.log)" >&2; exit 1; }
  echo "   $name: $((SECONDS - t0)) s"
}

# Names the app uses that no longer exist (a second; for every release, also
# a promotion or one whose tests are skipped): DESIGN.md 16.43.
mkdir -p "$R/dist"
node "$R/app/test-names.mjs" > "$R/dist/release-names.log" 2>&1 || { cat "$R/dist/release-names.log" >&2; echo "the app uses something that no longer exists: no release" >&2; exit 1; }
# Who gets a share from whom: the rules (DESIGN.md 16.27; under a second).
node "$R/app/test-feeds.mjs" > "$R/dist/release-feeds.log" 2>&1 || { grep WRONG "$R/dist/release-feeds.log" | head -5 >&2; echo "who feeds whom breaks the rules: no release" >&2; exit 1; }
# What diagnostics may hold, and to whom they go (DESIGN.md 16.55; instant).
node "$R/app/test-scrub.mjs" > "$R/dist/release-scrub.log" 2>&1 || { cat "$R/dist/release-scrub.log" >&2; echo "diagnostics would hold what they mustn't: no release" >&2; exit 1; }

# The tested code: app, server and helper as committed (a release from a
# changed tree tests that). Code that already passed isn't tested again (a
# release that stopped after its tests, retried).
CODE_ID=$(git -C "$R" ls-files -s app server helper | grep -v ' helper/build-windows.sh$' | sha256sum | cut -c1-16)
git -C "$R" diff --quiet HEAD -- app server helper || CODE_ID=""
STAMP="$R/dist/tested-$CODE_ID"
if [ -n "$CAND" ]; then
  echo "== tests: skipped, the same code was tested as $CAND"
elif [ -n "${SKIP_TESTS:-}" ]; then
  echo "== tests: SKIPPED at the owner's word (SKIP_TESTS=1): to be tested by hand"
elif [ -n "$CODE_ID" ] && [ -f "$STAMP" ]; then
  echo "== tests: skipped, this exact code passed them $(date -r "$STAMP" '+%F %H:%M')"
else
  # The server's own tests, then a real call end to end on this PC (silent,
  # its own ports, never the live server's): 0.7.0 broke calls while every
  # server test passed. About three minutes in all (16.33's budget: 5).
  echo "== tests"
  GATE0=$SECONDS
  (cd "$R/server" && go test ./... >/dev/null) || { echo "the server's tests fail: no release (cd server && go test ./...)" >&2; exit 1; }
  (cd "$R/app" && npx vite build >/dev/null 2>&1) || { echo "the app doesn't build: no release (cd app && npx vite build)" >&2; exit 1; }
  (cd "$R/server" && go build -o bin/eris-server . ) || { echo "the server doesn't build: no release" >&2; exit 1; }
  (cd "$R/helper" && go build -o bin/ ./cmd/...) || { echo "the helper doesn't build: no release" >&2; exit 1; }
  gate "locked messages" vault node "$R/app/test-vault.mjs"
  gate "code updates" codeupdate node "$R/app/test-codeupdate.mjs"
  gate "call" calls "$R/app/test-calls.sh"
  gate "network-change" netchange "$R/app/test-netchange.sh"
  gate "mute key" keys "$R/app/test-keys.sh"
  gate "introducer" link "$R/app/test-link.sh"
  gate "restart" restart "$R/app/test-restart.sh"
  gate "direct voice" direct-voice "$R/app/test-direct-voice.sh"
  gate "lossy share" share-loss env GATE=1 "$R/app/test-share-loss.sh"
  gate "paced share" share-pace env GATE=1 PACE=1 "$R/app/test-share-loss.sh"
  gate "files kept by the server" files-local env -u ERIS_R2 "$R/app/test-files.sh"
  # Files through real outside storage, when its details are at hand (ERIS_R2=FILE).
  if [ -n "${ERIS_R2:-}" ]; then
    gate "outside storage files" files env ERIS_R2="$ERIS_R2" "$R/app/test-files.sh"
  fi
  echo "   all tests: $((SECONDS - GATE0)) s"
  [ -n "$CODE_ID" ] && touch "$STAMP"
fi
took "tests"

if [ "$PUBLISH" = "--publish" ]; then
  git -C "$R" diff --quiet && git -C "$R" diff --cached --quiet || { echo "commit your changes first" >&2; exit 1; }
  if [ -n "$RC" ]; then
    [ "$START" = next ] || { echo "candidates are published from next, not $START" >&2; exit 1; }
  else
    case "$START" in
      next)
        git -C "$R" switch -q master
        git -C "$R" merge -q --no-edit next || { echo "merging next into master failed; sort it out by hand" >&2; exit 1; }
        echo "== merged next into master" ;;
      master) ;;
      *) echo "publish from next (or master for a fix to released code), not $START" >&2; exit 1 ;;
    esac
  fi
  gh auth status 2>&1 | grep -A1 "account freethought78" | grep -q "Active account: true" || { echo "gh isn't on freethought78" >&2; exit 1; }
fi

B0=$SECONDS
echo "== version $V ($TRACK)"
(cd "$R/app" && npm version --no-git-tag-version --allow-same-version "$V" >/dev/null)
mkdir -p "$R/server/bin" "$R/server/bin-windows" "$R/helper/dist/windows"
# Exactly the code GitHub is building, or nothing (next merged into master must still be it).
if [ -n "$GHSHA" ]; then
  git -C "$R" diff --quiet "$GHSHA" -- app server helper || { echo "GitHub is building other code than this: no release" >&2; exit 1; }
fi

echo "== server"
server() { (cd "$R/server" && CGO_ENABLED=0 GOOS=$1 GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$V" -o "$2" .); }
server linux "$OUT/eris-server-linux-amd64"
if [ -z "$GHSHA" ]; then
  "$R/tools/winres.sh" "$V" "$R/server" eris-server.exe "Eris server"
  server windows "$R/server/bin-windows/eris-server.exe"
fi
# The apps carry the server too, for hosting (Host).
cp "$OUT/eris-server-linux-amd64" "$R/server/bin/eris-server.new" && mv -f "$R/server/bin/eris-server.new" "$R/server/bin/eris-server"
echo "== helper"
# (-buildvcs=false: no commit stamped in, so unchanged code gives the same
# files, which are then neither uploaded nor downloaded again: 16.38)
(cd "$R/helper" && go build -trimpath -buildvcs=false -ldflags "-s -w" -o bin/ ./cmd/...)
[ -n "$GHSHA$PREV" ] || "$R/helper/build-windows.sh" >/dev/null

# Eris's code: one app.asar for both platforms and both tracks (the track is
# the installed app's, 16.38), taken from an unpacked build.
echo "== code"
(cd "$R/app" && rm -rf out && npx vite build >/dev/null && npx electron-builder --linux dir --publish never >/dev/null)
cp "$R/app/out/linux-unpacked/resources/app.asar" "$OUT/app.asar"
took "building here"

if [ -n "$GHSHA" ]; then
  RUN=""
  for _ in $(seq 60); do
    RUN=$(gh run list --repo $REPO --workflow windows --branch github-build --limit 5 --json databaseId,headSha --jq ".[]|select(.headSha==\"$GHSHA\")|.databaseId" | head -1)
    [ -n "$RUN" ] && break; sleep 2
  done
  [ -n "$RUN" ] || { echo "GitHub never started the Windows build" >&2; exit 1; }
  echo "== Windows, from GitHub: https://github.com/$REPO/actions/runs/$RUN"
  gh run watch "$RUN" --repo $REPO --interval 5 --exit-status >/dev/null || { echo "the Windows build failed on GitHub: no release" >&2; exit 1; }
  mkdir -p "$OUT/github"
  gh run download "$RUN" --repo $REPO --dir "$OUT/github"
  cp "$OUT/github/programs/server/bin-windows/eris-server.exe" "$R/server/bin-windows/"
  [ -n "$PREV" ] || cp "$OUT/github/programs/helper/dist/windows/"* "$R/helper/dist/windows/"
  took "waiting for GitHub"
fi
cp "$R/server/bin-windows/eris-server.exe" "$OUT/eris-server-windows-amd64.exe"
# Compressed copies (a third of the size): what new servers, the test server
# and code updates download. SHA256SUMS keeps the programs' own checksums.
for s in "$OUT"/eris-server-*; do gzip -9 -n -c "$s" > "$s.gz"; done
SERVER_URL="$DL/v$V"; [ -n "$RC" ] && SERVER_URL="$DL/test"
gh release view eris-files --repo $REPO --json assets --jq '.assets[].name' > "$OUT/have.txt" 2>/dev/null || : > "$OUT/have.txt"
python3 -I "$R/tools/codelist.py" "$OUT" "$V" "$BASE" "$SERVER_URL" "$OUT/have.txt" $PREV

# Installers (see BASE above): Windows' from GitHub, Linux' from here.
if [ -n "$INSTALLERS" ]; then
  echo "== installers ($TRACK: base ${OLD_BASE:-none} -> $BASE)"
  mkdir -p "$OUT/installers"
  CFG=(); NAME=Eris; YML=latest
  if [ -n "$RC" ]; then CFG=(--config builder-test.cjs); NAME=Eris-Test; YML=test; fi
  WIN=(--win nsis --x64); [ -n "$GHSHA" ] && WIN=()
  (cd "$R/app" && npx electron-builder "${CFG[@]}" "${WIN[@]}" --linux AppImage --publish never >/dev/null)
  FROM="$R/app/out"; [ -n "$GHSHA" ] && FROM="$OUT/github/installer/app/out"
  cp "$FROM/$NAME-Setup-$V.exe" "$FROM/$NAME-Setup-$V.exe.blockmap" "$FROM/$YML.yml" \
     "$R/app/out/$NAME-$V.AppImage" "$R/app/out/$YML-linux.yml" "$OUT/installers/"
  printf '{"base": "%s", "version": "%s"}\n' "$BASE" "$V" > "$OUT/installers/$INST_JSON"
else
  echo "== installers: unchanged ($TRACK base $BASE)"
fi
# Apps from before code updates (0.19.1 and older) look for latest.yml in the
# newest stable release, whichever it is, and nowhere else. So every stable
# release carries it: without new installers, the last ones' (from the
# eris-installers feed), pointing back at the release they sit in. Missing
# from 0.20.1 to 0.21.0, it left those apps unable to update (DESIGN.md 16.47).
OLDWAY=()
if [ -z "$RC" ] && [ -z "$INSTALLERS" ]; then
  mkdir -p "$OUT/oldway"
  for y in latest.yml latest-linux.yml; do
    curl -fsSL "$DL/eris-installers/$y" | sed "s#$DL/#../#" > "$OUT/oldway/$y"
    OLDWAY+=("$OUT/oldway/$y")
  done
  node "$R/app/test-oldupdate.mjs" "$OUT/oldway" || { echo "apps from before 0.20.0 couldn't update to this release: no release (DESIGN.md 16.47)" >&2; exit 1; }
fi

(cd "$OUT" && sha256sum -- eris-server-linux-amd64 eris-server-windows-amd64.exe code-*.json > SHA256SUMS)
# What goes up: the compressed servers only (servers from 0.20.0 on update
# from them). The uncompressed ones, for servers from before 0.20.0, stopped
# at the owner's word after 0.20.1 (2026-12-16); RAW_SERVERS=1 adds them back.
SERVERS=("$OUT"/eris-server-*.gz)
[ -z "$RC" ] && [ "${RAW_SERVERS:-0}" = 1 ] && SERVERS+=("$OUT/eris-server-linux-amd64" "$OUT/eris-server-windows-amd64.exe")
NEW=$( (du -cb "${SERVERS[@]}" "$OUT"/code-*.json "$OUT"/blobs/* "$OUT"/installers/* 2>/dev/null || true) | tail -1 | cut -f1)
echo "== built in $OUT ($((SECONDS - B0)) s); to upload: $((NEW / 1000000)) MB"
took "lists and installers"

[ "$PUBLISH" = "--publish" ] || { times; exit 0; }

# up RELEASE FILES...: an upload that gives up on a stalled connection and tries again.
up() {
  local rel=$1; shift
  [ $# -gt 0 ] || return 0
  for i in 1 2 3; do
    timeout 1200 gh release upload "$rel" --repo $REPO --clobber "$@" && return 0
    echo "   upload to $rel failed or stalled; trying again ($i)" >&2
  done
  return 1
}
# old_installers TAG: Eris's installers in every other release, as "tag file".
old_installers() {
  gh api "repos/$REPO/releases" --paginate -q '.[] | .tag_name as $t | .assets[] | select(.name | test("^Eris-(Setup-)?[0-9.]+\\.(exe|AppImage)$")) | $t + " " + .name' | awk -v keep="$1" '$1 != keep'
}
# drop_installers: takes down the ones listed on its input (one that stays is only said).
drop_installers() {
  while read -r t f; do
    if gh release delete-asset "$t" "$f" --repo $REPO -y </dev/null; then echo "old installer taken down: $f"; else echo "still up: $f (take it down by hand)" >&2; fi
  done
}
# ensure NAME TITLE NOTES: a release that's never "latest" (file stores, feeds).
ensure() {
  gh release view "$1" --repo $REPO >/dev/null 2>&1 ||
    gh release create "$1" --repo $REPO --prerelease --latest=false --target next --title "$2" --notes "$3" >/dev/null
}
# tidy: once published, older build folders go (they had piled up to 21 GB):
# only this release's stays, and the installer build's leftovers.
tidy() {
  find "$R/dist" -maxdepth 1 -type d -name 'release-*' ! -name "release-$V" -exec rm -rf {} +
  rm -rf "$R/app/out"
}
U0=$SECONDS
ensure eris-files "Eris's code, by content" "Files the apps' code updates point to (DESIGN.md 16.38). Not for downloading by hand."
up eris-files "$OUT"/blobs/*

git -C "$R" add app/package.json app/package-lock.json
if [ -n "$RC" ]; then
  git -C "$R" diff --cached --quiet || git -C "$R" commit -q -m "Candidate $V"
  git -C "$R" tag -a "v$V" -m "Eris $V (release candidate)"
  git -C "$R" push -q origin next "v$V"
  NOTES="Eris Test $V: the release candidate being tested (DESIGN.md 16.37). Not for everyday use: it joins only the Eris test server. Install Eris Test from the eris-installers release; it updates itself to each candidate."
  ensure test "Eris Test $V" "$NOTES"
  gh release edit test --repo $REPO --prerelease --latest=false --title "Eris Test $V" --notes "$NOTES" >/dev/null
  for a in $(gh release view test --repo $REPO --json assets --jq '.assets[].name'); do
    gh release delete-asset test "$a" --repo $REPO -y >/dev/null
  done
  up test "${SERVERS[@]}" "$OUT"/code-*.json "$OUT/SHA256SUMS"
  if [ -n "$INSTALLERS" ]; then
    ensure eris-installers "Eris installers" "Eris and Eris Test installers. After installing, Eris updates itself."
    up eris-installers "$OUT"/installers/*
    gh release view eris-installers --repo $REPO --json assets -q '.assets[].name' | awk -v v="$V" '/^Eris-Test-.*[.](exe|AppImage)$/ && !index($0, v) { print "eris-installers", $0 }' | drop_installers
  fi
  echo "== published candidate $V ($((SECONDS - U0)) s uploading)"
  took "uploading"
  "$R/tools/pages-deploy.sh" test || echo "the test web client wasn't deployed (tools/pages-deploy.sh test): do it by hand" >&2
  "$R/tools/test-server.sh" up || echo "the test server didn't come up (tools/test-server.sh up): do it by hand" >&2
  took "web client and test server"
  tidy
  times
  exit 0
fi

git -C "$R" diff --cached --quiet || git -C "$R" commit -q -m "Release $V"
git -C "$R" tag -a "v$V" -m "Eris $V"
git -C "$R" push -q origin master "v$V"
FILES=("${SERVERS[@]}" "$OUT"/code-*.json "$OUT/SHA256SUMS")
# New installers sit in this release, with latest.yml beside them (for apps
# from before code updates: OLDWAY above); the eris-installers feed points at them.
[ -n "$INSTALLERS" ] && FILES+=("$OUT"/installers/Eris-* "$OUT"/installers/latest*.yml)
FILES+=("${OLDWAY[@]}")
gh release create "v$V" --repo $REPO --latest --title "Eris $V" \
  --notes "Install Eris: from the eris-installers release (Windows: Eris-Setup-….exe, Linux: Eris-….AppImage); it updates itself after that. Servers on their own: eris-server-<os>-amd64, or \`eris-server -update\`. [Code signing policy](https://github.com/$REPO/blob/master/CODE_SIGNING_POLICY.md) · [Privacy](https://github.com/$REPO/blob/master/PRIVACY.md) · [Installing and removing](https://github.com/$REPO#installing)" >/dev/null
up "v$V" "${FILES[@]}"
if [ -n "$INSTALLERS" ]; then
  ensure eris-installers "Eris installers" "Eris and Eris Test installers. After installing, Eris updates itself."
  mkdir -p "$OUT/feed"
  for y in latest.yml latest-linux.yml; do
    python3 -I - "$OUT/installers/$y" "$OUT/feed/$y" "$DL/v$V/" <<'PY'
import re, sys
src, dst, base = sys.argv[1:4]
text = open(src).read()
text = re.sub(r"^(\s*(?:- )?url: |path: )(?!https?:)(\S+)", lambda m: m.group(1) + base + m.group(2), text, flags=re.M)
open(dst, "w").write(text)
PY
  done
  up eris-installers "$OUT"/feed/*.yml "$OUT/installers/$INST_JSON"
fi
echo "== published v$V ($((SECONDS - U0)) s uploading)"
took "uploading"
# GitHub can take a couple of minutes to show a new release as the newest
# (107 s for 0.25.1): the rest goes on meanwhile.
node "$R/app/test-oldupdate.mjs" "$V" > "$OUT/oldupdate.log" 2>&1 & OLDCHECK=$!
# The website's download links follow new installers.
[ -n "$INSTALLERS" ] && { "$R/tools/pages-deploy.sh" site || echo "the website's download links weren't updated (tools/pages-deploy.sh site)" >&2; }
"$R/tools/pages-deploy.sh" app || echo "the web client wasn't deployed (tools/pages-deploy.sh app): do it by hand" >&2
if [ "$START" = next ]; then
  git -C "$R" switch -q next
  git -C "$R" merge -q --ff-only master
  git -C "$R" push -q origin next
  echo "== next is level with master again"
fi
# Nothing left to test: the test server goes down (its data kept).
"$R/tools/test-server.sh" down || echo "the test server is still up (tools/test-server.sh down)" >&2
took "web client, branches and test server"
echo "== waiting for GitHub to show $V as the newest release"
if wait "$OLDCHECK"; then
  # The installers these replace are taken down (the owner, 2026-12-28; DESIGN.md 16.70):
  # only now that old apps are seen to be sent to the new ones.
  if [ -n "$INSTALLERS" ]; then old_installers "v$V" | drop_installers; fi
else
  echo "!! APPS FROM BEFORE 0.20.0 CAN'T UPDATE: put this right now (DESIGN.md 16.47)" >&2
fi
cat "$OUT/oldupdate.log"
took "until GitHub shows it"
tidy
times
