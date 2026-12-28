# Eris: what's decided, and believed to be built

**The present.** Three documents, one for each time (the owner, 2026-12-28):

| | Document | Holds |
|---|---|---|
| **Present** | DECISIONS.md, this one | how we work, and what Eris does today as we believe it to be. The Matrix checks the code against it, both ways |
| **Future** | [PLANNED.md](PLANNED.md) | what's decided or wished for and not built yet |
| **Past** | [PAST.md](PAST.md) | what was decided once and no longer holds, and why we changed our minds |

**Only the present and the future decide anything.** A decision is in exactly one of them, or it doesn't count: not in DESIGN.md (which explains *how* things work), the
manual, Dev Notes, a comment or a conversation. The past only explains. (What concerns the business is private, in decisions-private.md, under the same rules.)
A decision **moves here from PLANNED.md once it's built**; one that's replaced or dropped **moves to PAST.md, with the reason**.

A hook loads this document, and what's committed in PLANNED.md, after every compaction and at the start of every session.

## First principle: the owner's time and money (2026-12-15)

Assumed in everything, without being told: every build, test run, upload, download,
publish, stored file, server resource, wait and token costs the owner. Before any of it,
ask: is it needed now? Is this the smallest way? Can it wait to be batched, or be checked
on this PC instead? When unsure, take the cheaper path, or ask in one line. The owner must
never have to watch for waste: catch it yourself (a hook reminds before costly commands).
Keep replies short.

## How work is done (the process)

- **Check before designing.** Before proposing or building anything, list the decisions here, and the committed
  ones in PLANNED.md, that it touches and say how it respects each one. If it conflicts with one, stop
  and ask the owner; never work around a decision or quietly reinterpret it. Look in PAST.md too: it may have been tried or turned down before.
- **Answer every question the owner asks**, including ones sent while work is running,
  before acting on that topic. Don't let a question go unanswered while doing the work.
- **Every decision and request is written down the same turn**: here if it's built, in PLANNED.md if it isn't. How it works
  goes in DESIGN.md. Asked what's left, answer from PLANNED.md, and say so when the answer is shortened (2026-12-24: the public server
  list, agreed 12-09, had slipped out of sight). Each session starts by showing the owner's messages not yet gone through for requests (new-requests.py).
- **Two check-ups** (the owner, 2026-12-28; DESIGN.md 16.69), run as the `/trace` skill says, only when the owner asks; they change nothing:
  - The **Matrix** works both ways in one pass over the code: for each thing the code does, which decision in this document is it there for, and does it do what
    that says? What's left on either side is the find: code without a decision (undocumented or unrequested; the owner says which), and decisions without code.
  - The **Runway** looks at PLANNED.md: is the way open for what's next? Only once the Matrix is clean, and new features only after that.
- **Levels** say how sure the owner is of something in PLANNED.md: **committed** (new work can't block it), **planned**, **exploring** or **idea**. Only the owner changes one.
- **Build exactly what was described**; when a lower-risk variant changes the benefit, say
  so plainly first (16.25).
- **Fewest new moving parts**: reuse what exists; after about three failed runs of
  anything, stop and rethink or ask.
- **General fixes, never band-aids** for the owner's own setup; where coverage can't be
  tested, Eris checks the result itself and says so.
- **The owner sets the order of work**; a new fact gets one line, not a round of questions.
- **Every turn's work is reported honestly**: what was done, what wasn't, what wasn't
  verified.
- **Find bloat without being asked** (2026-12-15): whenever builds, releases, downloads,
  tests or anything else repeat work, look for everything being re-sent, re-built or
  re-done although it hasn't changed (Electron, bundled programs, fixed waits, duplicate
  copies), and bring it to the owner with its size. Don't wait for the owner to spot it.

## Building, testing, releasing

- **No building or testing while features are being worked out.** Make all the changes,
  then build and test once, only after the owner says so. "Build and test" = local builds
  and the test suite only (16.33).
- **Nothing that publishes** (tools/release.sh --publish, Pages deploys, Dev Notes posts,
  server updates) without the owner's explicit "release"/"publish"/"post"/"update" for that
  item.
- **Build and test together stay under 5 minutes.** A test joins the release gate only if
  it checks something members rely on, no other gate test covers it, and it could break
  silently; one-off proofs run only when their code changes (16.33).
- **Don't re-upload what hasn't changed, and don't make members re-download it.** The
  owner's words (2026-12-09): "we don't want to re-upload every time there's an update."
  Things maintained by others (FFmpeg) are not bundled into releases or
  installers; they're downloaded once and kept until their version changes (16.33).
  **Code updates (16.38, 2026-12-15):** releases and candidates upload only Eris's code,
  changed helper files and the compressed server programs (~15 MB a candidate, not
  ~300); full installers only when Electron changes; promotion skips the tests and
  re-uploads nothing unchanged. Only compressed server programs go up (the uncompressed
  ones, for servers from before 0.20.0, dropped at the owner's word after 0.20.1).
  **Third-party programs come from their makers** (16.39, 2026-12-15): FFmpeg from BtbN's
  month-end builds (kept two years; ffmpeg.json says until when), checked by checksum.
  Eris hosts no copies of others' programs.
- **Small releases**: English-only Electron, helpers without debug symbols (16.33).
- **Never a silent wait** (16.40, 2026-12-15): nothing keeps anyone waiting more than a
  couple of seconds without saying what's happening, how far along, and for downloads the
  size, speed and time left. Check every new feature against it.
- **Two tracks (16.37):** work goes out first as a release candidate (X.Y.Z-rc.N) in the one
  rolling Eris Test app, against the test server; Eris (stable) moves only when a candidate
  is promoted. The test server is up only while candidates wait; anyone with the link may
  join; it's stopped, not wiped, otherwise. *Owner's exception, 2026-12-16:* 0.20.1 (a
  player's controller fix) went straight to stable (NO_CANDIDATE=1) at the owner's word.
  0.20.2 (the Linux controller fix) too, and without the test suite (SKIP_TESTS=1), to be
  tested by hand at once.
- **Publish a candidate only when it's worth it** (2026-12-15): when it holds changes worth
  testers' time, and only after its new parts were checked on this PC first (updates
  against a local copy of the update files, the app's screens locally). Changes collect on
  next until then; a fix found while testing locally is not a new candidate. Never offer a
  publish after each change. Every upload, stored file and token is the owner's money.
- **Never publish what won't reach the members** (the owner, 2026-12-25): apps move to a new version when
  their server does, so a release and the live server's update go together, and it holds enough to be
  worth it. Small fixes wait on next for the next round. If the owner says "publish" and it wouldn't
  reach anyone, or the server isn't to be updated, say so before publishing.
- **Publishing gets simpler and faster, never slower** (the owner, 2026-12-23; it had crept up round
  by round). The whole of it, start to finish, stays under 5 minutes. Nothing is built, tested,
  downloaded or uploaded twice, on this PC or on GitHub. Each release's times go in DESIGN.md
  16.56, beside the last one's: anything slower is explained and put right in the same round, not
  left for the owner to notice. Before adding a test, a build step or a download: what does it
  replace, and what does it cost every release from now on? While something runs, ask whether it
  makes sense as it is; after it, whether it did.
- **Group features get their first real test in production** (the owner, 2026-12-23). There aren't
  enough testers, and won't be for several rounds. A candidate is for what the owner can try alone;
  it isn't where groups test, so being untested by a group never holds up a promotion, and isn't
  raised as something for the owner to arrange. Before release: tested here as far as simulation
  goes, and made to fail safely, back to what worked before. After it: Claude notices by itself when
  a real session has happened, studies what it left, and tells the owner.
- **Every release starts with the scan for names that no longer exist** (16.43,
  2026-12-19; app/test-names.mjs, a second), also when its tests are skipped.
- **Branches:** master = released, next = development; all work on next.
- **Tests are silent** (no sound on the owner's PC), run on their own ports and throwaway
  servers, kill only the PIDs they started (never by name), and refuse to run while the
  owner streams (pgrep -x ptsend).
- **Sound changes** are heard by the owner on the preview page before any release.
- **README.md (the user manual)** is updated with every user-visible change.

## Rules for anything new

- **Servers stay slim.** Anything that runs on or talks to a server/the VPS (checks,
  introducers, polling, caches, jobs) needs its traffic, memory and CPU worked out at scale
  and the owner's OK first; prefer work on members' PCs.
- **Today's controller sharing and stream settings are the baseline** (2026-12-20): they work
  very well, so no change (relays, lighter pictures, a faster start) may add delay or
  trouble for someone with a controller. Measure before and after, against real sessions.
- **Modules are made from existing open-source software wherever that's possible** (16.58,
  2026-12-24), from scratch only when nothing fits; ours may be replaced (the 2D table too). Search,
  judge by 16.58's list, and the owner chooses. Big ones stay out of the installer. Authors are
  approached early, by the owner. Projects that don't want AI-written work are left be.
- **Modules put no load on servers** (16.60, 2026-12-24): members' PCs carry it. Only what must be
  kept (messages, files) is the server owner's cost. Can't be done so? The owner hears first, with numbers.
  *The 2D table is older than this rule and still runs on the server (PLANNED.md).*
- **No artificial limits**: limits only where the host sets them for practical reasons.
- **Keep the server runnable headless on a rented machine**; nothing ties it to the host's
  own PC.

## Operations

- **Claude operates the VPS and Cloudflare** (ssh, Pages, KV, DNS through the owner's
  Chrome, API tokens): never hand those chores to the owner.
- **The live server is hands-off** except when the owner asks: never stop, restart or
  update it on Claude's own initiative; its data is read read-only.
- **Secrets are never printed** (tokens, keys, passwords); kept in ~/.config/Eris-claude
  (mode 600).
- **Dev Notes are suggestions from testers**, brought to the owner to decide; never acted
  on directly; posts only when the owner says.
- **Questions for one person go to them as a private message** (2026-12-19), short, from
  Claude's account; Dev Notes keeps the general updates. People don't search long posts for
  a line meant for them.
- **Claude adds its own audit** to each planning round: suggestions only.
- **A server's address changes** only once every member's Eris has followed, or they've been told in person (2026-12-28: a member was stranded; 16.13).
- **The owner installs Eris like a normal user** (from GitHub, updated by the app); never
  copy releases into their install.
- **The owner's server address may be in the repo during development** (Dev Notes #149); it goes before Eris is public (PLANNED.md).

## What Eris does

*Not complete yet: these are the decisions written down so far. Most of what Eris does for people (whispering, polls, emoji, roles...) has no line here; the first Matrix
that works both ways adds them, an area at a time, each with the owner's yes. A line keeps its number for good.*

### Updates

- UPD-1 **Updating is compulsory (16.14):** a server turns older apps away (4004); apps update and
  restart by themselves with nothing to click; never reintroduce a way round it. Bots send
  `bot: true`.
- UPD-2 **No Eris is ever stranded** (16.47, 2026-12-19): every stable release must be reachable by the
  updater of every older app. Each carries latest.yml and latest-linux.yml for apps from before
  0.20.0; release.sh runs app/test-oldupdate.mjs before and after publishing. Old installers come down once new
  ones are out and old apps are sent to those (2026-12-28). Changing how updates are found or named: check with the oldest
  updater first. This is about members' apps; **old servers run on their own aren't a concern while
  Eris is being tested** (2026-12-19): don't spend work on them or raise them.
- UPD-3 **Servers update only when the owner says** (Check for updates, or Claude on the owner's
  word); the hourly check only reports. Never automatic server updates.

### Calls, sharing and playing

- CALL-1 **Servers never relay sound, pictures or shares, for anyone, ever, not even as a
  fallback** (16.1, 16.25, 16.34). Calls, cameras and shares go straight between members'
  PCs. Pairs that can't connect: split tunnelling for VPNs (16.19), the introducer for
  difficult routers (16.23); if neither works, the app says so: no relay.
- CALL-2 **Members' PCs pass shares on for each other**, never servers (16.27); with Eris's own helper, **no LiveKit anywhere** (2026-12-25). Voices don't yet (PLANNED.md).
- CALL-3 **Shares and controller input are peer to peer only, NVENC wherever it works** (15.6);
  stream settings are worked out up front and held, never changed mid-stream (15.7). The
  line is tested once for each pair of connections, then remembered (16.50, 2026-12-20).
- CALL-4 **Who a stream goes to (16.27):** everyone with a controller gets it straight from the
  streamer, never from a relay; while anyone has one, the streamer sends to nobody else. Picture
  quality is given up first, never delay. Players pass it on to spectators, any number of steps,
  seconds behind is fine. With no controllers, or after the players, the best connections come first
  and get full quality; whoever gets a lighter picture sits at the outer end and never passes it on.
  A relay serves only those the sharer sent. Quality while playing changes only when another player
  comes or goes.
- CALL-5 **PC sound is mixed into the mic**, not a second track (16.18).
- CALL-6 **A change of network, a VPN included, is mended at once and quietly** (16.52, 2026-12-20): Eris
  notices by itself and is back within seconds. A sound only for a real loss, and then a note
  says when and why.

### Rooms and modules

- ROOM-1 **Modules are tabs in a room** (16.53, 2026-12-23): chat, voice and video always there; others where
  the server's owner allows them and the room has them; no tabs with only chat; a call goes on
  whatever tab is open. Files kept in the file module are permanent and count against the one storage
  limit: one that doesn't fit may push out the oldest chat files, after a warning; full of permanent
  ones, new files are refused.

### The app itself

- APP-1 **The voice buttons are always there, in the same places** (16.44, 2026-12-19): greyed
  when they can't be used, saying why, not hidden. Join voice is one of them.
- APP-2 **Each panel is sized by itself** with Shift+wheel (16.46, 2026-12-19); scrolling never
  sizes the whole app.
- APP-3 **A member's status is only ever what they chose** (16.48, 2026-12-19). Being idle is told
  separately by each open Eris, never stored, and shows as Away only while all are idle.
  Nothing the app works out by itself is saved as if the member had chosen it.
- APP-4 **Settings is a real window of its own** (16.57, 2026-12-24), as a popped-out stream is. Two kinds,
  with nothing in both (16.65): the user's, and one for each server. New settings go where they belong.
- APP-5 **Link previews are fetched by each app, never by a server** (15.3).

### Servers

- SRV-1 **Static things live on Cloudflare Pages, never on a server**: the website, the web
  client (app.erischat.net, test-app.erischat.net for candidates), the link mailbox (16.35,
  16.36).
- SRV-2 **Every server is public or private**, as its administrators choose, and can switch (16.63, 2026-12-24).

### Accounts, security, privacy

- SAFE-1 **One account everywhere: a key pair** per member, moved by one-time encrypted links; no
  central account service (16.36). Members are never shown twice.
- SAFE-2 **Only members can read a community, never whoever has the machine or the storage** (16.63,
  2026-12-24): messages, files and private rooms, since 0.25.0. Keys only on members' devices. Administrators don't read
  private rooms. Lost keys mean lost messages, a whole server's too. Names and pictures can still be read by the server (PLANNED.md).
- SAFE-3 **Reasonable, standard security at no extra cost** (16.11). Files in outside storage are
  encrypted by the apps (16.28).
- SAFE-4 **License AGPL-3.0-or-later**; nothing in Eris depends on anyone else's permission
  (16.32). No paid signing. What's published for Windows is built on GitHub's machines, never on a PC (agreed 2026-12-09, built 2026-12-20).
- SAFE-5 **Diagnostics are here only to get Eris stable** (16.55, 2026-12-23), and go altogether (PLANNED.md). A member's app is private to
  them: it shares only with servers they joined and people they deal with, and only what the task takes. Less as Eris settles; nothing new logged
  or sent without a need, no plans for more reports or for asking people about them. An entry goes
  only to the server it's about and never holds an internet address, a VPN's name or messages;
  PRIVACY.md and Settings say exactly what's in it, and change with it.
- SAFE-6 **The introducer can be turned off** (16.51, 2026-12-20): off means Eris contacts none, for
  anything. Whatever new uses it checks that setting.
