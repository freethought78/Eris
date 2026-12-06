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
. "$R/app/test-lib.sh"
for d in :95 :96; do
  if [ -e "/tmp/.X11-unix/X${d#:}" ]; then echo "Display $d is already in use." >&2; exit 1; fi
done
pids=()
H=~/.config/Eris-calls-host/logs/app.log
P=~/.config/Eris-calls-player/logs/app.log
WATCH=($T/server.log $H $P)
cleanup() { stopall "${pids[@]}"; waitport 7398; rm -rf ~/.config/Eris-calls-host ~/.config/Eris-calls-player; }
trap cleanup EXIT
rm -rf ~/.config/Eris-calls-host ~/.config/Eris-calls-player # (a stopped run may have left its logs behind)
waitport 7398
$R/server/bin/eris-server -addr 127.0.0.1:7398 -media-port 7322 -data $T/data -voice livekit -no-update-check -router no > $T/server.log 2>&1 & pids+=($!)
serverready $T/server.log
CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
LINK="127.0.0.1:7398#$FP"
Xvfb :95 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :96 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
xready :95; xready :96
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=calls-host DISPLAY=:95 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"answerCalls\":true,\"camOn\":true,\"pcSound\":\"send\"}" > $T/app-host.log 2>&1 & pids+=($!)
waitfor "the Host's app to start" -- grep -q "auto test: Eris" $H
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=calls-player DISPLAY=:96 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Player\"},\"call\":\"Host\",\"privateMode\":true}" > $T/app-player.log 2>&1 & pids+=($!)
apps=("${pids[@]:3}")
waitfor "both apps in the call" -- atleast 2 "auto test: in the call" $H $P
ring=$(grep -c "auto test: call from Player ringing" $H 2>/dev/null)
incall=$(cat $H $P 2>/dev/null | grep -c 'auto test: in the call "Call: Player & Host" (private: list, vanishes: true)')
echo "== the Host was rung: $ring of 1; both in the call's private, vanishing room: $incall of 2"
# Private mode (DESIGN.md 16.10): the Player makes no direct connection, so
# the Host's camera goes to nobody, and the Player's own camera is refused.
waitfor "private mode checked on both sides" -- eval 'grep -q "auto test: private mode:" $P && grep -q "auto test: camera on:" $H'
priv=$( (grep -c "auto test: private mode: cameras received 0, own camera refused: true" $P; grep -c "auto test: camera on: true, sending to 0" $H) 2>/dev/null | awk '{s+=$1} END {print s+0}')
echo "== private mode: no camera either way: $priv of 2"
# PC sound (Dev Notes #220): the Host's PC's sound is captured (never played:
# silent) and mixed into its microphone, in a room that allows it.
waitfor "PC sound mixed" -- grep -q "auto test: pc sound: mixed" $H
pcs=$(grep -c "auto test: pc sound: mixed true" $H 2>/dev/null)
waitfor "the Player to learn about the PC sound" -- grep -q "sends PC sound: their voice is left unlevelled" $P
unlev=$(grep -c "sends PC sound: their voice is left unlevelled" $P 2>/dev/null)
echo "== PC sound mixed into the Host's voice: $pcs of 1; the Player leaves it unlevelled: $unlev of 1"
# The server checks who is really in each call (server/callcheck.go): it
# must reach LiveKit, and two well-behaved apps never need correcting.
cc=$(grep -c "calls: " $T/server.log)
hook=$(grep -c "LiveKit tells us who joins and leaves calls" $T/server.log)
echo "== the call check ran with nothing to correct: $([ "$cc" = 0 ] && echo 1 || echo "0 ($cc lines)") of 1; LiveKit's word on calls arrived: $hook of 1"
# Everyone leaves: the room must go (the server waits 2 minutes, quietly).
stopall "${apps[@]}"
gone=0
waitfor "the call's room to go" 200 -- grep -q "everyone had left, so it went" $T/server.log && gone=1
echo "== the call's room vanished once everyone left: $gone of 1"
if [ "$ring" -ge 1 ] && [ "$incall" -ge 2 ] && [ "$priv" -ge 2 ] && [ "$pcs" -ge 1 ] && [ "${unlev:-0}" -ge 1 ] && [ "$gone" -ge 1 ] && [ "$cc" = 0 ] && [ "$hook" -ge 1 ]; then echo PASS; rm -rf "$T"; else echo "FAIL (logs: $T)${STALLED:+; stalled:$STALLED}"; cp -r ~/.config/Eris-calls-host/logs $T/logs-host 2>/dev/null; cp -r ~/.config/Eris-calls-player/logs $T/logs-player 2>/dev/null; exit 1; fi
