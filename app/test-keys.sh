#!/usr/bin/env bash
# The push-to-mute key outside Eris (silent, hidden; safe while you stream:
# its own server and ports, no going live). The app joins a call on a
# throwaway server with push-to-mute on NumLock (Press to switch); the
# test presses NumLock on the app's private display, as a finger would
# (100 ms), three times: the key reader must watch the key, and each press
# must switch exactly once (muted, unmuted, muted), and the other member
# must see it as muted each time (Dev Notes #167). NumLock only worked
# inside Eris's window before (the reader didn't know it, 2026-12-01).
# Then the key reader is killed: it must come back by itself, and a fourth
# press must still switch (it stayed dead before: DESIGN.md 16.45).
#
#   app/test-keys.sh [key-code] [x11-keysym]     (defaults: NumLock Num_Lock)
#
# Needs the server, the helper (eris-keys) and the app built, and xdotool.
set -u
CODE_KEY=${1:-NumLock}; SYM=${2:-Num_Lock}
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data
. "$R/app/test-lib.sh"
for d in :93 :94; do
  if [ -e "/tmp/.X11-unix/X${d#:}" ]; then echo "Display $d is already in use." >&2; exit 1; fi
done
pids=()
H=~/.config/Eris-keys-a/logs/app.log
P=~/.config/Eris-keys-b/logs/app.log
WATCH=($T/server.log $H $P)
cleanup() { stopall "${pids[@]}"; waitport 7396; rm -rf ~/.config/Eris-keys-a ~/.config/Eris-keys-b; }
trap cleanup EXIT
rm -rf ~/.config/Eris-keys-a ~/.config/Eris-keys-b # (a stopped run may have left its logs behind)
waitport 7396
$R/server/bin/eris-server -addr 127.0.0.1:7396 -media-port 7324 -data $T/data -no-update-check -router no > $T/server.log 2>&1 & pids+=($!)
serverready $T/server.log
OWNER=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
LINK="127.0.0.1:7396#$FP"
Xvfb :93 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :94 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
xready :93; xready :94
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=keys-a DISPLAY=:93 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"A\",\"ownerCode\":\"$OWNER\"},\"voice\":true,\"muteKey\":\"$CODE_KEY\"}" > $T/a.log 2>&1 & pids+=($!)
waitfor "A's app to start" -- grep -q "auto test: Eris" $H
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=keys-b DISPLAY=:94 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"B\"},\"voice\":true,\"seeMute\":\"A\"}" > $T/b.log 2>&1 & pids+=($!)
L=$H
waitfor "A's mute key watched" -- grep -q "auto test: mute key" $L
grep "push-to-talk\|auto test: mute key" $L
DISPLAY=:93 xdotool mousemove 1279 799 # the pointer off the window
LB=$P
waitfor "B to hear A" -- grep -q "auto test: hearing" $LB
count() { echo "$(grep -c 'auto test: mute key muted' $L) $(grep -c 'auto test: mute key unmuted' $L)"; }
seen() { echo "$(grep -c 'auto test: sees A muted' $LB) $(grep -c 'auto test: sees A unmuted' $LB)"; }
got=""; saw=""
APP=${pids[3]} # A's app
reader() { for p in $(tree "$APP"); do ps -o args= -p "$p" | grep -q "eris-keys -key " && echo "$p"; done; }
for n in 1 2 3 4; do
  if [ $n = 4 ]; then
    old=$(reader); up=$(grep -c "push-to-talk: watching" $L)
    kill -9 $old # (this test's own app's)
    waitfor "the key reader to come back" 15 -- eval '[ "$(grep -c "push-to-talk: watching" $L)" -gt "$up" ]'
    new=$(reader); echo "== key reader killed ($old), back as $new"
  fi
  before=$(count); seenbefore=$(seen)
  DISPLAY=:93 xdotool keydown $SYM; sleep 0.1; DISPLAY=:93 xdotool keyup $SYM # (a tenth of a second held, as a finger does)
  # Until A has switched and B has seen it (or, if a press did nothing, until nothing moves).
  waitfor "press $n to switch A's mute" 15 -- eval '[ "$(count)" != "$before" ] && [ "$(seen)" != "$seenbefore" ]'
  got="$got$(count);"; saw="$saw$(seen);"
done
echo "== after each press (muted unmuted): $got"
echo "== B sees A (muted unmuted): $saw"
if grep -q "auto test: mute key watched" $L && [ -n "$old" ] && [ -n "$new" ] && [ "$old" != "$new" ] && [ "$got" = "1 0;1 1;2 1;2 2;" ] && [ "$saw" = "1 0;1 1;2 1;2 2;" ]; then
  echo "PASS: the key reader watched $CODE_KEY, each press switched once, the other member saw it, and it came back after being killed"
else
  echo "FAIL${STALLED:+ (stalled:$STALLED)}"; exit 1
fi
