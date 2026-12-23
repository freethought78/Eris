#!/usr/bin/env bash
# Relays (DESIGN.md 16.27) among simulated members, in a sealed-off network of
# its own: nothing here touches this PC's network, the real Eris or a server
# anyone uses. Each member has a line of their own (upload speed, a home
# router's small buffer, distance). The sharer and the player are the real
# app; the others are helper/cmd/crowd, which join and connect as real
# members do but decode nothing, so a crowd fits on one PC.
#
#   app/test-relay.sh
#     WATCHERS=3        how many others watch
#     VIA=player     who they get it from: player (passed on), host (as today), none
#     UP_HOST=22000 UP_PLAYER=25000 UP=20000   uploads, kbps
#     RELAY_KBPS=0   the most the player may use for passing on (0: as much as fits)
#     JITTER=0       ms: a shaky line (Wi-Fi) for everyone
#     BUSY=0         kbps: someone else in the player's home sends this much for 6 s, half way
#     FRONT=1        the share comes in through the player's helper (front.go)
#     CHAIN=1        with VIA=player: each watcher gets it from the one before, the first from the player
#     DELAY=30       ms one way to each member
#     SECS=20        how long is measured
#
# Prints one line for the player (what they saw while playing) and one for each
# of the others. Silent. Not in the release gate.
set -u
if [ -z "${SEALED:-}" ]; then
  . "$(dirname "$0")/test-lib.sh"
  SEALED=1 timeout 240 unshare -rnm --kill-child --fork --pid --mount-proc bash "$0"; r=$?
  exit $r
fi
R=$(cd "$(dirname "$0")/.." && pwd); LOGS="$R/dist/relay-test"; mkdir -p "$LOGS"; T=$(mktemp -d "$LOGS/$(date +%H%M%S)-XXXX")
mount -t tmpfs none /tmp # its own: runs side by side never meet (screens, sockets)
WATCHERS=${WATCHERS:-3} VIA=${VIA:-player} UP_HOST=${UP_HOST:-22000} UP_PLAYER=${UP_PLAYER:-25000} UP=${UP:-20000}
RELAY_KBPS=${RELAY_KBPS:-0} DELAY=${DELAY:-30} JITTER=${JITTER:-0} BUSY=${BUSY:-0} SECS=${SECS:-20}
until_() { local e=$((SECONDS + $1)); until eval "$2"; do [ $SECONDS -ge $e ] && return 1; sleep 0.1; done; }
die() { echo "STOPPED: $1"; tail -n 6 "$T"/*.log 2>/dev/null | cut -c1-220; tail -n 12 $H/logs/app.log $P/logs/app.log 2>/dev/null | cut -c1-220; exit 1; }
export XDG_CONFIG_HOME="$T/config" # each run has its own folder: nothing to clean up, and several can run side by side
H=$XDG_CONFIG_HOME/Eris-e2e-relay-host P=$XDG_CONFIG_HOME/Eris-e2e-relay-player; mkdir -p "$XDG_CONFIG_HOME"
# The internet: one switch, the server on it.
ip link set lo up; ip link add sw0 address 02:00:00:00:00:01 type bridge; ip link set sw0 up; ip addr add 10.9.0.1/16 dev sw0
n=0
# member NAME UPLOAD_KBPS: a place of their own on it; in_ NAME CMD runs there.
declare -A NS
member() {
  n=$((n + 1)); unshare -n sleep 1000 & local p=$!; NS[$1]=$p
  until_ 5 "[ \"\$(readlink /proc/$p/ns/net)\" != \"\$(readlink /proc/self/ns/net)\" ]"
  ip link add v$n type veth peer name eth0 netns $p; ip link set v$n master sw0 up
  tc qdisc add dev v$n root netem delay ${DELAY}ms $([ $JITTER -gt 0 ] && echo ${JITTER}ms distribution normal rate 1gbit) limit 20000
  nsenter -t $p -n sh -c "ip link set lo up; ip addr add 10.9.1.$n/16 dev eth0; ip link set eth0 up; tc qdisc add dev eth0 root tbf rate ${2}kbit burst 12kb latency 40ms"
}
in_() { local p=${NS[$1]}; shift; nsenter -t $p -n "$@"; }
"$R/server/bin/eris-server" -addr 10.9.0.1:7300 -data "$T/d" -no-update-check -router no -via off > "$T/server.log" 2>&1 &
until_ 20 'grep -q "Join link" $T/server.log' || die server
CODE=$(grep -oE "Owner code \(first join only\): \S+" "$T/server.log" | awk '{print $NF}'); FP=$(grep -oE "Join link: \S+" "$T/server.log" | sed 's/.*#//')
DH=70 DP=71
for d in $DH $DP; do Xvfb :$d -screen 0 1920x1080x24 -nolisten tcp >/dev/null 2>&1 & until_ 10 "[ -e /tmp/.X11-unix/X$d ]" || die display; done
SDL_AUDIODRIVER=dummy DISPLAY=:$DH ffplay -loglevel quiet -an -noborder -left 0 -top 0 -x 1920 -y 1080 -f lavfi -i "testsrc2=s=1920x1080:r=60,noise=alls=12:allf=t" >/dev/null 2>&1 &
member host $UP_HOST; member player $UP_PLAYER
app() { # app NAME DISPLAY AUTO
  (cd "$R/app" && ERIS_FAKE_MEDIA=1 ERIS_PROFILE=e2e-relay-$1 DISPLAY=:$2 in_ $1 ./node_modules/electron/dist/electron . --no-sandbox --disable-gpu --auto="$3" > "$T/$1.log" 2>&1) &
}
app host $DH "{\"join\":{\"link\":\"10.9.0.1:7300#$FP\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"voice\":true,\"live\":true}"
until_ 40 'grep -q "Host joined" $T/server.log' || die "the host didn't join"
RL=""; [ -n "${FRONT:-$([ "$VIA" = player ] && echo 1)}" ] && RL=",\"front\":true"; [ "$VIA" = player ] && RL="$RL,\"relay\":{\"kbps\":$RELAY_KBPS}"
app player $DP "{\"join\":{\"link\":\"10.9.0.1:7300#$FP\",\"name\":\"Player\"},\"voice\":true,\"watch\":true,\"playCall\":true,\"playSeconds\":$((SECS + 6))$RL}"
until_ 60 'grep -qs "playing peer to peer" $P/logs/app.log' || die "nobody played"
[ "$VIA" = none ] && WATCHERS=0
for i in $(seq $WATCHERS); do
  member w$i $UP
  F=(); [ "$VIA" = player ] && F=(-from Player)
  [ -n "${CHAIN:-}" ] && [ $i -gt 1 ] && F=(-from "Watcher $((i - 1))")
  in_ w$i "$R/helper/bin/crowd" -name "Watcher $i" -seconds $((SECS + 2)) "${F[@]}" > "$T/w$i.out" 2> "$T/w$i.log" &
done
[ $BUSY -gt 0 ] && (sleep $((SECS / 2 + 3)); in_ player python3 -I -c "
import socket,time
s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM); t=time.time(); n=0
while (d:=time.time()-t)<6:
    while n*1228*8<d*$BUSY*1000: s.sendto(b'x'*1200,('10.9.0.1',9)); n+=1
    time.sleep(.002)") &
until_ $((SECS + 40)) 'grep -q "auto test: played" $P/logs/app.log' || die "the player never finished"
sleep 1
grep -h 'auto test: played' $P/logs/app.log | sed 's/.*played: //' | python3 -I -c "
import json,sys
s=json.loads(sys.stdin.read()); s=s.get('summary',s)
k=['seconds','shown_fps','video_mbps','lost_pct','freezes','input_to_screen','ping','arrive_to_decoded','smoothing_wait','decode','picture']
print('player ',json.dumps({x:s.get(x) for x in k}))"
for i in $(seq $WATCHERS); do cat "$T/w$i.out" 2>/dev/null || true; [ -s "$T/w$i.out" ] || { echo "watcher $i: nothing"; tail -3 "$T/w$i.log"; }; done
grep -h 'relay:' $P/logs/*.log | sed 's/^[^ ]* //' | grep -v ' served, ' ; grep -h ' served, ' $P/logs/*.log | tail -1
echo "logs: $T"
