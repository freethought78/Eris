#!/usr/bin/env bash
# Running and belonging to a server, clicked through in the real app (DESIGN.md
# 16.65, 16.31): right-clicks for invites and the server's settings, invites
# within what a role allows, the two kinds of settings window, leaving and
# staying, and handing the server over. The rules, and attacks on them, are in
# test-vault.mjs. Silent, its own server and displays; pictures in dist/belong.
# About 25 s; not in the gate.
. "$(dirname "$0")/test-lib.sh"
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); O="$R/dist/belong"; mkdir -p "$O"; pids=()
export XDG_CONFIG_HOME=$T/cfg ERIS_FAKE_MEDIA=1
trap '[ -n "${KEEP:-}" ] && cp "$T"/*.log "$O/" 2>/dev/null; stopall "${pids[@]}" 2>/dev/null; rm -r "$T"' EXIT
# (Clearing out is on since long ago, so whoever was last here longer ago than
# that is due at once; the owner code is ours.)
mkdir -p "$T/d"; echo '{"name":"Eris server","owner_code":"belong","inactive_days":365,"inactive_since":1}' > "$T/d/settings.json"
"$R/server/bin/eris-server" -addr 127.0.0.1:7377 -data "$T/d" -no-update-check -router no -via off > "$T/server.log" 2>&1 & pids+=($!)
WATCH=("$T/server.log")
serverready "$T/server.log"
CODE=belong; FP=$(grep -oE "Join link: \S+" "$T/server.log" | sed 's/.*#//')
for d in 89 90; do Xvfb :$d -screen 0 1400x950x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!); xready :$d; done
app() { (cd "$R/app" && ERIS_PROFILE=belong-$1 DISPLAY=:$2 exec ./node_modules/electron/dist/electron --remote-debugging-port=$3 . --no-sandbox --disable-gpu --auto="$4" > "$T/$1.log" 2>&1) & pids+=($!); }
app owner 89 9389 "{\"join\":{\"link\":\"127.0.0.1:7377#$FP\",\"name\":\"Olive\",\"ownerCode\":\"$CODE\"}}"
waitfor "the owner to join" -- grep -q "Olive joined" "$T/server.log"
app other 90 9390 "{\"join\":{\"link\":\"127.0.0.1:7377#$FP\",\"name\":\"Theo\"}}"
waitfor "the other to join" -- grep -q "Theo joined" "$T/server.log"
node "$R/app/test-belong.mjs" 9389 9390 "$O" "$T" || fail=1
grep -hiE "\[error|uncaught" "$T"/cfg/*/logs/app.log | grep -viE "dbus|gpu" | head -5
[ -z "${fail:-}" ] && [ -z "$STALLED" ] && echo PASS || { echo "FAIL $STALLED"; exit 1; }
