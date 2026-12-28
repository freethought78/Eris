# Eris: standing decisions

The owner's decisions that everything else has to respect, one line each, with where the
reasoning lives (DESIGN.md sections). DESIGN.md is the full record; this is the short list
that must be read **in full after every compaction and at the start of every session**
(a hook loads it), and checked **before** any change is designed.

## First principle: the owner's time and money (2026-12-15)

Assumed in everything, without being told: every build, test run, upload, download,
publish, stored file, server resource, wait and token costs the owner. Before any of it,
ask: is it needed now? Is this the smallest way? Can it wait to be batched, or be checked
on this PC instead? When unsure, take the cheaper path, or ask in one line. The owner must
never have to watch for waste: catch it yourself (a hook reminds before costly commands).
Keep replies short.

## How work is done (the process)

- **Check before designing.** Before proposing or building anything, list the decisions
  below that it touches and say how it respects each one. If it conflicts with one, stop
  and ask the owner; never work around a decision or quietly reinterpret it.
- **Answer every question the owner asks**, including ones sent while work is running,
  before acting on that topic. Don't let a question go unanswered while doing the work.
- **New decisions go here the same turn** they're made (plus DESIGN.md 16 and its change
  log 16.9). A decision that changes an earlier one replaces its line here, dated.
- **Everything asked for has a row in DESIGN.md 16.64** the day it's asked for, until it's released
  or dropped (2026-12-24: the public server list, agreed 12-09, had slipped out of sight). Asked what's
  left, answer from that list, and say so when the answer is shortened. Each session starts by showing
  the owner's messages not yet gone through for requests (new-requests.py).
- **The names for check-ups** (16.69, the owner, 2026-12-25): the **Matrix** (do our decisions hold in the
  code?), **Orphans** (the Matrix the other way round: every working piece of code paired with a decision; one
  with none is either undocumented or unrequested, and the owner says which) and the
  **Runway** (is the way open for what's asked for?). All three together: a **full trace**. Run them as the
  `/trace` skill says, only when the owner asks; they change nothing. **Both check against this one list**
  (the owner, 2026-12-25): a decision made anywhere else (a conversation, Dev Notes, DESIGN.md) counts once it's in here. **In this order of importance**: the
  Matrix, then Orphans, both kept clean at all times; then the Runway.
  Each request in 16.64 has a level, how sure the owner is of it: **committed** (new work can't block it),
  **planned**, **exploring** or **idea**. Only the owner changes a level.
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

## Updates

- **Updating is compulsory (16.14):** a server turns older apps away (4004); apps update and
  restart by themselves with nothing to click; never reintroduce a way round it. Bots send
  `bot: true`.
- **No Eris is ever stranded** (16.47, 2026-12-19): every stable release must be reachable by the
  updater of every older app. Each carries latest.yml and latest-linux.yml for apps from before
  0.20.0; release.sh runs app/test-oldupdate.mjs before and after publishing. Old installers come down once new
  ones are out and old apps are sent to those (2026-12-28). Changing how updates are found or named: check with the oldest
  updater first. This is about members' apps; **old servers run on their own aren't a concern while
  Eris is being tested** (2026-12-19): don't spend work on them or raise them.
- **Servers update only when the owner says** (Check for updates, or Claude on the owner's
  word); the hourly check only reports. Never automatic server updates.
- **The owner installs Eris like a normal user** (from GitHub, updated by the app); never
  copy releases into their install.

## Servers, the VPS and media

- **Servers never relay sound, pictures or shares, for anyone, ever, not even as a
  fallback** (16.1, 16.25, 16.34). Calls, cameras and shares go straight between members'
  PCs. Pairs that can't connect: split tunnelling for VPNs (16.19), the introducer for
  difficult routers (16.23); if neither works, the app says so: no relay.
- **Members' PCs will relay for each other** in big calls, spread evenly with spares
  (16.27); servers never do. With Eris's own helper; **no LiveKit anywhere** (2026-12-25).
- **Servers stay slim.** Anything that runs on or talks to a server/the VPS (checks,
  introducers, polling, caches, jobs) needs its traffic, memory and CPU worked out at scale
  and the owner's OK first; prefer work on members' PCs.
- **Static things live on Cloudflare Pages, never on a server**: the website, the web
  client (app.erischat.net, test-app.erischat.net for candidates), the link mailbox (16.35,
  16.36).
- **Messages between people on different servers go through home servers, like email**
  (16.26, 2026-12-20; to go ahead, 2026-12-28): servers whose owners choose to offer it. What waits
  there goes to the person as soon as they're there, and leaves the server. Nothing of the owner's
  (machines, introducer, storage, Cloudflare) carries or keeps them for people who aren't
  members of the owner's own server. Not built until the details (16.70) are settled and the owner says so.
- **Link previews are fetched by each app, never by a server** (15.3).
- **Shares and controller input are peer to peer only, NVENC wherever it works** (15.6);
  stream settings are worked out up front and held, never changed mid-stream (15.7). The
  line is tested once for each pair of connections, then remembered (16.50, 2026-12-20).
- **Today's controller sharing and stream settings are the baseline** (2026-12-20): they work
  very well, so no change (relays, lighter pictures, a faster start) may add delay or
  trouble for someone with a controller. Measure before and after, against real sessions.
- **Who a stream goes to (16.27, built, in 0.24.0):** everyone with a controller gets it straight from the
  streamer, never from a relay; while anyone has one, the streamer sends to nobody else. Picture
  quality is given up first, never delay. Players pass it on to spectators, any number of steps,
  seconds behind is fine. With no controllers, or after the players, the best connections come first
  and get full quality; whoever gets a lighter picture sits at the outer end and never passes it on.
  A relay serves only those the sharer sent. Quality while playing changes only when another player
  comes or goes. Lighter layers: built only if real groups wait.
- **PC sound is mixed into the mic**, not a second track (16.18).
- **Keep the server runnable headless on a rented machine**; nothing ties it to the host's
  own PC.
- **The voice buttons are always there, in the same places** (16.44, 2026-12-19): greyed
  when they can't be used, saying why, not hidden. Join voice is one of them.
- **Each panel is sized by itself** with Shift+wheel (16.46, 2026-12-19); scrolling never
  sizes the whole app.
- **A member's status is only ever what they chose** (16.48, 2026-12-19). Being idle is told
  separately by each open Eris, never stored, and shows as Away only while all are idle.
  Nothing the app works out by itself is saved as if the member had chosen it.
- **A change of network, a VPN included, is mended at once and quietly** (16.52, 2026-12-20): Eris
  notices by itself and is back within seconds. A sound only for a real loss, and then a note
  says when and why.
- **Modules are tabs in a room** (16.53, 2026-12-23): chat, voice and video always there; others where
  the server's owner allows them and the room has them; no tabs with only chat; a call goes on
  whatever tab is open. Files kept in the file module are permanent and count against the one storage
  limit: one that doesn't fit may push out the oldest chat files, after a warning; full of permanent
  ones, new files are refused.
- **Modules are made from existing open-source software wherever that's possible** (16.58,
  2026-12-24), from scratch only when nothing fits; ours may be replaced (the 2D table too). Search,
  judge by 16.58's list, and the owner chooses. Big ones stay out of the installer. Authors are
  approached early, by the owner. Projects that don't want AI-written work are left be.
- **Modules put no load on servers** (16.60, 2026-12-24): members' PCs carry it. Only what must be
  kept (messages, files) is the server owner's cost. Can't be done so? The owner hears first, with numbers.
- **What modules share is encrypted on everyone's PC, and never opened unseen** (16.61, 2026-12-24): a
  module either lets people look at each other's hidden things, telling everyone, or not at all.
- **Settings is a real window of its own** (16.57, 2026-12-24), as a popped-out stream is. Two kinds,
  with nothing in both (16.65): the user's, and one for each server. New settings go where they belong.
- **No artificial limits**: limits only where the host sets them for practical reasons.

## Accounts, security, privacy

- **One account everywhere: a key pair** per member, no central account service (16.36). Members are
  never shown twice. **Everyone has a password** (16.70, 2026-12-28; not built): name and password is the
  ordinary way in, one for each server or a saved default; one-time links are the extra. Administrators may let someone back in.
- **Only members can read a community, never whoever has the machine or the storage** (16.63,
  2026-12-24; messages, files and private rooms in 0.25.0, names and pictures to come): keys
  only on members' devices. Administrators don't read
  private rooms. Lost keys and password mean lost messages, a whole server's too. Administrators choose public or private, and can switch.
- **Every server is to be one of two kinds** (16.66, 2026-12-24; not built): privacy first (all fades, in
  members' apps too) or kept for good (archive on members' PCs). Shown before joining.
- **Reasonable, standard security at no extra cost** (16.11). Files in outside storage are
  encrypted by the apps (16.28).
- **License AGPL-3.0-or-later**; nothing in Eris depends on anyone else's permission
  (16.32). Free code signing through SignPath (no paid signing). What's published for Windows
  is built on GitHub's machines, never on a PC (agreed 2026-12-09, built 2026-12-20).
  SignPath is asked only once Eris meets all its conditions (2026-12-20).
- **Diagnostics are phased out altogether** (16.55, 2026-12-23): they're here only to get Eris stable.
  The finished Eris sends no reports or usage data of any kind, not even by asking; the code for it
  is taken out. A member's app is private to them: it shares only with servers they joined and people
  they deal with, and only what the task takes. Until then: less as Eris settles, nothing new logged
  or sent without a need, no plans for more reports or for asking people about them. An entry goes
  only to the server it's about and never holds an internet address, a VPN's name or messages;
  PRIVACY.md and Settings say exactly what's in it, and change with it.
- **The introducer can be turned off** (16.51, 2026-12-20): off means Eris contacts none, for
  anything. Whatever new uses it checks that setting.
- **The owner's server address may be in the repo during development** (Dev Notes #149);
  scrub it from the repo and history when Eris goes public.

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

## Order of work (2026-12-07)

Infrastructure first (domain, outside storage: done; cross-server DMs 16.26; call hubs 16.27: shares
done, voices not). 0.26.0 is out. **Next, being settled:** home servers, devices in step, passwords (16.70).
Also ready: locking names and pictures (16.63), the public server list, the whiteboard (16.60).
All: 16.64. Werewolf/Mafia (12.9) later, phone apps (17) much later.

## What Eris will do: decided, not built yet

(The owner, 2026-12-28; how each works: DESIGN.md 16.70. The first lines of the one list's third part, 16.69.)

- **Waiting messages:** a home server holds one locked copy for each person, until all their devices have it, 30 days
  at most, 20 MB for each person; its owner sets both limits. Out of time or room, the sender's Eris keeps the message, says
  it wasn't delivered and tries again.
- **Files never wait on a home server:** they go straight between the two PCs when both are on; only a small version of a
  picture waits.
- **Several devices on one account stay in step:** through the waiting messages, and straight from one to the other
  after a longer absence or when a new one is added. History is kept on people's own devices, never on a server for it.
- **Private conversations stay on people's devices** until deleted, or for a time both choose.
- **Passwords:** each server has its own, or the same one everywhere. A default can be saved, so a new server asks nothing.
  No password opens a server it wasn't set for. Eris remembers it if the person wants. Weak ones are refused; the password as
  typed never goes to a server.
- **Lost every device:** the person gets back in, and to their messages, with their password. Nobody else can read or recover them.
- **Letting someone back in:** an administrator can give a member's account on that server to their new key; everybody
  sees it was done; old private conversations don't come back.
- **Hiding someone's profile picture** for yourself, one person at a time, for good: it isn't loaded, and they aren't told.
- **A server's address changes** only once every member's Eris has followed, or they've been told in person.
