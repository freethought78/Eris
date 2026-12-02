#!/usr/bin/env bash
# End to end on this PC, on two private virtual screens: a fresh eris-server,
# one copy of the app that joins as owner and goes live (on :97, streaming
# busy test content), and one that joins as a member (on :98), both with the
# join link (so with the server's certificate fingerprint). They chat (a
# message with a file and a picture each, over the encrypted connection),
# join the first room's voice with cameras on (Chromium's fake microphone and
# camera); the host shares its screen and the player, after checking nothing
# comes before it presses Watch, watches it; then the host starts a stream test with the player; it passes when
# both messages arrived, each hears and sees the other, and both sides'
# results are stored on the server.
#
#   app/test-e2e.sh [seconds] [watching|game]       (default 20)
#
# "watching": the player joins the stream first, the ordinary way, and the
# test starts 10 s later and replaces that run (as in the first test between
# two homes, whose results were lost that way).
#
# Needs the server, the helper and the app built: (cd server && go build -o
# bin/eris-server .), (cd helper && go build -o bin/ ./cmd/...), (cd app &&
# npx vite build).
set -u
for d in :97 :98; do
  if [ -e "/tmp/.X11-unix/X${d#:}" ]; then echo "Display $d is already in use." >&2; exit 1; fi
done
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); mkdir -p $T/data
SECS=${1:-20}
HOSTX=""; PLAYERX=""
if [ "${2:-}" = watching ]; then HOSTX=',"testDelay":10'; PLAYERX=',"watch":"Host"'; fi
# "game": the host doesn't share by hand; going live shares its game in the
# call (for spectators), which the player watches (without the game's sound
# here: Chromium's fake devices hide the device it comes from).
# The player also plays through the call before the stream test starts, and
# afterwards the host switches controllers off and on without stopping.
SHARE=true; [ "${2:-}" = game ] && SHARE=false && PLAYERX="$PLAYERX,\"playCall\":true" && HOSTX="$HOSTX,\"testDelay\":30,\"toggleControllers\":true"
pids=()
# The test server's port, free again: the server runs under a keeper
# (server/keeper.go) and takes a few seconds to close after it's stopped.
portfree() { for i in $(seq 1 40); do ss -ltn 2>/dev/null | grep -q ":7399 " || return 0; sleep 0.5; done; }
# Only what this test started, with everything those started (the apps'
# helpers): never other programs of the same name. (It once stopped every
# "ptsend" on the PC, the owner's own live stream among them.)
tree() { for p in "$@"; do echo $p; tree $(pgrep -P $p); done; }
cleanup() { local all; all=$(tree "${pids[@]}"); for p in $all; do kill $p 2>/dev/null; done; sleep 1; for p in $all; do kill -9 $p 2>/dev/null; done; portfree; }
trap cleanup EXIT
# Not while Eris streams or plays on this PC: the test's helpers would fight
# it over the game sound and the streaming port.
if pgrep -x ptsend >/dev/null || pgrep -x ptrecv >/dev/null; then
  echo "Eris is streaming or playing on this PC (a ptsend or ptrecv runs): not testing now." >&2
  exit 2
fi
# Its own ports (7399, and UDP 7321 for voice), so a real or dev server can run meanwhile.
portfree # (a run just before may still be closing its server)
LK=$($R/tools/livekit.sh linux) && cp -f "$LK" $R/server/bin/livekit-server.new && mv -f $R/server/bin/livekit-server.new $R/server/bin/livekit-server
$R/server/bin/eris-server -addr 127.0.0.1:7399 -media-port 7321 -data $T/data -router no -no-update-check > $T/server.log 2>&1 & pids+=($!)
# Until it has printed its owner code (a fixed second wasn't always enough).
for i in $(seq 1 60); do grep -q "Owner code" $T/server.log 2>/dev/null && break; sleep 0.25; done
CODE=$(grep -oE "Owner code \(first join only\): \S+" $T/server.log | awk '{print $NF}')
FP=$(grep -oE "Join link: \S+" $T/server.log | sed 's/.*#//') # the certificate's fingerprint
LINK="127.0.0.1:7399#$FP"
Xvfb :97 -screen 0 2560x1440x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
Xvfb :98 -screen 0 1920x1080x24 -nolisten tcp >/dev/null 2>&1 & pids+=($!)
sleep 1
DISPLAY=:97 $R/helper/bin/ptclock -busy -pattern shapes -noise 128 -w 2560 -h 1440 >/dev/null 2>&1 & pids+=($!)
cd $R/app
ERIS_FAKE_MEDIA=1 ERIS_AUTO_SHARE=1 ERIS_PROFILE=e2e-host DISPLAY=:97 npx electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Host\",\"ownerCode\":\"$CODE\"},\"say\":\"hello from Host\",\"expect\":\"hello from Player\",\"voice\":true,\"camera\":true,\"share\":$SHARE,\"live\":true,\"draft\":true,\"expectSocial\":true,\"stageSide\":true,\"table\":\"host\",\"queue\":\"host\",\"testWith\":\"Player\",\"seconds\":$SECS$HOSTX}" \
  > $T/app-host.log 2>&1 & pids+=($!)
sleep 2
ERIS_FAKE_MEDIA=1 ERIS_PROFILE=e2e-player DISPLAY=:98 npx electron . --no-sandbox --disable-gpu \
  --auto="{\"join\":{\"link\":\"$LINK\",\"name\":\"Player\"},\"say\":\"hello from Player\",\"expect\":\"hello from Host\",\"social\":\"Host\",\"stageSide\":true,\"table\":\"player\",\"queue\":\"player\",\"voice\":true,\"camera\":true,\"watch\":true$PLAYERX}" > $T/app-player.log 2>&1 & pids+=($!)
for i in $(seq 1 $((SECS + 100))); do
  n=$(ls $T/data/tests 2>/dev/null | wc -l)
  [ "$n" -ge 2 ] && break
  sleep 1
done
echo "== server log"; sed 's/^/  /' $T/server.log
n=$(ls $T/data/tests | wc -l)
echo "== results stored: $n"; ls $T/data/tests | sed 's/^/  /'
for p in host player; do echo "== $p app.log"; sed 's/^/  /' ~/.config/Eris-e2e-$p/logs/app.log 2>/dev/null; done
for p in host player; do cp -r ~/.config/Eris-e2e-$p/logs $T/logs-$p 2>/dev/null; done
rm -rf ~/.config/Eris-e2e-host ~/.config/Eris-e2e-player
echo "Logs: $T"
chat=$(cat $T/logs-host/app.log $T/logs-player/app.log 2>/dev/null | grep -c "auto test: got")
echo "== chat messages received with their files: $chat of 2"
draft=$(cat $T/logs-host/app.log 2>/dev/null | grep -c "auto test: draft kept: true; other room empty: true")
echo "== unsent text kept with its room: $draft of 1"
social=$(cat $T/logs-host/app.log 2>/dev/null | grep -c "auto test: reply with mention seen\|auto test: reaction seen\|auto test: direct message from Player seen\|auto test: notifications: [1-9]")
echo "== everyday chat (reply with @mention, reaction, direct message, notifications): $social of 4"
extras=$( (grep -c "auto test: poll voted and pinned" $T/logs-player/app.log; grep -c "auto test: formatting and poll shown\|auto test: search found [1-9][0-9]* and [1-9][0-9]*, pins 1\|auto test: profile extras seen\|auto test: invisible, still in the call" $T/logs-host/app.log) 2>/dev/null | awk '{s+=$1} END {print s+0}')
echo "== this update's chat (formatting, poll, pin, search, profile extras; invisible in a call): $extras of 5"
prof=$( (grep -c "auto test: profile seen (busy, picture 200)" $T/logs-host/app.log; grep -c "auto test: made admin" $T/logs-player/app.log) 2>/dev/null | awk '{s+=$1} END {print s+0}')
echo "== profiles (status and picture seen, made admin): $prof of 2"
tbl=$( (grep -c "auto test: table set out, dealt and rolled" $T/logs-host/app.log; grep -c "auto test: table: 5 cards in my hand, the other holds 5; .*rolled.*; faces seen that shouldn't be: 0" $T/logs-player/app.log) 2>/dev/null | awk '{s+=$1} END {print s+0}')
echo "== table (cards dealt into hands, a die rolled, no hidden faces sent): $tbl of 2"
heard=$(cat $T/logs-host/app.log $T/logs-player/app.log 2>/dev/null | grep -c "auto test: hearing")
seen=$(cat $T/logs-host/app.log $T/logs-player/app.log 2>/dev/null | grep -c "auto test: seeing")
lit=$(cat $T/logs-host/app.log $T/logs-player/app.log 2>/dev/null | grep -c "auto test: speaking light on")
echo "== voice: $heard of 2 hear the other; speaking lights: $lit of 2; cameras: $seen of 2 see the other"
# Calls from outside broke twice when LiveKit served callers from a Docker
# address (DESIGN.md 15.9, 16.15): the call's server must never offer one
# of this PC's container or VM bridge addresses.
bridges=$(ip -o addr show 2>/dev/null | awk '$2 ~ /^(docker|br-|veth|virbr|cni|podman)/ {split($4,a,"/"); print a[1]}')
offered=$(cat $T/logs-host/app.log $T/logs-player/app.log 2>/dev/null | grep -o "auto test: call server addresses: .*" | sed 's/.*addresses: //')
nbad=0; for b in $bridges; do echo "$offered" | tr ' ' '\n' | grep -qxF "$b" && nbad=$((nbad+1)); done
naddr=$(echo "$offered" | grep -c . )
echo "== the call offers only the real address: $naddr of 2 apps saw addresses; bridge addresses among them: $nbad (bridges here: $(echo $bridges | wc -w))"
bridgeok=0; [ "$naddr" -ge 2 ] && [ "$nbad" = 0 ] && ! echo "$offered" | grep -qx "none" && bridgeok=1
camp2p=$(cat $T/logs-host/app.log $T/logs-player/app.log 2>/dev/null | grep -c "auto test: cameras peer to peer: [1-9][0-9]* received directly, .*; video in the call: 0")
echo "== cameras peer to peer, no video in the call: $camp2p of 2"
optin=$(cat $T/logs-player/app.log 2>/dev/null | grep -c "share offered; received before Watch: false")
watched=$(cat $T/logs-player/app.log 2>/dev/null | grep -c "auto test: watching")
echo "== screen share: nothing received before Watch: $optin of 1; watched: $watched of 1"
gameok=1
if [ "${2:-}" = game ]; then
  # Its sound can't come in a test (fake devices hide the capture's device).
  game=$(cat $T/logs-player/app.log 2>/dev/null | grep -c "auto test: watching Host's game")
  echo "== game shared for spectators and watched: $game of 1"
  [ "$game" -ge 1 ] || gameok=0
  # ...as the host helper's picture (graphics card, full frame rate), and
  # played through the call: the helper plugged in a controller for it.
  helperpic=$(grep -h "auto test: game picture from the helper" $T/logs-player/app.log 2>/dev/null | head -1)
  played=$(grep -h "auto test: playing through the call" $T/logs-player/app.log 2>/dev/null | head -1)
  plugged=$(cat $T/logs-host/host-*.log 2>/dev/null | grep -c "call: virtual controller plugged in")
  echo "== ${helperpic#*auto test: }"
  echo "== ${played#*auto test: }; controller plugged in on the host: $plugged"
  echo "$helperpic" | grep -q "helper: true" || gameok=0
  echo "$played" | grep -q " fps" || gameok=0
  [ "$plugged" -ge 1 ] || gameok=0
  toggled=$(grep -c "auto test: controllers off and on again; the share went on: true" $T/logs-host/app.log 2>/dev/null)
  echo "== controllers switched off and on, the share going on: $toggled of 1"
  [ "$toggled" -ge 1 ] || gameok=0
  # The stream's settings by hand and back (Dev Notes #175), in the helper's
  # log; and the player's round trip (#176).
  byhand=$(cat $T/logs-host/host-*.log 2>/dev/null | grep -c "settings: resolution 720p (by hand), bitrate 3000 kbps (by hand), frame rate 30 fps (by hand); now [0-9]*x720 at 30 fps, 3.0 Mbps")
  backauto=$(cat $T/logs-host/host-*.log 2>/dev/null | grep -c "settings: resolution auto, bitrate auto, frame rate auto; now")
  reenc=$(cat $T/logs-host/host-*.log 2>/dev/null | grep -c "call: encoding [0-9]*x720 at 30 fps")
  echo "== stream settings by hand: $byhand, encoder at 720p30: $reenc, back to automatic: $backauto"
  [ "$byhand" -ge 1 ] && [ "$backauto" -ge 1 ] && [ "$reenc" -ge 1 ] || gameok=0
  echo "$played" | grep -q "input back in [1-9]" || gameok=0
  # Peer to peer only (DESIGN.md 15.6): the host's helper streams with no
  # call, and the player's picture and controller go straight between them.
  road=$(grep -h "auto test: playing peer to peer" $T/logs-player/app.log 2>/dev/null | head -1)
  nocall=$(cat $T/logs-host/host-*.log 2>/dev/null | grep -c "streaming game peer to peer: no call")
  direct=$(cat $T/logs-host/host-*.log 2>/dev/null | grep -c "connected directly")
  inlk=$(cat $T/logs-host/host-*.log 2>/dev/null | grep -c "call: publishing")
  echo "== ${road#*auto test: }; on the host: no call $nocall, direct connections $direct, published into the call $inlk"
  echo "$road" | grep -q "peer to peer: on" || gameok=0
  [ "$nocall" -ge 1 ] && [ "$direct" -ge 1 ] && [ "$inlk" = 0 ] || gameok=0
  # Settings worked out up front (DESIGN.md 15.7): one line test for the
  # first watcher, the settings from it and both PCs, held after that.
  upf=$(cat $T/logs-host/host-*.log 2>/dev/null | grep -h "worked out up front" | head -1)
  lt=$(grep -h "stream: line test:" $T/logs-player/app.log 2>/dev/null | head -1)
  echo "== up front: ${upf#*call: }"
  echo "== the player's line test: ${lt#*stream: line test: }"
  [ -n "$upf" ] && [ -n "$lt" ] || gameok=0
fi
# Play Together's game sound (Linux hosts with PipeWire): the host sent it,
# the player decoded it (and, being a test, played it nowhere).
sndhost=$(cat $T/data/tests/*-host-*.json 2>/dev/null | grep -c '"game_sound": *"on"')
sndpkts=$(cat $T/data/tests/*-player-*.json 2>/dev/null | grep -oE '"sound_packets": *[0-9]+' | grep -oE '[0-9]+$' | head -1)
echo "== game sound: host sending: $sndhost of 1; packets the player decoded: ${sndpkts:-0}"
sndok=1
if command -v pactl >/dev/null && { [ "$sndhost" -lt 1 ] || [ "${sndpkts:-0}" -lt 100 ]; }; then sndok=0; fi
sleep 12 # the apps send diagnostics every 10 s
diagfiles=$(ls $T/data/logs/diag-*.jsonl 2>/dev/null | wc -l)
voicediag=$(cat $T/data/logs/diag-*.jsonl 2>/dev/null | grep -c '"kind":"voice"')
echo "== diagnostics: files for $diagfiles of 2 members; voice stats entries: $voicediag"
# Roles, typing, closing a direct message (Dev Notes #81, #87, #84).
newer=$(cat $T/logs-player/app.log 2>/dev/null | grep -c "auto test: role Testers seen (colour #3fa7d6)\|auto test: someone typing seen\|auto test: DM closed and opened again")
echo "== a coloured role given, typing seen, a direct message closed and back: $newer of 3"
# Games step 2, and the mic queue (Dev Notes #60).
popped=$( (grep -c "auto test: table popped out and brought back" $T/logs-host/app.log; grep -c "(table window) .*table window: showing" $T/logs-host/app.log) 2>/dev/null | awk '{s+=($1>0)} END {print s+0}')
echo "== the table in its own window, and back: $popped of 2"
turns=$( (grep -c "auto test: turns: sat, moved with strict turns, ended my turn" $T/logs-host/app.log; grep -c "auto test: turns: my turn came" $T/logs-player/app.log) 2>/dev/null | awk '{s+=($1>0)} END {print s+0}')
echo "== seats and turns: $turns of 2"
chipsok=$( (grep -c "auto test: chips: bets collected and the pot paid" $T/logs-host/app.log; grep -c "auto test: chips: bet 50 and won the pot of 50" $T/logs-player/app.log) 2>/dev/null | awk '{s+=($1>0)} END {print s+0}')
echo "== chips (a bet, the pot, paid out): $chipsok of 2"
games=$(grep -c 'auto test: games: chess set out (32 pieces), a move undone ("true"), a game pack set out' $T/logs-host/app.log 2>/dev/null)
queue=$(grep -c "auto test: mic queue: closed while waiting: true, open when up: true" $T/logs-player/app.log 2>/dev/null)
echo "== games (chess, undo, a pack): $games of 1; mic queue: $queue of 1"
streamvol=$(cat $T/logs-player/app.log 2>/dev/null | grep -c "auto test: stream sound control: shown, volume 200%")
echo "== stream sound control: $streamvol of 1"
if [ "$n" -ge 2 ] && [ "$chat" -ge 2 ] && [ "$draft" -ge 1 ] && [ "$social" -ge 4 ] && [ "$extras" -ge 5 ] && [ "$prof" -ge 2 ] && [ "$tbl" -ge 2 ] && [ "$heard" -ge 2 ] && [ "$lit" -ge 2 ] && [ "$seen" -ge 2 ] && [ "$camp2p" -ge 2 ] && [ "$bridgeok" = 1 ] && [ "$optin" -ge 1 ] && [ "$watched" -ge 1 ] && [ "$diagfiles" -ge 2 ] && [ "$voicediag" -ge 2 ] && [ "$sndok" = 1 ] && [ "$gameok" = 1 ] && [ "$newer" -ge 3 ] && [ "$streamvol" -ge 1 ] && [ "$games" -ge 1 ] && [ "$queue" -ge 1 ] && [ "$popped" -ge 2 ] && [ "$turns" -ge 2 ] && [ "$chipsok" -ge 2 ]; then
  echo "PASS"
  [ -n "${KEEP:-}" ] || rm -rf "$T" # the logs are only kept when it fails (or with KEEP=1)
else
  echo "FAIL: expected both sides' results, both chat messages, voice and cameras both ways (peer to peer, no video in the call), an opt-in screen share watched, game sound, and both apps' diagnostics"
  exit 1
fi
