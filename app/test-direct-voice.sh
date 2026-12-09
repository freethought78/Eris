#!/usr/bin/env bash
# Direct voice (DESIGN.md 16.25, the owner's Option C): three apps in one call
# (hidden, silent) on a server with no LiveKit: each hears the other two
# straight from their PCs, and nothing goes through any server (the server
# doesn't even start LiveKit).
#
#   app/test-direct-voice.sh
set -u
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data
. "$R/app/test-lib.sh"
for d in 83 84 85; do [ -e /tmp/.X11-unix/X$d ] && { echo "Display :$d is already in use." >&2; exit 1; }; done
pids=()
LA=~/.config/Eris-dv-a/logs/app.log; LB=~/.config/Eris-dv-b/logs/app.log; LC=~/.config/Eris-dv-c/logs/app.log
WATCH=($T/server.log $LA $LB $LC)
cleanup() { stopall "${pids[@]}"; waitport 7379; rm -rf ~/.config/Eris-dv-a ~/.config/Eris-dv-b ~/.config/Eris-dv-c; }
trap cleanup EXIT
rm -rf ~/.config/Eris-dv-a ~/.config/Eris-dv-b ~/.config/Eris-dv-c # (a stopped run may have left its logs behind)
waitport 7379
$R/server/bin/eris-server -addr 127.0.0.1:7379 -media-port 7320 -data $T/data -no-update-check -router no -via off > $T/server.log 2>&1 & pids+=($!)
waitfor "the server to start" 30 -- grep -q "listening on" $T/server.log
LINK="127.0.0.1:7379#$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')"
for d in 83 84 85; do Xvfb :$d -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!); done
xready :83; xready :84; xready :85
cd $R/app
app() { # app PROFILE DISPLAY NAME [extra auto JSON]
  ERIS_FAKE_MEDIA=1 ERIS_PROFILE=$1 DISPLAY=$2 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
    --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"$3\"},\"voice\":true${4:-}}" > $T/$1.log 2>&1 & pids+=($!)
}
app dv-a :83 A
waitfor "A to join" -- grep -q "A joined" $T/server.log
app dv-b :84 B
waitfor "B to join" -- grep -q "B joined" $T/server.log
app dv-c :85 C
# Settled: each hears the other two, straight.
settled() { grep "auto test: voices:" $1 2>/dev/null | tail -1 | grep -q "$2"; }
for x in $LA $LB $LC; do waitfor "$(basename $(dirname $(dirname $x))): both others straight" -- settled $x "direct 2, through the server 0"; done
a=$(grep "auto test: voices:" $LA | tail -1 | sed 's/.*voices: //'); b=$(grep "auto test: voices:" $LB | tail -1 | sed 's/.*voices: //'); c=$(grep "auto test: voices:" $LC | tail -1 | sed 's/.*voices: //')
nolk=$(grep -c "voice: straight between the members' PCs" $T/server.log)
echo "== A hears: $a; B: $b; C: $c; the server started no LiveKit: $nolk of 1"
ok=$([ "$a" = "direct 2, through the server 0" ] && [ "$b" = "direct 2, through the server 0" ] && [ "$c" = "direct 2, through the server 0" ] && [ "$nolk" = 1 ] && echo 1 || echo 0)
if [ "$ok" = 1 ]; then echo PASS; rm -rf "$T"; else echo "FAIL (logs: $T)${STALLED:+; stalled:$STALLED}"; for x in a b c; do cp -r ~/.config/Eris-dv-$x/logs $T/logs-$x 2>/dev/null; done; exit 1; fi
