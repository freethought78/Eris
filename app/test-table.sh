#!/usr/bin/env bash
# The table and the tabs in the real app (DESIGN.md 12, 16.53): on a new
# server there's nothing of it; the owner puts the module on and a table in a
# room; two play; a message marks the Chat tab. Silent, its own server and
# displays; pictures of the tabs in dist/tabs. About 20 s; not in the gate.
. "$(dirname "$0")/test-lib.sh"
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); O="$R/dist/tabs"; mkdir -p "$O"; pids=()
export XDG_CONFIG_HOME=$T/cfg ERIS_FAKE_MEDIA=1 ERIS_SHOTS=$O
trap '[ -n "${KEEP:-}" ] && cp "$H" "$O/host.log" && cp "$P" "$O/player.log"; stopall "${pids[@]}"; rm -r "$T"' EXIT
"$R/server/bin/eris-server" -addr 127.0.0.1:7371 -data "$T/d" -no-update-check -router no -via off > "$T/server.log" 2>&1 & pids+=($!)
WATCH=("$T/server.log" "$T/host.log" "$T/player.log")
waitfor "the server" -- grep -q "Join link" "$T/server.log"
CODE=$(grep -oE "first join only\): \S+" "$T/server.log" | awk '{print $NF}'); FP=$(grep -oE "Join link: \S+" "$T/server.log" | sed 's/.*#//')
for d in 83 84; do Xvfb :$d -screen 0 1280x860x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!); done
sleep 1
app() { (cd "$R/app" && ERIS_PROFILE=table-$1 DISPLAY=:$2 exec ./node_modules/electron/dist/electron . --no-sandbox --disable-gpu --auto="$3" > "$T/$1.log" 2>&1) & pids+=($!); }
app host 83 "{\"join\":{\"link\":\"127.0.0.1:7371#$FP\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"table\":\"host\",\"tabs\":true}"
waitfor "the host to join" -- grep -q "Host joined" "$T/server.log"
app player 84 "{\"join\":{\"link\":\"127.0.0.1:7371#$FP\",\"name\":\"Player\"},\"table\":\"player\",\"tabs\":true}"
H=$T/cfg/Eris-table-host/logs/app.log P=$T/cfg/Eris-table-player/logs/app.log; WATCH+=("$H" "$P")
waitfor "the game to be over" 40 -- grep -q "auto test: chips: bet 50" "$P"
grep -h "auto test:\|rror" "$H" "$P" | grep -v "auto test: Eris" | cut -c1-260
grep -q "tabs: Chat, Table; the message marked the Chat tab, and shows under New true; read now true" "$H" && grep -q "nothing of the table before true, put on true, permission listed true, tabs still none true" "$H" && grep -q "full screen fills it true" "$H" && [ -z "$STALLED" ] && echo PASS || { echo "FAIL $STALLED"; exit 1; }
