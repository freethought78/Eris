# Shared by the app's test scripts (source it): waiting on events.
#
# A test never waits a fixed time "to be safe" (the owner's rule,
# 2026-12-06): each wait checks for its own result several times a second
# and goes on the moment it's there. It gives up only when nothing moves:
# none of the logs in WATCH has shown a new kind of line for its stall time (STALL, 60 s by
# default; a step that is quiet by design, like the server's 2-minute wait
# before a call's room goes, says how long it may be quiet). Then it says
# which step stalled, and the test's checks report the rest.

# Never while the owner streams or plays: a test once ended their live stream
# (2026-11-29). Every test loads this file first, so this guards them all.
if pgrep -x ptsend >/dev/null || pgrep -x ptrecv >/dev/null; then
  echo "== a stream is running on this PC (ptsend/ptrecv): no tests while it does" >&2
  exit 2
fi

WATCH=()     # logs whose growth counts as progress
STALLED=""   # the steps that stalled, for the final report

# moved: how many different lines the WATCH logs hold. A new kind of line
# is progress; the same line again and again (a periodic report) isn't.
moved() { [ ${#WATCH[@]} -gt 0 ] || { echo 0; return; }; cat "${WATCH[@]}" </dev/null 2>/dev/null | sed 's/[0-9]\+/N/g' | sort -u | wc -l; }

# waitfor "step" [quiet seconds] -- command...: until the command succeeds.
waitfor() {
  local what=$1 stall=${STALL:-60}
  shift
  if [ "$1" != "--" ]; then stall=$1; shift; fi
  shift
  local last=-1 since=$SECONDS size n=0
  until "$@" >/dev/null 2>&1; do
    ((n++ % 5 == 0)) && size=$(moved) # (once a second)
    if [ "$size" != "$last" ]; then last=$size; since=$SECONDS; fi
    if ((SECONDS - since >= stall)); then
      echo "== stalled: $what (nothing moved for $stall s)"
      STALLED="$STALLED $what;"
      return 1
    fi
    sleep 0.2
  done
}

# atleast N "pattern" files...: at least N lines match across the files.
atleast() { local n=$1 pat=$2; shift 2; [ "$(cat "$@" 2>/dev/null | grep -c -- "$pat")" -ge "$n" ]; }

# Xvfb started: ready once its socket is there.
xready() { waitfor "display $1" 20 -- test -e "/tmp/.X11-unix/X${1#:}"; }

# The server started: ready once it has printed its owner code.
serverready() { waitfor "the server to start" 30 -- grep -q "Owner code" "$1"; }

portfree() { ! ss -ltn 2>/dev/null | grep -q ":$1 "; }
# waitport PORT: the port free again (a server runs under a keeper and takes
# a moment to close after it's stopped).
waitport() { waitfor "port $1 to be free" 20 -- portfree "$1"; }

# Only what this test started, with everything those started (never other
# programs of the same name: a test once stopped the owner's live stream).
tree() { for p in "$@"; do echo $p; tree $(pgrep -P $p); done; }
# alive: any of them still running (one that has ended but isn't collected yet doesn't count).
alive() { for p in "$@"; do ps -o stat= -p $p 2>/dev/null | grep -qv '^Z' && return 0; done; return 1; }
# stopall PID...: asks them (and theirs) to stop, waits until they have,
# and ends any still there when they stop making progress. The programs first,
# and only then their helpers and the displays: an app whose drawing process is
# stopped before it is dies with a crash of its own ("GPU process isn't usable").
stopall() {
  local all first="" WATCH=() # (nothing to watch: stopping is quiet)
  all=$(tree "$@" | tr "\n" " ")
  for p in "$@"; do [ "$(ps -o comm= -p $p 2>/dev/null)" = Xvfb ] || first="$first $p"; done
  for p in $first; do kill $p 2>/dev/null; done
  for _ in $(seq 50); do alive $first || break; sleep 0.1; done
  for p in $all; do kill $p 2>/dev/null; done
  if ! waitfor "the test's programs to stop" 10 -- eval '! alive '"$all"; then
    echo "   still running: $(for p in $all; do ps -o comm= -p $p 2>/dev/null | grep -v defunct; done | sort | uniq -c | tr -s ' \n' ' ')"
  fi
  for p in $all; do kill -9 $p 2>/dev/null; done
}
