#!/usr/bin/env bash
# A room's files in the real app (DESIGN.md 16.53): on, folders, adding, moving,
# a picture opened, a folder for one role, and another member seeing it all change;
# then, clicked through (test-shelf.mjs): doubles, a deleted role's folder, a lower
# storage limit, and deleting a room with all it keeps.
# Silent, its own server and displays; pictures in dist/tabs. Not in the gate.
. "$(dirname "$0")/test-lib.sh"
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); O="$R/dist/tabs"; mkdir -p "$O"; pids=()
export XDG_CONFIG_HOME=$T/cfg ERIS_FAKE_MEDIA=1 ERIS_SHOTS=$O
trap '[ -n "${KEEP:-}" ] && cp "$H" "$O/host.log" && cp "$P" "$O/player.log"; stopall "${pids[@]}"; rm -r "$T"' EXIT
"$R/server/bin/eris-server" -addr 127.0.0.1:7373 -data "$T/d" -no-update-check -router no -via off > "$T/server.log" 2>&1 & pids+=($!)
WATCH=("$T/server.log" "$T/host.log" "$T/player.log")
waitfor "the server" -- grep -q "Join link" "$T/server.log"
CODE=$(grep -oE "first join only\): \S+" "$T/server.log" | awk '{print $NF}'); FP=$(grep -oE "Join link: \S+" "$T/server.log" | sed 's/.*#//')
for d in 81 82; do Xvfb :$d -screen 0 1280x860x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!); done
sleep 1
app() { (cd "$R/app" && ERIS_PROFILE=shelf-$1 DISPLAY=:$2 exec ./node_modules/electron/dist/electron ${4:+--remote-debugging-port=$4} . --no-sandbox --disable-gpu --auto="$3" > "$T/$1.log" 2>&1) & pids+=($!); }
app host 81 "{\"join\":{\"link\":\"127.0.0.1:7373#$FP\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"files\":\"host\"}" 9381
waitfor "the host to join" -- grep -q "Host joined" "$T/server.log"
app player 82 "{\"join\":{\"link\":\"127.0.0.1:7373#$FP\",\"name\":\"Player\"},\"files\":\"player\"}"
H=$T/cfg/Eris-shelf-host/logs/app.log P=$T/cfg/Eris-shelf-player/logs/app.log; WATCH+=("$H" "$P")
waitfor "both to be done" 40 -- sh -c "grep -q \"the other's came by itself\" '$H' && grep -q 'with mine:' '$P'"
node "$R/app/test-shelf.mjs" 9381 "$O" "$T"; clicks=$?
grep -h "auto test:\|rror" "$H" "$P" | grep -v "auto test: Eris" | cut -c1-300
grep -q "nothing of them before true, on true; added: Maps empty, big one.zip 2.9 MB, island.png .*, notes.txt 293 KB" "$H" && grep -q "now: Maps 1 inside, big one.zip" "$H" && grep -q "with theirs I may: Save to this PC; with mine: Save to this PC/Rename.../Move/Delete" "$P" && ! grep -q "Uncaught" "$H" "$P" && [ -z "$STALLED" ] && [ $clicks = 0 ] && echo PASS || { echo "FAIL $STALLED"; exit 1; }
