#!/usr/bin/env bash
# Locked messages in the real app (DESIGN.md 16.63), clicked and typed: the
# owner of a new server and someone joining by its link; what they say, search,
# react to and send; private and public; what the server has on its disk; and
# an app started again. The rules themselves, and attacks, are test-vault.mjs.
# Silent, its own server and displays; pictures in dist/locks. About 30 s; not
# in the gate.
. "$(dirname "$0")/test-lib.sh"
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); O="$R/dist/locks"; mkdir -p "$O"; pids=()
export XDG_CONFIG_HOME=$T/cfg ERIS_FAKE_MEDIA=1
trap '[ -n "${KEEP:-}" ] && cp "$T"/*.log "$T"/cfg/*/logs/app.log "$O/" 2>/dev/null; stopall "${pids[@]}" 2>/dev/null; rm -r "$T"' EXIT
"$R/server/bin/eris-server" -addr 127.0.0.1:7375 -data "$T/d" -no-update-check -router no -via off > "$T/server.log" 2>&1 & pids+=($!)
WATCH=("$T/server.log")
serverready "$T/server.log"
CODE=$(grep -oE "first join only\): \S+" "$T/server.log" | awk '{print $NF}'); FP=$(grep -oE "Join link: \S+" "$T/server.log" | sed 's/.*#//')
for d in 87 88; do Xvfb :$d -screen 0 1400x950x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!); xready :$d; done
app() { (cd "$R/app" && ERIS_PROFILE=locks-$1 DISPLAY=:$2 exec ./node_modules/electron/dist/electron --remote-debugging-port=$3 . --no-sandbox --disable-gpu ${4:+--auto="$4"} > "$T/$1.log" 2>&1) & echo $! > "$T/$1.pid"; pids+=($!); }
app owner 87 9387 "{\"join\":{\"link\":\"127.0.0.1:7375#$FP\",\"name\":\"Olive\",\"ownerCode\":\"$CODE\"}}"
waitfor "the owner to join" -- grep -q "Olive joined" "$T/server.log"
node "$R/app/test-locks.mjs" 9387 "$O" first "$T" || fail=1
LINK=$(cat "$T/link" 2>/dev/null)
app other 88 9388 "{\"join\":{\"link\":\"$LINK\",\"name\":\"Theo\"}}"
waitfor "the other to join" -- grep -q "Theo joined" "$T/server.log"
node "$R/app/test-locks.mjs" 9387 "$O" both "$T" 9388 "$R" || fail=1
# Started again: what was said is still there, and the lock with it.
stopall "$(cat "$T/other.pid")" 2>/dev/null
app other 88 9388
node "$R/app/test-locks.mjs" 9387 "$O" again "$T" 9388 || fail=1
grep -hiE "\[error|uncaught" "$T"/cfg/*/logs/app.log | grep -viE "dbus|gpu" | head -5
[ -z "${fail:-}" ] && [ -z "$STALLED" ] && echo PASS || { echo "FAIL $STALLED"; exit 1; }
