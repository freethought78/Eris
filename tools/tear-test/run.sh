#!/usr/bin/env bash
# How many pictures of a shared Linux screen hold parts of more than one (DESIGN.md 16.67): through the helper's own
# capture and encoder, the old way and the new, then decoded as a watcher's app does. Shows a bar gliding sideways on
# the main screen for some 15 s, silent, closed by any key or click: only on the owner's word, never while a share is on.
#   run.sh [WIDTH HEIGHT]      LOAD=12 (the default) keeps the graphics card as busy as a heavy game; LOAD=0 doesn't
# grab.c compares the two ways of copying by themselves, with how long each takes.
set -eu
pgrep -x ptsend >/dev/null && { echo "a share is running: not now"; exit 1; }
W=${1:-2560} H=${2:-1440} S=$(cd "$(dirname "$0")" && pwd) T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
gcc -O2 "$S/bar.c" -o "$T/bar" $(pkg-config --cflags --libs sdl2 gl); gcc -O2 "$S/dec.c" -o "$T/dec"
(cd "$S/../../helper" && go test -c -o "$T/cap" ./internal/avenc)
cd "$T"; LOAD=${LOAD:-12} ./bar 15 0 "$W" "$H" > id & B=$!; sleep 1; w=$(cat id)
c() { ERIS_CAPTURE=$1 ERIS_CAP="${DISPLAY:-:0} $W $H 1920 1080 $2 1.8 $3 auto $4" ./cap -test.v -test.run Capture 2>&1 | grep 'avenc_test' | sed "s/.*go:[0-9]*: /$4: /"; }
c x11grab 30 0 old-30; c "" 30 0 new-30; c x11grab 60 0 old-60; c "" 60 0 new-60; c "" 60 "$w" new-window
wait $B
for f in old-30 new-30 old-60 new-60 new-window; do printf '%-11s' "$f"; ffmpeg -v error -f h264 -i $f -f rawvideo -pix_fmt gray - | ./dec 1920 1080; done
