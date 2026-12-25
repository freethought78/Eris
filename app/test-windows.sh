#!/usr/bin/env bash
# Eris's windows in the real app, clicked through from outside (DESIGN.md
# 16.57, 16.59): someone watching a share leaves it while it fills the screen,
# and Eris leaves full screen too; Settings opens in a window of its own, with
# the same colours and live state, and comes back where it was. Silent, its own
# server and displays; pictures in dist/windows. About 25 s; not in the gate.
#
#   app/test-windows.sh [APP FOLDER]    (another build of the app, to compare)
. "$(dirname "$0")/test-lib.sh"
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); O="$R/dist/windows"; mkdir -p "$O"; pids=(); APP=${1:-$R/app}
export XDG_CONFIG_HOME=$T/cfg ERIS_FAKE_MEDIA=1
trap '[ -n "${KEEP:-}" ] && cp "$T"/*.log "$V" "$O/"; stopall "${pids[@]}"; rm -r "$T"' EXIT
"$R/server/bin/eris-server" -addr 127.0.0.1:7373 -data "$T/d" -no-update-check -router no -via off > "$T/server.log" 2>&1 & pids+=($!)
WATCH=("$T/server.log" "$T/host.log" "$T/viewer.log")
serverready "$T/server.log"
CODE=$(grep -oE "first join only\): \S+" "$T/server.log" | awk '{print $NF}'); FP=$(grep -oE "Join link: \S+" "$T/server.log" | sed 's/.*#//')
for d in 85 86; do Xvfb :$d -screen 0 1600x1000x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!); xready :$d; done
app() { (cd "$APP" && ERIS_PROFILE=windows-$1 DISPLAY=:$2 exec ./node_modules/electron/dist/electron --remote-debugging-port=$4 . --no-sandbox --disable-gpu --auto="$3" > "$T/$1.log" 2>&1) & pids+=($!); }
# (the owner of the server is the one watching: Settings then has every section)
app viewer 86 "{\"join\":{\"link\":\"127.0.0.1:7373#$FP\",\"name\":\"Viewer\",\"ownerCode\":\"$CODE\"},\"voice\":true,\"watch\":true}" 9386
waitfor "the viewer to join" -- grep -q "Viewer joined" "$T/server.log"
app host 85 "{\"join\":{\"link\":\"127.0.0.1:7373#$FP\",\"name\":\"Host\"},\"voice\":true,\"shareScreen\":true}" 9385
V=$T/cfg/Eris-windows-viewer/logs/app.log; WATCH+=("$V" "$T/cfg/Eris-windows-host/logs/app.log")
waitfor "the viewer to watch" 60 -- grep -q "auto test: watching" "$V"
node "$R/app/test-windows.mjs" 9386 "$O"; ok=$?
grep -iE "error|uncaught" "$V" | grep -viE "auto test|dbus|gpu" | head -5
[ $ok = 0 ] && [ -z "$STALLED" ] && echo PASS || { echo "FAIL $STALLED"; exit 1; }
