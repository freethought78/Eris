#!/usr/bin/env bash
# Hosting at home with no router setup, through the introducer (DESIGN.md
# 16.23), in Docker: a server and a friend each behind their own home
# router (a container that lets its home out but nothing in, as home
# routers do: Linux's NAT), and an introducer on the "internet" between
# them. The friend first can't reach the server at all (no port
# forwarding); then, introduced, it connects straight to it and gets the
# server's answer, while the introducer carries nothing but the hello.
#
#   app/test-introducer.sh
#
# Needs the server built (server/bin/eris-server) and Docker. Silent; its
# own containers and networks only. The first run makes a small image.
set -u
R=$(cd "$(dirname "$0")/.." && pwd)
. "$R/app/test-lib.sh"
IMG=eris-test-nat:1
P=eris-test-intro # names of everything this test makes
[ -x "$R/server/bin/eris-server" ] || { echo "build the server first (server/bin/eris-server)"; exit 2; }
if ! docker image inspect $IMG >/dev/null 2>&1; then
  echo "== making the test image $IMG"
  docker rm -f $P-build >/dev/null 2>&1
  docker run --name $P-build ubuntu:24.04 sh -c \
    "apt-get update -qq >/dev/null && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq iptables iproute2 curl >/dev/null" || exit 1
  docker commit $P-build $IMG >/dev/null && docker rm $P-build >/dev/null
fi
T=$(mktemp -d)
cleanup() {
  docker rm -f $P-intro $P-routera $P-server $P-routerb $P-friend $P-routerc $P-strict >/dev/null 2>&1
  docker network rm $P-wan $P-lana $P-lanb $P-lanc >/dev/null 2>&1
  [ -n "${KEEP:-}" ] || rm -rf "$T"
}
trap cleanup EXIT
cleanup
mkdir -p "$T/srv"
cp "$R/server/bin/eris-server" "$T/srv/"
# The "internet", and two homes.
docker network create --subnet 10.231.0.0/24 $P-wan >/dev/null || exit 1
docker network create --internal --subnet 10.231.1.0/24 $P-lana >/dev/null || exit 1
docker network create --internal --subnet 10.231.2.0/24 $P-lanb >/dev/null || exit 1
docker network create --internal --subnet 10.231.3.0/24 $P-lanc >/dev/null || exit 1
run() { # run NAME NETWORK IP command...
  local name=$1 net=$2 ip=$3; shift 3
  docker run -d --name $name --network $net --ip $ip --cap-add NET_ADMIN --sysctl net.ipv4.ip_forward=1 \
    -v "$T/srv:/srv:ro" $IMG sh -c "$*" >/dev/null || exit 1
}
# A home router: out through NAT, answers back in, nothing new in, and
# nothing unasked for to the router itself either (as real ones: that also
# keeps a stray early packet from leaving a record that would block the way).
router() { # router NAME LAN-NET LAN-IP WAN-IP [strict]
  run $1 $2 $3 "sleep infinity"
  docker network connect --ip $4 $P-wan $1 || exit 1
  docker exec $1 sh -c "W=\$(ip -o -4 addr | awk '/$4/ {print \$2}'); \
    iptables -t nat -A POSTROUTING -o \$W -j MASQUERADE ${5:+--random-fully} && \
    iptables -A FORWARD -i \$W -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT && \
    iptables -A FORWARD -i \$W -j DROP && \
    iptables -A INPUT -i \$W -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT && \
    iptables -A INPUT -i \$W -j DROP" || exit 1
}
run $P-intro $P-wan 10.231.0.10 "exec /srv/eris-server -addr :7300 -data /tmp/d -router no -no-update-check -via off -introducer"
router $P-routera $P-lana 10.231.1.2 10.231.0.21
router $P-routerb $P-lanb 10.231.2.2 10.231.0.22
router $P-routerc $P-lanc 10.231.3.2 10.231.0.23 strict # a new outside port for every destination
run $P-server $P-lana 10.231.1.10 "ip route replace default via 10.231.1.2 && exec /srv/eris-server -addr :7300 -data /tmp/d -router no -no-update-check -via 10.231.0.10:7300"
run $P-friend $P-lanb 10.231.2.10 "ip route replace default via 10.231.2.2 && sleep infinity"
run $P-strict $P-lanc 10.231.3.10 "ip route replace default via 10.231.3.2 && sleep infinity"
logs() { docker logs $P-server 2>&1; }
WATCH=() # (container logs: the waits below have their own stall times)
waitfor "the server to start" 30 -- eval 'logs | grep -q "Owner code"'
FP=$(logs | grep -oE "Join link: \S+" | sed 's/.*#//')
waitfor "the server to register with the introducer" 30 -- eval 'logs | grep -q "introducer: registered"'
reg=$(logs | grep -c "introducer: registered")
echo "== the server registered with the introducer: $reg of 1 ($(logs | grep -o 'the outside sees this server at [0-9.:]*'))"
# Without the introducer the friend can't get in: its router lets it out,
# the server's router lets nothing in.
direct=$(docker exec $P-friend curl -sk -m 4 https://10.231.0.21:7300/api/info >/dev/null && echo 1 || echo 0)
echo "== straight to the server's home (no port forwarding): got in $direct (want 0)"
# Through the introducer.
docker exec -d $P-friend sh -c "sleep infinity | /srv/eris-server -link $FP -via 10.231.0.10:7300 -link-listen 127.0.0.1:7500 > /tmp/link.log 2>&1"
waitfor "the friend's link" 40 -- eval 'docker exec $P-friend grep -q "\"ready\"\|\"error\"" /tmp/link.log'
docker exec $P-friend cat /tmp/link.log | sed 's/^/   /'
info=$(docker exec $P-friend curl -sk -m 8 https://127.0.0.1:7500/api/info)
got=$(echo "$info" | grep -c '"version"')
echo "== through the introducer, the server answered: $got of 1 ($info)"
# The friend's own address (its router's), not a local one, at the server.
from=$(docker exec $P-friend curl -sk -m 8 -X POST https://127.0.0.1:7500/api/join -d '{"name":"Friend"}' >/dev/null; logs | grep -o "Friend joined.*from [0-9.]*" | tail -1)
echo "== the server saw: ${from:-nothing}"
seen=$(echo "$from" | grep -c "from 10.231.0.22")
# A friend behind a strict router (and the server behind its own): hole
# punching can't work; it must say so plainly, not hang.
docker exec -d $P-strict sh -c "sleep infinity | /srv/eris-server -link $FP -via 10.231.0.10:7300 -link-listen 127.0.0.1:7500 > /tmp/link.log 2>&1"
waitfor "the strict friend's answer" 40 -- eval 'docker exec $P-strict grep -q "\"error\"\|\"ready\"" /tmp/link.log'
strict=$(docker exec $P-strict head -1 /tmp/link.log)
said=$(echo "$strict" | grep -c "couldn't get through to the server")
echo "== behind a strict router, it says so: $said of 1 ($strict)"
if [ "$reg" -ge 1 ] && [ "$direct" = 0 ] && [ "$got" -ge 1 ] && [ "$seen" -ge 1 ] && [ "$said" -ge 1 ]; then
  echo "PASS: friends get in through the introducer with no router setup"
else
  echo "FAIL${STALLED:+ (stalled:$STALLED)} (logs: KEEP=1 to keep $T)"
  logs | tail -20 | sed 's/^/   server: /'
  for r in routera routerb; do echo "   $r:"; docker exec $P-$r iptables -L FORWARD -v -n | sed 's/^/     /'; docker exec $P-$r iptables -t nat -L POSTROUTING -v -n | sed 's/^/     /'; done
  docker logs $P-intro 2>&1 | tail -5 | sed 's/^/   introducer: /'
  exit 1
fi
