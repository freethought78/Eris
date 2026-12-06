#!/usr/bin/env bash
# The app reaching a server through an introducer (DESIGN.md 16.23), on
# this PC: the join link names an address where nothing answers, and an
# introducer; the server itself is elsewhere and registered with it. The
# app (hidden, silent) must join through the introducer, connect, and post.
# (test-introducer.sh does the same through simulated home routers.)
#
#   app/test-link.sh
set -u
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data $T/intro
. "$R/app/test-lib.sh"
[ -e /tmp/.X11-unix/X92 ] && { echo "Display :92 is already in use." >&2; exit 1; }
pids=()
A=~/.config/Eris-link-a/logs/app.log
WATCH=($T/server.log $T/intro.log $A)
cleanup() { stopall "${pids[@]}"; waitport 7386; waitport 7391; rm -rf ~/.config/Eris-link-a; }
trap cleanup EXIT
rm -rf ~/.config/Eris-link-a # (a stopped run may have left its logs behind)
waitport 7386; waitport 7391
$R/server/bin/eris-server -addr 127.0.0.1:7391 -data $T/intro -no-update-check -router no -via off -introducer > $T/intro.log 2>&1 & pids+=($!)
waitfor "the introducer to start" 30 -- grep -q "introducer: on UDP" $T/intro.log
$R/server/bin/eris-server -addr 127.0.0.1:7386 -data $T/data -no-update-check -router no -via 127.0.0.1:7391 > $T/server.log 2>&1 & pids+=($!)
serverready $T/server.log
waitfor "the server to register" 30 -- grep -q "introducer: registered" $T/server.log
CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
LINK="127.0.0.1:7385?via=127.0.0.1:7391#$FP" # nothing answers on 7385
Xvfb :92 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
xready :92
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=link-a DISPLAY=:92 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Linked\",\"ownerCode\":\"$CODE\"},\"post\":\"hello through the introducer\"}" > $T/app.log 2>&1 & pids+=($!)
waitfor "the app to join" -- grep -q "Linked joined" $T/server.log
waitfor "the app to connect" -- grep -q "Linked connected" $T/server.log
road=$(grep -c "joining through the introducer 127.0.0.1:7391" $A 2>/dev/null)
joined=$(grep -c "Linked joined" $T/server.log)
conn=$(grep -c "Linked connected" $T/server.log)
echo "== the app found the introducer's road: $road of 1; joined: $joined of 1; connected: $conn of 1"
posted() { python3 -c "import sqlite3,sys; print(sqlite3.connect('file:'+sys.argv[1]+'?mode=ro', uri=True).execute(\"select count(*) from messages where text = 'hello through the introducer'\").fetchone()[0])" "$T/data/eris.db" 2>/dev/null; }
waitfor "the message to arrive" -- eval '[ "$(posted)" = 1 ]'
posted=$(posted)
echo "== its message arrived: ${posted:-0} of 1"
if [ "$road" -ge 1 ] && [ "$joined" -ge 1 ] && [ "$conn" -ge 1 ] && [ "${posted:-0}" -ge 1 ]; then echo PASS; rm -rf "$T"; else echo "FAIL (logs: $T)${STALLED:+; stalled:$STALLED}"; cp -r ~/.config/Eris-link-a/logs $T/logs-app 2>/dev/null; exit 1; fi
