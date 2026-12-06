#!/usr/bin/env bash
# Calls, end to end on this PC (silent: Chromium's fake devices, all sound
# muted, ringtones not played): a fresh eris-server on its own ports, two
# copies of the app on private virtual screens; the Player calls the Host,
# the Host accepts, and both must end up in the call's own private room, in
# its voice. Then everyone leaves, and the room must vanish.
#
#   app/test-calls.sh
set -u
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data
for d in :95 :96; do
  if [ -e "/tmp/.X11-unix/X${d#:}" ]; then echo "Display $d is already in use." >&2; exit 1; fi
done
pids=()
portfree() { for i in $(seq 1 40); do ss -ltn 2>/dev/null | grep -q ":7398 " || return 0; sleep 0.5; done; }
tree() { for p in "$@"; do echo $p; tree $(pgrep -P $p); done; }
cleanup() { local all; all=$(tree "${pids[@]}"); for p in $all; do kill $p 2>/dev/null; done; sleep 1; for p in $all; do kill -9 $p 2>/dev/null; done; portfree; rm -rf ~/.config/Eris-calls-host ~/.config/Eris-calls-player; }
trap cleanup EXIT
portfree
$R/server/bin/eris-server -addr 127.0.0.1:7398 -media-port 7322 -data $T/data -no-update-check -router no > $T/server.log 2>&1 & pids+=($!)
# Until it has printed its owner code (a fixed second wasn't always enough).
for i in $(seq 1 60); do grep -q "Owner code" $T/server.log 2>/dev/null && break; sleep 0.25; done
CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
LINK="127.0.0.1:7398#$FP"
Xvfb :95 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :96 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
sleep 1
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=calls-host DISPLAY=:95 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"answerCalls\":true,\"camOn\":true,\"pcSound\":\"send\"}" > $T/app-host.log 2>&1 & pids+=($!)
sleep 2
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=calls-player DISPLAY=:96 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Player\"},\"call\":\"Host\",\"privateMode\":true}" > $T/app-player.log 2>&1 & pids+=($!)
for i in $(seq 1 60); do
  n=$(cat ~/.config/Eris-calls-*/logs/app.log 2>/dev/null | grep -c "auto test: in the call")
  [ "$n" -ge 2 ] && break
  sleep 1
done
ring=$(grep -c "auto test: call from Player ringing" ~/.config/Eris-calls-host/logs/app.log 2>/dev/null)
incall=$(cat ~/.config/Eris-calls-*/logs/app.log 2>/dev/null | grep -c 'auto test: in the call "Call: Player & Host" (private: list, vanishes: true)')
echo "== the Host was rung: $ring of 1; both in the call's private, vanishing room: $incall of 2"
# Private mode (DESIGN.md 16.10): the Player makes no direct connection, so
# the Host's camera goes to nobody, and the Player's own camera is refused.
for i in $(seq 1 60); do grep -q "auto test: private mode:" ~/.config/Eris-calls-player/logs/app.log 2>/dev/null && grep -q "auto test: camera on:" ~/.config/Eris-calls-host/logs/app.log 2>/dev/null && break; sleep 1; done
priv=$( (grep -c "auto test: private mode: cameras received 0, own camera refused: true" ~/.config/Eris-calls-player/logs/app.log; grep -c "auto test: camera on: true, sending to 0" ~/.config/Eris-calls-host/logs/app.log) 2>/dev/null | awk '{s+=$1} END {print s+0}')
echo "== private mode: no camera either way: $priv of 2"
# PC sound (Dev Notes #220): the Host's PC's sound is captured (never played:
# silent) and mixed into its microphone, in a room that allows it.
for i in $(seq 1 30); do grep -q "auto test: pc sound: mixed" ~/.config/Eris-calls-host/logs/app.log 2>/dev/null && break; sleep 1; done
pcs=$(grep -c "auto test: pc sound: mixed true" ~/.config/Eris-calls-host/logs/app.log 2>/dev/null)
echo "== PC sound mixed into the Host's voice: $pcs of 1"
# The server checks who is really in each call (server/callcheck.go): it
# must reach LiveKit, and two well-behaved apps never need correcting.
cc=$(grep -c "calls: " $T/server.log)
echo "== the call check ran with nothing to correct: $([ "$cc" = 0 ] && echo 1 || echo "0 ($cc lines)") of 1"
# Everyone leaves: the room must go (after the server's 2-minute wait).
for p in "${pids[@]:3}"; do kill $p 2>/dev/null; done
gone=0
for i in $(seq 1 40); do grep -q "everyone had left, so it went" $T/server.log && { gone=1; break; }; sleep 5; done
echo "== the call's room vanished once everyone left: $gone of 1"
if [ "$ring" -ge 1 ] && [ "$incall" -ge 2 ] && [ "$priv" -ge 2 ] && [ "$pcs" -ge 1 ] && [ "$gone" -ge 1 ] && [ "$cc" = 0 ]; then echo PASS; rm -rf "$T"; else echo "FAIL (logs: $T)"; cp -r ~/.config/Eris-calls-host/logs $T/logs-host 2>/dev/null; cp -r ~/.config/Eris-calls-player/logs $T/logs-player 2>/dev/null; exit 1; fi
