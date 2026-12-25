#!/usr/bin/env bash
# How many copies of a Linux screen hold parts of two pictures (DESIGN.md 16.64). Shows a bar gliding sideways on the
# main screen for 20 s, silent, closed by any key or click: only on the owner's word, never while a share is on.
#   run.sh [WIDTH HEIGHT]
set -eu
pgrep -x ptsend >/dev/null && { echo "a share is running: not now"; exit 1; }
W=${1:-2560} H=${2:-1440} S=$(cd "$(dirname "$0")" && pwd) T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
gcc -O2 "$S/bar.c" -o "$T/bar" $(pkg-config --cflags --libs sdl2 gl)
gcc -O2 "$S/grab.c" -o "$T/grab" $(pkg-config --cflags --libs libavdevice libavformat libavcodec libavutil)
D=${DISPLAY:-:0}
"$T/bar" 20 1 "$W" "$H" > "$T/id" & B=$!; sleep 1.5; w=$(cat "$T/id")
echo "game with vsync:"; "$T/grab" "$D+0,0" "$W" "$H" 30 4 0; "$T/grab" "$D+0,0" "$W" "$H" 120 3.5 0; "$T/grab" "$D" "$W" "$H" 120 3 "$w"
sleep 1.3; echo "game without vsync:"; "$T/grab" "$D+0,0" "$W" "$H" 120 2.5 0; "$T/grab" "$D" "$W" "$H" 120 2.5 "$w"
wait $B
