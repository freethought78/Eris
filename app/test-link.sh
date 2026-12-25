#!/usr/bin/env bash
# The app reaching a server through an introducer (DESIGN.md 16.23), on
# this PC: the join link names an address where nothing answers, and an
# introducer; the server itself is elsewhere and registered with it. The
# app (hidden, silent) must join through the introducer, connect, and post;
# then talk in a call with a second app that reached the server straight
# (the introduced one's call goes through the server's relay, in the tunnel).
# (test-introducer.sh does the same through simulated home routers.)
#
#   app/test-link.sh
set -u
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data $T/intro
. "$R/app/test-lib.sh"
for d in 92 91; do [ -e /tmp/.X11-unix/X$d ] && { echo "Display :$d is already in use." >&2; exit 1; }; done
pids=()
A=~/.config/Eris-link-a/logs/app.log
B=~/.config/Eris-link-b/logs/app.log
WATCH=($T/server.log $T/intro.log $A $B)
cleanup() { stopall "${pids[@]}"; waitport 7386; waitport 7391; rm -rf ~/.config/Eris-link-a ~/.config/Eris-link-b; }
trap cleanup EXIT
rm -rf ~/.config/Eris-link-a ~/.config/Eris-link-b # (a stopped run may have left its logs behind)
waitport 7386; waitport 7391
$R/server/bin/eris-server -addr 127.0.0.1:7391 -data $T/intro -no-update-check -router no -via off -introducer > $T/intro.log 2>&1 & pids+=($!)
waitfor "the introducer to start" 30 -- grep -q "introducer: on UDP" $T/intro.log
$R/server/bin/eris-server -addr 127.0.0.1:7386 -media-port 7314 -data $T/data -no-update-check -router no -via 127.0.0.1:7391 > $T/server.log 2>&1 & pids+=($!)
serverready $T/server.log
waitfor "the server to register" 30 -- grep -q "introducer: registered" $T/server.log
CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
# An address kept for examples (RFC 5737): nothing ever answers there, as at a
# home whose router lets nobody in. Not this PC's own: Eris doesn't ask an
# introducer about that (DESIGN.md 16.49).
LINK="192.0.2.1:7385?via=127.0.0.1:7391#$FP"
Xvfb :92 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :91 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
xready :92; xready :91
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=link-a DISPLAY=:92 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Linked\",\"ownerCode\":\"$CODE\"},\"post\":\"hello through the introducer\",\"voice\":true}" > $T/app.log 2>&1 & pids+=($!)
waitfor "the app to join" -- grep -q "Linked joined" $T/server.log
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=link-b DISPLAY=:91 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"127.0.0.1:7386#$FP\",\"name\":\"Direct\"},\"voice\":true}" > $T/app-b.log 2>&1 & pids+=($!)
waitfor "the app to join" -- grep -q "Linked joined" $T/server.log
waitfor "the app to connect" -- grep -q "Linked connected" $T/server.log
road=$(grep -c "joining through the introducer 127.0.0.1:7391" $A 2>/dev/null)
joined=$(grep -c "Linked joined" $T/server.log)
conn=$(grep -c "Linked connected" $T/server.log)
echo "== the app found the introducer's road: $road of 1; joined: $joined of 1; connected: $conn of 1"
# (its text is locked, so only that one came can be seen here: DESIGN.md 16.63)
posted() { python3 -c "import sqlite3,sys; print(sqlite3.connect('file:'+sys.argv[1]+'?mode=ro', uri=True).execute(\"select count(*) from messages where text like 'e1.%'\").fetchone()[0])" "$T/data/eris.db"; }
waitfor "the message to arrive" -- eval '[ "$(posted)" = 1 ]'
posted=$(posted)
echo "== its message arrived: ${posted:-0} of 1"
waitfor "both to hear each other" -- eval 'grep -q "auto test: hearing Direct" $A && grep -q "auto test: hearing Linked" $B'
relayed=$(grep -c "voice: through the introducer's tunnel\|direct: straight between PCs" $A 2>/dev/null)
heard=$( (grep -c "auto test: hearing Direct" $A; grep -c "auto test: hearing Linked" $B) 2>/dev/null | awk '{s+=$1} END {print s+0}')
echo "== the call went straight between the PCs (or, with LiveKit switched back on, through the server's relay): $relayed of 1; they hear each other: $heard of 2"
if [ "$road" -ge 1 ] && [ "$joined" -ge 1 ] && [ "$conn" -ge 1 ] && [ "${posted:-0}" -ge 1 ] && [ "$relayed" -ge 1 ] && [ "$heard" -ge 2 ]; then echo PASS; rm -rf "$T"; else echo "FAIL (logs: $T)${STALLED:+; stalled:$STALLED}"; cp -r ~/.config/Eris-link-a/logs $T/logs-app 2>/dev/null; cp -r ~/.config/Eris-link-b/logs $T/logs-b 2>/dev/null; exit 1; fi
