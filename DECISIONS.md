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

A hook loads the first part (how we work), the ★ lines of the second (what Eris does), and what's committed in PLANNED.md, after every compaction and at the start of every session.
**Read an area's other lines before touching it.**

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

*The features Eris has, counted as asked for because it has them (the owner, 2026-12-28), until the owner says otherwise. In brackets, where one is known: when the owner decided it, the Dev Notes post it came
from (#), or the section of DESIGN.md with the how; nothing in brackets means it was never written down who asked. What clearly doesn't belong, or is out of date, isn't here but in PLANNED.md, to be taken out.
A line keeps its number for good. ★: everything new has to respect it; the hook loads those, and the rest is read when an area is touched.*

### Updates

- UPD-1 ★ **Updating is compulsory (16.14):** a server turns older apps away (4004); apps update and
  restart by themselves with nothing to click; never reintroduce a way round it. Bots send
  `bot: true`.
- UPD-2 ★ **No Eris is ever stranded** (16.47, 2026-12-19): every stable release must be reachable by the
  updater of every older app. Each carries latest.yml and latest-linux.yml for apps from before
  0.20.0; release.sh runs app/test-oldupdate.mjs before and after publishing. Old installers come down once new
  ones are out and old apps are sent to those (2026-12-28). Changing how updates are found or named: check with the oldest
  updater first. This is about members' apps; **old servers run on their own aren't a concern while
  Eris is being tested** (2026-12-19): don't spend work on them or raise them.
- UPD-3 ★ **Servers update only when the owner says** (Check for updates, or Claude on the owner's
  word); the hourly check only reports. Never automatic server updates.
- UPD-4 **Updates are small and safe:** only Eris's own code comes down, and a version that won't start gives way to the last one that did (12-09;
  16.38).
- UPD-5 ★ **Eris updates when a server it joins is newer,** or when someone presses *Check for updates*. That works, and isn't to be changed (12-28).

### Chat

- CHAT-1 **Writing:** Enter sends, Shift+Enter starts a new line, Up edits your last message (11-30). Up to 4,000 characters. What you haven't sent,
  files too, stays with its room (#201). You see who's typing.
- CHAT-2 **Formatting as on Discord:** bold, italic, underline, struck, code, quotes, spoilers (11-30).
- CHAT-3 **Files:** by button, by dragging in or by pasting, up to 10 in a message; they wait above the box until you send. Pictures show, sound and
  video play in the chat (over 40 MB after a click), anything else has *Save*.
- CHAT-4 **You edit and delete your own messages;** those who manage messages delete anyone's.
- CHAT-5 **Replies** show what they answer, and jump to it. **Reactions** with any emoji.
- CHAT-6 **@mentions** by typing @ and a name: highlighted, a red count, a desktop notification. @everyone for those allowed.
- CHAT-7 **A room opens at its newest message,** with a *New* line above what came since you last looked; scrolled up, *Newest* takes you back down
  (11-30).
- CHAT-8 **Unread rooms have a dot.** Each room can be set to every message, only mentions, or nothing (11-30).
- CHAT-9 **Direct messages** are for the two people in them and nobody else, the owner included. One can be closed, and comes back when somebody
  writes.
- CHAT-10 **Whisper:** a private message that makes a soft sound for whoever gets it.
- CHAT-11 **Emoji:** all of them with search, and by typing : and two letters (11-30). Anyone can add the server's own, moving ones too; whoever added
  one, or manages emoji, removes it.
- CHAT-12 **Your own emoji** go with you to every server (11-30).
- CHAT-13 **Polls:** 2 to 10 answers, one choice or several; whoever made it can end it (11-30). It can hide its results until it ends (12-06).
- CHAT-14 **Pins, search** (words, from, before, after, on), **links to a message, and a topic for each room** (11-30).
- CHAT-15 **Links:** a YouTube link shows its title and plays in the chat (#228); others show a preview, which can be switched off, or left out by
  putting the link in angle brackets (11-30). A server's join link offers to add that server.
- CHAT-16 **Right-click does what it does elsewhere:** copy, paste, spelling suggestions; on a message, a room, a person or a server, what can be done
  with it.
- CHAT-17 **Eris speaks up in two ways only** (#188): passing news is a small line in the corner; what needs an answer, or that you may come back to,
  goes to *@Eris*, a conversation of the app's own, kept on your PC, apart for each server (#250).

### Rooms and modules

- ROOM-1 ★ **Modules are tabs in a room** (16.53, 2026-12-23): chat, voice and video always there; others where
  the server's owner allows them and the room has them; no tabs with only chat; a call goes on
  whatever tab is open. Files kept in the file module are permanent and count against the one storage
  limit: one that doesn't fit may push out the oldest chat files, after a warning; full of permanent
  ones, new files are refused.
- ROOM-2 **Everything happens in rooms,** as in TeamSpeak: each has its own chat, voice and cameras (4.3).
- ROOM-3 **Anyone may add a room,** unless a role says otherwise; it's theirs to change. Rooms made by members disappear a minute after everybody has
  left; those who manage rooms choose that for each. Whoever runs a
  room can change it without that changing.
- ROOM-4 **Private rooms** open with a password, given once, or to people picked from a list, who alone see that it's there. A new password locks
  everybody out until they give it. **Only whoever made a private room says who's in it,** and its password; others who may change rooms can change the rest (12-29).
  Out of the room is out of its call.
- ROOM-5 **Each room can have permissions of its own,** for everyone or a role: allow, deny, or as the server has it; hiding the room too.
- ROOM-6 **A call can take turns** (#60): people raise their hand, only the first in line speaks and passes on; whoever runs the room can always speak
  and moves the line along. Kept by the apps.
- ROOM-7 **A room can let members play their PC's sound into its call** (#220); off unless its owner allows it. The server's owner
  always may (12-05).
- ROOM-8 **A server keeps at least one room that's open to everybody** (12-29).
- ROOM-9 **Administrators see that a private room exists and can delete it,** not read it (12-24; 16.63). Only they, not everybody who manages rooms (12-29).
- ROOM-10 **In a room's own permissions** a role's ✓ wins over another role's ✕, and both over everyone's; administrators aren't touched by them. The room's
  owner and those who manage rooms set them, and can't allow what they can't do themselves (11-29). A room is never hidden from who made it (12-29).
- ROOM-11 **The list** shows the rooms, private ones under a heading of their own, then direct messages; under a room for picked people, who's allowed in, grey while
  they aren't in its call.
- ROOM-12 **A private room can be opened to everyone, and made private again.** What was said in private stays closed to those who weren't in it.
- ROOM-13 **When a private room's maker goes,** whoever has been in it longest runs it. An open room's goes to those who manage rooms.
- ROOM-14 **A room's number is never used again** (12-29), nor is anything that hung on it.

### Files that stay

- FILE-1 **A room can keep files in folders,** in a tab of its own (12-23; 16.53): add, open, rename, move, delete. You change what you added; those
  who manage files, everything.
- FILE-2 **A folder can be for some roles only,** to see or to add to; folders in it follow it. Kept by the server, not by a key. When its role is
  deleted, only those who manage files see it, until one of them says whom it's for (12-28).
- FILE-3 **Deleting a room deletes the files it keeps too,** and whoever deletes it is shown every one of them first and has to agree (12-28). For a
  private room they aren't in: how many and how big. A room that disappears by itself can't keep files.
- FILE-4 **Who may:** *Add to Files* and *Manage Files* are permissions, for the server and for each room. Everyone may add when the module is first
  put on, until the owner says otherwise.
- FILE-5 **The list shows** how big each file is, who added it and when, by name, newest or biggest, and how much of the server's storage is kept.
  Pictures, sound and video open there; anything else is saved.
- FILE-6 **Two of the same name** in a folder: the second gets a number.
- FILE-7 **What someone added stays** when they leave the server or are removed.

### Calls: voice and cameras

- CALL-1 ★ **Servers never relay sound, pictures or shares, for anyone, ever, not even as a
  fallback** (16.1, 16.25, 16.34). Calls, cameras and shares go straight between members'
  PCs. Pairs that can't connect: split tunnelling for VPNs (16.19), the introducer for
  difficult routers (16.23); if neither works, the app says so: no relay.
- CALL-2 ★ **Members' PCs pass shares on for each other**, never servers (16.27); with Eris's own helper, **no LiveKit anywhere** (2026-12-25). Voices don't yet (PLANNED.md).
- CALL-3 ★ **Shares and controller input are peer to peer only, NVENC wherever it works** (15.6);
  stream settings are worked out up front and held, never changed mid-stream (15.7). The
  line is tested once for each pair of connections, then remembered (16.50, 2026-12-20).
- CALL-4 ★ **Who a stream goes to (16.27):** everyone with a controller gets it straight from the
  streamer, never from a relay; while anyone has one, the streamer sends to nobody else. Picture
  quality is given up first, never delay. Players pass it on to spectators, any number of steps,
  seconds behind is fine. With no controllers, or after the players, the best connections come first
  and get full quality; whoever gets a lighter picture sits at the outer end and never passes it on.
  A relay serves only those the sharer sent. Quality while playing changes only when another player
  comes or goes.
- CALL-5 ★ **PC sound is mixed into the mic**, not a second track (16.18).
- CALL-6 ★ **A change of network, a VPN included, is mended at once and quietly** (16.52, 2026-12-20): Eris
  notices by itself and is back within seconds. A sound only for a real loss, and then a note
  says when and why.
- CALL-7 **You join a call on purpose:** the phone button or a double-click on the room. One call at a time; you can read other rooms meanwhile. Under
  each room you see who's in its call, ringed green while they speak.
- CALL-8 **Mute and deafen,** also before joining.
- CALL-9 **Calling someone** opens a private room for the two of you; they hear their ringtone and accept or decline. A missed call is noted. More
  people can be added.
- CALL-10 **Cameras** go to everyone in the call, sharp for one or two, smaller as more join, so an ordinary upload carries them (12-01; 16.1).
- CALL-11 **The media area is as Discord's** (#189): a tile for everyone, a share as a tile of its own; one alone, full screen, or popped out into its
  own window, cameras too (#249); above the chat or beside it.
- CALL-12 **Noise reduction:** strong (as it comes), standard or off. Then your loudness is evened out while you speak (16.17). Echo cancellation is
  always on. Your voice goes out as one channel (#159).
- CALL-13 **Sending your voice:** when you speak above a line you set, by push-to-talk, or with a key that mutes you (#167); the key held or pressed,
  and working in a game too.
- CALL-14 **You can hear how you sound to others,** recorded or live (#327).
- CALL-15 **Everyone's volume is yours to set,** from silent to 300%. Quiet and loud people are brought closer together, unless you turn that off; a
  limiter stops crackling (12-01, 12-02).
- CALL-16 **Those allowed can move people** to another room's call (#102); nobody goes where they couldn't join themselves.
- CALL-17 **A sound for each kind of event,** each with its own switch (#123), all made by Eris, one volume; a ringtone to choose, or a sound file of
  your own.
- CALL-18 **Private mode:** your PC connects to nobody directly, so nobody learns your internet address; then no calls, cameras or shares either
  (12-01; 16.10).
- CALL-19 **When two people can't reach each other,** the call says so on that person and keeps trying (16.25).

### Sharing a screen

- SHARE-1 **You share a whole screen or one window,** encoded on the graphics card, up to 1440p at 60 a second, with your PC's sound and without the
  call's voices, so nobody hears themselves (#71). Without a graphics card, the processor, up to 1080p.
- SHARE-2 **Only who presses *Watch* gets it,** and you can watch several at once; a new one leaves room for those you already watch.
- SHARE-3 **Your stream's size, bitrate and frame rate** are automatic or by hand, in Settings and by right-click on your own share (#175, #191).
- SHARE-4 **A stream you watch** has its own volume, to 300%, and a mute button (#206, #327). Right-click shows its live figures (#69).
- SHARE-5 **Lost pieces are sent again to those who watch,** never to someone playing, who would have to wait (16.29). Each picture leaves spread out,
  as home uploads drop bursts (16.30).
- SHARE-6 **Passing shares on can be turned off.** It's off on a PC that runs a server; a browser never does it (16.27).

### Playing together

- PLAY-1 **You offer your controller to someone in your call** (#188), while sharing your whole screen (11-30); they accept or decline. You take it
  back from one or from all, and stopping the share ends it.
- PLAY-2 **Up to three players beside you,** each with a controller of their own, which your games see as an Xbox controller. The driver Windows needs
  comes with Eris (#190).
- PLAY-3 **A player's game fills their window,** with no smoothing wait; a bar shows how long their own input takes to come back (#176).
- PLAY-4 **Controllers are read by what their controls are,** whatever the make or mode (16.42).

### The table

- TABLE-1 **A room can have a table** for board, card and tile games: a module, there only where it's added (11-29, #165). It's kept, so a game goes
  on another night. In a tab, over the whole screen, or in its own window (12-23).
- TABLE-2 **The table enforces no game's rules.** The rules panel explains the built-in games, written for Eris (11-29).
- TABLE-3 **Built-in games** (11-29): Go, Reversi, Backgammon, Morris, Mancala; Chinese Checkers, Ludo, Snakes and Ladders; Chess, Shogi, Xiangqi,
  Hnefatafl, Tablut; Four in a Row, Gomoku, Tic-tac-toe, five kinds of draughts; decks for many card games, dominoes, Mahjong, the piecepack.
- TABLE-4 **Seats and turns** (11-29): sit where you like, the table turns to you; turns free or strict; *End my turn*, and a nudge for whoever is
  slow. Whoever runs the table can take a seat away (11-30).
- TABLE-5 **Pieces** land on a board's squares or points, come out of bags, flip, turn, get crowned or marked; dice roll together with their total;
  counters, a score sheet, a chess clock (11-29).
- TABLE-6 **Your hand is yours alone:** the server never sends it to anyone else, and shuffles and rolls itself, so it's fair.
- TABLE-7 **For hidden-role games:** look at a card (the others see that you did), swap two face down, a moderator who sees everything (12-05).
- TABLE-8 **Chips are play money,** never bought or cashed out: a table's own, or a wallet for the whole server that refills as its owner chooses
  (11-29).
- TABLE-9 **Undo and redo** the last 30 moves, whoever made them, also after a restart (11-29).
- TABLE-10 **Game packs** made by players: load one, keep your own, add it to the server's, save a table as one (11-29).
- TABLE-11 **You see everyone's pointer** on the table.

### People and roles

- PEOPLE-1 **Your profile, on each server apart:** name, picture (moving too, cut as you like), About me, banner, the card's colour, and one or two
  colours for your name (11-30).
- PEOPLE-2 **Status:** online, away, busy, do not disturb (no calls, pop-ups or sounds), invisible (still shown in a call you're in), and a line of
  your own (11-30). Ten minutes away from everything shows as Away.
- PEOPLE-3 **The members list** shows who's there; a click gives someone's card, a right-click the same as a menu.
- PEOPLE-4 **Roles, as on Discord** (#81, #82): a name, colour, icon (11-30) and permissions; everyone has the *everyone* role. Nobody gives what they
  don't have; only the owner makes administrators:
  by a role with *Administrator*, or at once with *Make admin*, a shortcut kept on purpose (12-28).
  Nor does anybody give, take or delete a role that allows more than they may do. **Who may remove, ban or invite people is for administrators only** to
  decide, as everybody's Eris trusts them with who gets in (12-29).
  A deleted role is gone everywhere, and no new one ever stands in for it (12-28).
- PEOPLE-5 **Removing** someone lets them come back with the link; **banning** shuts out their internet address, and can be lifted (#127). Only the
  owner removes administrators.
- PEOPLE-6 **One owner,** who can make another member the owner and becomes an administrator (12-25).
- PEOPLE-7 **Leaving a server** takes effect after 7 days, with *Stay* until then; what you wrote stays, marked (left). *Take off my list* only takes
  it off this PC (12-08, 12-25).
- PEOPLE-8 **Members long gone** can be cleared out after 90 days to 2 years: off until the owner turns it on, named a week before, never the owner or
  administrators (12-08, 12-25).
- PEOPLE-9 **Administrators can change someone's picture.**
- PEOPLE-10 **A name takes the colour of the person's highest role,** with that role's icon beside it (11-30), unless they chose colours of their own.
- PEOPLE-11 **On a new server everyone may** write, attach files, react, make rooms, join calls, speak, use the camera, share, and add game packs; on a public
  one also invite. Everything else comes with a role.
- PEOPLE-12 **A change of permissions reaches everybody at once,** people in a call too: a voice that may not speak isn't sent, and
  isn't played by the others either (12-29).

### The app itself

- APP-1 ★ **The voice buttons are always there, in the same places** (16.44, 2026-12-19): greyed
  when they can't be used, saying why, not hidden. Join voice is one of them.
- APP-2 ★ **Each panel is sized by itself** with Shift+wheel (16.46, 2026-12-19); scrolling never
  sizes the whole app.
- APP-3 ★ **A member's status is only ever what they chose** (16.48, 2026-12-19). Being idle is told
  separately by each open Eris, never stored, and shows as Away only while all are idle.
  Nothing the app works out by itself is saved as if the member had chosen it.
- APP-4 ★ **Settings is a real window of its own** (16.57, 2026-12-24), as a popped-out stream is. Two kinds,
  with nothing in both (16.65): the user's, and one for each server. New settings go where they belong.
- APP-5 ★ **Link previews are fetched by each app, never by a server** (15.3).
- APP-6 **Your servers down the left, rooms, chat, members on the right,** as on Discord. The two side lists can be hidden (#133), and the panels made
  wider or narrower by their edges (#308).
- APP-7 **Ctrl with + or - sizes all of Eris,** Ctrl+0 puts everything back. The window opens where and how you left it.
- APP-8 **Colour palettes,** nineteen of them, or your own (#145, #251).
- APP-9 **Closing the window keeps Eris running** in the tray, unless you turn that off; the icon shows when your voice goes out, or that you're
  muted. Only one Eris runs at a time.
- APP-10 **A lost server** makes a sound only after 15 seconds, and a note says when and why. One that stays off is tried calmly, not all the time
  (#266).
- APP-11 **Your VPN:** Eris sees whether one carries its traffic, shows how to leave Eris outside it (one click with Mullvad), and checks that it
  worked (12-05; 16.19).
- APP-12 **Eris runs on Windows and Linux.** On Windows it installs for you alone, showing the privacy policy first; on Linux it's one file that puts
  itself in the menu. The video tools come down once.
- APP-13 **Eris in a browser** (12-05, 12-14; 16.35): chat, files, voice, cameras, watching and sharing, as the same member. Not there: controllers,
  hosting, a key that works outside the tab, previews.
- APP-14 **A new Eris offers to join the owner's server,** while it's in development (#149).

### Servers and hosting

- SRV-1 ★ **Static things live on Cloudflare Pages, never on a server**: the website, the web
  client (app.erischat.net, test-app.erischat.net for candidates), the link mailbox (16.35,
  16.36).
- SRV-2 ★ **Every server is public or private**, as its administrators choose, and can switch (16.63, 2026-12-24).
- SRV-3 **Anyone hosts a server from the app,** on Windows or Linux: it runs in a window of its own, goes on when Eris closes, and is started, stopped
  and restarted from its settings. The first to join with its owner code owns it.
- SRV-4 **Friends get in by whatever way works,** tried by the server itself and listed with what to do: the router (UPnP, PCP, NAT-PMP; #99), IPv6,
  the introducer, or ports opened by hand (12-06; 16.23). Hosting with a VPN on brings a warning (11-30).
- SRV-5 **A join link proves the server:** it carries the fingerprint of the server's own certificate, and every connection is encrypted.
- SRV-6 **Invites** (12-24; 16.65): temporary ones by right-click, within what your role allows; permanent ones in the server's settings; each can be
  taken back. They end when whoever made them leaves. On a new public server everyone may invite one person for a day.
- SRV-7 **What's kept, and how long, is the owner's choice:** messages and files 30 days, files up to 100 MB each and 10 GB in all, unless changed;
  messages needn't be stored at all. Lowering the total never goes below what stays in Files, and says first which chat files would go (12-28).
- SRV-8 **Whoever runs the machine can set limits** the app can't go above (12-01).
- SRV-9 **The owner runs it from any PC:** name, icon, modules, log, storage, updates. A restart is a real one, in the same window.
- SRV-10 **Modules:** the owner chooses which a server has; a new one has none (12-23).
- SRV-11 **Usage:** what the server handled today, in 7 and in 30 days (12-06).
- SRV-12 **The daily check** looks at the server's name, disk, updates and backups, and reports to a room the owner picks, only when something is
  wrong or put right (12-01; 16.12).
- SRV-13 **When a server's address changes,** the apps follow, once they've seen it's the same server (12-01; 16.13).
- SRV-14 **Files can be kept in outside storage,** straight from and to the members' apps, with an encrypted backup of the database each night (12-06;
  16.28).
- SRV-15 **A server can answer browsers** under its own name, with a certificate it gets by itself (12-14; 16.35).
- SRV-16 **Too many tries from one address are turned away** (12-01; 16.11).
- SRV-17 **Logs are kept 3 days.**
- SRV-18 **Limits only against misuse, or because the layout needs one** (12-28): 20 uploads at once, 10 open invites for a member, a game pack's
  size, a moving picture's length; 32 letters for a name, 48 for a server's.
- SRV-19 **A module that's off isn't seen anywhere,** and what rooms had in it is kept for when it's on again (12-23; 16.53).

### Accounts, security, privacy

- SAFE-1 ★ **One account everywhere: a key pair** per member, moved by one-time encrypted links; no
  central account service (16.36). Members are never shown twice.
- SAFE-2 ★ **Only members can read a community, never whoever has the machine or the storage** (16.63,
  2026-12-24): messages, files and private rooms, since 0.25.0. Keys only on members' devices. Administrators don't read
  private rooms. Lost keys mean lost messages, a whole server's too. Names and pictures can still be read by the server (PLANNED.md).
- SAFE-3 ★ **Reasonable, standard security at no extra cost** (16.11). Files in outside storage are
  encrypted by the apps (16.28).
- SAFE-4 ★ **License AGPL-3.0-or-later**; nothing in Eris depends on anyone else's permission
  (16.32). No paid signing. What's published for Windows is built on GitHub's machines, never on a PC (agreed 2026-12-09, built 2026-12-20).
- SAFE-5 ★ **Diagnostics are here only to get Eris stable** (16.55, 2026-12-23), and go altogether (PLANNED.md). A member's app is private to
  them: it shares only with servers they joined and people they deal with, and only what the task takes. Less as Eris settles; nothing new logged
  or sent without a need, no plans for more reports or for asking people about them. An entry goes
  only to the server it's about and never holds an internet address, a VPN's name or messages;
  PRIVACY.md and Settings say exactly what's in it, and change with it.
- SAFE-6 ★ **The introducer can be turned off** (16.51, 2026-12-20): off means Eris contacts none, for
  anything. Whatever new uses it checks that setting.
- SAFE-7 **Another device** gets your account by a link or QR code that works once, for 10 minutes; your other devices are told. **A recovery file**
  brings it back if you lose them all, and **a new key** shuts every other device out (12-14; 16.36).
- SAFE-8 **Nobody joins under a name somebody there already has** (12-16).
- SAFE-9 **Eris warns** when a server's record of its members was changed, a message isn't from who it says, or one wasn't locked (12-24; 16.63).
- SAFE-10 **Going private** ends the public link, and ordinary members' invites; **going public,** newcomers can't read what was written while it was
  private (12-24).
