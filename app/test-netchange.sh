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
for d in :93 :94; do
  if [ -e "/tmp/.X11-unix/X${d#:}" ]; then echo "Display $d is already in use." >&2; exit 1; fi
done
pids=()
portfree() { for i in $(seq 1 40); do ss -ltn 2>/dev/null | grep -q ":7388 " || return 0; sleep 0.5; done; }
tree() { for p in "$@"; do echo $p; tree $(pgrep -P $p); done; }
cleanup() { local all; all=$(tree "${pids[@]}"); for p in $all; do kill $p 2>/dev/null; done; sleep 1; for p in $all; do kill -9 $p 2>/dev/null; done; portfree; rm -rf ~/.config/Eris-net-host ~/.config/Eris-net-player; }
trap cleanup EXIT
portfree
$R/server/bin/eris-server -addr 127.0.0.1:7388 -media-port 7312 -data $T/data -no-update-check -router no > $T/server.log 2>&1 & pids+=($!)
# Until it has printed its owner code (a fixed second wasn't always enough).
for i in $(seq 1 60); do grep -q "Owner code" $T/server.log 2>/dev/null && break; sleep 0.25; done
CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
LINK="127.0.0.1:7388#$FP"
Xvfb :93 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :94 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
sleep 1
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=net-host DISPLAY=:93 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"answerCalls\":true,\"camOn\":true,\"netChange\":true}" > $T/app-host.log 2>&1 & pids+=($!)
sleep 2
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=net-player DISPLAY=:94 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Player\"},\"call\":\"Host\",\"camOn\":true}" > $T/app-player.log 2>&1 & pids+=($!)
for i in $(seq 1 60); do
  n=$(cat ~/.config/Eris-net-*/logs/app.log 2>/dev/null | grep -c "auto test: in the call")
  [ "$n" -ge 2 ] && break
  sleep 1
done
ring=$(grep -c "auto test: call from Player ringing" ~/.config/Eris-net-host/logs/app.log 2>/dev/null)
incall=$(cat ~/.config/Eris-net-*/logs/app.log 2>/dev/null | grep -c 'auto test: in the call "Call: Player & Host" (private: list, vanishes: true)')
echo "== the Host was rung: $ring of 1; both in the call's private, vanishing room: $incall of 2"
# Both cameras come through, the Host's network "changes", and each side must
# receive the other's camera again (a second "receiving" line each).
for i in $(seq 1 60); do
  h=$(grep -c "camera: receiving Player's" ~/.config/Eris-net-host/logs/app.log 2>/dev/null)
  p=$(grep -c "camera: receiving Host's" ~/.config/Eris-net-player/logs/app.log 2>/dev/null)
  [ "${h:-0}" -ge 2 ] && [ "${p:-0}" -ge 2 ] && break
  sleep 1
done
sim=$(grep -c "auto test: network change simulated" ~/.config/Eris-net-host/logs/app.log 2>/dev/null)
told=$(grep -c "network changed: reconnecting 1 camera(s), 0 share(s); telling 1 other(s)" ~/.config/Eris-net-host/logs/app.log 2>/dev/null)
echo "== network change simulated: $sim of 1, the other told: $told of 1"
echo "== cameras received again after it: Host $h (want 2), Player $p (want 2)"
# The VPN check (DESIGN.md 16.19) runs in the app and says where Eris comes out.
vpnline=$(grep -h "network: " ~/.config/Eris-net-host/logs/app.log 2>/dev/null | head -1)
echo "== VPN check: ${vpnline:-none}"
if [ "$incall" -ge 2 ] && [ "$sim" -ge 1 ] && [ "$told" -ge 1 ] && [ "${h:-0}" -ge 2 ] && [ "${p:-0}" -ge 2 ] && [ -n "$vpnline" ]; then echo PASS; rm -rf "$T"; else echo "FAIL (logs: $T)"; cp -r ~/.config/Eris-net-host/logs $T/logs-host 2>/dev/null; cp -r ~/.config/Eris-net-player/logs $T/logs-player 2>/dev/null; exit 1; fi
