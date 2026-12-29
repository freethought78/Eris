#!/usr/bin/env bash
# Roles and permissions in the real app, clicked through with two (test-roles.mjs):
# in a call (Speak, Camera, Share, Join calls taken away), @everyone in one room,
# attaching files, and what somebody who only manages roles may give. Silent, its
# own server and displays; pictures in dist/tabs. Not in the gate.
. "$(dirname "$0")/test-lib.sh"
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); O="$R/dist/tabs"; mkdir -p "$O"; pids=()
export XDG_CONFIG_HOME=$T/cfg ERIS_FAKE_MEDIA=1 ERIS_SHOTS=$O
trap '[ -n "${KEEP:-}" ] && for x in host player; do cp "$T/cfg/Eris-roles-$x/logs/app.log" "$O/roles-$x.log"; done; stopall "${pids[@]}"; rm -r "$T"' EXIT
"$R/server/bin/eris-server" -addr 127.0.0.1:7374 -data "$T/d" -no-update-check -router no -via off > "$T/server.log" 2>&1 & pids+=($!)
WATCH=("$T/server.log" "$T/host.log" "$T/player.log")
waitfor "the server" -- grep -q "Join link" "$T/server.log"
CODE=$(grep -oE "first join only\): \S+" "$T/server.log" | awk '{print $NF}'); FP=$(grep -oE "Join link: \S+" "$T/server.log" | sed 's/.*#//')
for d in 91 92; do Xvfb :$d -screen 0 1280x860x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!); xready :$d; done
app() { (cd "$R/app" && ERIS_PROFILE=roles-$1 DISPLAY=:$2 exec ./node_modules/electron/dist/electron --remote-debugging-port=$4 . --no-sandbox --disable-gpu --auto="$3" > "$T/$1.log" 2>&1) & pids+=($!); }
app host 91 "{\"join\":{\"link\":\"127.0.0.1:7374#$FP\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"}}" 9383
waitfor "the host to join" -- grep -q "Host joined" "$T/server.log"
app player 92 "{\"join\":{\"link\":\"127.0.0.1:7374#$FP\",\"name\":\"Player\"}}" 9384
waitfor "the player to join" -- grep -q "Player joined" "$T/server.log"
node "$R/app/test-roles.mjs" "$T" "$O"; clicks=$?
H=$T/cfg/Eris-roles-host/logs/app.log P=$T/cfg/Eris-roles-player/logs/app.log
! grep -h "Uncaught" "$H" "$P" && [ -z "$STALLED" ] && [ $clicks = 0 ] && echo PASS || { echo "FAIL $STALLED"; exit 1; }
