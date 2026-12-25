#!/usr/bin/env bash
# The web client in a real Chrome (headless, a profile of its own), joining by
# a browser link with its secret (DESIGN.md 16.35, 16.63): straight into the
# server, what was said before is read, both ways, a file; a private server by
# an invite. The other member is tools/client.mjs. Silent; about 15 s; not in
# the gate.
. "$(dirname "$0")/test-lib.sh"
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); O="$R/dist/web"; mkdir -p "$O"; pids=()
CHROME=$(command -v google-chrome || command -v chromium) || { echo "no Chrome here"; exit 2; }
trap 'stopall "${pids[@]}" 2>/dev/null; sleep 0.5; rm -rf "$T"' EXIT
"$R/server/bin/eris-server" -addr 127.0.0.1:7379 -data "$T/d" -no-update-check -router no -via off -web 127.0.0.1 -web-addr 127.0.0.1:8481 -web-app http://localhost:8479 > "$T/server.log" 2>&1 & pids+=($!)
WATCH=("$T/server.log")
serverready "$T/server.log"
CODE=$(grep -oE "first join only\): \S+" "$T/server.log" | awk '{print $NF}'); FP=$(grep -oE "Join link: \S+" "$T/server.log" | sed 's/.*#//')
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$T/k.pem" -out "$T/c.pem" -days 2 -subj /CN=127.0.0.1 2>/dev/null
"$CHROME" --headless=new --user-data-dir="$T/chrome" --remote-debugging-port=9379 --ignore-certificate-errors --mute-audio --no-first-run --use-fake-device-for-media-stream --use-fake-ui-for-media-stream --window-size=1200,800 about:blank > "$T/chrome.log" 2>&1 & pids+=($!)
node "$R/app/test-web.mjs" "$R" "$T" "$O" "$CODE" "$FP" && echo PASS || { echo FAIL; exit 1; }
