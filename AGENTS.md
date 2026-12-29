# Eris — Agent Guide

## First: the standing decisions (the owner's rule, 2026-12-15)

Three documents, one for each time (2026-12-28):
- `DECISIONS.md`, the present: how we work, and what Eris does today as we believe it to be. Every change must respect it.
- `PLANNED.md`, the future: everything decided or wished for and not built yet. What's *committed* there binds too.
- `PAST.md`, the past: what no longer holds, and why. Look there before proposing something.

Only the first two hold decisions, each in exactly one of them. `DESIGN.md` explains how things work; nothing counts as decided for being in it.
A SessionStart hook (.claude/settings.local.json) loads the first, and what's committed in the second, after every compaction and at
every session start; if they aren't in context, read them before doing anything else.
- **Before proposing or building anything**, name the decisions it touches and say how it
  respects each. A conflict means stop and ask the owner, never work around it.
- **Answer every question the owner asks** before acting on that topic, including ones
  sent while work is running.
- **Write down new decisions and requests the same turn**: in PLANNED.md until they're built, then they move to DECISIONS.md. What
  they replace goes to PAST.md, with the reason.

## State of the repo

Eris is being redesigned. `DESIGN.md` has the how: an Electron app, a Go helper
for streaming and controllers, and a Go dedicated server. Calls go straight between
members' PCs; servers never carry them. LiveKit is gone (2026-12-25): members' PCs pass shares on with
Eris's own helper.

- `helper/`: the streaming helper, grown from the Phase 0 prototype (`ptsend` host,
  `ptrecv` player). Its README has the prototype's measurements.
- `server/`: eris-server (Go): joining, presence, rooms, chat and files, encryption, who
  is in which call (calls themselves go between PCs), stream signalling, owner controls and self-updates.
- `app/`: the Electron app (Svelte): servers, rooms with chat, files, voice and cameras,
  members, Go Live, Join, stream tests, and Host (starts and controls this PC's server, which runs in
  its own terminal window: app/main/host.js, server/control.go).
  The release tests (tools/release.sh) run them together on one PC.
  `app/test-keys.sh` checks the push-to-talk/mute key works outside the window.
  `app/test-shelf.sh` keeps files in a room with two in the real app, and clicks through deleted roles, a lower storage limit and deleting a room (DESIGN.md 16.53);
  `app/test-rooms.sh` clicks through private rooms and their calls with two;
  `app/test-roles.sh` clicks through roles and permissions with two, in a call too (DESIGN.md 3.2);
  `app/test-vault.mjs` tries the locks, and attacks on them, with the real server (before every
  release; DESIGN.md 16.63); `app/test-locks.sh` clicks through them in the real app;
  `app/test-web.sh` joins by a browser link in a real Chrome;
  `app/test-belong.sh` clicks through invites, a server's settings, leaving and handing over with two (DESIGN.md 16.65);
  `app/test-windows.sh` clicks through Settings' own window and full screen (DESIGN.md 16.57, 16.59);
  `app/test-table.sh` plays at the table with two in the real app, with the tabs (DESIGN.md 16.53);
  `app/test-scrub.mjs` checks what diagnostics may hold and who gets them (before every release);
  `app/test-feeds.mjs` checks who feeds whom against the rules (a second, before every release);
  `app/test-relays.sh` tries relays among simulated members in a sealed-off network (DESIGN.md 16.27).
- `audits/`: the check-ups, one file each time (DESIGN.md 16.69): the Matrix (the code against DECISIONS.md, both ways), then
  the Runway (PLANNED.md against the code). Read the newest.

The old browser prototype (Node `server/`, `client/`, `build.js`) has been removed; it's in
git history. Its UI palette lives on in `app/src/app.css`.

Build order: DESIGN.md section 6, "Order, revised after the first test between two homes".

## Branches, testing and releases (as in FT Assistant)

- **`master` = released code** (what GitHub shows; every release is tagged on it).
  **`next` = development**: all work lands there.
- **Changes go out as release candidates first** (DESIGN.md 16.37): the one Eris Test app
  rolls with every candidate (X.Y.Z-rc.N) against the test server, which is up only while
  candidates are waiting; the main Eris app is the stable track, moved only by promoting a
  candidate (`tools/release.sh X.Y.Z-rc.N --publish`, then `X.Y.Z --publish` to promote;
  releases upload only what changed, and apps update by their code only: DESIGN.md 16.38;
  `tools/test-server.sh` for the test server). The old local dev server and tools/dev.sh
  were removed on 2026-12-15.
- **Changes reach the user only as releases, through the app's updater**, never by copying
  files into their install: bring README.md (the user manual) up to date with every
  user-visible change, then `tools/release.sh VERSION --publish` from `next` (it merges `next`
  into `master`, publishes from `master`, and brings `next` level again). Only with the user's
  go-ahead.

## Key points

- Eris replaces Discord; it is never run alongside it.
- Anonymity and zero-persistence are no longer goals. The server stores history and files
  with host-set retention.
- The interface (app/src) talks to the PC only through app/src/lib/bridge.js, so a web
  version can supply its own later (DESIGN.md 17). The earlier loopback browser client
  was removed on 2026-12-09 (DESIGN.md 16.32); the web client is to be built anew.
- Phase 0 (the streaming latency prototype) comes before anything else is built.
- Related project: `~/repos/ft party play` (Selkies-based remote play). Its auto-quality
  method, network test tools and controller permission model carry over.
