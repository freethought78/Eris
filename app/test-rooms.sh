#!/usr/bin/env bash
# Rooms and their calls in the real app, clicked through with two (test-rooms.mjs):
# two calls in a row, a password room with a call going on, being taken out of a
# private room, a room deleted during its call, and who may change what. Silent, its
# own server and displays; pictures in dist/tabs. Not in the gate.
. "$(dirname "$0")/test-lib.sh"
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); O="$R/dist/tabs"; mkdir -p "$O"; pids=()
export ERIS_ROOM_GRACE=2s XDG_CONFIG_HOME=$T/cfg ERIS_FAKE_MEDIA=1 ERIS_SHOTS=$O
trap '[ -n "${KEEP:-}" ] && for x in host player; do cp "$T/cfg/Eris-rooms-$x/logs/app.log" "$O/rooms-$x.log"; done; stopall "${pids[@]}"; rm -r "$T"' EXIT
"$R/server/bin/eris-server" -addr 127.0.0.1:7376 -data "$T/d" -no-update-check -router no -via off > "$T/server.log" 2>&1 & pids+=($!)
WATCH=("$T/server.log" "$T/host.log" "$T/player.log")
waitfor "the server" -- grep -q "Join link" "$T/server.log"
CODE=$(grep -oE "first join only\): \S+" "$T/server.log" | awk '{print $NF}'); FP=$(grep -oE "Join link: \S+" "$T/server.log" | sed 's/.*#//')
for d in 93 94; do Xvfb :$d -screen 0 1280x860x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!); xready :$d; done
app() { (cd "$R/app" && ERIS_PROFILE=rooms-$1 DISPLAY=:$2 exec ./node_modules/electron/dist/electron --remote-debugging-port=$4 . --no-sandbox --disable-gpu --auto="$3" > "$T/$1.log" 2>&1) & pids+=($!); }
app host 93 "{\"join\":{\"link\":\"127.0.0.1:7376#$FP\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"}}" 9385
waitfor "the host to join" -- grep -q "Host joined" "$T/server.log"
app player 94 "{\"join\":{\"link\":\"127.0.0.1:7376#$FP\",\"name\":\"Player\"}}" 9386
waitfor "the player to join" -- grep -q "Player joined" "$T/server.log"
node "$R/app/test-rooms.mjs" "$T" "$O"; clicks=$?
H=$T/cfg/Eris-rooms-host/logs/app.log P=$T/cfg/Eris-rooms-player/logs/app.log
! grep -h "Uncaught" "$H" "$P" && [ -z "$STALLED" ] && [ $clicks = 0 ] && echo PASS || { echo "FAIL $STALLED"; exit 1; }
