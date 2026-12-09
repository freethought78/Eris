#!/usr/bin/env bash
# A call survives a server restart (Dev Notes #246; updates restart it too):
# two apps (hidden, silent) talk in a call, the server stops and starts
# again, and both must come back into the call and hear each other again.
#
#   app/test-restart.sh
set -u
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data
. "$R/app/test-lib.sh"
for d in 89 90; do [ -e /tmp/.X11-unix/X$d ] && { echo "Display :$d is already in use." >&2; exit 1; }; done
pids=()
A=~/.config/Eris-restart-a/logs/app.log
B=~/.config/Eris-restart-b/logs/app.log
WATCH=($T/server.log $T/server2.log $A $B)
cleanup() { stopall "${pids[@]}" ${srv:-}; waitport 7384; rm -rf ~/.config/Eris-restart-a ~/.config/Eris-restart-b; }
trap cleanup EXIT
rm -rf ~/.config/Eris-restart-a ~/.config/Eris-restart-b # (a stopped run may have left its logs behind)
waitport 7384
$R/server/bin/eris-server -addr 127.0.0.1:7384 -data $T/data -no-update-check -router no -via off > $T/server.log 2>&1 & srv=$!
serverready $T/server.log
CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
LINK="127.0.0.1:7384#$FP"
Xvfb :89 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :90 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
xready :89; xready :90
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=restart-a DISPLAY=:89 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"A\",\"ownerCode\":\"$CODE\"},\"voice\":true}" > $T/app-a.log 2>&1 & pids+=($!)
waitfor "A to join" -- grep -q "A joined" $T/server.log
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=restart-b DISPLAY=:90 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"B\"},\"voice\":true}" > $T/app-b.log 2>&1 & pids+=($!)
waitfor "both to hear each other" -- eval 'grep -q "auto test: hearing B" $A && grep -q "auto test: hearing A" $B'
echo "== in a call, hearing each other: yes"
# The server stops and starts again (as a restart or an update does).
stopall $srv; waitport 7384
$R/server/bin/eris-server -addr 127.0.0.1:7384 -data $T/data -no-update-check -router no -via off > $T/server2.log 2>&1 & srv=$!
waitfor "the server to start again" 30 -- grep -q "listening on" $T/server2.log
# Direct calls may carry on through it, or reconnect: either way, once the
# server is back each must hear the other.
waitfor "both to hear each other again" -- eval 'grep -q "auto test: hearing after the server came back B" $A && grep -q "auto test: hearing after the server came back A" $B'
again=$( (grep -c "auto test: hearing after the server came back B" $A; grep -c "auto test: hearing after the server came back A" $B) 2>/dev/null | awk '{s+=$1} END {print s+0}')
how=$(grep -h -o "voice: back in the call\|voice: the server is back: rejoining room [0-9]*" $A $B | sort | uniq -c | tr -s ' \n' ' ')
echo "== after the restart, hearing each other again: $again of 2 (${how:-no reconnect line})"
if [ "$again" -ge 2 ]; then echo PASS; rm -rf "$T"; else echo "FAIL (logs: $T)${STALLED:+; stalled:$STALLED}"; cp -r ~/.config/Eris-restart-a/logs $T/logs-a 2>/dev/null; cp -r ~/.config/Eris-restart-b/logs $T/logs-b 2>/dev/null; exit 1; fi
