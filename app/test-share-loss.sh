#!/usr/bin/env bash
# A shared screen over a lossy line (DESIGN.md 16.29): one app shares, with
# the helper sending through a simulated line that loses packets; another
# watches for a while. With re-sends for viewers the picture must keep
# going; without them (-resend=false, for comparison) it freezes again and
# again, as Chunk's did on 2026-12-08.
#
#   app/test-share-loss.sh [loss profile] [seconds]   (default loss=2%,burst=3, 20 s)
#
# GATE=1 (the release gate) runs only the fixed version and checks it holds
# up on its own (a steady picture: at least 50 fps on average, at most one
# freeze); the comparison run, which shows the fix is what makes the
# difference, is for when this code changes.
#
# PACE=1 tests pacing instead (DESIGN.md 16.30): an upload that drops bursts
# (22 Mbps with 2 ms of buffer: each frame overflows it, as on the sharer's
# cable line on 2026-12-08), a busy moving picture, and the comparison run
# with -pace off. Paced, the picture must keep its frame rate (once: 60 fps
# against 17 without).
#
# Silent; its own server, profiles (e2e-..., so the helper uses the test
# port, never the real app's) and displays.
set -u
R=$(cd "$(dirname "$0")/.." && pwd)
. "$R/app/test-lib.sh"
export ERIS_LOG_ALL=1 # the helper logs how it arrives every 2 s, also when all is well
NET=${1:-loss=2%,burst=3}
SECS=${2:-20} # (enough to tell: 61 fps against 14 without re-sends, 60 against 23 unpaced, 2026-12-24)
ON="-resend=true" OFF="-resend=false" WHAT="re-sends"
if [ -n "${PACE:-}" ]; then
  NET=${1:-kbps=22000,queue=2ms}
  ON="-pace auto" OFF="-pace off" WHAT="pacing"
fi
for d in 94 95; do [ -e /tmp/.X11-unix/X$d ] && { echo "Display :$d is already in use." >&2; exit 1; }; done
run() { # run ARGS: one share, watched for SECS; prints "freezes reports fps-average"
  local args=$1 T; T=$(mktemp -d); mkdir -p $T/data
  local H=~/.config/Eris-e2e-loss-host V=~/.config/Eris-e2e-loss-viewer
  pids=()
  WATCH=($T/server.log $H/logs/app.log $V/logs/app.log)
  rm -rf $H $V
  waitport 7392
  $R/server/bin/eris-server -addr 127.0.0.1:7392 -data $T/data -no-update-check -router no -via off > $T/server.log 2>&1 & srv=$!
  serverready $T/server.log
  local CODE FP
  CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
  FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
  Xvfb :94 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
  Xvfb :95 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
  xready :94; xready :95
  if [ -n "${PACE:-}" ]; then # a busy moving picture over the whole shared screen, silent
    SDL_AUDIODRIVER=dummy DISPLAY=:94 ffplay -loglevel quiet -an -noborder -left 0 -top 0 -x 1280 -y 800 \
      -f lavfi -i "testsrc2=s=1280x800:r=60,noise=alls=30:allf=t" >/dev/null 2>&1 & pids+=($!)
  fi
  (cd $R/app && ERIS_FAKE_MEDIA=1 ERIS_PROFILE=e2e-loss-host ERIS_HELPER_ARGS="-net $NET $args" DISPLAY=:94 \
    $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
    --auto="{\"join\":{\"link\":\"127.0.0.1:7392#$FP\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"voice\":true,\"shareScreen\":true}" > $T/app-host.log 2>&1) & pids+=($!)
  waitfor "Host to join" -- grep -q "Host joined" $T/server.log
  (cd $R/app && ERIS_FAKE_MEDIA=1 ERIS_PROFILE=e2e-loss-viewer DISPLAY=:95 \
    $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
    --auto="{\"join\":{\"link\":\"127.0.0.1:7392#$FP\",\"name\":\"Viewer\"},\"voice\":true,\"watch\":true}" > $T/app-viewer.log 2>&1) & pids+=($!)
  waitfor "the viewer to watch" 90 -- grep -q "auto test: watching" $V/logs/app.log
  sleep "$SECS" # (the measurement: watching for this long)
  local log; log=$(ls -t $H/logs/host-*.log | head -1)
  grep -h "connected directly" "$log" | tail -1 | sed 's/^/   /'
  python3 -I - "$log" <<'EOF'
import re, sys
fr = 0; fps = []
for l in open(sys.argv[1]):
    if "picture froze" in l: fr += 1
    m = re.search(r"watchers: \d+ (\d+) fps [\d.]+ Mbps lost ([\d.]+)%", l)
    if m: fps.append(int(m[1]))
print(fr, len(fps), round(sum(fps) / len(fps), 1) if fps else 0)
EOF
  [ -n "${KEEP:-}" ] && { cp -r $H/logs $T/host-logs; cp -r $V/logs $T/viewer-logs; echo "kept: $T" >&2; }
  stopall "${pids[@]}" $srv; waitport 7392; rm -rf $H $V; [ -n "${KEEP:-}" ] || rm -rf "$T"
}
cleanup() { stopall "${pids[@]}" ${srv:-}; rm -rf ~/.config/Eris-e2e-loss-host ~/.config/Eris-e2e-loss-viewer; }
trap cleanup EXIT
echo "== with $WHAT ($NET, ${SECS} s)"
with=$(run "$ON" | tee /dev/stderr | tail -1)
if [ -n "${GATE:-}" ]; then
  read fw nw aw <<<"$with"
  echo "== $WHAT: $fw freezes, $aw fps on average ($nw reports)"
  ok=$(python3 -I -c "print(int(${nw:-0} >= 5 and ${fw:-9} <= 1 and ${aw:-0} >= 50))")
  [ "$ok" = 1 ] && { echo PASS; exit 0; }
  echo "FAIL${STALLED:+ (stalled:$STALLED)}"; exit 1
fi
echo "== without $WHAT, for comparison"
[ -n "${ONE:-}" ] && exit 0
without=$(run "$OFF" | tee /dev/stderr | tail -1)
read fw nw aw <<<"$with"; read fo no ao <<<"$without"
echo "== freezes: $fw with $WHAT, $fo without; average frame rate seen: $aw with, $ao without ($nw and $no reports)"
if [ -n "${PACE:-}" ]; then # paced: frame rate kept, at least half again what it is unpaced
  ok=$(python3 -I -c "print(int($nw >= 5 and $no >= 5 and $fw <= $fo and $aw >= 1.5 * $ao and $aw >= 50))")
else
  ok=$(( ${nw:-0} >= 5 && ${no:-0} >= 5 && fw < fo && fw <= fo / 3 ))
fi
if [ "$ok" = 1 ]; then
  echo PASS
else
  echo "FAIL${STALLED:+ (stalled:$STALLED)}"; exit 1
fi
