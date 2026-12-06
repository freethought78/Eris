#!/usr/bin/env bash
# A network change mid-call (DESIGN.md 16.3 B), end to end on this PC
# (silent: Chromium's fake devices, all sound muted): two copies of the app
# call each other and turn their cameras on, peer to peer; then the Host acts
# as if its VPN had been switched on or off. Both sides must reconnect the
# cameras by themselves, with no restart.
#
#   app/test-netchange.sh
set -u
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data
. "$R/app/test-lib.sh"
for d in :93 :94; do
  if [ -e "/tmp/.X11-unix/X${d#:}" ]; then echo "Display $d is already in use." >&2; exit 1; fi
done
pids=()
H=~/.config/Eris-net-host/logs/app.log
P=~/.config/Eris-net-player/logs/app.log
WATCH=($T/server.log $H $P)
cleanup() { stopall "${pids[@]}"; waitport 7388; rm -rf ~/.config/Eris-net-host ~/.config/Eris-net-player; }
trap cleanup EXIT
rm -rf ~/.config/Eris-net-host ~/.config/Eris-net-player # (a stopped run may have left its logs behind)
waitport 7388
$R/server/bin/eris-server -addr 127.0.0.1:7388 -media-port 7312 -data $T/data -no-update-check -router no > $T/server.log 2>&1 & pids+=($!)
serverready $T/server.log
CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
LINK="127.0.0.1:7388#$FP"
Xvfb :93 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :94 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
xready :93; xready :94
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=net-host DISPLAY=:93 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"answerCalls\":true,\"camOn\":true,\"netChange\":true}" > $T/app-host.log 2>&1 & pids+=($!)
waitfor "the Host's app to start" -- grep -q "auto test: Eris" $H
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=net-player DISPLAY=:94 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Player\"},\"call\":\"Host\",\"camOn\":true}" > $T/app-player.log 2>&1 & pids+=($!)
waitfor "both apps in the call" -- atleast 2 "auto test: in the call" $H $P
ring=$(grep -c "auto test: call from Player ringing" ~/.config/Eris-net-host/logs/app.log 2>/dev/null)
incall=$(cat ~/.config/Eris-net-*/logs/app.log 2>/dev/null | grep -c 'auto test: in the call "Call: Player & Host" (private: list, vanishes: true)')
echo "== the Host was rung: $ring of 1; both in the call's private, vanishing room: $incall of 2"
# Both cameras come through, the Host's network "changes", and each side must
# receive the other's camera again (a second "receiving" line each).
waitfor "both cameras received again" -- eval 'atleast 2 "camera: receiving Player'"'"'s" $H && atleast 2 "camera: receiving Host'"'"'s" $P'
h=$(grep -c "camera: receiving Player's" $H 2>/dev/null)
p=$(grep -c "camera: receiving Host's" $P 2>/dev/null)
sim=$(grep -c "auto test: network change simulated" ~/.config/Eris-net-host/logs/app.log 2>/dev/null)
told=$(grep -c "network changed: reconnecting 1 camera(s), 0 share(s); telling 1 other(s)" ~/.config/Eris-net-host/logs/app.log 2>/dev/null)
echo "== network change simulated: $sim of 1, the other told: $told of 1"
echo "== cameras received again after it: Host $h (want 2), Player $p (want 2)"
# The VPN check (DESIGN.md 16.19) runs in the app and says where Eris comes out.
waitfor "the VPN check" -- grep -q "network: " $H
vpnline=$(grep -h "network: " $H 2>/dev/null | head -1)
echo "== VPN check: ${vpnline:-none}"
if [ "$incall" -ge 2 ] && [ "$sim" -ge 1 ] && [ "$told" -ge 1 ] && [ "${h:-0}" -ge 2 ] && [ "${p:-0}" -ge 2 ] && [ -n "$vpnline" ]; then echo PASS; rm -rf "$T"; else echo "FAIL (logs: $T)${STALLED:+; stalled:$STALLED}"; cp -r ~/.config/Eris-net-host/logs $T/logs-host 2>/dev/null; cp -r ~/.config/Eris-net-player/logs $T/logs-player 2>/dev/null; exit 1; fi
