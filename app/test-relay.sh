#!/usr/bin/env bash
# Relays (DESIGN.md 16.27) among simulated members, in a sealed-off network of
# its own: nothing here touches this PC's network, the real Eris or a server
# anyone uses. Each member has a line of their own (upload speed, a home
# router's small buffer, distance). The sharer and the player are the real
# app; the others are helper/cmd/crowd, which join and connect as real
# members do but decode nothing, so a crowd fits on one PC.
#
#   app/test-relay.sh
#     WATCHERS=3     how many others watch (0: the player alone, to compare with)
#     UP_HOST=22000 UP_PLAYER=25000 UP=20000   uploads, kbps
#     RELAY_KBPS=0   the most the player may use for passing on (0: as much as fits)
#     JITTER=0       ms: a shaky line (Wi-Fi) for everyone
#     BUSY=0         kbps: someone else in the player's home sends this much for 6 s, half way
#     FIRST=1        the others watch before anyone plays
#     VANISH=1       half way, one whom the player feeds is gone without a word (power cut)
#     KILL=1         half way, the player's relaying helper dies
#     WINE=1         the player's relaying helper is the Windows one, under Wine (helper/build-windows.sh with WINE=1)
#     STRONG=1       10 s later comes one with 80 Mbps up, known from before
#     REAL=1         one more watches in the real app
#     HAND=1         ...and is handed a controller too, half way
#     DELAY=30       ms one way to each member
#     SECS=20        how long is measured
#
# Who gets it from whom is the sharer's app's doing (src/lib/feeds.js); nothing
# here says so.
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
WATCHERS=${WATCHERS:-3} UP_HOST=${UP_HOST:-22000} UP_PLAYER=${UP_PLAYER:-25000} UP=${UP:-20000}
RELAY_KBPS=${RELAY_KBPS:-0} DELAY=${DELAY:-30} JITTER=${JITTER:-0} BUSY=${BUSY:-0} SECS=${SECS:-20}
until_() { local e=$((SECONDS + $1)); until eval "$2"; do [ $SECONDS -ge $e ] && return 1; sleep 0.1; done; }
die() { echo "STOPPED: $1"; tail -n 6 "$T"/*.log 2>/dev/null | cut -c1-220; tail -n 12 $H/logs/app.log $P/logs/app.log 2>/dev/null | cut -c1-220; exit 1; }
export XDG_CONFIG_HOME=/tmp/config # gone with this run's own /tmp; only the logs are kept
H=$XDG_CONFIG_HOME/Eris-e2e-relay-host P=$XDG_CONFIG_HOME/Eris-e2e-relay-player S=$XDG_CONFIG_HOME/Eris-e2e-relay-spectator; mkdir -p "$XDG_CONFIG_HOME"
trap 'for a in host player spectator; do mkdir -p "$T/$a"; cp $XDG_CONFIG_HOME/Eris-e2e-relay-$a/logs/*.log "$T/$a/" 2>/dev/null; done' EXIT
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
DH=70 DP=71 DS=72
for d in $DH $DP $DS; do Xvfb :$d -screen 0 1920x1080x24 -nolisten tcp >/dev/null 2>&1 & until_ 10 "[ -e /tmp/.X11-unix/X$d ]" || die display; done
SDL_AUDIODRIVER=dummy DISPLAY=:$DH ffplay -loglevel quiet -an -noborder -left 0 -top 0 -x 1920 -y 1080 -f lavfi -i "testsrc2=s=1920x1080:r=60,noise=alls=12:allf=t" >/dev/null 2>&1 &
member host $UP_HOST; member player $UP_PLAYER
if [ -n "${WINE:-}" ]; then # the player's app gets a folder of helpers of its own
  export WINEPREFIX="$LOGS/../wine" WINEDEBUG=-all; mkdir -p /tmp/code/helper; cp "$R"/helper/bin/ptrecv "$R"/helper/bin/eris-keys /tmp/code/helper/ 2>/dev/null
  printf '#!/bin/bash\ncase "$*" in *" -relay "*) a=(); for x in "$@"; do case "$x" in /*) x="Z:$x";; esac; a+=("$x"); done; exec wine "%s/helper/dist/windows-wine/ptsend.exe" "${a[@]}";; *) exec "%s/helper/bin/ptsend" "$@";; esac\n' "$R" "$R" > /tmp/code/helper/ptsend; chmod +x /tmp/code/helper/ptsend
fi
app() { # app NAME DISPLAY AUTO
  local code=(); [ -n "${WINE:-}" ] && [ $1 = player ] && code=(env ERIS_CODE_DIR=/tmp/code)
  (cd "$R/app" && ERIS_FAKE_MEDIA=1 ERIS_PROFILE=e2e-relay-$1 DISPLAY=:$2 in_ $1 "${code[@]}" ./node_modules/electron/dist/electron . --no-sandbox --disable-gpu --auto="${3/\{/\{\"unlocked\":true,}" > "$T/$1.log" 2>&1) &
}
app host $DH "{\"join\":{\"link\":\"10.9.0.1:7300#$FP\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"voice\":true,\"live\":true$([ -n "${FIRST:-}" ] && echo ",\"unheard\":true")}"
until_ 40 'grep -q "Host joined" $T/server.log' || die "the host didn't join"
CAP="\"relay\":{\"kbps\":$RELAY_KBPS}"
join() { echo "\"join\":{\"link\":\"10.9.0.1:7300#$FP\",\"name\":\"$1\"},\"voice\":true,\"watch\":true,$CAP"; }
crowd() {
  for i in $(seq $WATCHERS); do
    member w$i $UP
    in_ w$i "$R/helper/bin/crowd" -name "Watcher $i" > "$T/w$i.out" 2> "$T/w$i.log" & W[$i]=$!
  done
  [ -n "${STRONG:-}" ] && { member strong 80000; (sleep 10; in_ strong "$R/helper/bin/crowd" -name Strong -line 60000 > "$T/strong.out" 2> "$T/strong.log") & }
  if [ -n "${REAL:-}${HAND:-}" ]; then
    member spectator $UP
    app spectator $DS "{$(join Spectator),\"watchSeconds\":$((SECS + 6))$([ -n "${HAND:-}" ] && echo ",\"playAfter\":$((SECS / 2))")}"
  fi
}
declare -a W
# (The host shares once it hears someone in the call.)
[ -n "${FIRST:-}" ] && { crowd; until_ 30 '[ $(cat $T/w*.log | grep -c "from ") -ge $WATCHERS ]' || die "not everyone watched before"; }
app player $DP "{$(join Player),\"playCall\":true,\"playSeconds\":$((SECS + 6))}"
until_ 60 'grep -qs "playing peer to peer" $P/logs/app.log' || die "nobody played"
[ -n "${FIRST:-}" ] || crowd
[ $BUSY -gt 0 ] && (sleep $((SECS / 2 + 3)); in_ player python3 -I -c "
import socket,time
s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM); t=time.time(); n=0
while (d:=time.time()-t)<6:
    while n*1228*8<d*$BUSY*1000: s.sendto(b'x'*1200,('10.9.0.1',9)); n+=1
    time.sleep(.002)") &
[ -n "${VANISH:-}" ] && (sleep $((SECS / 2 + 3)); w=$(grep -l "from Player" $T/w*.log | head -1 | grep -o '[0-9]*[.]log'); w=${w%.log}; echo "gone without a word: Watcher $w" > $T/vanished; ip link set v$((2 + w)) down) &
[ -n "${KILL:-}" ] && (sleep $((SECS / 2 + 3)); pkill -KILL -f "ptsend.* -relay " --ns $$ --nslist pid && echo "the player's relaying helper killed" > $T/killed) &
until_ $((SECS + 40)) 'grep -q "auto test: played" $P/logs/app.log' || die "the player never finished"
[ -z "${REAL:-}${HAND:-}" ] || until_ 15 'grep -q "auto test: watched" $S/logs/app.log' || die "the real watcher never finished"
pkill -TERM -x crowd --ns $$ --nslist pid
sleep 1
grep -h 'auto test: played' $P/logs/app.log | sed 's/.*played: //' | python3 -I -c "
import json,sys
s=json.loads(sys.stdin.read()); s=s.get('summary',s)
k=['seconds','shown_fps','video_mbps','lost_pct','freezes','input_to_screen','ping','arrive_to_decoded','smoothing_wait','decode','picture']
print('player ',json.dumps({x:s.get(x) for x in k}))"
for i in $(seq $WATCHERS); do cat "$T/w$i.out" 2>/dev/null || true; [ -s "$T/w$i.out" ] || { echo "watcher $i: nothing"; tail -3 "$T/w$i.log"; }; done
cat $T/killed $T/vanished $T/strong.out 2>/dev/null
grep -h 'auto test: watched' $S/logs/app.log 2>/dev/null | sed 's/.*auto test: watched: /spectator /'
grep -h 'who feeds whom' $H/logs/app.log | sed 's/.*who feeds whom: /order: /' | tail -${ORDERS:-1}
grep -h 'peer to peer:\|asking for it\|relay: stopped\|played on' $P/logs/app.log | sed 's/^\[[a-z]*\] /player: /' | tail -${LINES_P:-0}
for a in Player Spectator; do pkill -KILL -f "\"name\":\"$a\"" --ns $$ --nslist pid; done; until_ 25 'grep -q "share report" $H/logs/app.log'; [ -n "${KEEP:-}" ] && sleep 11; grep -h 'share report' $H/logs/app.log | tail -1
grep -h 'relay:' $P/logs/*.log | sed 's/^[^ ]* //' | grep -v ' served, '
echo "logs: $T"
