#!/usr/bin/env bash
# The push-to-mute key outside Eris (silent, hidden; safe while you stream:
# its own server and ports, no going live). The app joins a call on a
# throwaway server with push-to-mute on NumLock (Press to switch); the
# test presses NumLock on the app's private display, as a finger would
# (100 ms), three times: the key reader must watch the key, and each press
# must switch exactly once (muted, unmuted, muted), and the other member
# must see it as muted each time (Dev Notes #167). NumLock only worked
# inside Eris's window before (the reader didn't know it, 2026-12-01).
#
#   app/test-keys.sh [key-code] [x11-keysym]     (defaults: NumLock Num_Lock)
#
# Needs the server, the helper (eris-keys) and the app built, and xdotool.
set -u
CODE_KEY=${1:-NumLock}; SYM=${2:-Num_Lock}
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data
for d in :93 :94; do
  if [ -e "/tmp/.X11-unix/X${d#:}" ]; then echo "Display $d is already in use." >&2; exit 1; fi
done
pids=()
portfree() { for i in $(seq 1 40); do ss -ltn 2>/dev/null | grep -q ":7396 " || return 0; sleep 0.5; done; }
tree() { for p in "$@"; do echo $p; tree $(pgrep -P $p); done; }
cleanup() { local all; all=$(tree "${pids[@]}"); for p in $all; do kill $p 2>/dev/null; done; sleep 1; for p in $all; do kill -9 $p 2>/dev/null; done; portfree; rm -rf ~/.config/Eris-keys-a ~/.config/Eris-keys-b; }
trap cleanup EXIT
portfree
$R/server/bin/eris-server -addr 127.0.0.1:7396 -media-port 7324 -data $T/data -no-update-check -router no > $T/server.log 2>&1 & pids+=($!)
for i in $(seq 1 60); do grep -q "Owner code" $T/server.log 2>/dev/null && break; sleep 0.25; done
OWNER=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
LINK="127.0.0.1:7396#$FP"
Xvfb :93 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :94 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
sleep 1
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=keys-a DISPLAY=:93 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"A\",\"ownerCode\":\"$OWNER\"},\"voice\":true,\"muteKey\":\"$CODE_KEY\"}" > $T/a.log 2>&1 & pids+=($!)
sleep 3
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=keys-b DISPLAY=:94 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"B\"},\"voice\":true,\"seeMute\":\"A\"}" > $T/b.log 2>&1 & pids+=($!)
L=~/.config/Eris-keys-a/logs/app.log
for i in $(seq 1 60); do grep -q "auto test: mute key" $L 2>/dev/null && break; sleep 1; done
grep "push-to-talk\|auto test: mute key" $L
DISPLAY=:93 xdotool mousemove 1279 799 # the pointer off the window
LB=~/.config/Eris-keys-b/logs/app.log
count() { echo "$(grep -c 'auto test: mute key muted' $L) $(grep -c 'auto test: mute key unmuted' $L)"; }
seen() { echo "$(grep -c 'auto test: sees A muted' $LB) $(grep -c 'auto test: sees A unmuted' $LB)"; }
got=""; saw=""
for n in 1 2 3; do
  DISPLAY=:93 xdotool keydown $SYM; sleep 0.1; DISPLAY=:93 xdotool keyup $SYM; sleep 1.5
  got="$got$(count);"; saw="$saw$(seen);"
done
echo "== after each press (muted unmuted): $got"
echo "== B sees A (muted unmuted): $saw"
if grep -q "auto test: mute key watched" $L && [ "$got" = "1 0;1 1;2 1;" ] && [ "$saw" = "1 0;1 1;2 1;" ]; then
  echo "PASS: the key reader watched $CODE_KEY, each press switched once, and the other member saw it"
else
  echo "FAIL"; exit 1
fi
