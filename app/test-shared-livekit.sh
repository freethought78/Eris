#!/usr/bin/env bash
# One LiveKit shared by two Eris servers on one machine (DESIGN.md 16.24,
# audit 5): each server's calls are its own. Server A has two apps in its
# room 1's call, server B one app in its own room 1's call: A's two hear
# each other, B's hears nobody, and neither server touches the other's
# callers (its call check). All hidden and silent.
#
#   app/test-shared-livekit.sh
set -u
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/a $T/b
. "$R/app/test-lib.sh"
for d in 86 87 88; do [ -e /tmp/.X11-unix/X$d ] && { echo "Display :$d is already in use." >&2; exit 1; }; done
pids=()
X=~/.config/Eris-shared-x/logs/app.log; Y=~/.config/Eris-shared-y/logs/app.log; Z=~/.config/Eris-shared-z/logs/app.log
WATCH=($T/a.log $T/b.log $X $Y $Z)
cleanup() { stopall "${pids[@]}"; waitport 7381; waitport 7382; rm -rf ~/.config/Eris-shared-x ~/.config/Eris-shared-y ~/.config/Eris-shared-z; }
trap cleanup EXIT
rm -rf ~/.config/Eris-shared-x ~/.config/Eris-shared-y ~/.config/Eris-shared-z # (a stopped run may have left its logs behind)
# The shared LiveKit.
SECRET=$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')
echo "{\"api_key\":\"shared\",\"api_secret\":\"$SECRET\"}" > $T/keys.json
IP=$(ip -4 route get 192.0.2.1 | grep -oP 'src \K\S+')
cat > $T/lk.yaml <<YAML
port: 7383
bind_addresses: ["127.0.0.1"]
rtc:
  udp_port: 7318
  tcp_port: 0
  use_external_ip: false
  ips:
    includes: ["$IP/32"]
keys:
  shared: $SECRET
logging:
  level: warn
YAML
$R/server/bin/livekit-server --config $T/lk.yaml > $T/lk.log 2>&1 & pids+=($!)
waitfor "the shared LiveKit" 30 -- curl -s -o /dev/null http://127.0.0.1:7383/
for s in a b; do
  port=$([ $s = a ] && echo 7381 || echo 7382)
  $R/server/bin/eris-server -addr 127.0.0.1:$port -data $T/$s -voice livekit -no-update-check -router no -via off -livekit-shared 127.0.0.1:7383 -livekit-keys $T/keys.json > $T/$s.log 2>&1 & pids+=($!)
  serverready $T/$s.log
done
link() { echo "127.0.0.1:$1#$(grep -oE "Join link: \S+" $T/$2.log | sed 's/.*#//')"; }
code() { grep -oE "Owner code \(first join only\): \S+" $T/$1.log | awk '{print $NF}'; }
for d in 86 87 88; do Xvfb :$d -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!); done
xready :86; xready :87; xready :88
cd $R/app
app() { # app PROFILE DISPLAY LINK NAME [ownercode]
  ERIS_FAKE_MEDIA=1 ERIS_PROFILE=$1 DISPLAY=$2 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
    --auto="{\"join\":{\"link\":\"$3\",\"name\":\"$4\",\"ownerCode\":\"${5:-}\"},\"voice\":true}" > $T/$1.log 2>&1 & pids+=($!)
}
app shared-x :86 "$(link 7381 a)" X "$(code a)"
waitfor "X to join" -- grep -q "X joined" $T/a.log
app shared-y :87 "$(link 7381 a)" Y
app shared-z :88 "$(link 7382 b)" Z "$(code b)"
waitfor "A's two to hear each other" -- eval 'grep -q "auto test: hearing Y" $X && grep -q "auto test: hearing X" $Y'
waitfor "Z in its call" -- grep -q "voice: joined room" $Z
# Proving nothing crosses needs a window: two of the call checks' rounds
# (every 15 s with a shared LiveKit), with all three in their calls.
sleep 35
zheard=$(grep -c "auto test: hearing" $Z)
kicks=$(cat $T/a.log $T/b.log | grep -c "calls: .*taken out\|isn't a member")
prefixes=$(grep -ho "this server's calls are [a-z0-9-]*" $T/a.log $T/b.log | sort -u | wc -l)
echo "== A's two hear each other: yes; B's one hears: ${zheard} (want 0); servers with their own call names: $prefixes of 2; callers taken out: $kicks (want 0)"
if [ "$zheard" = 0 ] && [ "$prefixes" = 2 ] && [ "$kicks" = 0 ]; then echo PASS; rm -rf "$T"; else echo "FAIL (logs: $T)${STALLED:+; stalled:$STALLED}"; exit 1; fi
