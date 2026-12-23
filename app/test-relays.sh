#!/usr/bin/env bash
# Several cases of app/test-relay.sh side by side (about a minute, three at a
# time is what one PC takes without the runs disturbing each other), each
# printed in short: how the player fared, and what each watcher got. Always
# compare with the plain case run beside it: "alone|WATCHERS=0".
#
#   app/test-relays.sh "alone|WATCHERS=0" "25 up, 4 want it|UP_PLAYER=25000 WATCHERS=4"
#
# With no cases it runs the three that matter most.
set -u
R=$(cd "$(dirname "$0")/.." && pwd); O="$R/dist/relay-test/cases-$(date +%H%M%S)"; mkdir -p "$O"
[ $# -gt 0 ] || set -- "alone|WATCHERS=0" "25 up, 4 want it|UP_PLAYER=25000 WATCHERS=4" "12 up, 3 want it|UP_PLAYER=12000 WATCHERS=3"
i=0
for c in "$@"; do i=$((i + 1)); (env ${c#*|} timeout 110 "$R/app/test-relay.sh" > "$O/$i" 2>&1) & done
wait
i=0
for c in "$@"; do i=$((i + 1)); echo "=== ${c%%|*}"; python3 -I - "$O/$i" <<'PY'
import sys, json
for l in open(sys.argv[1]):
    l = l.rstrip()
    if l.startswith('player '):
        s = json.loads(l[7:])
        print(f"  PLAYER {s['shown_fps']} fps, {s['video_mbps']} Mbps, input back in {s['input_to_screen']} ms (middle, 95%, worst second), ping {s['ping']}, lost {s['lost_pct']}, freezes {s['freezes']}")
    elif l.startswith('{'):
        s = json.loads(l)
        got = f"{s.get('fps')} fps for {s.get('seconds')} s, first picture {s.get('first_picture_s')} s, lost {s.get('lost')}, freezes {s.get('freezes')}, longest gap {s.get('worst_gap_ms')} ms" if s['frames'] else 'no picture'
        print(f"  {s['name']}: {got}; {'; '.join(s.get('way') or [])}")
    elif l.startswith('spectator '):
        s = json.loads(l[10:])
        print(f"  REAL WATCHER: {'; '.join(s['from'])}; fps each second {s['fps']}" + (f"; playing, input back in {s['input']} ms" if s.get('input') else ''))
    elif not l.startswith('logs'):
        print('  ' + l[:200])
PY
done
