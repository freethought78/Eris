#!/usr/bin/env bash
# Voice from outside the server's home, with the real app.
#
# 0.7.0 broke voice for members outside the host's home (2026-11-29) while
# it went on working on the host's own PC, so the other tests (all on one
# PC) didn't see it. This one puts the server where an outside member sees
# it: in its own container (Docker), reached through port forwarding like a
# router's, with a firewall that lets the server answer the app but never
# reach it first, as a member's home router does, and a delay like a real
# connection's. The app (this folder's build, hidden, silent) joins a room's
# voice; it passes when the call connects every time.
#
#   app/test-voice-outside.sh [tries] [delay ms]     (defaults: 3, 46)
#
# Needs the server and the app built, as for test-e2e.sh, and Docker. The
# first run makes a small image (Ubuntu with iptables and tc).
set -u
R=$(cd "$(dirname "$0")/.." && pwd)
TRIES=${1:-3}
DELAY=${2:-46}
IMG=eris-test-outside:1
NAME=eris-test-outside-server
if pgrep -x ptsend >/dev/null || pgrep -x ptrecv >/dev/null; then
  echo "Someone is streaming on this PC (ptsend/ptrecv running): not testing now."
  exit 2
fi
[ -x "$R/server/bin/eris-server" ] && [ -x "$R/server/bin/livekit-server" ] || { echo "build the server first (server/bin/eris-server, tools/livekit.sh)"; exit 2; }
[ -f "$R/app/dist/index.html" ] || { echo "build the app first (cd app && npx vite build)"; exit 2; }
if ! docker image inspect $IMG >/dev/null 2>&1; then
  echo "== making the test image $IMG"
  docker rm -f eris-test-outside-build >/dev/null 2>&1
  docker run --name eris-test-outside-build ubuntu:24.04 sh -c \
    "apt-get update -qq >/dev/null && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq iptables iproute2 >/dev/null" || exit 1
  docker commit eris-test-outside-build $IMG >/dev/null && docker rm eris-test-outside-build >/dev/null
fi
T=$(mktemp -d)
pids=()
tree() { for p in "$@"; do echo $p; tree $(pgrep -P $p); done; }
cleanup() {
  local all; all=$(tree "${pids[@]}")
  for p in $all; do kill $p 2>/dev/null; done
  docker rm -f $NAME >/dev/null 2>&1
  docker run --rm -v "$T:/t" $IMG sh -c 'rm -rf /t/data' >/dev/null 2>&1 # written by the container's root
  [ -n "${KEEP:-}" ] || rm -rf "$T"
  rm -rf "$HOME/.config/Eris-test-outside"
}
trap cleanup EXIT
mkdir -p "$T/data" "$T/srv"
cp "$R/server/bin/eris-server" "$R/server/bin/livekit-server" "$T/srv/"
# The server's firewall: answers only (it can't start anything towards the
# app, like a member's router), and the delay of a real connection.
FW="tc qdisc add dev eth0 root netem delay ${DELAY}ms && iptables -A OUTPUT -o lo -j ACCEPT && iptables -A OUTPUT -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT && iptables -A OUTPUT -p udp -j DROP"
docker rm -f $NAME >/dev/null 2>&1
docker run -d --name $NAME --cap-add NET_ADMIN -p 127.0.0.1:7497:7497 -p 172.17.0.1:7497:7497 -p 7332:7332/udp \
  -v "$T/srv:/srv:ro" -v "$T/data:/data" $IMG \
  sh -c "$FW && exec /srv/eris-server -addr :7497 -media-port 7332 -public 172.17.0.1 -data /data -router no -no-update-check" >/dev/null || exit 1
for i in $(seq 1 80); do docker logs $NAME 2>&1 | grep -q "Owner code" && break; sleep 0.25; done
docker logs $NAME 2>&1 | grep "voice:" | sed 's/^/  /'
CODE=$(docker logs $NAME 2>&1 | grep -oE "Owner code \(first join only\): \S+" | awk '{print $NF}')
FP=$(docker logs $NAME 2>&1 | grep -oE "Join link: \S+" | sed 's/.*#//')
Xvfb :95 -screen 0 1280x720x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
sleep 1
ok=0
for n in $(seq 1 "$TRIES"); do
  rm -rf "$HOME/.config/Eris-test-outside"
  L="$HOME/.config/Eris-test-outside/logs/app.log"
  (cd "$R/app" && ERIS_FAKE_MEDIA=1 ERIS_PROFILE=test-outside DISPLAY=:95 ./node_modules/.bin/electron . --no-sandbox --disable-gpu \
    --auto="{\"join\":{\"link\":\"172.17.0.1:7497#$FP\",\"name\":\"Outside$n\",\"ownerCode\":\"$CODE\"},\"voice\":true}" >"$T/app-$n.log" 2>&1) &
  E=$!; pids+=($E)
  r="no answer in 45 s"
  for i in $(seq 1 90); do
    if grep -q "voice: joined room" "$L" 2>/dev/null; then r="connected ($(grep -o 'connection setup took [0-9]* ms' "$L" | head -1))"; ok=$((ok + 1)); break; fi
    if grep -q "auto test: voice:" "$L" 2>/dev/null; then r="FAILED: $(grep -o 'auto test: voice:.*' "$L" | head -1)"; break; fi
    sleep 0.5
  done
  echo "== try $n: $r"
  cp "$L" "$T/applog-$n.log" 2>/dev/null
  for p in $(tree $E); do kill $p 2>/dev/null; done
  wait $E 2>/dev/null
done
dropped=$(docker exec $NAME iptables -L OUTPUT -v -n -x | awk '/DROP/ {print $1}')
echo "== the server's own first packets dropped by its firewall (as an outside member's router would): $dropped"
if [ "$ok" -eq "$TRIES" ]; then
  echo "PASS: voice connected from outside $ok of $TRIES times"
else
  echo "FAIL: voice connected from outside $ok of $TRIES times (logs kept in $T)"
  KEEP=1
  exit 1
fi
