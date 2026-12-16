#!/usr/bin/env bash
# Files in outside storage (DESIGN.md 16.28), with the real storage: a server
# given its details (-files-r2), one app sends a file of several pieces and a
# picture, another gets them back whole and sees the picture. The storage
# only ever gets them encrypted. Silent; its own server, profiles and
# objects only (under this test server's own fingerprint, removed after).
#
#   ERIS_R2=FILE app/test-files.sh   (FILE: the storage's details, as for -files-r2)
#   app/test-files.sh                (no details: the server keeps the files itself,
#                                     as self-hosters' do; in the release tests)
set -u
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data
. "$R/app/test-lib.sh"
KEYS=${ERIS_R2:-}
LOCAL=""; [ -z "$KEYS" ] && LOCAL=1
[ -n "$LOCAL" ] || [ -r "$KEYS" ] || { echo "ERIS_R2 names no readable details file" >&2; exit 2; }
for d in 91 92; do [ -e /tmp/.X11-unix/X$d ] && { echo "Display :$d is already in use." >&2; exit 1; }; done
pids=()
A=~/.config/Eris-files-a/logs/app.log
B=~/.config/Eris-files-b/logs/app.log
WATCH=($T/server.log $A $B)
# The test server's objects (under its fingerprint) are removed afterwards.
r2() { # r2 METHOD PATH: one signed request with the details file's key
  local cfg; cfg=$(mktemp); chmod 600 "$cfg"
  printf 'user = "%s:%s"\n' "$(sed -n 's/^access_key_id *= *//p' "$KEYS" | tr -d '[:space:]')" "$(sed -n 's/^secret_access_key *= *//p' "$KEYS" | tr -d '[:space:]')" > "$cfg"
  curl -s -K "$cfg" --aws-sigv4 "aws:amz:auto:s3" -X "$1" "$(sed -n 's/^endpoint *= *//p' "$KEYS" | tr -d '[:space:]')$2"
  rm -f "$cfg"
}
BUCKET=$(sed -n 's/^files_bucket *= *//p' "$KEYS" | tr -d '[:space:]')
removeobjects() {
  [ -n "${FP:-}" ] && [ -z "$LOCAL" ] || return 0
  for k in $(r2 GET "/$BUCKET?list-type=2&prefix=$FP/" | grep -o '<Key>[^<]*</Key>' | sed 's/<[^>]*>//g'); do r2 DELETE "/$BUCKET/$k" >/dev/null; done
  echo "== left in the storage after removing: $(r2 GET "/$BUCKET?list-type=2&prefix=$FP/" | grep -c '<Key>')"
}
cleanup() { stopall "${pids[@]}" ${srv:-}; waitport 7386; removeobjects; rm -rf ~/.config/Eris-files-a ~/.config/Eris-files-b; }
trap cleanup EXIT
rm -rf ~/.config/Eris-files-a ~/.config/Eris-files-b
waitport 7386
R2ARGS=(); [ -z "$LOCAL" ] && R2ARGS=(-files-r2 "$KEYS")
$R/server/bin/eris-server -addr 127.0.0.1:7386 -data $T/data -no-update-check -router no -via off "${R2ARGS[@]}" > $T/server.log 2>&1 & srv=$!
serverready $T/server.log
CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//')
LINK="127.0.0.1:7386#$FP"
Xvfb :91 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :92 -screen 0 1280x800x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
xready :91; xready :92
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=files-a DISPLAY=:91 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"A\",\"ownerCode\":\"$CODE\"},\"filesOut\":\"files test\"}" > $T/app-a.log 2>&1 & pids+=($!)
waitfor "A to join" -- grep -q "A joined" $T/server.log
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=files-b DISPLAY=:92 $R/app/node_modules/electron/dist/electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"B\"},\"filesIn\":\"files test\",\"filesLocal\":$([ -n "$LOCAL" ] && echo true || echo false)}" > $T/app-b.log 2>&1 & pids+=($!)
waitfor "B to open the files" -- grep -q "auto test: encrypted files opened" $B
waitfor "the picture to show" 30 -- grep -q "auto test: the picture shows" $B
WANT="encrypted, in outside storage"; [ -n "$LOCAL" ] && WANT="kept by the server"
up=$(grep -c "$WANT" $A)
opened=$(grep -o "encrypted files opened [0-9]* of [0-9]*" $B | tail -1)
shows=$(grep -c "the picture shows in the chat" $B)
echo "== sent ($WANT): $up of 2"
echo "== the other app: $opened; picture shown: $shows"
if [ "$up" = 2 ] && [ "$opened" = "encrypted files opened 2 of 2" ] && [ "$shows" -ge 1 ]; then
  echo PASS; rm -rf "$T"
else
  echo "FAIL (logs: $T)${STALLED:+; stalled:$STALLED}"; grep -h "auto test\|files\|upload" $A $B | tail -20; exit 1
fi
