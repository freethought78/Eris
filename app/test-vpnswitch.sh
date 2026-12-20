#!/usr/bin/env bash
# A VPN switched on and off under a running Eris that goes around it (DESIGN.md
# 16.52), in a sealed-off network of its own: nothing here touches this PC's
# network or VPN. The "VPN" does to Eris's connection what Mullvad's split
# tunnelling on Linux does (talpid-core/src/firewall/linux.rs): marks it,
# sends it around the tunnel with its address rewritten, and drops anything
# arriving unmarked. Checked:
#   - switched off, under a connection opened while it was on (which dies
#     without a word): back within 6 s, nothing said;
#   - switched on: the same connection goes on;
#   - the internet gone for 25 s: back, with one note saying when and why.
#
#   app/test-vpnswitch.sh     (about a minute and a half; silent; not in the release gate)
set -u
if [ -z "${SEALED:-}" ]; then
  . "$(dirname "$0")/test-lib.sh"
  [ -e /tmp/.X11-unix/X88 ] && { echo "Display :88 is already in use." >&2; exit 1; }
  SEALED=1 timeout 240 unshare -rn --kill-child --fork --pid --mount-proc bash "$0"; r=$?
  rm -f /tmp/.X11-unix/X88 /tmp/.X88-lock; rm -rf ~/.config/Eris-vpnswitch
  exit $r
fi
R=$(cd "$(dirname "$0")/.." && pwd); T=$(mktemp -d); F=0x6d6f6c65; bad=0
until_() { local e=$((SECONDS + $1)); until eval "$2"; do [ $SECONDS -ge $e ] && return 1; sleep 0.1; done; }
say() { if [ "$1" = 0 ]; then echo "ok    $2"; else echo "FAIL  $2"; bad=1; fi; }
# This PC (here), its router and the internet (another network namespace).
ip link set lo up
unshare -n sleep 1000 & B=$!
until_ 5 '[ "$(readlink /proc/$B/ns/net)" != "$(readlink /proc/self/ns/net)" ]'
out() { nsenter -t $B -n "$@"; }
ip link add eth0 type veth peer name wan netns $B; ip addr add 192.168.7.2/24 dev eth0; ip link set eth0 up; ip route add default via 192.168.7.1
out ip link set lo up; out ip addr add 192.168.7.1/24 dev wan; out ip addr add 10.9.0.1/32 dev lo; out ip link set wan up
vpn_on() {
  ip link add wg0 type dummy; ip addr add 10.64.0.2/32 dev wg0; ip link set wg0 up; ip route add default dev wg0 table 51
  nft -f - <<N
table inet vpn {
  chain prerouting { type filter hook prerouting priority -199; ct mark 0xf41 meta mark set $F; }
  chain mangle { type route hook output priority mangle; tcp dport 7300 ct mark set 0xf41 meta mark set $F; }
  chain input { type filter hook input priority filter; policy drop; iifname lo accept; ct mark 0xf41 accept; iifname wg0 accept; }
  chain output { type filter hook output priority filter; policy drop; oifname lo accept; ct mark 0xf41 accept; oifname wg0 accept; reject; }
  chain nat { type nat hook postrouting priority srcnat; oif != lo ct mark 0xf41 masquerade; }
}
N
  ip rule add not fwmark $F table 51; ip rule add table main suppress_prefixlength 0
}
vpn_off() { ip rule del not fwmark $F table 51; ip rule del table main suppress_prefixlength 0; nft delete table inet vpn; ip link del wg0; }

out "$R/server/bin/eris-server" -addr 10.9.0.1:7300 -data "$T/d" -no-update-check -router no -via off > "$T/s.log" 2>&1 &
until_ 20 'grep -q "Join link" $T/s.log'
CODE=$(grep -oE "Owner code \(first join only\): \S+" "$T/s.log" | awk '{print $NF}'); FP=$(grep -oE "Join link: \S+" "$T/s.log" | sed 's/.*#//')
Xvfb :88 -screen 0 1100x720x24 -nolisten tcp >/dev/null 2>&1 &
until_ 10 '[ -e /tmp/.X11-unix/X88 ]'
vpn_on
C=$HOME/.config/Eris-vpnswitch; rm -rf "$C"
(cd "$R/app" && ERIS_FAKE_MEDIA=1 ERIS_PROFILE=vpnswitch DISPLAY=:88 ./node_modules/electron/dist/electron . --no-sandbox --disable-gpu --remote-debugging-port=9499 \
  --auto="{\"join\":{\"link\":\"10.9.0.1:7300#$FP\",\"name\":\"Alex\",\"ownerCode\":\"$CODE\"}}" > "$T/a.log" 2>&1) &
ins() { grep -c 'Alex connected' "$T/s.log"; }; gone() { grep -c 'Alex disconnected' "$T/s.log"; }
notes() { node -e "
fetch('http://127.0.0.1:9499/json').then(r=>r.json()).then(l=>{const w=new WebSocket(l.find(p=>p.type==='page').webSocketDebuggerUrl)
w.onopen=()=>w.send(JSON.stringify({id:1,method:'Runtime.evaluate',params:{expression:'JSON.parse(localStorage.getItem(\"eris-inbox\")||\"[]\").filter(n=>/^Lost the conn/.test(n.text)).map(n=>n.text).join(\"|\")',returnByValue:true}}))
w.onmessage=e=>{console.log(JSON.parse(e.data).result.result.value);process.exit()}})"; }
until_ 40 '[ $(ins) -ge 1 ]'; say $? "connected, with the VPN on"
sleep 4 # (settled: its own first checks are over)
a=$(ins); t=$(date +%s%N); vpn_off
until_ 6 '[ $(ins) -gt $a ]'; say $? "VPN switched off: connected again after $(( ($(date +%s%N) - t) / 1000000 )) ms"
until_ 40 '[ $(gone) -ge 1 ]' # (the server has given up on the old connection)
a=$(ins); g=$(gone); vpn_on
sleep 35 # (longer than the server waits for an answer: 20 s between questions, 10 s for each)
[ "$(ins)" = "$a" ] && [ "$(gone)" = "$g" ]; say $? "VPN switched on: the same connection goes on"
n=$(notes); [ -z "$n" ]; say $? "and nothing was said about either $n"
vpn_off; sleep 4; a=$(ins); ip link set eth0 down; sleep 25; ip link set eth0 up; ip route add default via 192.168.7.1 2>/dev/null
until_ 70 '[ $(ins) -gt $a ]'; say $? "the internet gone for 25 s: connected again"
until_ 5 '[ -n "$(notes)" ]'; say $? "and a note says so: $(notes)"
[ $bad = 0 ] && { echo PASS; rm -rf "$T"; } || { echo "FAIL (logs: $T)"; cp "$C/logs/app.log" "$T/" 2>/dev/null; }
exit $bad
