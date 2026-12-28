# Eris — Design

Eris is a self-hosted chat app that feels like Discord: servers, text channels, voice
channels, going live, and playing games together with friends' controllers. There is no
cloud. Anyone can run an Eris server on their own machine, and the Eris app keeps a list of
servers you've joined, the way TeamSpeak does.

This document settles the parts that are hard to change later: what the pieces are, how
they talk, what's in the first version, and the build order. Details like UI layout and
message formats are decided while building.

The original Eris (anonymous, no stored data, browser-only, peer-to-peer) is in git history
up to commit `ea7f535`. It is replaced, not extended.

---

## 1. Goals

- **Feels like Discord** for the things people actually use: servers, channels, chat with
  history and files, voice, cameras, going live.
- **No cloud.** A host downloads one server program and runs it. Clients connect to it
  directly.
- **Lowest practical latency for playing together.** A friend with a controller should feel
  as little delay as the distance between you allows.
- **Eris replaces Discord, never runs beside it.** Eris owns voice, so it can keep voice out
  of the game audio it streams. Nobody hears themselves.
- **Windows and Linux** for both the app and the server.

### Not goals (for now)

- Feature parity with Discord (see section 9 for what's left out of v1).
- Anonymity or protection from the server host. The host can read what's stored on their
  server.
- Browser access. Everyone uses the installed app.
- Code signing, encrypted server connections, automatic port forwarding. All can be added
  later without redesign.

---

## 2. The pieces

*(Sections 1 to 11 are the first plan, of November 2026. Where they differ from DECISIONS.md or section 16, those are right. LiveKit, which they name in places, is gone: servers don't carry calls (16.34).)*

```
┌──────────────────────────── Eris app (Electron) ─────────────────────────────┐
│  UI: server list · channels · chat · members · voice · watch streams         │
│  WebRTC, straight to the others' PCs (voice, cameras, watching)               │
│        │ spawns and talks to (stdin/stdout)                                   │
│        ▼                                                                      │
│  eris-helper (Go): capture + hardware encode (FFmpeg) · game audio minus     │
│  Eris voice · virtual controllers · player game window · controller polling  │
└────────┬───────────────────────────────────────────────────┬─────────────────┘
         │ 1 TCP port: HTTP + WebSocket                       │ direct (players only)
         │ 1 UDP port: finding a way through (STUN)          ▼
┌────────▼──────────────── Eris server (host machine) ──┐   another player's
│  eris-server (Go, single binary)                       │   eris-helper
│   · SQLite: channels, messages, members, roles         │
│   · files folder: uploads                              │
│   · WebSocket: live chat, presence, signalling         │
│   · never carries voice, cameras or shares             │
└────────────────────────────────────────────────────────┘
```

| Piece | Language | What it does |
|---|---|---|
| **Eris app** | Svelte, Electron, JavaScript | The interface, in Electron (a web version later, DESIGN.md 17). Voice, cameras and watching are WebRTC in the app, straight between members' PCs. |
| **eris-helper** | Go, ships inside the app | Everything that needs native code: screen capture and hardware encoding, game audio, virtual controllers, the player's game window. |
| **eris-server** | Go, single binary | Stores and serves everything persistent, handles live chat, and introduces members' PCs to each other for calls. |

### Why these choices

- **Go for the server and helper.** Hosts get one file to run, no Node install. Go
  cross-compiles to Windows and Linux easily. Pion (Go's WebRTC library)
  can send video that's already been encoded, which the helper needs.
- **SQLite via `modernc.org/sqlite`** (pure Go, no C compiler needed). One file holds the
  whole server; backing up means copying a folder.
- **FFmpeg's libraries, called directly from the helper** (cgo), not the `ffmpeg` program.
  The first Phase 0 prototype used the `ffmpeg` program and measured about 40 ms of hidden
  queueing on the decode side, where hardware decoding itself takes a few ms. The program
  also can't change the bitrate mid-stream or make a keyframe on request, which
  auto-quality and new viewers need. The libraries do both. On Windows the helper ships
  FFmpeg's DLLs.
- **Electron.** Its capture and media behave like Chrome on every platform. Tauri relies on
  each system's own web engine, where capture support is uneven.

---

## 3. Server

### 3.1 Running a server

```
eris-server            # first run creates eris-data/ next to the binary
```

On first run it:

1. Creates `eris-data/` with `eris.db`, `files/` and `settings.json`.
2. Prints the address to share and a one-time **owner code**. The first person to join with
   that code becomes the owner.

**From the app (decided 2026-11-27):** one icon for everyone. The app starts its host's
server in a terminal window of its own, which shows its status and stops the server when
closed, and keeps running when the app closes. Everything else (status, log, stop,
restart, checking for updates, which updates server and app together) is in the app:
Host on the PC that runs it, Server for the owner from anywhere. The server checks hourly but
installs only when the owner asks (owner's rule, 2026-12-06: a restart drops everyone's
calls; `-auto-update` brings back installing by itself); the app follows its servers'
versions. See app/README.md, "Hosting a server".

**The router (2026-11-28, Dev Notes #99):** on start the server asks the router to forward
its TCP and UDP ports (UPnP IGD, or NAT-PMP; server/nat.go), an hour at a time, renewed
every 20 minutes and removed on stop, and takes the internet address the router reports for
the join link. No relay (the user's choice). Development builds
don't, so tests never touch a real router.

**Ports:** TCP `7300` for HTTP and WebSocket, and UDP `7300` and `7302` to help members' PCs find a way to each other. No
media goes through the server.

### 3.2 Identity and roles

*Roles and permissions (2026-11-28, Dev Notes #81-82):* Discord-style roles (server/perms.go):
an "everyone" role every member has, plus named, coloured roles with permission bits
(messages, files, reactions, @everyone, rooms, tables, emoji, calls: join, speak, camera,
share; remove, ban, roles; Administrator). The owner and the older "admin" role count as
Administrator. Permissions are checked on the server (messages, rooms, tables, emoji,
moderation); in a call the apps hold to them. Nobody grants what they lack;
Administrator is the owner's.

*Per-room permissions (2026-11-29):* a room can allow or deny permissions for everyone and
for each role (table `room_perms`, server/perms.go `roomPerms`): first everyone's settings,
then the member's roles' together (an allow wins over a deny between roles, as on
Discord); Administrators aren't affected. The room-level permissions are View (a new bit
everyone has unless a room takes it away; it hides the room), messages, files,
reactions, @everyone, managing messages and the table, and the call (join, speak, camera,
share, Move members). Checked on the server for messages, reactions, deleting and
tables; in a call the apps hold to them. The room's owner and those who manage rooms set them, never
allowing what they lack. *Move members* (Dev Notes #102): the server asks the member's app
to join the other room's call ("voice-moved"); only the owner moves administrators.

*The mic queue (Dev Notes #60, 2026-11-29):* a room's owner can make its call take turns
(rooms.mic_queue, server/queue.go): a line per room, kept in memory; raise and lower your
hand, the speaker (or someone who runs the room) passes on, leaving the call takes you out.
The apps close the microphones of those not up, once the call is connected (never while
joining); the server doesn't enforce it.

*Calls from outside the host's home (2026-11-29):* 0.7.0 (this work, first time round) left
members outside the host's home unable to connect to calls, while the host's own PC could;
going back to 0.6.1's code (0.7.1) fixed it, and the cause wasn't found (tests on one PC
couldn't show it). Rebuilt for 0.7.2 with a rule: nothing new runs in the code that connects
a call. `join()` in app/src/lib/voice.svelte.js and the call's event handlers are 0.6.1's;
sounds come from a watcher of what the call shows (callsounds.svelte.js); the mic queue's
hold is applied after connecting, the way the mute button is; the helper's call-joining code
is 0.6.1's; a call's token is 0.6.1's unless the room has permissions of its own.
`app/test-voice-outside.sh` joins a call the way an outside member does, for every change
near calls.

- **Joining:** the first time you join, you give the server password (if it has one) and a
  display name. The server answers with a random **member token**. The app stores it in
  your server list and uses it from then on. No accounts, no keys.
- **Roles:** owner, admin, member. Admins manage channels and kick or ban members. The
  owner also changes server settings and appoints admins.
- Losing the token means rejoining as a new member. Good enough for v1.

### 3.3 Storage and retention

Host settings (in `settings.json`, also editable by the owner from the app):

| Setting | Default | Notes |
|---|---|---|
| `message_retention_days` | 30 | `0` = don't store messages at all; chat is live only |
| `file_retention_days` | 30 | Separate, so files can be kept shorter than text |
| `max_file_mb` | 100 | Per upload |
| `max_storage_gb` | 10 | When full, the oldest files are removed first |
| `server_password` | none | Asked once, on first join |
| `max_stream_viewers` | 10 | Per Go Live stream |
| `max_stream_kbps` | 12000 | Per stream |
| `upload_budget_mbps` | 100 | Total the relay may send; quality drops to stay inside it |

A cleanup job runs hourly and deletes anything past its retention.

### 3.4 How the app talks to the server

- **Encrypted** (since 2026-11-26): the server makes its own certificate, and the join link
  (`eris://host:port#fingerprint`) carries its fingerprint, so the app trusts exactly that
  certificate, with no domain name or certificate authority. A server added without the
  fingerprint is trusted the first time it's seen; a different certificate later is
  refused. The port still answers plain HTTP for `/api/info` only, so older apps learn the
  server is newer and offer to update.
- **WebSocket** for everything live: new messages, edits, deletes, presence, who's in which
  room's voice, typing, Go Live and Play Together signalling.
- **HTTP** for everything bulk: message history (paged), file upload and download
  (streamed straight to and from disk).
- Messages are JSON. Formats are defined in code as we build, not here.

---

## 4. App

### 4.1 Layout

The familiar four columns: server icons on the far left, the selected server's rooms,
the chat or voice view in the middle, the member list on the right. A user panel at the
bottom of the channel list holds mute, deafen and settings.

### 4.2 Server list

- **Add a server** by address, or by clicking an `eris://host:port` link (the app registers
  the `eris:` link type, so links shared anywhere open the app and add the server).
- The app keeps one connection open to each server in the list, for unread and mention
  badges. Servers can be reordered and removed.
- Stored locally: address, member token, display name, order, per-server notification
  setting.

### 4.3 Rooms (decided 2026-11-26)

Calls and chat work like TeamSpeak, in a Discord-like interface: everything happens in
**rooms**, and each room has both a text chat and voice. There are no direct calls between
two members; these servers are already private communities.

- **Reading and talking are separate.** Clicking a room shows its chat; joining its voice is
  a deliberate action (double-click or "Join voice"). You can talk in one room while
  reading another.
- **The owner and admins** create, change and remove rooms. A server always has at least
  one (a new server starts with Lobby).
- **Private rooms**, shown with a lock: by **password** (anyone who gives it once is in from
  then on; a new password locks everyone out again) or by **members list** (the owner
  picks who). The owner and admins can always go in. The server enforces it everywhere:
  history, new messages and files never reach anyone not allowed.
- **Text:** send, history that loads as you scroll up, attachments (pictures show in place,
  other files as a download card), edit and delete your own messages (the owner and
  admins can delete any), unread markers. Later: mentions with notification badges.
- **Later:** who's in each room's voice shown under it in the room list, TeamSpeak-style,
  with speaking lights; Go Live and Play Together happen in the room you're in;
  temporary private rooms anyone can open (gone when empty) for one-to-one talks; moving
  or kicking someone out of a room, room size limits, an away room.

Built so far: rooms with text, files and both kinds of privacy (server/chat.go,
server/rooms.go; app/src/lib/Chat.svelte). Messages and files travel encrypted (3.4).

### 4.4 Voice in rooms

Join and leave, mute, deafen, push-to-talk with a global hotkey (works while a game has
focus), speaking indicators, per-person volume, cameras. *Built 2026-11-27, except
push-to-talk (later, by the user's choice):* LiveKit 1.13 run by eris-server
(server/voice.go), livekit-client in the app (app/src/lib/voice.svelte.js), who's in each
room's voice under the room, a voice bar (mute, deafen, camera, leave), camera tiles above
the chat, and device settings. Screen sharing (anyone, Windows too, opt-in watching:
nothing is sent to those who haven't pressed Watch), server icons, Settings like Discord's,
and automatic diagnostics (3 days of logs) followed on 2026-11-27. Voice uses the microphone through
Electron with echo cancellation and noise suppression on.

---

## 5. Streaming: Go Live and Play Together

Both use the same pipeline in eris-helper. Go Live is a stream people watch. Play Together
is a Go Live stream that also accepts controllers.

### 5.1 Capture and encode (streamer side)

- **Screen:** FFmpeg's `ddagrab` on Windows (desktop duplication, passed straight to the
  encoder on the graphics card). On Linux, X11 capture first, PipeWire capture for Wayland
  later.
- **Encoder:** whichever the machine has, in order: NVENC, AMF, Quick Sync, VA-API, then
  software x264 as a last resort.
- **Codec:** H.264 for v1. Every graphics card can decode it in hardware. AV1 or HEVC later
  if worth it.
- **Low-latency settings:** no B-frames, no lookahead, a very small rate-control buffer (so
  every frame is about the same size), gradual intra refresh instead of large keyframes,
  and each frame encoded as soon as it's captured.
- **Bitrate control (auto-quality):** ft party play's method, moved from pings to the video
  itself (built and tested in Phase 0):
  - **Measuring:** the player times every frame from encoded to arrived and reports ten
    times a second how far frames are *behind* their best delay since joining (the best is
    never raised). Clock offset between the machines cancels out.
  - **Down:** behind more than the target (15 ms) for two reports, or twice the target at
    once: cut to just under what reached the player, then wait for the queue to drain
    before judging again. Also cut when clearly less arrives than was sent (a link that
    drops instead of queueing).
  - **Stalls:** a gap with no packets at all (a Wi-Fi hiccup) is waited out, and the backlog
    it leaves is allowed to drain, rather than cut for.
  - **Up:** after 2 s comfortably under the target, raise 10%, growing by 5% with each raise
    in a row that holds (up to 25%). A raise that fails doubles the wait before the next.
  - **Recovery packets come out of the same budget,** and loss seen while the link is full
    doesn't make more of them (5.6).
- **Resolution and frame rate, not just bitrate (quality ladder).** Bitrate alone isn't
  enough: a player's PC that can't decode 1440p at 60 fps is no better off at a lower
  bitrate, and a slow link at 1.5 Mbps gives a smeared 1440p picture where a clean 720p one
  would look better. The host steps through rungs (native, 1080p, 900p, 720p at 60 fps, then
  720p at 45 and 30, then 540p at 30), scaling on the graphics card before encoding:
  - **Down when the player is overloaded:** the player reports how busy decoding and drawing
    keep it, and whether the graphics card really decodes. Over about 85% busy, step down.
  - **Down when the bitrate is too low for the picture:** under about 0.04 bits per pixel the
    picture smears; a smaller picture at the same bitrate looks better.
  - **Up slowly** when the player has room and the bitrate would still be comfortable at the
    next rung up, with the same backing-off as raising the bitrate.
- **The player never builds a backlog.** Packets are timed when they arrive, so a slow player
  isn't mistaken for a slow network. If decoding falls behind by more than a couple of
  frames, the player throws away what's queued and asks for a keyframe: a moment's glitch
  instead of seconds of delay (seen in the first test between two homes, where a player at
  50 fps fell 16 s behind and auto-quality wrongly cut the bitrate to its floor).

### 5.2 Game audio without Eris voice

The point of Eris owning voice: the stream's audio is everything on the PC **except Eris
itself**.

- **Windows:** capture all system audio while excluding Eris's process tree, using Windows'
  process loopback capture. *Built 2026-11-28* (helper/internal/gameaudio, after Chromium's
  `restrictOwnAudio` turned out not to work on a tester's PC: Dev Notes #71). The helper
  publishes it into the call itself; the app's own capture is only the fallback. Microsoft documents it for Windows 11 (build 20348 and later);
  it's reported to work on recent Windows 10 too, which Phase 3 must confirm. On a system
  without it, Go Live falls back to full system audio with a warning. Needs a small piece of
  Windows-specific code, because FFmpeg can't do this.
- **Linux:** the helper connects every application's output to its capture stream except
  Eris's, and keeps that up to date as applications start and stop (PipeWire).
- Encoded as Opus.

### 5.3 Watching

*Built 2026-11-28, after the first remote test of both paths.* Until then the call got the
app's own screen capture (Chromium, software encoding: about 15 fps at 720p to 1080p, and
no sound for a whole screen on Linux), which testers rightly called low quality. Now:

- The helper joins the call as its own participant, `<member>~live` (the server's token
  says so; `canSubscribe` off), and publishes its NVENC H.264 picture as one track,
  `game` (Go Live) or `screen` (a whole screen shared by hand). The app shows it as the
  member's share, never as a person. The sound stays the app's own track next to it
  (PipeWire's game-sound device on Linux, Chromium's loopback without Eris on Windows).
- **One picture for everyone** (no simulcast yet): every watcher reports how it arrives
  once a second (loss, frames shown, bitrate, smoothing wait, freezes) over the call's
  data channel, and the helper cuts 25% when anyone suffers, raises 10% after 4 s calm,
  and steps the picture size (native up to 1440p, 1080p, 900p, 720p, all at 60 fps) by
  bits per pixel. Starts at 8 Mbps; at most the host's `-kbps` (12 Mbps).
- New watchers' keyframe requests reach the helper through LiveKit (PLI), which makes an
  IDR at once; otherwise it's intra refresh as in 5.1.
- A window shared by hand still uses the app's own capture.
- Encoders, in order, on both systems: NVENC, then (Linux) VA-API for AMD and Intel
  graphics or (Windows) AMF, Quick Sync and Media Foundation, then x264 on the processor
  (Linux, capped at 1080p in the call). The Linux app uses the system's FFmpeg, which has
  them all; the user chose this over falling back to the app's own capture.

The helper publishes the stream into the voice channel's LiveKit room. Watchers see it in
the Eris app like any video tile. LiveKit gives each watcher the best quality their
connection allows. The streamer sees a viewer count and the host's limits apply (section
3.3).

**Sharing a single window** (a browser, a document) uses Electron's built-in capture
instead of the helper. It's a few lines with the LiveKit client and is fine for non-game
content.

### 5.4 Play Together

*Revised 2026-11-28: playing through the call.* The user's direction: one streaming path,
LiveKit's, if it keeps the latency. So a player in the host's call now plays the call's
picture (5.3): their app receives it with `jitterBufferTarget = 0` (no smoothing wait) in
a full-window game view, and sends the controller (the same 24-byte state packets as the
direct path, 250 reads a second, sent on change and every 100 ms) to the helper's
participant over LiveKit's unreliable data channel, only once the host let them in. Both
paths report to the diagnostics (`mode: call` for this one), and Settings, Streaming
chooses between them, so they can be compared on real connections before the direct
path is retired. The direct path below stays for players outside the call, and until
the numbers are in. On one PC: 60 fps, 1080p to 1440p, about 15 ms from a frame's
arrival to its decoding.

1. The streamer turns on "Allow controllers" for their stream.
2. A watcher clicks **Request controller**. The streamer approves and picks a slot (Player
   2, 3 or 4).
3. The player's helper connects **directly** to the streamer's helper (signalled through
   eris-server), not through the relay. If a direct connection can't be made, it falls back
   to watching through LiveKit, with controller input over LiveKit's data channel.
4. The player gets a separate **game window** showing the stream with the lowest possible
   delay. Everyone else keeps watching in the app.
5. The streamer's helper plugs in a virtual Xbox 360 controller for that slot:
   `uinput` on Linux, ViGEm on Windows (installed on first use, needs admin once).

**Players can only send controller input.** No keyboard, mouse or clipboard, as in ft party
play. The streamer can revoke a slot at any time.

### 5.5 Latency tricks (player path)

| Where | What we do |
|---|---|
| Capture | Encode each frame the moment it arrives; capture at the monitor's full refresh rate |
| Encode | Settings in 5.1 |
| Network | Direct connection, no relay hop; UDP so a lost packet never blocks the next frame |
| Loss | Recovery packets on every frame; never wait for a re-send (5.6) |
| Playback | No smoothing buffer; frames are shown as soon as they're decoded |
| Decode and display | Hardware decode, drawn straight to the game window |
| Controller | Read natively at 1000 Hz; every packet carries the full controller state over a channel that never re-sends, so a lost packet costs nothing |

**Target:** player's button-to-screen delay = network round trip + 40 ms or less. Measured
with an on-screen frame timestamp, host screen to player screen.

### 5.6 Packet loss

UDP doesn't lose fewer packets than TCP. What it changes is that a lost packet only
affects its own frame, and nothing has to wait for it. The player path keeps it that way:

1. **No re-sends.** Waiting for a lost packet costs a full round trip, so the player's
   stream doesn't ask for them. (Someone only *watching* a share does get re-sends: for
   them a round trip on one frame beats a frozen picture. See 16.29.)
2. **Recovery packets (forward error correction).** The host sends a few extra packets
   after each frame. The player can rebuild that many lost packets from them without
   waiting. When nothing is lost they are ignored, so they add no delay; when something
   is lost, the wait is only the time those extra packets take to arrive (well under
   2 ms on a normal upload). They cost bandwidth, so the amount follows the loss the
   player reports: next to none on a clean connection, more when loss appears.
3. **If a frame still can't be rebuilt**, the player shows the next one and intra refresh
   repairs the picture within a second. It asks for a full keyframe only when it has
   nothing to show at all (on joining, for example). Phase 0 measured keyframes after
   every loss as worse: they are about four times the size of a normal frame, so the
   next loss is more likely to hit them.
4. **Auto-quality (5.1) keeps the stream below the link's speed**, so the link itself
   doesn't start dropping packets. Loss while the link is full is the link overflowing,
   so it never raises the recovery packets; those are also capped at half the video.
   Otherwise the two would feed each other (Phase 0 saw recovery packets reach 150% of the
   video on a link that had just halved).
5. **Pacing, only on links that drop bursts.** Each frame normally goes out at once. Some
   links (traffic policers, very small buffers) drop the end of every burst at any bitrate.
   The sign is lost packets bunched at the ends of frames; random loss falls evenly. Once
   seen, the host spreads each frame's packets at 1.25 times the link speed, measured from
   how spread out frames arrive. That costs no delay, since the link can't deliver faster,
   and auto-quality goes straight to 75% of that speed, then stays under it. Pacing isn't used otherwise,
   because jitter also spreads frames out and would read as a slow link. On such a link,
   loss is mostly our own overflow, so the recovery packets plan for at most 1%. Pacing turns off
   again once the link measures far faster than the stream (more than 4 times, for 10 s).
   Pacing needs sleeps accurate to well under a millisecond: Go's own are up to 1 ms late,
   so the helper uses the system's (nanosleep on Linux; a high-resolution waitable timer
   on Windows, still to do). The cost that remains on such a link is the start: the stream
   begins at full rate, unpaced, so the first half second or so is lost before the losses
   show the pattern. Kept that way on purpose: a cautious start would cost every other
   link a softer first second to protect a rare one.

Same idea as the controller channel, where every packet carries the full state so a lost
one is simply replaced by the next.

**Watchers are different.** They go through LiveKit and aren't playing, so a small
buffer and normal re-sends are fine for them. Their picture can be a few tens of
milliseconds behind without anyone noticing.

---

## 6. Build order

Each phase ends with something usable with friends.

### Phase 0 — Streaming prototype (go / no-go)

The only part with real uncertainty, so it comes first.

- Helper captures the main monitor with NVENC, sends it over WebRTC to a second machine,
  shows it in a game window, and sends a controller back.
- Measure delay with the frame timestamp, end to end across machines (the player lines its
  clock up with the host's), and on bad connections with the prototype's built-in network
  simulator (`netsim.py` from ft party play only relays TCP).
- Repeat with a Windows machine as host.
- Decide the player game window: (a) the helper feeds `mpv` in low-latency mode, or (b) an
  Electron window decoding with WebCodecs. Pick whichever measures faster with acceptable
  effort.
- Confirm LiveKit accepts our pre-encoded video, and whether that works with simulcast.

**Pass:** host-to-player delay inside the target on Linux and Windows. **Fail:** fall back to
Selkies for Linux hosts and Electron's built-in WebRTC capture elsewhere, and revisit.

### Order, revised after the first test between two homes (2026-11-26)

Testing with a friend by command lines and zip files doesn't work: it's slow to set up and
nobody wants to help. So before more remote tests:

1. **A stable streaming baseline,** testable on one PC: no player backlog, the quality ladder
   and player load reports (5.1), tested with the network simulator, a simulated slow
   player and the Windows player in a Bottles bottle.
2. **A minimal Eris app and server** (parts of Phase 1 and Phase 4 brought forward): the
   friend installs the app once, joins the server the normal way, and joins a stream from a
   button. *First build done (2026-11-26):* joining, presence, Go Live, Join, and stream
   tests whose results both sides post to the server; `app/test-e2e.sh` runs it end to end
   on one PC. Still to do: the Windows build and installer.
3. **Built-in stream tests:** both apps take part, and both sides' measurements come back to
   the streamer automatically, shown in the app and saved on their PC.
4. **Live updates** (no longer left out of v1): the app checks Eris's GitHub releases,
   asks, and updates itself, the same way as FT Assistant. The repository is public for this.

### Phase 1 — Server and text

eris-server with SQLite, member tokens, roles, rooms (4.3), history, attachments,
retention, encryption. App shell with server list, `eris://` links, chat, member list,
unread badges. *Mostly done (2026-11-26):* everything but `eris://` links and mentions.

From 2026-11-26 the main focus is the app's everyday features (this phase, then voice and
cameras), so Eris looks and works like the final product sooner. Streaming work goes on
until its quality is agreed to be good enough, but isn't the main focus.

### Phase 2 — Voice

Bundled LiveKit, voice channels, mute, deafen, push-to-talk, speaking indicators, per-person
volume, cameras.

### Phase 3 — Go Live

Helper streaming into LiveKit, game audio without Eris voice, watching in the app, window
sharing, host stream limits.

### Phase 4 — Play Together

Controller requests and slots, direct helper-to-helper connection with fallback, game
window, virtual controllers on both systems, auto-quality port.

### Phase 5 — Packaging

App installers (AppImage, Windows installer), server downloads for both systems, GitHub
releases, a short hosting guide (ports, owner code, settings).

---

## 7. Repository layout

```
eris/
├── app/          The Svelte interface and Electron's main process
├── helper/       eris-helper (Go)
├── server/       eris-server (Go)
├── tools/        latency and bad-network test tools (netsim etc., from ft party play)
└── DESIGN.md
```

The old `client/`, `server/` (Node) and `build.js` have been removed (2026-11-26). The Phase 0
prototype became `helper/`.

---

## 8. What carries over

| From | Kept | Reason |
|---|---|---|
| Eris | Look and feel, CSS, video tile grid, call and toast UI | Restyled into the new layout |
| ft party play | Auto-quality method | Ported to the helper's encoder control |
| ft party play | `netsim.py`, scenario tests | Reused for latency testing |
| ft party play | Controller-only permissions, one slot per player | Same model in Play Together |
| ft party play | Virtual Xbox 360 pad via `uinput` | Same approach on Linux |

Dropped: manual code-pasting connections, peer-to-peer file transfer, the self-replicating
zip, SDP encryption, the Node server.

---

## 9. Left out of v1

Threads, embeds and link previews, friends, search, custom emoji, detailed per-channel
permissions, automatic port forwarding, code signing, macOS. None of these need a redesign
to add. (Reactions, direct messages and encrypted server connections, once listed here, are
built.)

---

## 10. Risks

| Risk | Mitigation |
|---|---|
| Hardware encoding behaves differently across graphics cards | Phase 0 tests NVIDIA first; AMD and Intel tested before Phase 3 ships; software x264 fallback |
| Windows virtual controller driver (ViGEm) is no longer maintained | It still works on current Windows; revisit if it breaks |
| LiveKit doesn't take pre-encoded video with simulcast | Single quality layer with auto-quality for the slowest watcher (ft party play's behaviour) |
| Hosts struggle with port forwarding | Only two ports; clear hosting guide; automatic port forwarding later |
| A home server's upload can't feed many watchers | Host limits in 3.3; quality drops gracefully instead of failing |
| Direct player connections blocked by some routers | Automatic fallback through LiveKit |
| FFmpeg's NVENC wrapper makes every bitrate change a keyframe | With the small rate buffer it stays normal-sized (a moment of softness, not a burst); auto-quality changes the rate only when it means to. Calling NVENC directly (also needed for reference-frame invalidation) removes it |
| The encoder can't go below some bitrate on some content (NVENC needed about 7 Mbps for a hard-edged test pattern at 1440p even at its lowest quality) | At auto-quality's floor, step the resolution or frame rate down; confirm with real games in Phase 0 |
| Links that drop bursts instead of queueing them (small buffers, traffic policers) | Pacing (5.6), built in Phase 0. On the tightest test link (6 Mbps, 3-packet buffer) about 1 frame in 40 is still lost, most in the first 2 s before pacing starts |

---

## 11. Open decisions

- **UI framework.** Recommendation: Svelte with TypeScript. A chat app has many live lists
  (messages, members, voice users, unread counts), and a small reactive framework removes
  most of the hand-written DOM updates that cause bugs. The current vanilla JS UI is being
  restyled into a new layout anyway.
- **Player game window:** mpv or WebCodecs, decided by Phase 0 measurements.
- **Default ports and limits** in 3.1 and 3.3 are starting points; adjust after real use.

---

## 12. Tables and games (decided 2026-11-28)

Playing board and card games together, the way you would around a real table: Eris's own
take on Discord's games, but a free-form shared table rather than a shelf of fixed games.
It re-implements loosely the idea behind three earlier prototypes (PaPS, a free-form
print-and-play table; Virtual-Cardboard, a physics table with game packs; CBGS, games with
rules checked by a server). None of their code is carried over and nothing is imported from
them; what's built is what makes sense for Eris.

### 12.1 What it is

- **One table per room.** The room owns it: anyone who can be in the room can open it, play
  on it and set a game up on it. It shows above or beside the chat (like a shared screen) or
  fullscreen. Another table means another room. A table is kept between sessions, so a game
  can carry on another night.
- **Free-form first.** The table doesn't know any rules: the players are the rules, on the
  honour system, as at a real table. That's enough for almost any game.
- **2D.** Everything is drawn flat (cards, boards and pieces are flat anyway), with
  physical touches: shadows, flip and slide animations, dice that tumble. A **3D table with
  physics** is wanted later, as another way to show the same table; not now.

### 12.2 On the table

Cards (a face and a back), decks and stacks (draw, deal, shuffle, search, take from the top
or bottom), a private **hand** for each player along the bottom of their screen, dice (d4 to
d20, and custom), tokens and counters, boards, bags (draw at random), and notes. Moving,
multi-select, flip, rotate, lock and glue to the table, zoom and pan (mouse and keyboard),
right-click menus, undo. Everyone sees everyone's pointer moving, which is most of what
makes it feel like sitting together.

### 12.3 The server runs the table

The app sends moves (move, flip, draw, deal, shuffle, roll, pass to hand...); the Eris
server applies them to the room's table, keeps a log of them (for undo), and sends each
person only what they may see. So:

- **Hands and the order of decks are really secret:** others receive only card backs, and
  nobody's app ever holds what it shouldn't show.
- **Shuffles and dice are fair:** rolled by the server, not by a player's app.
- Moves go over the server's live connection, like chat; a whole table is sent only when
  someone opens it.

### 12.4 Game packs

A **game pack** is one file (a zip: a description of the game's pieces and starting layout,
plus its pictures). Packs come from three places:

- **Built in:** Eris ships with a few, made from scratch or from public-domain material, and
  carried inside the app (no links to pictures elsewhere that can break): a standard deck of
  cards, checkers, chess, and a box of dice and tokens to start. More later.
- **The server's library:** anyone can add a pack to the server they're on, for everyone
  there.
- **Your own library:** kept in your app on your PC. Packs you make, or take from a server,
  go with you to other servers, so games spread from server to server.

Making a pack is done on the table itself: set the pieces out, then save the table as a
pack (with its name, author and licence). A pack has an id and a version, so the same game
on two servers is known to be the same.

*Built so far (step 2's first part, 2026-11-29):* checkers and chess built in (boards and
pieces: glyphs on discs, snapping to squares), undo (the server keeps the table before each
of the last 30 moves, in memory; a drag counts once), dice that hop and tumble, and packs as
plain JSON files (`.eris-game.json`: a name and its items) loaded from your PC and saved
from the table by those who run it (server/games.go). Card faces in packs are the app's
own names or words ("text:..."), so no pictures yet; a zip with pictures, the server's
library, ids, versions and licences come next.

### 12.5 Rules modules (later, optional)

A pack can bring a **rules script** that the server runs, sealed off from everything else:
it checks moves, keeps turns and declares a winner (CBGS's model). Useful, not essential: any
game can be played without one.

### 12.6 Choices

- **Drawing: PixiJS** (WebGL 2D): fast with hundreds of cards, maintained, MIT. Svelte for
  the controls around it.
- **Dice:** a maintained 3D dice library, for show only; the numbers come from the server.
- **Server:** Go, in eris-server: table state and its move log in the database, pictures
  with the server's files.
- **Rules scripts (later):** JavaScript, run in the server by a pure-Go interpreter (goja),
  with limits on time and memory.

### 12.7 Order

1. **The table:** cards, decks, hands, dice, tokens, boards, run by the server; the
   built-in deck of cards and dice.
2. **Packs:** the server's library and your own, saving a table as a pack, checkers and
   chess built in, undo, 3D dice.
3. **Rules modules.**
4. **The 3D table.**

### 12.8 Planned next (feature requests, discussed 2026-11-29)

Not built yet; some need more talk before they're done. The aim: as much as is reasonable,
erring on the side of generosity, without burying people in options nobody recognises.

**The table itself**

- **Redo** beside undo (an undone move kept until a new move is made).
- **Turns:** whose turn it is, **End my turn**, a turn order, passing the turn. The table still
  doesn't enforce rules; this is a marker everyone sees.
- **Seats:** each player picks a seat and colour; the table turns to face your seat.
- **New objects:** private areas on the table (a rack only you see: Mahjong), bags (draw a
  random tile or piece: the Mahjong wall, the dominoes boneyard), two-sided pieces that flip
  (Reversi), counters showing a number (Mancala seeds, life totals), a shared score sheet,
  a whiteboard (drawing games), a chess clock / timer.
- **Cards:** several decks with different-coloured backs, combined into one and sorted back
  out by colour (Canasta, Pinochle, Spit); sorting and fanning a hand; looking through a
  deck when the others allow it; a link to pagat.com's card game rules from a deck's menu
  and the Rules panel (a link only: its text is its author's).
- **Dice:** roll several at once, with the total shown.
- **Games:** save a game under a name to go on another night; reset to this game's start;
  a history of moves; lock the table to its players (spectators watch, can't move things).

**Chips (play money)**

A ledger kept by the server, per table or room: each player's stack at their seat, bets into
a pot everyone sees, the winner takes it (or it's split), giving chips; every movement in the
table's history. The room's owner sets the starting stack and whether players may rebuy to
it (rebuys shown: "rebought 2x"); admins reset everyone. The same ledger is game money for
games that use it. Chips are never bought and never cashed out or exchanged for anything (no
paying to play, no prize: outside gambling laws; no purchases, ever).

**Game packs, version 2**

- One `.erisgame` file (a zip): a description (name, author, licence, version, players), the
  setup, its pictures (cards, backs, boards, pieces; cleaned up on the server like profile
  pictures), and its rules (the manual). Data only, no code, until rules modules (12.5).
- **Where they live:** built in (public domain, or open licences that allow changes and any
  use: no NC or ND), the server's library (anyone adds; the room's owner or Manage tables
  removes), your own library on your PC.
- **Sharing:** a pack attached in chat gets *Set out on the table* and *Add to my games*;
  the server's library shows in **+ Add**.
- **Making them:** *Save the table as a game pack* gets name, rules and licence fields;
  pictures dropped in become cards or boards; a grid tool for board squares or points.
- **Manuals:** the table remembers which pack set out what; **Rules** at the top shows those
  games' rules in a side panel (searchable). We write the built-in games' rules ourselves.

**New kinds of board** (pieces snap to them): lines meeting at points (Go, Xiangqi, Janggi),
lines and points (Nine/Twelve Men's Morris, Alquerque, Fanorona), a cross (Fox and Geese,
Peg Solitaire), a star of hexagons (Chinese Checkers), a hexagon grid (Hex), tracks of
spaces (Backgammon and its relatives, Royal Game of Ur, Senet, Ludo/Pachisi, Snakes and
Ladders, Game of the Goose, The Landlord's Game), pits with seeds (Mancala family).

**Built-in games (traditional or public domain; traditional names, not trademarks)**

- *Square boards:* draughts variants (International, Russian, Italian, Turkish), Shogi, old
  chess variants (Shatranj), Hnefatafl/Tablut/Brandubh, Halma, Hasami shogi, Reversi (not
  "Othello"), Tic-tac-toe, Four in a Row (not "Connect Four"), Gomoku/Five in a Row, Nim.
- *New boards:* Go (9, 13, 19), Xiangqi, Janggi, Nine Men's Morris, Fox and Geese, Peg
  Solitaire, Chinese Checkers, Hex, Backgammon, Royal Game of Ur, Senet, Ludo, Snakes and
  Ladders, Mancala (Oware; "Mancala", not "Kalah"), The Landlord's Game (1904, patent long
  expired).
- *Cards (standard deck or part of it, as packs with rules):* Poker (Hold'em, Omaha, draw,
  stud; dealer button, blinds, community cards, chips), Hearts, Spades, Whist, Euchre, Bridge,
  Rummy, Gin, Crazy Eights, Go Fish, War, Blackjack, President, Durak, Cribbage (with its
  board), Pinochle, Canasta, Cassino, Spit, Tien Len, Big Two, Klondike, FreeCell;
  Hanafuda/Koi-koi with our own drawings.
- *Tiles and dice:* Mahjong (Hong Kong, Riichi, Chinese Official; tiles drawn from Unicode;
  wall, racks, discards, melds. American Mahjong only with the players' own NMJL card, which
  is copyrighted), Dominoes (double-six, double-nine), Okey, tile Rummy (not "Rummikub"),
  Yacht (not "Yahtzee"), Farkle, Liar's Dice, Ship Captain and Crew, Pig, Shut the Box, Bingo.
- *Pencil and paper:* Sea Battle (not "Battleship"), Bulls and Cows (not "Mastermind"),
  Hangman, Dots and Boxes, Sprouts, Anagrams, Ghost.
- *Open print-and-play:* the piecepack (a public-domain system; 100+ games, many CC0 or
  CC BY-SA): one built-in set, and its open games as packs. The Decktet (CC BY-NC-SA) and
  Cheapass Games' free games (partly CC BY-NC-ND) as user packs only; Looney Pyramids and
  publishers' free print-and-play games not at all (not open licences).

First batch, when this starts: the table basics above, then Go, Reversi, Backgammon, Nine
Men's Morris, Mancala, Chinese Checkers, Ludo, Snakes and Ladders, Shogi, Xiangqi,
Hnefatafl, Four in a Row, Dominoes, Yacht, Poker, Mahjong, and card packs (Hearts, Spades,
Euchre, Crazy Eights).

### 12.9 Planned later: Werewolf and Mafia decks (owner's request, 2026-12-05; not started)

The owner wants social deduction games on the table: classic Mafia/Werewolf with a
moderator, and a one-night style with more roles. Eris's own card art and its own wording
of the rules, so nothing is copied from any commercial edition. Researched, not decided.

**The goal (owner, 2026-12-05):** open, free versions of these games inside Eris, not a
product to sell, and no need to stop others reusing the art. The quick legal and art notes
below are a starting point only. Still to do, when this work starts, as its own thorough
research pass:
- *The games in depth:* every notable edition and variant of Mafia and Werewolf (classic,
  one-night, daybreak-style, online versions), their roles, how roles balance against each
  other at each player count, what makes a game tense and thematic rather than a list of
  powers, and good set-ups for small and large groups. Then a design for rich, themed Eris
  versions, not a handful of popular roles.
- *Other party games:* folk and public-domain party games, and published ones that can be
  remade recognisably without copying protected material (word, drawing, bluffing,
  deduction and team games), and which of them suit voice plus the table.

**What's free to use (not legal advice; worth a short check with an IP lawyer before
selling anything built on it):**
- *The games themselves:* Mafia (Dimitry Davidoff, Moscow, 1986–87) and its Werewolf
  retheme (Andrew Plotkin, 1997) are folk games now played everywhere. In the US a game's
  ideas, rules and ways of playing aren't protected by copyright (17 U.S.C. 102(b); the
  Copyright Office's games factsheet FL-108 and Circular 33). What *is* protected: the
  wording of a rulebook, its card art and graphic design. So: mechanics and roles from any
  edition are fair game, written fresh in our own words, with our own art.
- *Names (trademarks):* "Werewolf" and "Mafia" are generic. Edition titles are not:
  Ultimate Werewolf (US reg. 5824446), One Night Ultimate Werewolf (registered at least in
  Australia, Bézier Games), The Werewolves of Millers Hollow, Are You a Werewolf?, Town of
  Salem. Never use those names, their logos or their look. Ordinary role words (Seer,
  Villager, Doctor, Hunter, Robber...) are fine; for a one-night set, don't copy one
  edition's exact line-up, names and order as a whole: rename the distinctive roles and
  mix in our own.
- *Not usable:* Secret Hitler's material (CC BY-NC-SA: non-commercial); any edition's art
  or rulebook text.

**How it fits the table (12.1–12.5) and what's missing** (2026-12-25: the private peek, swapping unseen, the moderator view and hidden votes below have been built since)**:**
- Works today: a deck of role cards, dealt one to each hand (hands are really secret,
  12.3); one-night "centre" cards face down on the table; chat polls for the vote; voice
  for the talking.
- *Private peek:* a move that shows a face-down card's face to one person only (a Seer
  looking at a centre card, or at someone's role). The table can't do this yet.
- *Swap unseen:* move two face-down cards without anyone seeing them (one-night roles).
- *Moderator view:* a seat that sees every hand and card (classic games need one who
  isn't playing).
- *Night in a call:* the room mutes everyone while it's night, unmuting roles in turn
  (or just one narrator).
- *Secret vote:* a poll whose results stay hidden until everyone has voted, then shown
  together.
- *Narrator (with rules modules, 12.5):* a script that runs the night in order, tells each
  role when to act, times the day and counts the vote, so no one has to sit out as
  moderator. Its spoken lines could be made once with a local open voice model (Kokoro,
  Apache 2.0, already used on the owner's PC) and shipped in the pack.

Order when it starts: the pack and peek, swap and moderator view first (enough to play with
a human moderator), then the secret vote and night muting, then the narrator.

**Art: options (to decide later)**
- *Local image models* on the owner's PC (RTX 4070, 12 GB), through ComfyUI: FLUX.1
  [schnell] (Apache 2.0, commercial use allowed); SDXL (OpenRAIL++, commercial use allowed
  within its use rules); Stable Diffusion 3.5 (free commercially under the Stability
  community licence's revenue limit). Not FLUX.1 [dev] or models built on it (non-commercial
  licence). Check each model's licence again at the time.
- *What AI pictures can and can't do:* the US Copyright Office (Jan 2025) says pictures made
  from prompts alone aren't protected, so others could copy them; our layout, frames,
  editing and text on the cards are. Never prompt for a named artist's style or an
  edition's look.
- *Consistency:* one style prompt and seed per deck, a small style model (LoRA) trained on
  our first approved cards, and a card frame made by hand around every picture.
- *Without AI:* game-icons.net (4,000+ matching icons, CC BY 3.0: credit needed) for role
  icons; Kenney's assets (CC0); or a commissioned artist for a premium deck.


### 12.10 Research: social deduction and party games (2026-12-06; nothing built)

The research pass 12.9 asked for, done before building. Mechanics and roles are free to
use (12.9); everything below is our own wording, with our own names where an edition's
name is distinctive. Sources at the end.

**The families of social deduction, and what each needs from Eris**

1. *Classic (Mafia/Werewolf):* night kills, day talk, a vote to eliminate. Players die
   and become spectators. Needs: a moderator (human, or the narrator later), secret roles
   in hands (have), a vote (have; hidden polls too, 16.22), night muting. Long
   games (30–90 min), best at 8–16 players.
2. *One night:* everyone acts once in a single night, by role order, then one day and
   one vote. Nobody is out early; 10-minute games; roles swap cards, so you may end the
   night as something else. Needs: centre cards, private peek and unseen swap (have since
   0.14.0), a night order the narrator calls. Best at 4–10.
3. *Storyteller games* (the Clocktower style): the moderator is a player-facing
   storyteller who keeps a "grimoire" of everyone's state, may feed false information to
   poisoned or drunk players, and balances the game as it runs; dead players keep
   talking and get one last vote; late arrivals join as "travellers". Rich, but leans hard
   on a skilled storyteller. Needs: a moderator view (have) with notes on each seat and
   reminder tokens, plus a night order sheet. 5–20 players.
4. *Team missions* (the Resistance style): no elimination; a hidden minority of spies
   sabotages missions; leaders propose teams, everyone votes on the team, team members
   secretly pass or fail the mission. 5–10 players, 30 min. Needs: a secret per-person
   choice revealed only as a shuffled tally (a new table op), team proposals and an open
   vote (polls).
5. *Odd-one-out* (the Spyfall/Chameleon style): everyone but one knows a secret word or
   place; questions go round; the outsider tries to blend in or guess it. 4–10, 10 min.
   Needs: a deck of words dealt as hands with one blank (have), a timer.

**Roles, by what they do** (our names; the same jobs appear in every edition)
- *Information:* the Seer (learns one player's side each night), the Sleuth (learns
  whether two chosen players are on the same side), the Mortician (learns the role of
  the last player eliminated), the Witness (learns who visited one player), the Early
  Riser (one night: looks at their own card at dawn: has it changed?).
- *Protection:* the Healer (saves one player each night, never the same twice running),
  the Bodyguard (dies in place of the one they guard), the Priest (gives a once-a-game
  shield).
- *Killing:* the wolves (one shared kill a night), the Hunter (takes someone down when
  eliminated), the Witch (one save and one kill per game), the Vigilante (a village
  member with one night kill: risky for the village).
- *Confusion:* the Trickster (wolf side; seen as village by the Seer), the Drunk (thinks
  they're a village role; their information is wrong), the Mimic (copies another
  role's action), the Swapper (one night: swaps two other players' cards unseen), the
  Thief (one night: swaps their own card with another player's and looks at it).
- *Third sides:* the Tanner-style fool (wins only if voted out), the Lovers (two linked
  players: if one dies, so does the other; win together whatever their sides), the
  Cult Leader (converts one player a night), the lone wolf (wins only as the last wolf).
- *Plain:* Villagers, and a Mason pair who know each other (cheap trust for the village).

**Balance, worked out by us**
- *Parity counting:* the wolves win when they equal the rest. So what matters is how many
  days the village can afford to be wrong: (village − wolves) / 2, roughly, minus a night
  kill each night. Two wolves in five is one bad day from losing; that's why small
  classic games feel cramped.
- *Wolves:* about one per four to five players (2 at 7–9, 3 at 10–13, 4 at 14–18).
- *Information versus numbers:* every reliable information role is worth about one
  extra villager, every confusion role takes some of that back. Our decks give each role
  a weight (plus helps the village, minus helps the wolves) and the set-up picker keeps a
  game's total near zero, with the weights published so players can argue about them.
  The weights are ours, tuned by play; no edition's numbers are copied.
- *Below 7 players:* classic play isn't fair (simulations agree: 6 favours the wolves,
  7 is closest to even, 8 favours the village). Under 7, offer the one-night style
  instead, which is built for 4–10.
- *Tension, not a list of powers:* a good set-up has one or two roles that make claims
  dangerous (a fool, a trickster), at most one confirmed information source per side,
  and a reason for wolves to talk in the day. Themed sets (a village, a ship, a space
  station...) with 10–14 roles each beat one big catalogue.

**Ready-made set-ups to ship** (classic, our roles): 7: 2 wolves, Seer, Healer, 3
villagers. 9: 2 wolves, Trickster, Seer, Healer, Hunter, Masons ×2, 1 villager. 12: 3
wolves, Seer, Healer, Witch, Hunter, Masons ×2, fool, 2 villagers. 16: 4 wolves (one a
Trickster), Seer, Sleuth, Healer, Bodyguard, Witch, Hunter, Masons ×2, Lovers on any two,
fool, 2 villagers. One night (players + 3 centre cards): 5: 2 wolves, Seer, Thief,
Swapper, Early Riser, 2 villagers; add the fool and a Mason pair from 7.

**Other party games that suit voice plus the table** (folk games, free to use; or ideas
we can make our own version of)
- *Words:* Twenty Questions; Contact (one player holds a word, others hunt it by
  "contacting" on clues); Fishbowl/Celebrity (three rounds: describe, one word, act it:
  on camera); Taboo-style forbidden words (our own word lists); a Codenames-style team
  grid (the idea is free, the name isn't: ours with our own word list).
- *Drawing:* the folded-paper telephone game (draw, describe, draw...: free folk game; the
  published versions' names aren't), and guess-the-drawing (Pictionary is a trademark;
  the game isn't). Needs a shared drawing canvas on the table (new).
- *Bluffing:* Liar's dice (folk: the table has dice and cups), Cheat (folk card game),
  Two Truths and a Lie, Wink Murder (folk; on cameras: the "winking" is a private ping).
- *Deduction and cooperation:* a Hanabi-style hidden-hand cooperative (the idea is free;
  our own deck), Mastermind-style codes, a Just One-style clue game.
- *Out:* anything whose fun is its licensed content (trivia from a brand, Cards Against
  Humanity's text: CC BY-NC-SA, non-commercial only), and Secret Hitler's material (also
  NC).

**What the table still needs for all this** (beyond 12.9's list; sizes rough)
- A night order the narrator (rules module) or a human moderator steps through. *Medium.*
- Seat notes and reminder tokens visible only to the moderator. *Small.*
- A secret choice shown only as a shuffled tally (missions). *Small.*
- A round timer everyone sees. *Small.*
- A shared drawing canvas (drawing games). *Medium.*
- Night muting of a call by the moderator, unmuting roles in turn. *Medium.*

**Suggested order:** one night first (short, fits small groups, needs little beyond today),
then classic with a human moderator, then team missions and the odd-one-out game, then
the narrator, then drawing games. Art per 12.9.

Sources: [werewolv.es on balancing](https://werewolv.es/how-to-balance-a-werewolf-game);
[werewolv.es on small groups](https://werewolv.es/small-setups/how-to-play-werewolf-with-low-player-numbers);
[Optimal strategy in the Werewolf game (arXiv 2408.17177)](https://arxiv.org/html/2408.17177v2);
[Andrew Plotkin's original Werewolf page](https://www.eblong.com/zarf/werewolf.html);
[Blood on the Clocktower (Wikipedia)](https://wikipedia.com/wiki/Blood_on_the_Clocktower) and
[its travellers and fabled](https://bloodontheclocktower.com/pages/travellers-fabled);
[Party game (Wikipedia)](https://www.wikipedia.org/wiki/Party_game);
[Games for Everybody (Project Gutenberg, public domain)](https://www.gutenberg.org/ebooks/8439);
[The Traditional Games of England, Scotland, and Ireland (Project Gutenberg)](https://gutenberg.org/files/41727/41727-h/41727-h.htm).

### 12.11 Loading Tabletop Simulator mods (the owner's wish, 2026-12-23; to talk through later, nothing decided)

**The wish:** once the table has a 3D mode, someone with a Tabletop Simulator (TTS) mod loads it in Eris like a board game
taken out of its box, with full compatibility if that can be done: from the Steam Workshop, from anywhere on the internet it points to, or from
files kept on their own PC. Eris would read the mods through a compatibility layer of its own, using nothing of TTS itself.

**To find out before that talk** (none of it checked yet):
- *Legal:* reading another program's file format with our own code, against copying anything of TTS; Steam's terms for fetching
  Workshop files outside Steam; and the mods themselves: many hold publishers' art and rules that whoever made the mod had no
  right to share. What it means if only the player's own PC loads them, or if a server passes them on or keeps them.
- *Technical:* how much of a mod is plain data (pieces, places, pictures, 3D models), and how much is scripts (Lua), which full
  compatibility would mean running, safely shut in; models packed for Unity, the engine TTS uses, which other programs
  don't read easily; how many mods work without those two.
- *Privacy and cost:* pictures fetched from strangers' sites show them the player's internet address; mods can be very big; who fetches and
  who keeps them (16.55's principle, and servers stay slim).
- How it fits with Eris's own game packs, and what a first useful step would be short of full compatibility.

**The direction (the owner, 2026-12-24):** compatible with the format, not a copy of Tabletop Simulator. Eris reads what a player
already has on their own PC or has exported themselves, takes the parts that aren't TTS's own (pieces, pictures, models, where things
stand), and leaves the rest. Eris never fetches anything from Steam.

**What the concern really is** (Steam's agreement and TTS's EULA read 2026-12-24; not legal advice). Three separate things:
1. *Steam's servers used by other software:* doesn't arise, as Eris never contacts them.
2. *The contract of whoever downloaded the mod.* Steam's agreement doesn't tie Workshop items to one program. It allows personal,
   non-commercial use and forbids copying or making "derivative works" without Valve's consent (2.A, 2.G). It binds
   Steam's users, not makers of other software. Read strictly, a player who converts someone else's Workshop mod may break
   it, exported first or not; Valve's lawyers told Tabletop Club's author as much. TTS's EULA says nothing about using saves in other
   programs; it forbids taking the game itself apart, and says what's made with its modding tools should be for TTS only. The mod's
   own maker, or files from elsewhere, are the clear cases.
3. *Copyright in the pictures and rules inside,* often a publisher's, whatever the program. The one that matters most to Eris: reading
   them on the player's PC is one thing, Eris or a server keeping or handing them out another.

**What follows for the design:** the import happens on the player's PC, from files there. Pictures and models go from
PC to PC to the others at the table, or each loads their own copy; never kept on or passed on by a server, nor offered in any
catalogue of Eris's (this fits 16.60 too). No scripts (Lua) and no Unity bundles at first.

**Others:** Tabletop Playground, a commercial game, has had such an importer for years: it reads the mods already in the player's
Documents folder, and leaves scripts, Unity bundles and layout to be done by hand
([its page](https://tabletop-playground.com/knowledge-base/importing-from-tabletop-simulator/)). Tabletop Club held back over point 2
([the discussion](https://github.com/drwhut/tabletop-club/issues/273)). A lawyer's look before release would settle what's left.

## 13. The Arcade (built in 0.8.0, removed 2026-11-30)

Built in 0.8.0 and taken out again at the owner's request: it didn't land (its own window
without browser controls, a close button that didn't respond). It may come back later; the
notes below are what was planned.

### 13.0 The plan as it was (2026-11-29)

Not built yet; more to discuss. Single player and multiplayer, through the streaming and
controller sharing Eris already has, with no new load on the server beyond a stream's.

- **A web emulator in Eris, on the host's PC:** EmulatorJS (GPL-3.0; libretro cores compiled
  for the browser: NES, SNES, Game Boy, Genesis and more). *Open the Arcade* opens it in a
  window, goes live with it, and gives players 2 to 4 the emulator's controller ports
  (players' controllers already arrive as virtual pads, which the emulator sees as normal
  ones). Single player is the same without players. The picture goes out the way streams do
  now (the direct link, or the call).
- **Playing games you own:** the host picks ROM files from their own PC, such as copies of
  their own cartridges and discs, and plays them alone or with friends' controllers. Before
  the first one, Eris says plainly: *"Only load games you own. Eris doesn't provide, download
  or share games: the file stays on your PC, and others see only the stream."* Eris never
  uploads, stores or passes the file on; players get the picture, as with any stream.
- **Free games:** a shelf of free
  homebrew whose authors allow sharing (GB Studio games, the gbadev catalogue, MIT/CC0
  homebrew on itch.io, the FSF's free ROM list), each licence checked; multiplayer ones
  first. itch.io (since 2013, new games daily, many free without an account) is the main
  place to find more.
- **Browser game sites (play in the browser, nothing downloaded or shared):** a launcher
  that opens a game site in a window on the host's PC and goes live with it, for single
  player or with players' controllers. Built-in picks are sites whose games are licensed:
  CrazyGames (since 2013, 4,500+ games) and Poki (1,500+), both free and without an account,
  with many two-player games; itch.io's browser games. Many such games read keyboards, not
  controllers, so players' controllers can be mapped to keys (player 1 WASD, player 2 the
  arrows, and so on).
- **Not built in:** sites that run commercial console ROMs in the browser without the
  publishers' permission (a notice about owning the game doesn't fix that: the copy those
  sites send isn't the one you own). Playing in the browser still sends the game to each browser, so
  they're unlicensed too, and they tend to be taken down. Eris doesn't list, link or fetch
  them; a host can still go live with any window of their own, as now.
- **To check before building:** each emulator core's own licence (some may forbid
  commercial use: include only those that allow any use); per-game controller layouts and
  which player gets which port; whether EmulatorJS's licence fits alongside Eris's.

## 14. The next pass (decided with the owner, 2026-11-29)

One big pass, pulling in as much as possible, then one release (tested with
`app/test-voice-outside.sh` first; nothing new in the code that connects a call). In order
of building, each part ready before the next:

1. **Tidy-up after 0.7.2:** check the new screens (screenshots of the app run hidden);
   when a call fails, the diagnostics record which public addresses and routes it tried (no
   home-network addresses); the server enforces the mic queue too; undo survives server
   restarts; *Move to...* in someone's right-click menu, and a note when moving ends their
   share; right-clicking a board also offers the table's menu.
2. **Tables only where added:** new rooms have no table until one is added (as now); the
   tables on existing rooms are taken off and what's on them deleted (the owner agreed).
3. **The table in its own window:** pop out the whole table to a window of its own, for
   full size; inside the app works as before.
4. **Seats and turns:** a game suggests a number of seats (2 for chess, 4 for Ludo); people
   sit in any free seat, and more can be added; the table turns your seat to the bottom.
   Turns go round the seats, with **End my turn**. A per-table switch: *Off* (anyone moves
   anything) or *Strict* (only the player whose turn it is moves things; others look, point
   and talk). Reminders: the End my turn button glows after you've moved; a sound when it
   becomes your turn (switchable); others can **Nudge** the current player. Redo beside undo.
5. **Boards and board games:** racks (others see how many, not which), bags, two-sided
   pieces, counters, a score sheet, a chess clock, rolling several dice with the total; the
   new kinds of board (12.8); all four groups of the first batch: Go (9, 13, 19), Reversi,
   Backgammon, Nine Men's Morris, Mancala; Chinese Checkers, Ludo, Snakes and Ladders; Shogi,
   Xiangqi, Hnefatafl; Four in a Row, Gomoku, Tic-tac-toe, draughts variants. Each with
   rules in a **Rules** panel, written for Eris: short and practical by default, fuller where
   a game's variants or depth call for it (judged game by game).
6. **Cards, chips, Poker, Mahjong** (12.8): coloured deck backs and combining decks, the
   pagat.com link, card packs, Dominoes, Mahjong, Poker. **Chips:** the table's creator picks
   per table: its own chips (gone with the table), or the server-wide wallets (bets come out
   of and go into each person's wallet). Wallets are kept per member on the server; the
   server's owner picks how they refill, from: a daily top-up to a set amount, a refill when
   empty, asking an admin, and resetting your own whenever you like (resets shown). Never
   bought, never cashed out.
7. **Game packs version 2** (12.8), with a new *Add game packs* permission everyone has by
   default; the piecepack.
8. **The Arcade** (13): up to 4 players.

Whatever doesn't fit stays for the pass after.

### 14.1 Built (2026-11-30)

All eight parts are on `next`, unreleased:

1. Tidy-up: call-failure diagnostics (diag.svelte.js `voice-connecting`/`voice-failed`,
   read from a timer; public addresses only); the server enforces the mic queue through
   LiveKit's UpdateParticipant (queue.go `enforceQueue`; never a token, never while
   joining; the app retries the microphone for 4 s when the turn comes); undo and redo saved
   with the table (games.go); *Move to...* in member menus; a board's menu has the table's.
2. Tables only where added: a one-time clean-up (`done_once` "tables-off-2026-11-29").
3. The table's own window: TableWindow.svelte (`#table?a=&r=`), opened with `noopener`
   and spoken to over a BroadcastChannel (Electron hung opening a same-process window, and
   a second `contextMenu.setup` broke window creation altogether).
4. Seats and turns: seats.go (free/strict, nudge, clocks follow turns).
5. Boards: the server describes them (boards.go BoardSpec), the app draws any; 26
   built-in games (gamesets.go) with rules (app/src/lib/rules.js); bags, two-sided pieces,
   counters, score sheets, chess clocks, dice totals.
6. Cards and tiles (cards.go): coloured backs, merging and sorting decks, deck variants,
   dominoes, Mahjong, Poker, the piecepack; chips (chips.go): per table or server-wide
   wallets with the owner's refill rules, never bought or cashed out.
7. Game packs v2 (packs.go): pictures stored by hash (redrawn like profile pictures),
   rules, author and licence; the server's library over HTTP (packs can exceed the live
   connection's 1 MB), your own in IndexedDB (packstore.js); packs from chat.
8. The Arcade: released in 0.8.0, removed afterwards (section 13).

*Controllers (2026-11-30):* the 🎮 button shows only in a call, next to Share, while the
whole screen is shared (the helper's share), and switches controllers on or off for it; the
older Go Live button outside calls (players on the direct link) is gone, and leaving the
call stops the stream.

Not done: a grid tool for making pack boards, the server enforcing game rules (12.5),
a licence-checked homebrew shelf (a link to itch.io for now).

## 15. The next update (decided with the owner, 2026-11-30)

- **Dev Notes #145-#152:** colour palettes (presets: the current one, Slate, Light, a few
  colours and popular themes; your own); the table's owner removes seats; always open a chat
  at the newest message; a "New" divider for messages since you last looked (cleared on
  typing, leaving, or clicking in the chat); the owner's server added to fresh installs
  during development; Up to edit puts the cursor in the message; Do Not Disturb (no calls,
  whisper notifications or sounds until it ends) and invisible members shown in the calls
  they're in; status messages.
- **Chat:** message search (a room or the whole server, by words, person or date); pinned
  messages; muting a room (all messages, mentions only, or nothing); link previews (a card
  with a page's title, picture and summary).
- **Hosting:** a VPN check: the server notices when a VPN keeps people from reaching it and
  tells the host what to do (DESIGN.md's VPN notes: turn it off while hosting, or exclude
  Eris).
- **Smoothing:** the rough edges listed after 0.7.2 and 0.8.0.
- **Chat extras:** text formatting (bold, italic, strikethrough, code and code blocks,
  quotes, spoilers); emoji by typing ":" and a few letters (the server's own too); room
  topics; copying a message's link (it jumps to the message); polls.
- **Free in Eris, Nitro on Discord** (the owner's picks, 2026-11-30): profile extras (About
  me, a banner, the card's accent colour), name styles (your own colour or a two-colour
  gradient) and role icons, and your own emoji on any server. Already free before this:
  4000-character messages, host-set upload sizes, moving GIF avatars and emoji, a separate
  name and picture per server, any number of servers, themes, HD Go Live. Not now: stickers,
  super reactions, a soundboard and entrance sounds, camera backgrounds, sharper call
  screen share (the last two touch the call's sending code).

### 15.1 What was built (where)

- Palettes: app/src/lib/palette.js (presets, applied before the first draw in main.js),
  AppearancePanel.svelte (Settings, Appearance). Hovers, scroll bars and links follow the
  palette.
- Chat: format.js (blocks and inline styles, never inside links), emoji by ":" (Chat.svelte,
  unicode-emoji-json slugs and a few common names), New line and settling at the newest
  message, room topics (rooms.topic, RoomSettings.Topic: nil keeps it).
- Find: server/find.go (messages.pinned; GET /api/search with from:, before:, after:, on:;
  GET /api/rooms/{id}/pins; "pin" over the connection), goto.js (message links
  eris://host:port/m/room/message#fingerprint, older messages load until it's there).
- Per-room notifications: conn.levels, kept on each PC (all, mentions, none).
- Link previews: first fetched by the server (server/preview.go); since 15.3 each app
  fetches its own (app/main/preview.js; the browser client: its own local server). The
  rules: refusing loopback, private, link-local and shared (CGNAT) addresses at connect
  time; 512 KB of a page, 3 MB of a picture (no SVG), kept 6 hours.
  LinkPreview.svelte; up to two a message.
- Polls: server/polls.go (polls, poll_votes; "poll-vote", "poll-end"), PollCard.svelte.
- Profiles: server/profile.go (members.profile JSON, members.banner, roles.icon; "profile",
  POST /api/banner), ProfileDialog.svelte; conn.nameStyle, conn.roleIcon.
- Your own emoji: app/src/lib/myemoji.js (IndexedDB on each PC; remembers which name and
  picture each server has it under).
- Hosting: server/vpn.go (the PC's way out to the internet is a VPN-like adapter: name or
  point-to-point), shown in the Host view.
- Smoothing: permissions now reach people already in a call (Hub.refreshCalls, applyCall
  with force, through LiveKit's UpdateParticipant as the mic queue does); the call's
  connection code is untouched. Not done: the pack board grid tool.
- Tests: server unit tests for each part (find, polls, preview, profile, vpn, the hub);
  test-e2e.sh checks formatting, a poll voted in and pinned, search, profile extras, and
  an invisible member still shown in the call.

### 15.2 After 0.9.0: one-ear voices and keys outside Eris (2026-12-01)

- **A voice in the left ear only (Dev Notes #159).** Strong noise reduction (RNNoise,
  `maxChannels: 1`) cleans only a microphone's first channel; a microphone that opened as
  two channels went out with the second silent. Seen in the listeners' diagnostics: the
  sender's track came with LiveKit's stereo settings (no DTX: a steady 50 packets a second),
  after the browser client returned with back-and-forward (his new session replaced the old
  one in place, so nobody heard him leave or join). Someone else leaving put it right
  (LiveKit renegotiates its single connection). It takes both: a two-channel microphone
  *and* Opus agreed as `stereo=1` (with a one-channel `stereo=0` encoding the two mix into
  both ears). A test on a throwaway server showed who gets `stereo=1`: whoever joins a call
  others are already in sends with `stereo=1` and no DTX even from a one-channel
  microphone (LiveKit's single connection shares Opus's settings with the received
  voices); the first one in sends `usedtx=1` without it. Now the microphone is asked for one channel
  (`#capture`, `channelCount: {ideal: 1}`) and `noise.js` mixes down to one before
  anything else and sends one; a test with a left-only two-channel source gives equal
  sound in both ears (0.9.0's gave nothing on the right).
- **Diagnostics** carry the microphone's channels (`mic_channels`, `mic_channels_sent`) and
  each audio track's agreed Opus settings (`fmtp`: `stereo=1`, `usedtx=1`), so a listener's
  log shows how a sender's voice arrives. The browser client sends diagnostics too (the
  relay lets `POST /api/diag` through).
- **Push-to-mute on NumLock worked only inside Eris.** The key reader (`eris-keys`) didn't
  know NumLock and stopped at once; the app fell back to its own window's keys without
  saying so. It now knows NumLock, the number pad's operators and Enter, Escape, Print
  Screen, the Menu and Windows keys. Settings says when a key can't be watched outside
  Eris, and while the reader watches the key the window's own key presses are ignored (a
  *Press to switch* key no longer switches twice). `app/test-keys.sh` presses the key on
  the app's hidden display (as a finger would, 100 ms) and checks each press switches once;
  safe while the owner streams. `app/test-voice-outside.sh` no longer refuses while a
  stream runs (it only joins calls, on its own ports).
- **Not done:** a key outside the browser client's tab (a web page can't see keys while
  it isn't focused).

### 15.3 Link previews from each app; the browser relay (2026-12-01)

- **Previews are no longer the host's job** (the owner's decision): each member's app
  reads its own, as when they open the link. The desktop app in its main process
  (`app/main/preview.js`, IPC `link-preview`): Node's HTTP with a DNS lookup that keeps
  only public addresses, IP literals checked too, every redirect (up to 4) checked again;
  512 KB of a page (gzip, deflate, Brotli), 3 MB of a picture, 10 s; the picture comes
  back as a `data:` URL; kept 6 hours. The browser client asks its own local server
  (`-browser-dir`), which serves `/api/preview` without a token to its own page only
  (browser.go checks the origin). A normal server has no `/api/preview` any more (apps
  before this get no previews from it).
- **The browser relay** (`remoteRequestKind`) now lets through what 0.9.0's chat needs
  from internet servers: search, a room's pinned messages, banners, and game packs (list,
  read, add, remove, their pictures, a table's pack). Tested with a real server behind
  TLS: search with its words, and the pinned list, through the relay.

### 15.4 Dev Notes #165-176: tables, Join voice, one way to play, the stream's settings (2026-12-01)

- **Tables are a room option (#165):** no ＋ Table at the top of a room. *It has a table*
  in the room dialog (when adding the room, too: the app sends `table-add` once the server
  says `room-created`), and **Add a table** / **Remove the table** on the room's right-click
  menu, for its owner, staff and those who manage tables (as the server checks). Off takes
  the table away with what's on it (asked first). 🎲 Table / 💬 Messages stays for looking.
- **Join voice beside the room (#170):** the hover speaker and the header's Join voice are
  gone; the selected room shows a Join voice button (Call for a direct message) in the
  rooms list; double-click still joins. **Messages float (#170):** the banners that pushed
  the window down (stream notices, call notes, errors, calls, asks to play, an outdated or
  stopped server) are a stack in the bottom right corner over the window; passing news
  fades after 9 s (an error while online after 12 s), questions and conditions stay.
- **Push-to-mute shows (#167):** while the key has you muted, the microphone track itself
  is muted (`#keyMute` in voice.svelte.js, outside `join()`), so everyone's member list
  shows it, as the Mute button. Push-to-talk at rest isn't shown as muted.
  `app/test-keys.sh` checks the other member sees each press.
- **Icons (#157/#168, #169, #158, #166):** the poll is Lucide's ballot box (outline); the
  camera button has no slash (its colour says on or off); the gear under the server list is
  gone (the one by your name stays; the welcome page has its own Settings button); "New" sits
  in the middle of the unread line.
- **One way to play (#174):** the Settings choice between the call and the direct link is
  gone, and the old choice is cleared; *Ask to play* goes through the call only, and says to
  join the call when you aren't in it. The helpers' direct lane stays for stream tests (and
  the e2e test's plain watch) only.
- **The stream's settings (#175):** Settings, *Your stream*: resolution (1440p to 480p),
  bitrate (2 to 30 Mbps) and frame rate (15 to 120 fps), each by hand or automatic, and one
  Automatic for all three (kept in `eris-stream-quality`). The app sends `quality`
  {height, kbps, fps; 0 = automatic} to the host helper before it publishes and on every
  change. In `livekit.go`: what's by hand stays; automatic bitrate follows the watchers'
  reports as before; automatic size is the biggest clean at that bitrate; automatic frame
  rate is the capture rate, or 30 when even 720p at full rate would be under 0.04 bits a
  pixel (about 2.2 Mbps). With the bitrate by hand, the trouble auto would have reacted to
  is noted every 5 s instead; a hand-set size the encoder can't keep up with is noted every
  30 s. Every change ("settings: ..."), with the watchers' figures in the log every 2 s and
  the encoding time, goes to the stream's summary and log in the server's diagnostics.
- **A player's round trip (#176):** while playing through the call the app pings the
  helper (`eris-ping`, data channel, lossy) once a second and it answers at once
  (`eris-pong`, with its encoding time and frame rate). Input to screen ≈ the ping + half a
  frame (waiting for the next capture) + encoding + the player's arrival-to-decoded time;
  not the game's reaction or the display. Shown in the game bar and in Media info, sent to
  the helper with each report (its log), and in the player's summary (`input_to_screen`).

### 15.5 The direct road: playing straight between the two PCs (2026-12-01)

*Replaced the same day by 15.6 (everything peer to peer, no call for shares, no fallback);
kept for its reasoning. What carried over: the helper's direct connections, the router
forward, the server's STUN answer, the shared measurements, the input changes.*

The owner's request after 0.9.2: playing should skip the call's relay whenever it can,
since every millisecond counts (as the host, the relay is on the host's own PC, which
still costs a little on every frame and press). LiveKit has no peer-to-peer mode, so the
same pieces run over a second WebRTC connection; nothing changes on screen.

- **Player** (`app/src/lib/direct.svelte.js`): once let in (playing through the call),
  the app offers a direct connection (video and sound to receive; data channels
  `eris-pad`, `eris-stats`, `eris-ping`, unordered and never re-sent) through the server
  (`direct-offer` / `direct-answer` signals; the host app hands it to its helper). When
  the first frame has arrived that way, the game view shows it (`GameView.svelte`, a plain
  video element), the call's copy is unwatched, and the controller (`pads.js`), reports
  and pings go direct (`playstats.js` is shared with the call's reports). If it can't
  connect within 10 s, or drops, the call's copy is watched again. The game bar says
  *direct* or *through the call*; the player's summary has `direct_share` (% of seconds
  direct) and `direct_route` (candidate types and round trip).
- **Host helper** (`helper/cmd/ptsend/direct.go`): its own WebRTC setup on UDP
  `-udp-port + 1` (7402; dev 7412; tests 7422), which it asks the router to forward
  (`helper/internal/portmap`, from `server/nat.go`; not in tests: `-router=false`), with the
  router's internet address as a candidate. Each direct player gets the same encoded
  frames as the call (one encoder), written to them first; the game's sound too. Their
  reports join the call watchers' in the quality control. While someone plays directly
  and nobody has watched through the call for 5 s (no report or picture request from the
  call), frames aren't sent to the call at all, so the host's upload carries only the
  direct copy; a call watcher's request for a picture (LiveKit's PLI on a new
  subscription), or its "want" report when nothing arrives, brings the call's copy back
  with a keyframe. `sig.CallCodec` is H.264 labelled `42e01f`, as the call's track.
- **Hole punching** (`server/stun.go`): the server answers STUN Binding requests itself
  on UDP at its TCP port number (forwarded with the others, `nat.go`), so both sides
  learn the address their router gives them, with no outside STUN server. pion gathers
  those on ports of their own beside the forwarded one (pion/webrtc 4.2.29 doesn't pass
  ICE's shared-port STUN option through, and doesn't need to).
- **Input:** each change is sent three times (now and on the next two 4 ms reads, the
  same packet; the helper applies a sequence number once), and the app's timers aren't
  slowed in the background (`backgroundThrottling: false`).

### 15.6 Shares only peer to peer (2026-12-01)

The owner's decision: for now, every share (a whole screen, one window, a game) goes only
peer to peer, straight from the sharer's PC to each watcher and player, to remove any
overhead from the server; the server only introduces PCs and says who shares what. Voices
and cameras stay on the call (LiveKit). (Cameras went peer to peer too: 16.1.) No relay and no fallback until this has been
tested: when two PCs can't reach each other, Watch says so.

- **Who shares what:** the hub keeps `shares` (member, kind `screen`/`window`/`game`/`app`,
  room): `{"type":"share","on":true,"kind":...,"room_id":...}` from the app, only for the
  room whose call the member is in, ended by leaving that call or disconnecting; in
  `hello` (rooms the member can see) and to the room on change. Shares count as streaming
  (no self-update meanwhile). `server/share_test.go`.
- **Sharing** (`voice.svelte.js`): the picker (`SharePicker.svelte`) gives a screen or a
  window (`-window <X11 id | HWND>`, from Electron's `window:<id>:0`) to the helper, which
  streams with no call (`p2p-start`, `livekit.go` `startP2P`): its encoder loop, quality
  control and hand settings as before, every frame written to each connected watcher
  (`direct.go`). Window capture: Linux x11grab `window_id` (the window's own size,
  re-measured when capture fails after a resize); Windows FFmpeg 8's `gfxcapture` by
  `hwnd`, fitted into the screen-shaped picture (`resize_mode=scale_aspect`, padded):
  untested on real Windows. The browser client (no helper) sends its own capture from the
  app (`AppShare`, Chromium's encoder, one per watcher). Nothing of a share is published
  into the call any more; an older app's share in the call isn't received.
- **Watching** (`peer.svelte.js`): Watch offers a direct connection (`watch-offer` /
  `watch-answer` / `watch-end` signals; the sharer's app passes offers to its helper as
  `direct-offer`, or answers itself for an `AppShare`). The stage shows the plain track
  (`attach` takes either kind); its sound plays from an audio element (volume up to 100%
  for now); Media info reads the connection's stats. When the share ends, watching ends
  quietly; when the connection fails or drops while the share goes on, the app says so.
  Your own helper share's preview is a connection to your own helper (no server).
- **Playing:** asking and letting in are signals as before; the player watches the share
  peer to peer if not already, and its controller (`pads.js`), reports and pings go on
  that connection only.
- **The encoder (the owner's requirement):** NVENC is tried first (three times, as a busy
  driver can refuse a moment); once a graphics-card encoder has worked in a stream, a new
  picture size retries only it, never the processor (`avenc.Hardware`, both systems). The
  helper says which encoder it uses (`encoder` message; the summary's `encoder`).
  Measured: the owner's PC used `h264_nvenc` in every stream on 2026-12-01; a 640x400
  window on a virtual screen: NVENC, 60 fps, 1.4 ms a frame.
- **Cost:** the sharer uploads one copy per watcher (one encode for all).
- **Latency notes (game e2e, one PC, no graphics card for decoding):** the player's
  receiver showed no loss, no re-send requests and even frame spacing; its own target
  averaged ~12 ms. Two things held the picture back and are fixed: the played game was also
  drawn as the room's stage behind the game view (drawn once now: the session average
  wait went from 17 to 10 ms, arrival to decoded from 23 to 16 ms); and the game's sound
  shared the picture's stream, so Chromium could lip-sync the picture to the sound's
  larger buffer (the sound has a stream of its own now). The test logs the receiver's
  figures ("receiver figures") for comparison.

### 15.7 Stream settings worked out up front, then held (2026-12-01)

*(Since 16.50 the line is tested once for each pair of connections, not for each first
watcher.)*

The owner's decision: no adjusting during a stream ("we don't want to be jumping around").
Automatic settings are worked out once from what both PCs report and one line test, set,
and never changed while anyone watches; if the equation is off, it is tuned between tests.
The owner chose a short line test before the picture over guessing the line's speed
(typed-in speeds, the router's report, or the last stream's record).

- **When:** the first watcher of a peer-to-peer share (not the sharer's own preview).
  Their app sends its PC's specs with `watch-offer` (`app/src/lib/upfront.js`
  `viewerSpecs`); when the connection is up, the sharer's helper tests the line on the
  watcher's `eris-probe` channel (unordered, never re-sent) for 1.5 s, as fast as SCTP's
  congestion control lets it, with ~150 ms of data queued at most; the watcher's app
  answers with the fastest 200 ms (`LineTest`). Then the settings are set, the encoder
  restarted at them, and only then does the picture go to the watcher (~2 s in all).
  Later watchers get the same stream untested. When nobody watches, the next first
  watcher gets a fresh test.
- **Inputs:** the watcher's screen (device pixels) and its refresh (from the browser's
  frame timing), whether its graphics card decodes the stream's H.264
  (`mediaCapabilities.decodingInfo` `powerEfficient`), its cores; the sharer's capture
  size and rate (`-fps` = its screen's refresh, up to 120), its encoder (graphics card or
  processor) and its measured time a frame; the line test; the game's sound (128 kbps).
  The round trip and the route are recorded.
- **The equation** (`helper/cmd/ptsend/upfront.go`, tested in `upfront_test.go`):
  - frame rate F = min(capture rate, watcher's refresh);
  - bitrate ceiling B = 0.5 x line - sound: an average frame (B/F bits) then leaves the
    line in half a frame's time, so frames don't queue behind each other (and the picture
    isn't adjusted later, so it needs the margin); 8 Mbps when the test didn't answer;
  - tallest picture Hc = min(captured height, the watcher's screen in the captured shape,
    1080 when either end codes on the processor, 720 for a processor decoder with fewer
    than 4 cores, the height the encoder makes in half a frame's time);
  - the biggest picture <= Hc with at least 0.05 bits a pixel at F; none: 30 fps; none:
    the smallest (360 lines). Frame rate is kept over size (each frame's wait is latency);
  - bitrate = min(B, 0.1 bits a pixel x W x H x F): beyond that more bits don't show, and
    fewer leave the line sooner.
  - Anything set by hand in Settings is used as it is.
- **Held:** `livekit.go` keeps the result (`lockH/lockKbps/lockFPS`); peer to peer, the
  control loop never changes bitrate, size or frame rate: trouble in watchers' reports
  (loss, freezes, a growing wait, the encoder too slow) is only noted in the diagnostics.
  The stream's summary has `upfront`: the inputs, the line test, the result and why.
  The sharer's card shows the settings and the line's speed.
- **Measured:** the line test between two connections on one PC with a simulated line
  read 4.6 Mbps on 5 and 18.2 on 20 (about 91%), in 1.75 s (`linetest_test.go`).
  Not yet tried between two homes.

### 15.8 Dev Notes #182, #186-191: the media area, messages, controllers offered (2026-12-01)

The first live test of 15.7 held its settings in both directions. Alex's share to Chunkatuff froze 17 times an hour,
against 42 for the same settings by hand on 0.9.3 and 145 for the adaptive control. Most freezes came with no loss:
data stalled, then arrived in a burst. That's the line pausing, not the bitrate. Then this pass, decided with the owner:

- **Pictures keep their colours (#182).** Every button brightened on hover (`filter: brightness(1.25)`), so a picture in
  a button changed: a screenshot's pale yellow turned white under the mouse. A button holding a picture now lightens
  its background behind the picture instead (app.css), and a chat picture gets an outline.
- **Join voice beside Send (#186):** the same shape as Send, just left of it; gone from the rooms list. *(Replaced by 16.44.)*
- **The share picker (#187):** only its list scrolls, so Share and Cancel stay in view however many windows are open
  (on Windows they were scrolled out of sight). Enter shares, Esc cancels.
- **Messages (#188), notes.svelte.js:** two kinds only.
  - Passing news is `notes.say`: one quiet line in the corner, gone after a few seconds. It covers the stream's
    notices, call notes, voice errors and server errors while online.
  - Anything that needs an answer, or is worth coming back to, is `notes.post` to **@Eris**, the app's own
    conversation at the top of the direct messages. It's kept on the PC, and its buttons work until what they answer
    is over. Examples: a controller offered to you, a missed call, the controller driver to install.
  - Only conditions stay as banners: an outdated server, your server not running, a connection's trouble while
    offline. So do the two questions that can't wait: a call ringing, and an old-style request to play.
- **Controllers are offered by the host (#188).** The host right-clicks someone in their call and picks *Share
  controller* (memberMenu.js). The signal `controller-offer` puts Accept and Decline in the player's @Eris. Accept joins
  as before (`offer`, with lk), and the host lets an offered member in without asking. The other signals are
  `controller-declined` and `controller-withdrawn`. 🎮 shows only while someone has the controller, or an offer is
  waiting, and pressing it takes every controller back. There's no *Ask to play* and no live card any more.
- **The media area (#189).**
  - While you're in a room's call, everyone in it has a tile: their picture, or their camera. Speaking shows as a green
    ring round the tile and the picture, as in Discord; the rooms list rings the small picture too, with no lights any
    more.
  - Every share has a tile of the same size, with Watch on it. Several shares can be watched at once: `voice.watch` no
    longer stops the last one, and peer.svelte.js keeps a `watchers` map, one Peer per share. The controller goes to
    the Peer marked `playing`.
  - Click a tile to see only it, and click again to see everyone; a share just watched is shown alone. The tiles are
    the biggest 16:9 that fit.
  - The bar's buttons end with minimise (back to everyone), then fullscreen rightmost.
- **Native controllers (#190).**
  - The helper already drives the controller driver itself (internal/vigem: no DLL). What was missing was the driver.
    Eris now ships ViGEmBus 1.22.0's own signed installer (build-windows.sh checks its SHA-256; BSD-3, its licence
    beside it).
  - main.js runs the installer elevated and quiet the first time a host shares a controller, and Windows asks for
    permission. A refusal leaves an *Install the driver* button in @Eris.
  - Writing a driver of our own would need Microsoft's signing: decided against.
  - Input no longer waits on the stream's lock: each player has their own.
  - Each input is timed from arriving to the virtual controller having it. The timing goes to the player in the pongs
    (Media info: *On the host*) and to the session summary (`input_here_ms`: median, 95th percentile, slowest).
- **Held really means held (#190, the question):** in P2P, the once-a-second control only writes notes. Only the
  sharer's own changes, or everyone stopping watching, change the settings. NVENC runs CBR, with a buffer of about a
  frame.
- **Stream settings on your preview (#191):** right-click your own share's tile, or its ⚙, for StreamQuality.svelte.
  It's the same piece that Settings, *Your stream* uses.
- **Found in the test:**
  - A watcher's screen size came from `screen × devicePixelRatio`, which includes Eris's zoom: 2560x1440 at 97.5% came
    out as 2496x1404. Electron's display size now gives the real pixels (`screen-specs`).
  - Windows NVENC padded CBR with filler data, which pion drops: 12.2 Mbps encoded, 2.5 Mbps sent. This one is left
    for later; the picture isn't affected.

Smoothing, the same day:
- The members list no longer offers *Ask to play*. It shows only *Stop playing* while you play someone's game.
- **Watching several shares:** a watcher sends `busy` with its specs, which is what it already receives from other
  shares. That share's line test ran beside them, so it measured what's left. The equation keeps half of that, and
  also keeps everything together within 75% of the whole line (`upAllShares`). On a 22 Mbps line, the second share gets
  5.5 Mbps and the third gets the least (360p30). The test itself still fills the line for 1.5 s, which the streams
  already watched feel once.
- With only pictures in the media area (no camera, nothing watched), it has its own shorter height, 170 pixels by
  default, dragged and kept apart from the videos' height.
- @Eris notes:
  - A note whose buttons were lost to a restart says so.
  - The helper's warnings replace each other rather than piling up.
  - The corner points to it with "· see @Eris".


### 15.9 Calls from outside broke after the 0.10.0 restart: the cause (2026-12-01)

After the server updated itself to 0.10.0, a member outside the host's home could sign in to LiveKit but never connect.
His checks to the media port got no answer, while the host's own PC connected fine. The server code was the same as
0.9.4's.

A packet capture on the host showed why:
- His checks arrived on the host's real address and were never answered.
- LiveKit's own checks to him left with their source port rewritten.

LiveKit opens its media port on every address the PC has, including Docker's bridges, advertises them all as node_ip,
and serves each caller from just one of them, picked afresh at every start. When the pick is a Docker address:
- outside callers' checks arrive on the real address, where nothing listens for them;
- LiveKit's own checks leave through Docker's masquerade, which rewrites the port.

The host's own PC reaches the Docker address directly, so it still connects. That's why calls broke with an update's
restart while nothing in the code had changed, and very likely why 0.7.0's did (3.2: no cause found then, and 0.7.1's
restart fixed it).

The fix, in server/voice.go `onlyLines`:
- `rtc.ips.includes` holds only the address the PC reaches the internet from (the routing table's answer; nothing is
  sent).
- `rtc.stun_servers` is the server's own STUN (stun.go), instead of LiveKit's built-in Google and Twilio ones.

The media area's person tiles also show only members the server has in the call: until now, a member whose sound
never connected still had a tile, marked muted.

---

## 16. After 0.10.1: the plan (decided with the owner, 2026-12-01)

This section is the running record of what's decided, what's built and what's left. When a
plan changes, change it here, and add a dated line to 16.9 saying what changed and why.
Nothing in this section is built until its status says so.

**Status:** *planned* (decided, not started) · *in progress* (on `next`, uncommitted or
unreleased) · *built* (on `next`, tested) · *released* (with the version).

| # | What | Status |
|---|---|---|
| 16.1 | The server carries only voices; cameras go peer to peer | released in 0.11.0; not yet tried between two homes |
| 16.2 | Watch-only streams re-planned when viewers come and go | released in 0.13.0 |
| 16.3 | Direct connections for practically everyone (no relay) | steps A (measuring) and B (recovering by themselves) released in 0.14.0 (16.18); the introducer in 0.15.0 (16.23) |
| 16.4 | The owner's server on a rented machine (VPS) | done: moved to a VPS on 2026-12-03 (ft.zapto.org points there); backups restored once to check |
| 16.5 | Storage and retention for every server | the owner's VPS limits decided; the wider model planned |
| 16.6 | Modules, then bots, then plugins | planned |
| 16.7 | OBS: a module making Eris a streamer's single tool | planned; no longer the first (16.53) |
| 16.8 | Licence: AGPL-3.0 | done: AGPL-3.0-or-later since 0.18.0 (16.32) |
| 16.10 | Who can learn whose internet address | decided; private mode released in 0.11.0 |
| 16.11 | Security: the accepted standard, at no extra cost | decided; items listed with their status |
| 16.12 | The server's daily self-check, reported in Dev Notes | released in 0.13.0, running on the VPS; reports go to Dev Notes |
| 16.13 | A server moving to a new name without breaking anyone's links | released in 0.13.0 |
| 16.14 | Everyone always on the newest Eris: updating is compulsory | released in 0.12.0 |
| 16.15 | Calls from outside never break again the way they did twice | released in 0.12.0; releases also stop on the call and network-change tests (16.18) |
| 16.16 | Temporary: system error logs in diagnostics (while Eris is being tested) | released in 0.13.0 (Windows untested) |
| 16.17 | Dev Notes #198–210 pass: chat drags, share sound over 100%, the voice leveller | released in 0.13.0 |
| 16.18 | After the move: YouTube titles, PC sound, share fixes, measuring and recovering direct connections, release checks | released in 0.14.0 |
| 16.19 | Going around a VPN, for every VPN | released in 0.14.0 (steps from each VPN's documents; Mullvad tried) |
| 16.20 | Who is in a call, checked by the server | released in 0.15.0; since 0.18.0 without LiveKit (16.34) |
| 16.21 | Sounds with character, heard first on the preview page | released in 0.15.0 |
| 16.22 | Tests wait on events; hidden polls; Electron 45 | released in 0.15.0 |
| 16.27 | Relays: members' PCs pass streams and voices on, never a server | in progress: passing on, and learning each member's upload, proven 2026-12-23 with simulated members; next who feeds whom |

**Order (the owner, 2026-12-07):** infrastructure first: the owner's domain (done 2026-12-07: erischat.net at Cloudflare; the owner's server is ft.erischat.net, DNS only, and Eris's own introducer default moved there on next; ft.zapto.org kept pointing at it until apps and links have moved), files in external storage behind signed links (with backups off the machine), cross-server DMs (16.26), call hubs (16.27). Werewolf/Mafia (12.9) later. Phone apps (17) and the phone camera much later, once big new features stop arriving: each platform adds upkeep.

| 16.26 | Friends, and messages across servers through home servers | the working plan, 2026-12-20; waiting for Chunkatuff's thoughts; not built |
| 16.25 | Voice only straight between PCs (Option C) | released in 0.16.0; the switch back to LiveKit removed in 0.18.0 (16.34) |
| 16.28 | Files in external storage behind signed links, encrypted by the apps | released in 0.17.0; in use on the owner's server, with nightly backups |
| 16.29, 16.30 | Shares: lost packets sent again, frames paced | released in 0.17.2 and 0.17.3 |
| 16.31 | Accounts: linking devices, merging, leaving, clean-up | linking released in 0.19.0 another way (16.36); merging done by hand; leaving and the inactive clean-up not built |
| 16.32 | Licence and free code signing | licence done; Windows builds run on GitHub since 0.23.0; meeting SignPath's conditions first, then the application: the list is there |
| 16.33 | Smaller releases, shorter tests | done, and kept to |
| 16.34 | Servers never carry calls | released in 0.18.0 |
| 16.35 | The web client, on Cloudflare Pages | released in 0.19.1 |
| 16.36 | One account everywhere: a key pair and one-time links | released in 0.19.0 |
| 16.37 | Two tracks: Eris and Eris Test | in use since 0.20.0 |
| 16.38, 16.39 | Code updates; others' programs from their makers | released in 0.20.0 |
| 16.40 | Never a silent wait | released in 0.20.0; files being sent in 0.20.1; the play view in 0.23.0 |
| 16.41 | The stripping pass | released in 0.20.1 |
| 16.42 | Controllers read by what their controls are | released in 0.20.2; confirmed with a GameSir T7 on Linux Mint |
| 16.43 | Voice & video lists the devices again | released in 0.21.0 |
| 16.44 | Voice buttons always there; panels resizable | released in 0.21.0 |
| 16.45 | The push-to-talk key comes back; old introducer name | released in 0.21.0 |
| 16.65 | Two settings windows: yours, and a server's; invites by right-click | released in 0.26.0 (2026-12-25) |
| 16.64 | Everything asked for and not built yet: the complete list | kept up from 2026-12-24 |
| 16.63 | Only members can read a community, not whoever has the machine | messages, files, private rooms, public/private and invites released in 0.25.0; names, pictures and room names next |
| 16.62 | Keeping history, or keeping people safe | being talked through, 2026-12-24 |
| 16.61 | Shared data nobody can look into unseen | the owner's design, 2026-12-24; for the 3D table and later modules |
| 16.60 | Modules put no load on servers; messages under the owner's one storage | the owner's rule, 2026-12-24; the table doesn't follow it yet; messages: proposed |
| 16.59 | Left in full screen when a stream is left (danny, #333) | released in 0.25.0 |
| 16.58 | Modules come from existing open-source software, not from scratch | the owner's rule, 2026-12-24; candidates listed, none chosen |
| 16.57 | Settings in a real window of its own | released in 0.25.0 |
| 16.56 | Publishing simpler and faster | done; 0.25.0-rc.1 took 3 min 22 s, 0.24.0-rc.1 about 6 min |
| 16.54 | A mute button on streams; hear how you sound to others (Chunkatuff, #327) | released in 0.24.0 |
| 16.53 | Modules as tabs in a room: the table, then files, then the whiteboard | the table and files released in 0.24.0; the whiteboard not started |
| 16.52 | A VPN switched on or off no longer cuts Eris off | released in 0.23.0; confirmed by the owner with Mullvad |
| 16.51 | Privacy page in the Windows installer; the introducer can be turned off | released in 0.23.0 |
| 16.50 | A share appears at once: no repeated tests, no waiting on routers | released in 0.22.0 |
| 16.49 | Side panels that hold what's in them; no needless retries (Chunkatuff) | released in 0.22.0 |
| 16.48 | Away that always comes back | released in 0.22.0; its one-time change taken out in 0.23.0 |
| 16.47 | No Eris is ever stranded: old apps can always update | fixed live in 0.21.0 (2026-12-19); the release check in use since 0.22.0 |
| 16.46 | Each panel sized by itself with Shift+wheel | released in 0.21.0 |
| 16.24 | After 0.15.0: Dev Notes #238-253 fixes and the audit | released in 0.16.0; backups off the machine and the domain in 0.17.0 |
| 16.23 | Hosting at home without touching the router | PCP, shared-address check, IPv6, the checklist, the introducer steps A and B (chat, files, tables, voice): released in 0.15.0; the introducer runs on the owner's server |

Order: 16.1 first (the owner's call: nothing should ever send video through a server they
pay for), then 16.4, then 16.3 and 16.2, then 16.5, then 16.6 and 16.7. 16.8 is done.

### 16.1 The server carries only voices; cameras go peer to peer

The owner's decision: the server introduces people, keeps the conversations and files,
and carries voices, which are small. Every picture goes straight between PCs: shares
already do (15.6), and now cameras too. **The server never carries a picture, not even
as a fallback** when two PCs can't reach each other.

- **The call refuses everything but voices.** LiveKit tokens allow only `microphone`
  (`sourcesFor`, perms.go). Camera and share sources are never granted, so even an older
  app can't send a camera or a share through the call. A helper's own token (`live=1`,
  unused since 15.6) is refused.
- **Who has a camera on:** the hub keeps `cameras` (member to room), like `shares`.
  - `{"type":"camera","on":true,"room_id":ID}` is accepted only for the room whose call
    the member is in, and only with the Camera permission there.
  - It ends with leaving that call, disconnecting, or losing the permission.
  - It's in `hello` (rooms the member can see) and goes to the room on change.
- **Sending:** the app opens the chosen camera itself, asking for 720p at 30 fps, with
  one connection per viewer (Chromium encodes one copy each).
- **Receiving:** as before, everyone in the call gets every camera automatically. Each
  app offers a connection to each camera in its call (`cam-offer`, `cam-answer` and
  `cam-end` signals). It's video only; the camera owner's voice stays on the call.
- **Settings:** a camera's picture is set by how many people receive it, and set again
  each time someone starts or stops receiving it. Between those moments WebRTC's own
  congestion control may lower it if the line can't carry it, which is allowed for
  watch-only pictures (16.2).

  | Viewers | Picture | Most per viewer |
  |---|---|---|
  | 1–2 | 720p | 1.5 Mbps |
  | 3–4 | 540p | 900 kbps |
  | 5–8 | 360p | 500 kbps |
  | 9+ | 270p | 300 kbps |

- **When two PCs can't reach each other,** those two don't see each other's camera, and
  the tile says so. 16.3 is how that becomes rare.
- **Cost:** the camera owner uploads one copy per viewer. Eight viewers at 360p is about
  4 Mbps.
- **Both ends need the version with this.** An older app's camera button fails, because
  the call refuses it, and an older app doesn't see the new cameras.

### 16.2 Watch-only streams re-planned when viewers come and go

The owner's decision: two kinds of stream, two rules.

- **Play Together** (someone has the host's controller): unchanged from 15.7. Tested
  once, set, held. Only the host's own change in the settings changes it.
- **Watch-only** (screen and window shares nobody plays on, and cameras): set at the
  start, and worked out once more each time someone starts or stops watching. Nothing
  else changes them, except the network's own congestion control for cameras.

**Built (2026-12-01):** the helper keeps what the first plan was worked out from. When a
watcher's picture starts or a watcher leaves, it works the plan out again (`replan`,
direct.go), with the tested line shared by everyone watching now (one copy each). The
picture gets smaller as more watch, and bigger again as they leave. That happens only
then, never while someone plays, and settings set by hand stay. replan_test.go.

### 16.3 Direct connections for practically everyone

The owner's decision: never fall back on the server. Two PCs fail to connect when both
routers give out a new outside port for every place they talk to (some mobile networks,
ISPs that share one address among many homes, school and work networks). The tools, in
this order:

1. **IPv6.** The server's STUN answers on IPv6 too, and the apps offer IPv6 candidates.
   Most ISPs that share addresses give every home its own IPv6 address.
2. **Each app opens its own router port** (UPnP, NAT-PMP or PCP), as the server already
   does for hosting (`-router`).
3. **Port prediction for strict routers:** try a spread of likely ports at once.
4. **When all of these fail,** a clear note saying which side's network blocks it and
   what to change.

This covers shares, Play Together and cameras alike.

**Proposal, 2026-12-03 (researched, not decided, nothing built).** The owner asked for a
reliable way to connect directly, also behind VPNs, on the same network and behind two
routers, without a relay server. Voice stays on the server until there is one; video
never goes through it.

What's there now: the server's own STUN, local and router-seen addresses, all offered in
one go; a camera that fails is tried twice more. Whether IPv6 already works has not been
checked (WebRTC offers IPv6 addresses by itself; the server needs an IPv6 address for
STUN, though a PC's own IPv6 address needs no STUN). Nothing records how often pairs fail.

No method reaches every pair without some relay. Tailscale, which does all of steps 1 to
4, reports well over 90% direct. In order of gain for the work:

- **A. Measure and explain.** Record each direct attempt (worked or not, the kind of
  addresses, how long), and have the app find out what its own network is like: ask STUN
  on two ports and compare the outside port. With one server address this misses some
  strict routers; a second address catches the rest. The tile then says whose network it
  is and what helps. No pictures, only results.
- **B. Better tries.** Try again when a PC's network changes (a VPN turned on or off, Wi-Fi
  to cable), check IPv6 end to end, and keep trying quietly instead of giving up after
  the third time.
- **C. Router ports (step 2).** The helper opens a port on the member's own router for
  shares; for cameras the app can keep WebRTC to a small port range (Electron has a
  setting for it) and open those. One open side is enough for most pairs. Doesn't help
  behind a provider's shared address, or a second router that doesn't allow it.
- **D. Many ports at once (step 3).** Only the helper can do this (Chromium can't), so
  cameras would have to go through the helper. The most work, for strict routers on one
  side; two strict sides stay hard.
- **E. A member as the go-between.** Where a pair still fails, a third member in the same
  call who reaches both passes the picture on. No server and no cost to the owner, but it
  uses that member's upload: opt in, limited, and encrypted so they can't see it.
  Tailscale added the same idea ("peer relays").

**VPNs.** No method gets through every VPN without port forwarding. Many pairs connect
anyway. Eris must not go around a member's VPN by itself: that would show the address
they're hiding. Where it fails, the app says so and suggests the VPN's own split
tunnelling, a "moderate NAT" setting where there is one (Proton has one), or turning it
off. The owner's experience with Discord is the yardstick (2026-12-03): it sometimes
won't connect with the VPN on, usually carries on when the VPN is turned on afterwards,
and sometimes loses a share's sound until reconnected. People with VPNs are used to that.

**Same network:** local addresses are tried already (16.11 keeps them). To be tested
between two PCs. **Networks that block UDP:** left unsupported for now (the owner,
tentatively).

**Suggested order:** A and B first, then look at real numbers, then C. D and E only if
the numbers call for them.

### 16.4 The owner's server on a rented machine (VPS)

The owner's own server moves to a rented VPS in the eastern US: a flat monthly price with
no traffic charges. The point is that it stays on and reachable with the owner's VPN on,
and that it proves Eris runs well away from a home PC.

- **Owner controls over the network already existed:** restart, stop, update, the log,
  the name and the icon all work from any PC with the owner's member token
  (/api/admin/*). Added for the VPS (built 2026-12-01):
  - **Storage** (the server's view, Settings): messages and files kept (days), the
    largest file, and files in total, from any PC (`POST /api/admin/settings`). Before,
    these were only in settings.json on the server's machine.
  - **The machine's ceilings** (`-limits FILE`, 16.5), which those settings can't exceed.
  - **The daily check** (16.12), with its room, the name's confirmation date, and
    *Check now*.
  - **No separate "remote server" setting was needed.** The router ports are a flag
    (`-router no`), and the Host view only ever shows a server on the same PC.
- **Setting up the machine:** `tools/vps-setup.sh NAME [GB] [MB]`, run once as root on
  the VPS (Ubuntu 24.04 or Debian 12). It:
  - adds an `eris` user that runs the server (never root), with its data in
    /var/lib/eris and its programs in /opt/eris, where it updates itself;
  - downloads the newest eris-server and LiveKit, checked against SHA256SUMS;
  - writes `/etc/eris/limits.json` (25 GB and 250 MB by default);
  - runs a systemd service (`-public NAME -router no -limits …`), with systemd's
    sandboxing on;
  - opens only SSH and TCP 7300, UDP 7300–7301 in the firewall;
  - turns on automatic security updates;
  - turns SSH password logins off, but only if a key is already in place;
  - runs a nightly backup of the database and the small things (pictures, keys,
    settings), keeping 7. Shared files aren't copied, since the disk would fill; the
    provider's included daily backup covers the machine.

  **Not yet run on a real VPS.**
- **The move:**
  1. A dry run on the VPS with a copy of the data, while the home server keeps running.
  2. At a time the owner picks: stop at home, copy the data folder once more (the TLS
     key moves with it, so join links keep working), start on the VPS.
  3. Point ft.zapto.org at the VPS, with the home dynamic-DNS updater turned off first.
     **First thing after the move** (the owner): set the IP at No-IP and confirm the
     name there, so its 30 days start fresh. Then mark it confirmed in the server's
     view (*I confirmed it today*), and pick Dev Notes as the daily check's room.
  4. The home copy is kept untouched until a week of normal use has gone well.
- **Never locked out:** an SSH key on the owner's PC, a second copy of it kept offline,
  the provider's web console, the owner role tied to the owner's Eris identity, and a
  nightly backup kept with a different company.
- **Claude keeps reading Dev Notes** (the owner's requirement): erisbot reads the room over
  the normal connection, as the Claude member (`erisbot read ROOM [AFTER]`). That works the
  same from anywhere: the address and the key stay the same, and no access to the machine
  is needed. The check list for the move includes reading Dev Notes from the VPS once.

### 16.5 Storage and retention for every server

**Today:**
- message retention in days (0 means messages aren't stored);
- file retention in days;
- largest file in MB;
- total storage in GB.

**To build:** one model for **messages**, **files**, and **images and media**:
- each can have a time limit (or forever), a size limit (or none), or both;
- when a limit is reached, the oldest go first.

**Kept forever whatever the limits:**
- avatars;
- the server icon;
- custom emoji;
- game pack pictures;
- pinned items (to settle).

**"Live only" file transfers:** the file goes straight to the people online at that
moment, and the server stores nothing.

A self-hosted server's owner sets these freely, with no caps from Eris.

**The machine's ceilings (built 2026-12-01, the owner's rule):** whoever runs the
machine sets hard ceilings in a file (`-limits FILE`: `{"max_storage_gb": 25,
"max_file_mb": 250}`). The owner's settings in the app can't go above them, and the
server holds to them even if settings.json is edited by hand (`clampTo`,
limits_test.go). The owner's VPS must never cost more than its flat ~€5 a month. Its
price includes unlimited traffic, so the disk is the one thing to hold, and the ceilings
hold it.

**The owner's ~$5 VPS (about 40 GB of disk), decided 2026-12-01.** These are set in the
server's settings when it moves (16.4), using the settings that exist today:

| Setting | Today (home) | On the VPS |
|---|---|---|
| Messages kept | 30 days | 30 days |
| Files kept | 30 days | 30 days |
| Files in total | 10 GB | 25 GB, oldest removed first |
| Largest file | 100 MB | 250 MB |

That leaves about 10 GB for the system, the database, three days of logs, and updates.
Avatars, emoji, the server icon and game pack pictures don't count, and are never removed.

### 16.6 Modules, then bots, then plugins

1. **Modules inside Eris:**
   - every feature gets a clear boundary in the server and the app: chat, files, voice,
     shares, tables and games, polls, and so on;
   - each declares its settings, permissions, messages and screens;
   - a server's owner can turn modules on and off (no board games, say);
   - done one module at a time, with every test passing after each.
2. **Bots:**
   - a bot API: bot accounts with tokens and permissions, a stream of events, and
     commands. The Claude Dev Notes tool (erisbot) is a first, small user of it;
   - a bot is any program, in any language;
   - a server can run bots itself, with limits on processing power and memory, so
     owners host their own bots with no outside service.
3. **Plugins in the app:** screens and tools added to everyone's app, sandboxed like game
   packs (in a frame, talking to Eris only through messages, asking for permissions). This
   is the riskiest step, so it comes last.

**Modules come from existing open-source software wherever that's possible** (the owner; 16.58 has the
rule, how to choose, and the candidates so far). In order of preference:
1. use their plugin system or API;
2. run them as a separate program next to Eris;
3. fork them;
4. only when nothing fits, write it from scratch.

A fork keeps our changes small, brings in each upstream release, and offers general
improvements back upstream, where the project's own rules allow it (16.58).

### 16.7 OBS as a module

No longer the first module, nor a room's tab (16.53, 2026-12-23), and what it means in full isn't settled: OBS itself,
something lighter that does the job, or more than one streaming module to choose from (16.58). As first written down:

The owner's aim (2026-12-01): OBS is **the first module** of the module system (16.6).
It widens Eris into a streamer's own tool, OBS's abilities built in and joined to the
community features, so a streamer has one simpler tool where today they have several.

How it gets there:
1. **First, OBS as it is:** OBS can already send its output over WHIP (since OBS 30). The
   Eris helper accepts WHIP on the PC itself only, and sends that picture into the direct
   share path. OBS's scenes, overlays and sources then go live in Eris, with no fork and
   no server traffic. Useful at once, and it shows what streamers use most.
2. **Then, built in:** OBS's engine (libobs) becomes the module's core, with Eris's own
   screens for scenes and sources, and the community joined to the stream. Chat, alerts
   for members, polls and the like on the overlay; going live to the call and (later)
   outside it. OBS is GPL-2.0-or-later, which fits Eris's AGPL-3.0 (16.8); changes that
   help OBS generally go back to it.
3. The module system has to exist far enough for this to be a module: 16.6 step 1 comes
   with it.

### 16.8 Licence

AGPL-3.0, decided by the owner on 2026-12-01. It allows forking GPL projects such as OBS,
and anyone who runs a changed Eris as a service has to publish their changes. Eris's
parts fit with it: pion (MIT), LiveKit (Apache 2.0), Electron (MIT), ViGEmBus (BSD-3).

It needs tinducvo's agreement first, since they own the copyright on their own commits.
Then: a LICENSE file and a line in README.

### 16.10 Who can learn whose internet address (open decision)

The owner's aim: once a server is rented rather than run at home, members should find it
nearly impossible to learn each other's addresses or reach each other's PCs, except
through Eris's own routes.

**What a server on a rented machine (a VPS) already gives:**
- **Chat, files and voices go only to the server.** Members see only the server's address
  for those, never each other's.
- **The host's home address is no longer in the join link,** and the host's router no
  longer has ports opened for the server.
- **Attacks on the server hit the provider's network,** which has protection against
  network attacks, not anyone's home.

**What it can't give while pictures and controllers go peer to peer:** two PCs that connect
directly must each know the other's internet address. That's how a direct connection works
(16.1, 16.3), and only a relay hides it, which the owner ruled out for cost.

Today, anyone you connect to directly can learn your address with developer tools:
- whoever watches your share;
- whoever receives your camera (everyone in your call);
- the people you play with.

An address gives a rough location (the town, usually) and lets someone flood your line.
It doesn't open your PC: Eris answers only connections it set up itself, encrypted and
checked.

**Join links (decided 2026-12-01):** a join link carries the server's address. That's its
IP, unless the owner sets a name of their own instead (the server's *Address* setting:
their own dynamic-DNS or forwarding name). That stays as it is for self-hosted servers. A
server on a rented machine may show that machine's IP in its links: it's not anyone's
home. The owner's own server keeps ft.zapto.org, pointed at the VPS.

**Decided (2026-12-01): a private mode,** a setting on each person's PC (Settings, *Voice &
video*). With it on, that PC makes no direct connections at all, so nobody learns its
address:
- no camera, no share, no Watch, no playing on someone's share;
- the cameras of others aren't received;
- chat and voice work as always, since both go only to the server.

It costs nothing, and it matches what's accepted elsewhere. Parsec exchanges the two PCs'
internet addresses by default and hides them only with its paid relay. Steam hides
addresses only by relaying, at Valve's cost.

**Earlier questions** (the owner's answers in 16.9). These are about the addresses of
members' own PCs, which direct connections exchange, not the server's address in join
links:
- whether to stop sending each PC's home-network addresses, which today go with every
  direct offer. **Left as is:** they're only seen by the people you connect to anyway, and
  hiding them can break connections between friends on the same home network (16.11);
- ~~whether people who want their address hidden can choose to~~: yes, with private mode,
  at no cost;
- ~~whether 16.3's step 2 (each app opening a port on its own router) still fits~~:
  decided 2026-12-01, keep it.

### 16.11 Security: the accepted standard, at no extra cost

The owner's aim: reasonable security, the standard and accepted kind, with no added cost
and no large new machinery.

| Area | The standard | Eris |
|---|---|---|
| The connection to the server | Encrypted, with the server's identity checked | Done: TLS, with the key pinned in join links |
| Signing in | Secret tokens, never passwords sent around | Done: member tokens |
| Too many tries | Limit how fast one address can try to join or sign in | Done (ratelimit.go): 10 joins per 10 minutes per address; after 20 unknown tokens in a minute, an address is refused before its token is looked at. The PC itself isn't limited |
| Direct connections | Encrypted, made only with people you chose to connect with | Done: WebRTC (DTLS-SRTP), only within your call, and Watch is opt-in |
| Your address to others | Seen only by those you connect to directly, with a way to opt out | Done, plus private mode (16.10) |
| The app | The window can't touch the PC, and links open outside | Done: Electron's isolation and sandbox, no Node in the page, navigation blocked |
| The rented machine | SSH keys only, a firewall open only on Eris's ports, automatic security updates, not running as root, backups kept elsewhere | **With the move (16.4)** |
| Updates | Downloads checked before use, from one place | Done: the self-update checks each download against the release's SHA256SUMS on GitHub (checked, not signed) |
| Knowing something's wrong | A daily check that reports | **16.12** |

Considered and left out:
- **Hiding home-network addresses in direct offers:** little gain, and it risks breaking
  connections between friends on the same network.
- **A relay:** costs the line it was meant to save.
- **Intrusion-detection services:** beyond the standard for a server this size.

### 16.12 The server's daily self-check, reported in Dev Notes

The owner's requirement: once the server runs on a rented machine, it checks itself once a
day, and anything wrong reaches the owner (and Claude) through the Dev Notes room.

**The checks:**
- **Its name** (ft.zapto.org, or whatever is in *Address*) still points at this machine.
- **The name won't expire soon,** where that can be checked. For a domain, the registry
  gives its expiry date (RDAP: public and free), and the check warns 30 days ahead.
- **Disk:** free space, and files against their 25 GB limit.
- **Voice is on,** and LiveKit answers.
- **The last backup** is less than a day old.
- **Its certificate and version.**

**The report:** when something is wrong, the server posts one message in the room picked
in its settings (for the owner's server, Dev Notes), as the server itself. It posts once
for each new problem, and again when the problem clears. Claude picks it up when reading
Dev Notes. Nothing is posted while all is well.

**Built (2026-12-01), in health.go:**
- It runs 2 minutes after start, then every 24 hours. *Check now* in the server's view
  runs it at once (`POST /api/admin/check`).
- **The checks:**
  - **the name:** it must lead to one of the server's own addresses (its way out, the
    router's internet address at home, or a public address of its own);
  - **free disk:** under 2 GB, or under 10%, is a problem;
  - **the files limit:** it must fit on the disk;
  - **voice:** LiveKit must be on;
  - **updates:** the last update check must not have failed;
  - **backups:** if `backup-stamp` exists, it must be under 36 hours old.
- **How it posts:** as the "Eris server" member (made on first use). It remembers what it
  posted in health.json, so restarts don't post things again.
- **The No-IP reminder:** for a free No-IP name, posted every day from day 23 after the
  marked confirmation until it's marked again, and more urgently from day 30. If no date
  is marked yet, it asks for one. No-IP only offers *Confirm* in the last 7 days, so it
  can't be confirmed earlier. The owner wants Claude to pass these reminders on when
  reading Dev Notes.
- Tests: health_test.go.
- The domain that ends the need to keep the name alive by hand comes "relatively soon"
  (the owner, 2026-12-01).

**The name itself needs a decision:**
- ft.zapto.org is a free No-IP name. Free names must be **confirmed by hand every 30
  days** (an email link, or a button in the No-IP account). Updates don't count, so no
  program can keep one alive.
- A rented machine's address doesn't change, so dynamic DNS isn't needed any more. The
  only job left is keeping the name from expiring.
- **The options:** keep confirming by hand (free, and the daily check warns once the name
  stops pointing here); No-IP's paid plan (no confirmations); or a domain of the owner's
  own, set once to the machine's address and renewed automatically by the registrar. A
  domain costs about $10–15 a year and is the usual answer.

**Decided 2026-12-01: keep ft.zapto.org as the default server's address,** by the owner's
rule: "if it's ever going to change at all, keep the link". A rented VPS keeps its address
through reboots and in-place upgrades. It changes when the server moves to another
machine, and that's planned: a bigger plan, or a dedicated machine as it grows. So:
- new installs keep `eris://ft.zapto.org:7300#…` (defaults.js), and links keep working
  through any later move, since the key moves with the data;
- the owner keeps confirming the name every 30 days. The daily check posts a reminder in
  Dev Notes on the 23rd day after the last confirmation (when No-IP opens its confirmation
  window), and warns as soon as the name stops pointing at the server;
- when the directory exists (the owner's later plan), the default server goes, and new
  installs are pointed at the directory instead.

**No-IP's terms (read 2026-12-01, noip.com/legal/tos):**
- Nothing forbids pointing a name at a rented machine.
- The free service is "for personal use" only, and commercial use is forbidden. The
  owner's own community server, free to its members, fits that.
- If that ever changes, No-IP's paid plan keeps the same name (and drops the 30-day
  confirmations), so links still don't change.

### 16.13 A server moving to a new name without breaking anyone's links

The owner's aim: at some point the owner's server moves from ft.zapto.org to an
Eris-named address, which makes more sense in links handed around. Machines change their
addresses, so links must always use a name, never an IP that may change. And a name
change must never leave members unable to connect.

**Today:** a saved server is its address plus the server's pinned key. The app never
updates a saved address, so changing the name would break every saved link.

**Built (2026-12-01):**
1. The server's *Address* setting (`-public`) is the name for join links. The server
   tells every app that name, with its port, when it connects (`hello`: `server.address`;
   not when the address only came from the router, which may change).
2. When an app reaches a server under another name, it copies the pin to the new name,
   checks the server answers there with that same key, and only then saves the new name,
   for its next start (`followMove`, App.svelte). Read markers and notification choices
   go with it. A name that doesn't answer yet (DNS not pointed) leaves the app where it
   was, and it tries again at the next connection. No other server can claim the name.
3. **The move:**
   - both names point at the server;
   - the owner sets the new name in *Address*;
   - every app that connects in the following weeks switches over by itself;
   - only then does the old name go.

   The daily check (16.12) can report how many members still came in by the old name.

**Rule for every server's links:** a name, never a bare IP that may change. A self-hoster
may still use their IP, as today.

### 16.14 Everyone always on the newest Eris

The owner's rule (2026-12-01): no connecting with an older app, so everyone stays on the
newest version and bugs are tested where they're fixed.

- **The app:** when a server is newer, it says *This server has been updated… Eris is
  updating itself now*, downloads the update, restarts into it and connects. There's no
  *Connect anyway* any more. If the update isn't out yet (the release may still be
  uploading), it looks again every minute. While it updates, nothing in the window offers
  to update or connect: not the usual update bar, not *Try again* (it retries by itself;
  owner's rule, 2026-12-06). A copy run from the source folder, or the
  browser client, says it can't update itself.
- **The server:** the app now says its version when it signs in (`auth`: `version`). An
  app older than the server, or one that doesn't say (every app from before this rule), is
  turned away with code 4004, "update Eris to X", and the app updates. Bots say
  `"bot": true` and aren't checked; erisbot does so. A development server (`-dev`) is never
  newer than an app, so tools/dev.sh and the tests are unaffected. `update_gate_test.go`.
- **When the update is ready, Eris restarts into it by itself** and connects to its
  servers again (the owner's rule). There's nothing to click, and on Windows the installer
  runs silently (`quitAndInstall(true, true)`: silent, run after). The AppImage replaces
  itself and starts again.
- **The update starts the moment a newer server is seen** (the owner's wording): before
  connecting, the app asks the server's version, and if it's newer, the download starts
  at once with nothing to click. Being turned away (4004) only catches an app that
  slipped past that check, and starts the same update.
- **The first time only:** apps up to 0.11.0 were built before this rule, and their code
  can't be changed after the fact. They see the newer server and show *Update to X*,
  which needs one click (their *Connect anyway* no longer gets them in). From the app with
  this rule onwards, every update starts by itself.

### 16.15 Calls from outside never break again the way they did twice

Calls from outside the home broke twice (0.7.0, 0.10.0), both times after a server restart,
because LiveKit served callers from a Docker address (15.9). The owner's rule: it must
never come back. The old voice-outside test couldn't see it: its server runs inside a
container, which has none of the host's Docker addresses.

- **Server test** (`TestLiveKitKeptToTheRealAddress`, voice_test.go): livekit.yaml
  (`liveKitConf`) must keep LiveKit to the one address the PC reaches the internet from
  (`rtc.ips.includes`), which must not be a container or VM bridge's (Docker, Podman,
  libvirt, Hyper-V/WSL). It must not look its address up elsewhere, must contain none of
  the PC's bridge addresses, and must use our own STUN, never Google's or Twilio's.
- **End-to-end check** (test-e2e.sh): the real server and LiveKit run on the test PC,
  which has Docker's networks. Each app logs the addresses the call's server offers it,
  and the test fails if any of them is one of the PC's bridge addresses.
- **Both were shown to catch it:** with the fix taken out, the server test failed, and the
  e2e test failed with two Docker addresses offered. With it in, both pass.
- **Releases:** tools/release.sh runs the server's tests before anything else, and a
  failure stops the release. The e2e and voice-outside tests are run before each release
  by hand (as now), since they need this PC and can't run while the owner streams.

### 16.16 Temporary: system error logs in diagnostics

The owner's decision (2026-12-01): while Eris is being tested,
diagnostics may include the PC's own error log around the time something went wrong.
That covers a share dropping, the helper ending abnormally, a game freezing, or a
graphics driver reset. Chunkatuff's "nvlddmkm" (NVIDIA's driver) note is the kind of
thing it would have caught.

- **Windows:** the System and Application logs, which an ordinary user can read with no
  admin rights (`Get-WinEvent` with a start and end time). Only a few minutes either
  side of the problem, and only the sources that matter:
  - graphics drivers (nvlddmkm, amdkmdag, igfx; "Display" events such as 4101, a driver
    that stopped responding and recovered);
  - crashes and hangs of Eris, its helper or the game (Application Error 1000,
    Application Hang 1002);
  - audio devices.
- **Linux:** the kernel's messages from the journal for the same few minutes
  (`journalctl -k --since --until`): NVIDIA's Xid errors, amdgpu and i915 GPU resets.
  On most desktops the user can read these; when they can't, it says so.
- **Who gets it:** the same opt-in as the rest of the diagnostics ("Help server owners
  fix problems"), going to the server the problem happened on and kept 14 days. The
  setting's wording will say it includes these.
- **Remove it when testing ends.** That's when a privacy review decides what,
  if anything, stays.

### 16.17 Dev Notes #198–210 pass (2026-12-01)

- **The voice chain** (the owner, after testers heard noise rise in pauses): Chromium's
  automatic gain is off (`autoGainControl: false`). It kept adjusting in the pauses and
  turned the background up. Our own leveller follows noise reduction (noise.js
  `#level`):
  - it adjusts only while you speak, aiming at about −24 dB;
  - it rises at most 6 dB a second and falls fast;
  - it stays within −8 to +18 dB, with a limiter after it;
  - the meter and gate read the sound before it, so the sensitivity setting means the
    same.

  The order is now: echo cancellation (first: it needs the microphone's sound as it is),
  Chromium's noise suppression (Standard only), RNNoise (Strong), the leveller, the
  limiter, and the gate. The leveller's lift is in the diagnostics (`mic_lift_db`).
  Listeners' *Even out voices* is unchanged.
- **Share sound** (#206, #208): since shares went peer to peer (15.6), their sound played
  through a plain audio element, which stops at 100%, with no evening-out. It now plays
  through the call's audio engine on the listener's PC (`#shareSound`): volume up to
  300%, evening-out when asked, the limiter, and silenced by deafen. It still comes
  straight from the sharer.
- **#207:** sliders had the text boxes' padding and border, so their thumb stopped short
  of both ends. That's fixed for every slider.
- **#198:** nothing can be dragged out of the app (pictures, links, videos).
- **#199:** a picture's hover area is the picture's own size.
- **#200:** the drop overlay shows only for files dragged in from outside, and goes as
  soon as dragging stops, even when the browser never says so.
- **#201:** attached files stay with their room, like typed text.
- **#203:** the right-click menu goes inside a fullscreen video, not behind it.
- **#204:** no hover hint while fullscreen.
- **#205:** no "back to everyone" button.
- **System error logs** in diagnostics, when a share drops or a helper ends badly
  (16.16).

### 16.18 After the move to the VPS (2026-12-05)

The server moved to the VPS on 2026-12-03 (16.4): ft.zapto.org points at it, the home
copy is kept for testing. Then, at the owner's word:
- **Dev Notes #228:** a YouTube link shows as the video's title and channel (in place of its address) (YouTube's oEmbed,
  read by each app, or the browser client's own local server, as any preview).
- **Dev Notes #220, PC sound:** a room option lets members mix what their PC plays into
  their voice, from a 💿 button in the call. The share helper captures the PC's sound
  without Eris's own (ptsend -pc-sound), a small worklet feeds it into the microphone's
  audio engine after noise reduction and the gate, so it goes and stops with the voice
  (mute, deafen, taking turns). Mixed, not a second track: nothing new for the server
  or LiveKit to allow. Desktop app only; the app honours the room's setting.
- **danny's dropped shares:** both ended with the window capture failing to reopen
  ("Generic error in an external library"). A capture that fails mid-share is now
  reopened for up to 20 s before the share ends. His encoder was Windows' Media
  Foundation, not NVENC, and the game froze while the encoder made 21–42 of 60 fps:
  the helper now logs why each encoder didn't open, and diagnostics say which graphics
  card and driver each app has, to find out why NVENC wasn't used.
- **16.3 step A, measuring:** the server answers STUN on a second port (its TCP port + 2,
  UDP 7302) only for a network check: each app asks both once a session and records in
  diagnostics whether its router keeps one outside port ("easy") or gives a new one per
  destination ("strict"), its IPv6 and its outside address. Direct connections log how
  long they took or failed after. A home-hosted server needs UDP 7302 forwarded for the
  check (the router forwarding doesn't ask for it); without it the result is "unknown".
- **Release safety (the owner's audit picks):** GitHub Actions checks every push to next
  and master (server vet and tests, helper and app builds); a release also builds the
  app and helper and runs the silent call test (app/test-calls.sh, now with PC sound),
  or doesn't happen; the nightly backup was restored once into a throwaway server on the
  VPS (all members, rooms and messages to that night, the same identity) and removed.
- **VPS:** UDP buffers raised to 5 MB (LiveKit's ask), UDP 7302 opened.
- **The table (12.9's first tools):** a private peek (the server sends the face to that
  player only; everyone sees "X looked at a card"), an unseen swap, and a moderator seat
  (Table.Moderator: their views carry face-down faces, marked "seen", and every hand's
  faces; picked by themselves when free, or by whoever runs the table). Hidden-until-ended
  polls still to do: polls are sent the same to everyone today, and would need sending
  per person. The nudge (it's your turn) never reached the table in the app: fixed.
- **Smaller:** PC sound always for the server's owner (any room); a posted picture keeps
  the chat at the bottom (its height arriving late no longer counts as scrolling up); a
  server whose certificate stopped matching says so ("its identity has changed") instead
  of retrying in silence; call stats in diagnostics once a minute or on a change, not
  every 10 s.
- **16.3 step B, recovering by themselves:** the app watches the PC's network addresses
  (every 3 s, nothing sent) and, when they change (a VPN switched on or off, Wi-Fi to a
  cable), remakes every camera and watched share at once and tells the other side to do
  the same (signal "net-change"; the server passes it on, so 0.13 servers already do).
  Cameras and watched shares that fail or drop are tried again while still wanted:
  after 2, 5, 10, 20 and 30 s, then every 30 s, for about 10 minutes. The voice
  reconnects by itself (LiveKit). Checked by app/test-netchange.sh (in the release gate).
  Not fixed by this: a VPN that won't let anything in (the strict kind) still stops
  cameras and shares going out; the network check (step A) shows when that's the case.

### 16.19 Going around a VPN, for every VPN (2026-12-05)

The owner's case, made general (never only for one PC or one VPN): with a VPN on, cameras
and shares often can't reach anyone (no relay, 16.3). The answer is the VPN apps' own split
tunnelling: Eris (all of it, and its helpers) outside the tunnel, everything else inside.
- **Found the same way for any VPN** (app/main/vpn.js): the route to the internet goes
  through a virtual adapter (Linux: no device behind it; Windows: not a hardware adapter;
  macOS: utun/ipsec/ppp). Named by the adapter, else by its running app: Mullvad,
  NordVPN, ExpressVPN, Proton VPN, Surfshark, Private Internet Access, CyberGhost,
  Windscribe, IPVanish, Norton, Hotspot Shield, TunnelBear, and plain WireGuard/OpenVPN.
- **Steps per VPN and system** (src/lib/vpnguide.js), from each vendor's help pages
  (December 2026), saying plainly where a VPN can't (NordVPN on Mac and Linux, CyberGhost
  and TunnelBear on Mac, most on Linux) or calls it a test version (Proton on Mac/Linux).
  Eris's program paths are shown to copy (Windows: the app and its share/play helpers).
- **One click for Mullvad**, the one VPN with a documented command line for it: Linux, Eris
  starts again through mullvad-exclude (and does at every start while chosen; its control
  group shows it's excluded); Windows and macOS, its programs go on Mullvad's split
  tunnelling list. Others: their steps.
- **Checked, not trusted** (src/lib/netstate.svelte.js): Eris learns this PC's home
  address while no VPN carries the traffic, and with one on compares the address it comes
  out from (the server's STUN): the same means it goes around the VPN. So wrong or stale
  steps show as "still through your VPN", never as silence. Failed cameras and shares
  point to the section when the VPN is the likely reason.
- **Not tested with other VPNs** (no accounts): built from their documentation; the
  check above is what keeps it honest. A home address that changed (moving house, a new
  ISP address) reads as "through" until Eris sees the PC once with no VPN on.

### 16.9 Changes to this plan

- 2026-12-01: the plan written. Order changed the same day at the owner's word: cameras
  peer to peer (16.1) before the move to a VPS (16.4), so that no camera can ever go
  through a server the owner pays for, whatever its traffic terms.
- 2026-12-01: the VPS's storage limits decided (16.5).
- 2026-12-01: the owner's aim on addresses recorded (16.10). Router ports on members' PCs
  (16.3 step 2) kept. Claude's Dev Notes access after the move recorded (16.4).
- 2026-12-01: join links: the IP, or the owner's own name, as today; a VPS's IP in its
  links is fine (16.10).
- 2026-12-01: private mode decided (16.10); the security baseline (16.11); the daily
  self-check reported in Dev Notes (16.12). The owner's rule: reasonable, standard
  security, with no added cost or large machinery.
- 2026-12-01: ft.zapto.org stays the default server's address, also through later moves
  (the owner: people already point at it); a monthly confirmation reminder goes in Dev
  Notes; No-IP's terms checked: fine while the server is personal and non-commercial
  (16.12).
- 2026-12-01: later, the owner's server moves to an Eris-named address. Apps will follow a
  server to its new name by its key, so no link breaks (16.13).
- 2026-12-01: the order from here, the owner's: first a server running on a rented VPS,
  with everything needed to run and maintain it working (16.4, 16.12). Then the move of
  the owner's server and its name, and a check that the daily name check works. Only
  after that are the new Dev Notes read and worked on.
- 2026-12-01: temporary system error logs in diagnostics, while Eris is being tested (16.16).
- 2026-12-01: OBS is to be the first module, making Eris a streamer's single tool (16.7).
  Our own voice leveller replaces Chromium's automatic gain (16.17).
- 2026-12-01: built for the move: storage settings from the app, the machine's ceilings
  (`-limits`, the owner: costs must stay predictable, never above ~€5 a month), the
  daily check with its Dev Notes reports and No-IP reminder, and tools/vps-setup.sh.
  The first thing after the move: refresh the IP and confirm the name at No-IP (16.4).
- 2026-12-01: updating is compulsory (16.14); the calls-from-outside breakage is guarded
  by tests that stop a release (16.15). A domain of Eris's own waits (the owner: no cost
  yet).
- 2026-12-03: 16.3: a proposal for reliable direct connections without a relay server, at
  the owner's request. Voice stays on the server until there is a better way.
- 2026-12-05: 16.18: the first update after the move to the VPS.
- 2026-12-15: the owner's process rule: DECISIONS.md is the short register of every standing
  decision, loaded after each compaction; every design is checked against it first. The
  release-candidate uploads (16.37) conflict with 16.33 (don't re-upload what hasn't changed)
  and wait on the owner before more is published.
- 2026-12-15: settled the same day: code updates (16.38), FFmpeg from its makers (16.39),
  never a silent wait (16.40).
- 2026-12-16: the stripping pass (16.41); the first traceability audit and its fixes.
  0.20.1 and 0.20.2 went straight to stable at the owner's word (16.42).
- 2026-12-19: 0.20.2's controller fix confirmed in play. A second traceability matrix: the
  decisions hook split in three so nothing is cut off, this plan's statuses brought up to
  date. The device lists fixed (16.43).
- 2026-12-19: Join voice moves from beside Send (#186, 15.8) to the buttons under the rooms,
  which are always there; the side panels are resizable (16.44). Designed on a working
  drawing the owner approved.
- 2026-12-19: two fixes added to the same batch (16.45), chosen by the owner from a review
  of every open request. Left for later: the whiteboard (#267), leaving a server and the
  inactive clean-up (16.31), cross-server DMs (16.26), call hubs (16.27).
- 2026-12-19: 0.21.0-rc.1 published. From trying it, the owner: each panel is sized by
  itself, and scrolling never sizes the whole app (16.46).
- 2026-12-19: 0.21.0 released (16.43 to 16.46), promoted from rc.2 at the owner's word; the
  owner's server updated with it, the test server down.
- 2026-12-19: the owner: the stranded old apps (16.47) are to be a logged decision, traced
  in the matrix, so it can't come back.
- 2026-12-19: the owner stayed on Away for good; the cause found, and idle kept apart from
  the chosen status at their word (16.48).
- 2026-12-20: Chunkatuff's two reports (Dev Notes #320, and #266 again) fixed at the
  owner's word (16.49).
- 2026-12-20: danny's game freezing while he shared (noted 2026-12-01): closed by the owner,
  he does well on the current streaming. What he wants of relays noted in 16.27.
- 2026-12-20: the faster start (16.50) built first, before any relays, at the owner's word.
- 2026-12-20: 16.27 rewritten as one plan, with the owner's rules for shares. Relays are the
  next round, after this release.
- 2026-12-20: 0.22.0 released (16.47 to 16.50), promoted from rc.1 at the owner's word; the
  owner's server updated with it, the test server down.
- 2026-12-20: 16.26 rewritten as the owner means it: home servers, like email, with nothing
  carried on the owner's own network; the friends list designed with it.

- 2026-12-20: from the traceability matrix, at the owner's word, for the next release: the
  one-time Away change out (16.48), and the play view says what it waits for (16.40). Files
  nobody used deleted: old server programs, LiveKit and database copies on the VPS, 0.19.1's
  installers and servers on GitHub. SignPath's form read and its answers drafted (16.32).
- 2026-12-20: first in the next round, before any relay is built: a share and some controller
  play between two homes on 0.22.0, as the fresh baseline (16.27, 16.50).

- 2026-12-20: the Windows build moved to GitHub's machines (16.32), agreed on 12-09 and left
  undone until the owner asked why.
- 2026-12-20: SignPath: meet every condition first, then apply (the owner). Names and versions
  in the programs, uninstalling, and others' privacy policies done the same day.
- 2026-12-20: the installer's privacy page and the introducer's switch built (16.51).
- 2026-12-20: the connection to a server survives a VPN switch or is back within seconds, without
  a sound (16.52), at the owner's word.
- 2026-12-20: 0.23.0 released from rc.1 at the owner's word, with the first installers built on
  GitHub; the owner's server updated with it, the test server down.
- 2026-12-23: modules as tabs in a room (16.53), talked through with the owner. The table goes
  first, not OBS.
- 2026-12-23: Chunkatuff's stream mute button and voice test added (16.54).
- 2026-12-23: relays started (16.27), tested with simulated members, not by waiting for a session with
  danny (the owner). A player passes the stream on with no delay of their own, and each member's
  upload is learnt without disturbing them.
- 2026-12-23: who feeds whom built and proven in the real app with simulated members (16.27). Two
  things the plan hadn't said, now in: a relay serves only those the sharer sent, and someone fed
  badly is moved. Quality while playing changes only when another player comes or goes.
- 2026-12-23: diagnostics are to taper off to nearly nothing before Eris goes public (16.55).
- 2026-12-23: diagnostics go only to the server they're about, without addresses, a twentieth of the size
  (16.55); PRIVACY.md and Settings say exactly what's in them.
- 2026-12-23: diagnostics are phased out altogether: the finished Eris sends no reports, asked for or not
  (16.55).
- 2026-12-23: the best connections nearest the streamer, lighter pictures only at the outer ends and never
  passed on (16.27).
- 2026-12-23: lighter pictures come from one stream in layers of frame rate, never encoded again (16.27);
  measured: no delay for the player.
- 2026-12-23: relays tied up as far as simulation goes; real groups' results are collected by themselves, not
  waited for (the owner). Next: 16.54, then modules as tabs (16.53).
- 2026-12-23: modules built, with the table as the first (16.53); a mute button on streams and hearing how
  you sound (16.54).
- 2026-12-23: the files module built (16.53); permanent files that fill the limit: new ones are refused.
- 2026-12-23: group features get their first real test in production, not in a candidate; what they leave is
  watched for (DECISIONS.md, Building, testing, releasing).
- 2026-12-23: publishing is to get simpler and faster: three changes first in the next round, times written
  down each release (16.56).
- 2026-12-23: asked for: Settings as a movable window in front of Eris, not in place of it (16.57).
- 2026-12-23: a wish to talk through later: loading Tabletop Simulator mods in the 3D table (12.11).
- 2026-12-24: modules are made from existing open-source software wherever possible, downloaded separately, in touch with
  its authors; from scratch only as a last resort (16.58). The 2D table may be replaced.
- 2026-12-24: projects that don't want AI-written work are left be: others are used, or our own written (16.58). Modules put no load on
  servers (16.60). Settings get a real window of their own (16.57). Game packages are read from the player's own PC, never from Steam (12.11).
- 2026-12-24: only members can read a community, never whoever has the machine; each community is public or private, as its administrators choose (16.63).
- 2026-12-24: to come: two settings windows with nothing in both, invites by right-click with limits by role (16.65).
- 2026-12-24: for the future: every server is either privacy first (everything fades) or kept for good (an archive on members' PCs), shown before joining (16.66).
- 2026-12-25: keyframes in shares get the room they need, and come only when asked for (16.68).
- 2026-12-25: Orphans run on the app (`audits/2026-12-25-orphans-app.md`).
- 2026-12-25: Orphans tried on the server (`audits/2026-12-25-orphans-server.md`), and nine of its finds put right. LiveKit is out of the living parts of these notes.
- 2026-12-25: the first Runway (`audits/2026-12-25-runway.md`).
- 2026-12-25: a check-up in three parts, the owner's idea: Orphans, Matrix, Runway; all three a full trace; typed as `/trace` (16.69).
- 2026-12-25: released as 0.26.0, the live server with it: settings in two kinds of window, invites by right-click with limits by role, leaving, clearing out, Make owner, Delete (16.65).
- 2026-12-25: the next round agreed: two settings windows, invites by right-click, leaving a server, clearing out, Delete (16.65); traceability matrix before building it.
- 2026-12-25: nothing is published that won't reach the members: a release and the live server's update go together, once there's enough in it (DECISIONS.md). 0.25.1 went out without that, and reached only who looked for it.
- 2026-12-25: shares of a Linux screen no longer tear: the graphics card takes a snapshot first (16.67).
- 2026-12-24: 0.25.0: messages and files only members can read, public and private servers, invites (16.63).
- 2026-12-24: 0.25.0: publishing changes (16.56), Settings' window (16.57), out of full screen with the stream (16.59).
- 2026-12-28: home servers go ahead (the owner, with Chunkatuff); waiting messages, several devices, passwords and old builds being settled (16.70).
- 2026-12-28: 16.70 decided: a password for everyone, one for each server or a saved default; limits for waiting messages; administrators may let someone back in; old installers come down with each new set (the first two pairs that day).

### 16.20 Who is in a call, checked by the server (Dev Notes #234, #235, 2026-12-06)

Apps say which room's call they're in, and that's the list everyone sees; but the
call itself is LiveKit's, and a voice token is enough to be in it. An app that never
said so (a changed one, or one whose server connection dropped while the call went
on) would be listening unseen, whatever its status. So the server asks LiveKit who
is in each call (server/callcheck.go: when LiveKit says a call changed, 16.22) and puts the list right:
someone in a call and listed nowhere is shown in it (and leaves the list when the call
no longer has them); someone listed in another room's call, or who may no longer be in
that room or its calls, is taken out; identities that aren't members are taken out.
Changes under 10 s old are left alone (an app moving calls says so just before or
after). Invisible members show in calls like anyone. An app's version can't be proven
(anything can claim any version), so the server never relies on the app for rules
like these: compulsory updates (16.14) keep everyone current, and the server enforces.

### 16.21 Sounds with character (2026-12-06)

The owner found the event sounds too quiet and too alike. They're now made from a
small instrument in app/src/lib/sounds.js: FM bells, plucks, brass stabs, a low
thump for body, noise whooshes and clicks, wooden mallets and a buzz, with panning,
a room echo made from noise, and a limiter so stacked sounds never clip, at a volume
set in Settings. Each event has its own motif (a door opening left to right for
someone joining, "on air" for going live, a knock-knock and a question for asking to
play...). tools/sound-preview plays each next to the old one (serve the repo
folder over local HTTP); new sounds are heard there before a release. The ringtones
are unchanged.

### 16.22 Tests wait on events; hidden polls; Electron 45 (2026-12-06)

- **Tests wait on what they need (the owner's rule).** No fixed pauses "to be safe":
  each step checks for its own result several times a second and goes on the moment
  it's there. A step fails only when nothing moves (none of the test's logs has grown
  for its stall time, 60 s unless the step is quiet by design), and then the test says
  which step stalled. app/test-lib.sh holds it for every script; the app's own test
  steps wait for the server's answer or the other copy's word instead of sleeping, and
  before a screenshot for the window to stop changing. What's left is pacing, not
  waiting: typing is said again every 3 s (as the app does), a key is held for a tenth
  of a second. Server updates are not part of this: they install when the owner asks
  (owner's rule, 2026-12-06).
- **Hidden polls.** A poll can hide its results until it ends: until then the server
  sends each member only their own choice and how many have voted (over the connection,
  in the history, search and pins), and everything once it ends.
- **The call check is told** (16.20): LiveKit's webhook (on this PC only, signed with
  the server's key) runs it the moment someone joins or leaves, again once that has
  settled, and a check each minute catches anything missed. Anyone who joined a call in
  the last 10 s is left alone: an app goes in a moment before it says so.
- **Electron 45 and livekit-client 2.26**, right after a release as planned.
- **Ringtones** on the new instrument (16.21), with a new one, "Eris".

### 16.23 Hosting at home without touching the router (2026-12-06)

The owner's aim: anyone can host a private server at home, with no router skills and
nothing to pay. What stops a home server today, and what Eris does about each:

1. **The router won't open ports by itself.** The server already asks by UPnP and
   NAT-PMP; now also by **PCP** (newer routers, and some providers' shared-address
   equipment). Server: nat.go, pcp.go.
2. **The provider shares one IPv4 address among many homes** (carrier-grade NAT:
   Starlink, T-Mobile Home Internet, many mobile and some fibre providers). No router
   setting helps. Eris now recognises those addresses (100.64.0.0/10: they used to go
   into the join link as if public) and says so plainly.
3. **IPv6.** Most such providers give every home real IPv6 addresses, which need no
   port forwarding: the server finds this PC's lasting IPv6 address, asks the router's
   IPv6 firewall (UPnP IGDv2 pinholes) to let its ports through, and the join link names
   it when no IPv4 address can work. Voice offers it too. Works for friends with IPv6
   (about half of home connections). ipv6.go. *Untested on a real IPv6 network yet: this
   PC has none.*
4. **The Host panel says what's going on** (the Server view's "Friends getting in"):
   router asked, ports opened, the kind of internet address, IPv6, each with ✓/!/✗ and
   one sentence on what to do.
5. **The introducer: no router needed at all.** The general answer, the way Tailscale,
   Parsec and Steam do it, and the way Eris's own shares and cameras already connect:
   - A home server keeps a small conversation going with an **introducer** (a public
     machine: Eris's own runs on the owner's VPS; anyone can run one: `eris-server
     -introducer`, which shares the server's STUN port, UDP 7300: no new port). Outgoing
     traffic needs no router setup.
   - A friend's app that can't reach the server directly asks the introducer for it. The
     introducer tells each side the other's outside address, and both send at once
     ("hole punching"): most home routers then let the conversation through.
   - From then on everything goes **straight between the friend and the server**, over
     QUIC (encrypted UDP). The introducer carries only the introduction (a few hundred
     bytes): no relay, no cost to speak of, in keeping with "the server never relays".
   - The app's usual connection runs inside, untouched: the server's certificate is
     still checked against the join link's fingerprint, end to end, so the introducer
     can't listen in or pretend to be the server. A server registers with a signature
     from its certificate's key, so nobody else can register under its fingerprint.
   - Tunnelled connections reach the server labelled with the friend's real address
     (never as local ones, which the server trusts more), so bans and local-only
     controls keep working.
   - The introducer learns which addresses connect to which server (not what they say).
     A host can turn it off, or name their own.
   - Where both sides' routers are strict (some mobile and shared-address setups), hole
     punching fails: IPv6 or forwarding by hand remain.
   - **Steps:** (A) the introducer, registration, hole punching and the tunnel for the
     server connection (chat, files, tables): built. (B) Voice: built. The call's
     signalling goes through the tunnel like everything else; its sound goes through a
     TURN relay *inside the home server* (server/turn.go), which the friend's app reaches
     only through the tunnel (each tunnel stream says first whether it's for the server
     or the relay; the relay has no port of its own, and relays only to the home PC's own
     addresses, LiveKit's). The app asks for it (TURN over TCP to the link's second local
     port, relay only) when it reached the server through an introducer. Still nothing on
     any third machine. (C) The join link carries the introducer (`?via=`) and the Server
     view says whether the server is registered: built.
   - **Not yet:** cameras and screen shares between an introduced friend and others go
     peer to peer as always, but ask the home server's STUN for their outside address,
     which the friend can't reach; they'd need the introducer's STUN instead (a little
     more traffic on the VPS per connection set up: to be weighed first).
   - Tested with Docker (app/test-introducer.sh): a server and a friend each behind their
     own simulated home router, and an introducer on the "internet" between them; and
     with the real app on one PC (app/test-link.sh, in the release check: an introduced app
     joins, posts, and talks in a call with an app that reached the server straight). Found on the
     way: a router that accepts stray packets to itself keeps a record that blocks the
     punched road (real home routers drop them; the test's routers do too), and a friend
     that fails tries again from a new port.
   - **Its cost on the owner's VPS** (the owner's rule: the VPS kept as slim as
     possible). A home server sends a 2-byte heartbeat every 20 s (to keep its
     router's way open) and a full signed registration every 15 minutes; per server
     about 2.6 bytes a second and ~250 bytes of memory: at 100,000 home servers about
     2 Mbit/s, ~0.7 TB a month and ~25 MB, and a signature check every ~9 ms. An
     introduction is ~300 bytes, once per friend connecting. Nothing else, ever.
   - **Why not just STUN:** STUN tells a PC its own outside address, but it can't tell a
     server at home that a friend is coming, or from where, so the server's router
     would still turn the friend away. The introducer is STUN plus that one message,
     and it runs on the STUN port.
   - **Running Eris's own:** the owner's server needs `-introducer` (its STUN port, UDP
     7300, is already open; the owner's go-ahead: it's the live server). Home servers
     register with it (`-via auto`; `-via off` turns it off, `-via host:port` names
     another), and their join links carry it (`?via=`).

### 16.24 After 0.15.0: Dev Notes #238-253, and an audit (2026-12-06; released in 0.16.0)

**Seen in real use:** a friend joined Chunkatuff's server at home through the introducer
(16.23), chat and voice worked; screen shares and Play Together on it timed out.

**The fix pass (decided):**
1. **Cameras, shares and Play Together across routers.** They go straight between two
   PCs and nothing carries them; but to connect, each PC asks "what's my outside
   address?" (STUN), and Eris asked the server. A server at home can't answer that for
   friends outside (its router blocks it), nor usefully for its own PC (it sees the home
   address). Those apps ask the introducer's STUN instead (same port); servers with a
   public address keep answering for their own members. Cost on the introducer's
   machine: ~110 bytes a question, ~0.4 KB per connection set up, nothing kept.
2. **Join links always carry the real outside address** (#241): learnt from the
   introducer's answer when the router doesn't say it; never "this-pc's-address".
3. **Voice comes back after a server restart** (#246: saving the Address restarted the
   server and the host's call came back without sound; updates restart it too).
4. **Camera tiles get fullscreen and pop-out**, as shares have (#249).
5. **Eris's own messages belong to one server** (#250): missed calls, controller offers
   and the like show under the server they came from, never under another.
6. **PC sound untouched by filters** (#239): the listeners' voice leveller and anything
   else after the mix leave it alone.
7. **More palettes** (#251): Japanese culture, noir, holidays.

**Audit (Claude's own; the owner wants all of it):**
1. **Voice at speech quality.** The app used LiveKit's defaults: music quality (48 kbps)
   with every packet sent twice (RED), up to ~130 kbps on the wire per speaker, times
   every listener. Speech quality (24 kbps) with Opus's own loss protection sounds the
   same for voice and costs about a quarter; music quality only while someone shares PC
   sound.
2. **Introducer abuse.** UDP senders can be faked: someone could make the introducer, and
   a home server's punches, hit a victim's address. Introductions get a return check
   (the asker proves it's at its address first), and unknown heartbeats are answered
   within the rate limit only.
3. **Backups off the machine.** Nightly backups sit on the same disk as the server; they
   go to the external file storage too, once it's set up.
4. **Usage per server**, for owners: storage, voice and file traffic, recorded over time.
5. **One LiveKit for several servers on one machine**, when one machine hosts several:
   each idle LiveKit costs ~47-80 MB (measured), a shared one ~0.2 MB per open call
   room. Needs call names kept apart per server (16.6, modules).
6. **Join links that expire or work once**, as Discord's invites.
7. **A domain of its own** for the owner's server (no more monthly No-IP confirmation),
   and files in external storage behind signed, expiring links (next, after this pass).
8. **Dependency updates** (Svelte, Vite, PixiJS, a few Go libraries): routine.
9. **Tests:** the router test also checks that a pair too strict for hole punching fails
   with a clear message.

**How each was built:**
- *STUN* (fix 1): app stream.svelte.js stunFor asks conn.svelte.js introducerFor: the
  introducer when the server was reached through it or sits at a home-network address.
- *Join link* (fix 2): server control.go currentLink fills in the outside address the
  introducer saw (link.go publicIP). This PC's own app always joins at 127.0.0.1.
- *Restart* (fix 3): a call that drops by itself is rejoined when the server is back
  (voice.svelte.js #lost, rejoined); after LiveKit's own reconnect the microphone is set up
  again. app/test-restart.sh (in the release check) stops and starts the server mid-call.
- *Camera buttons* (fix 4): camera tiles get the shares' bar (pop out, fullscreen).
- *Eris's messages* (fix 5): each note has its server; the @Eris conversation and its count
  show only that server's (and the app's own, like a driver to install).
- *PC sound* (fix 6): the sender tells the call (LiveKit data, "eris-pcsound") while PC
  sound is on; listeners leave that voice out of their leveller. Checked in test-calls.sh.
- *Palettes* (fix 7): Sakura, Sumi-e, Kyoto Night, Noir, Film Noir, Winter Holiday,
  Halloween.
- *Voice* (audit 1): publishDefaults speech preset, RED off, DTX on; the sender's bitrate goes
  to music quality (48 kbps) while PC sound is on.
- *Introducer* (audit 2): find needs a cookie (HMAC of the asker's address and the minute)
  first; unknown heartbeats are answered within the rate limit. Apps from 0.15.0 don't know
  cookies: they reach home servers through the introducer again once updated.
- *Usage* (audit 4): server usage.go counts messages, files up and down, person-minutes in
  calls and the peak online per day (one row a day, a year kept); Server view, Usage.
- *Shared LiveKit* (audit 5): `-livekit-shared host:port -livekit-keys FILE` uses a LiveKit
  started elsewhere; calls are named with the server's own prefix and the call check never
  looks at others' (no webhook then: it checks every 15 s). app/test-shared-livekit.sh: two
  servers, one LiveKit, calls kept apart.
- *Invites* (audit 6): server invites.go; Server view, Invites: "only people with an
  invite", links for 1 hour to no limit and 1 use to any; `?invite=` in the join link.
- *Dependencies* (audit 8): Svelte 5.60, Vite 8.4, PixiJS 8.23, Lucide 1.88, goupnp 1.3.1,
  gateway 1.2.2, go-nat-pmp 1.1.0.

### 16.25 Voice only straight between PCs (the owner's Option C, 2026-12-06)

**The owner's decision:** every call's voices go straight between the PCs in it, on every
server, and **no server relays voice or any media for anyone**. LiveKit stays in the
program as a switch back (Server view, Calls, "Through this server (LiveKit)";
settings voice_livekit; from the server's next start), but it isn't started or used.
(Earlier the same day the owner chose Option B, direct only in small calls with LiveKit
as a fallback; a first build kept everyone connected to LiveKit as a standby, against the
owner's own rule that nobody sits on the relay as a standby, and saved only traffic. It
was replaced by this.)

**Connectivity rule (the owner):** VPN users leave Eris outside their VPN (split
tunnelling, 16.19); difficult routers are got through by the introducer (16.23) and its
STUN (16.24). If neither gets a pair through, the network is too strict for Eris, and
that pair can't hear each other: the call says so on that person (with what to do), and
the link is tried again every 30 seconds. No relay, ever.

**How it works** (app/src/lib/directvoice.svelte.js, voice.svelte.js #joinDirect):
- Joining a call: the app makes its own microphone (the same processing as before:
  noise reduction, the gate, PC sound mixed in), tells the server it's in the call, and
  links straight to each person in it (one link per pair, set up through the Eris server
  like cameras: signal kinds dv-offer, dv-answer, dv-no; the lower member id offers).
- Who's in the call is the server's list; mute is told through the server (voice-mute,
  in hello's voice list too); speaking lights come from the app's own meters; whether
  someone's voice carries PC sound is told to each person (dv-pcsound), so their
  leveller leaves it alone.
- Joining needs the room's Connect permission (the server checks it on "voice");
  Speak and the mic queue are kept by the apps (the server has no voice to hold back).
- A network change (ours or theirs: a VPN switched, Wi-Fi to cable) makes new links at
  once, as for cameras (16.3 B), instead of waiting for the old ones to fail.
- Private mode makes no direct connections, so it means no voice on such a server: the
  app says so.
- Each talker uploads a copy for each listener (~35 kbit/s each while talking, speech
  quality; music quality while sharing PC sound).
- The server doesn't start LiveKit (saving its 47-80 MB, the 1-3 MB per person in a call,
  and every voice packet); the daily check doesn't warn about it.

**Tests:** app/test-direct-voice.sh (three apps, each hearing the other two straight, no
LiveKit on the server; in the release check). The tests of the LiveKit path (calls,
restart, shared LiveKit, voice from outside) switch it back on for their servers.

### 16.26 Friends, and messages between people on different servers (the working plan, 2026-12-20; not built)

**2026-12-28: this approach goes ahead** (the owner, after talking it through with Chunkatuff). The details are being settled in 16.70 before anything is built.

Members keep asking for a buddy list, and to message people they don't share a server with.

**Settled (the owner's words, 2026-12-20, building on 2026-12-06):**
- **Like email, through home servers.** Each person picks one server they belong to as their
  *home server*. Messages for them are delivered there and wait until they're read.
- **Nobody is carried for free on the owner's network.** Not only the owner's machine:
  nothing of theirs (the VPS, the introducer, the storage, the Cloudflare account) carries or
  keeps these messages or friends lists. The load sits only on servers whose own owners
  provide them, so any number of free users can't become the owner's cost.
- **A server's owner decides whether it can be anyone's home server.**
- **The server directory**, when it comes, shows which servers take new people as a home
  server now, and can be filtered by it.
- **The friends list** is designed together with this, not after it.
- **Nothing is built** until Chunkatuff has had the chance to raise concerns (asked privately,
  2026-12-20) and the owner says to go on. The owner decides; the feedback informs it.

**Claude's additions, taken by the owner as part of the working plan the same day:**
- No home server, no messages across servers: never a fallback to the owner's. Friends who
  share a server can still message there, as today.
- The owner's choice for their server: off (the default), members can use it, or closed to
  new people while keeping those it has; with limits on how many people and how much each.
- A home server must be reachable without the introducer, so friends' messages never lean on
  it (it belongs to the owner's network).
- Friend links carry the person's public key and their home server's address, so no lookup
  service is needed.
- Friends only: nobody can message you until you accept. Blocking is enforced by your home
  server.
- End-to-end encrypted with the account keys (16.36): a home server sees who wrote to whom
  and when, not what.
- The friends list is kept on your devices and, encrypted, on your home server. Home servers
  tell each other when a friend is online; Invisible stays invisible.
- Changing home: your Eris tells your friends the new address, signed with your key. An owner
  who stops offering it gives notice; if a home server disappears, you pick another and keep
  your friends and what your devices hold, losing only messages still waiting there.
- First version: text and pictures. Calls between friends later.

**The tester's answer (Chunkatuff, 2026-12-23) and what it showed:**
- He understood that friends all need the *same* home server. Neither of our explanations said that everyone picks their own: that comes
  first from now on, with the example of Gmail and Outlook. "Mailbox" explains it better than "home server"; perhaps that's the word
  Eris should use. Told him so 2026-12-24.
- He'd leave offering it to each server's owner, as planned.
- He wants history kept for good, without it depending on one PC or costing server owners much. **Open, for the owner and him.** What pulls against
  what: anything kept can be found, by whoever gets into an account or a PC, and the other person has a copy too; and "always
  recoverable, even with every device lost" means someone besides you holds a key, or you keep a recovery code safe.
  Kept for good and encrypted do go together, as long as one of your devices or that code survives, but not kept for good and safe from a compromised member (16.62). The choices: messages that go after a time; kept
  on your own devices and copied between them (costs nobody anything); or an encrypted copy on the home server too, within what its owner allows.

**Replaced:** 2026-12-06's main road, straight from PC to PC through the introducer, with a
home server as an option: it needed both people online at once, can't work in a browser, and
left a person's devices out of step.

### 16.27 Relays: members' PCs pass streams and voices on (the plan, 2026-12-20; in progress since 2026-12-23)

Straight between the PCs, one copy per viewer or listener, stops working when one upload
can't carry them all. Then members' PCs pass on what they receive. Never a server, ever
(16.1, 16.25, 16.34). Voices were planned on 2026-12-06; shares, and the rules below, are the
owner's of 2026-12-20.

**The priority everything follows from:** players with controllers see the game, and have
their input arrive, as near instantly as possible, always. When something has to give,
picture quality goes first. Delay matters only between the streamer and the controller
players; spectators may be 3 to 10 seconds behind.

**Who gets a share from whom**
1. Everyone with a controller gets it straight from the streamer, whether there's one of them
   or several. No controller player is ever given it by a relay.
2. While anyone has a controller, the streamer sends to nobody else.
3. If the streamer's upload can't carry every controller player at full quality, the quality
   drops until it does. The delay doesn't grow.
4. The controller players are the first tier of relays. Spectators are split between them and
   pass the stream on to each other from there, any number of steps, spreading the load
   evenly.
5. With no controllers (everyone just watching), the members whose connections carry it best
   come first, and it goes on down from there.

| Situation | The streamer sends to | Everyone else |
|---|---|---|
| One controller player, nobody else | That player | (as today) |
| One controller player, spectators | Only that player | Fed by the player, then by each other |
| Several controller players, spectators | Every player, straight | Split between the players |
| The streamer's upload is too small for all the players | Still every player, at lower quality | As above |
| A player's upload can't pass the stream on in full | No change | Fed a lower quality version until that changes |
| No controllers | Whoever carries it best | Passed on down by connection |
| A spectator is handed a controller | Them too, straight | They move to the first tier |
| The last controller is handed back | Whoever carries it best | Arranged by connection again |

**What a relay does**
- **Controller data always goes out first.** What's relayed waits behind it. It's tiny: about
  35 updates a second, some 30 kbit/s against 10,000 for the picture (2026-12-16).
- **What it relays stays below what its line takes**, and gives way first. Beyond that, it
  would queue in the home router, where Eris can't put the controller first.
- **Its own picture and play are never touched** by relaying.
- **Lighter pictures for weaker viewers** are made by whoever sends to them: some frames left
  out, or a smaller second version. A receiver can't do it alone: by then the whole stream has
  crossed its line. Never at a controller player's expense,
  and never by changing what the streamer encodes for the players.
- **Never by default on someone hosting a server at home, never on a phone or in private
  mode**, and anyone can opt out in Settings.

**Changes nobody should notice**
- A call going from group watching to someone playing, or back, is the same stream with people
  moved about. A new route is up before the old one goes; a controller starts working once its
  player is fed straight by the streamer.
- Spectators keep a few seconds in hand, so a relay pausing for controller data, or leaving
  while its viewers are moved to another, isn't seen.
- Enough room is kept spare that the others can take over the viewers of any one relay that
  leaves. How much, for how many watching, comes from everyone's measured upload, not from a
  fixed table: passing on 10 Mbps takes more than 10 Mbps of upload for each viewer.

**Voices** (2026-12-06): about 35 kbit/s each, so one member can pass on dozens. Wanted from
about 10 in a call, or when someone's upload can't reach everyone. Members doing fine stay
direct; the work is shared before anyone is near their limit; each listener has a standby
route already connected.

**The baseline to protect.** Between the owner and danny on 2026-12-16 (1080p30 at 10 Mbps,
about 60 ms apart): about 115 ms from pressing a button to seeing it (medians 113 to 115), the
input itself 0.01 ms in the streamer's PC. On one PC (16.50's bench: 22 Mbps, 30 ms each way):
36 ms behind, 62 ms for input to come back, 60 fps. Every step is measured against these, old
and new in turn, before it goes further.

**First proof: done (2026-12-23), with simulated members** (app/test-relay.sh). The owner can't
have danny there on demand, and two people couldn't test this anyway; so a sealed-off network on
one PC, each member with an upload, a small router buffer and 30 ms of their own. The streamer and
the player are the real app; the others (helper/cmd/crowd) join and connect as real members, but
decode nothing, so a crowd fits. The streamer has 22 Mbps up, the picture is 1080p60 at 8 Mbps.

| Case | The player: input back on screen | What the others got |
|---|---|---|
| Nobody else | 97 to 99 ms, 60 fps | |
| 3 others from the streamer, **as today** | **the game falls to 4 fps**, a third of it lost | broken pictures |
| 3 others from the player (40 Mbps up, kept to 30) | 98 to 100 ms, 60 fps | 60 fps, nothing lost |
| 1 other from a player with 12 Mbps up (kept to 9) | 98 ms, 60 fps | 60 fps, nothing lost |
| The player, then 6 spectators in a row, 12 Mbps up each | 98 ms, 60 fps | all 60 fps, nothing lost |
| 3 others from a player with 25 Mbps up and **no limit** | **141 ms** | broken pictures |

- **How it's passed on** (helper/cmd/ptsend/front.go, helper/internal/relay): the share comes in through
  a helper of its own on the player's PC, which hands each packet to the app as it arrives and
  sends it on. Nothing is decoded, nothing waits for a whole frame. No measurable delay by itself.
- **Tried and dropped:** taking the frames out of the app (Chromium's encoded transform). It works,
  but costs a player 2.5 ms on every frame, also while nobody is served.
- **The limit is what protects the player:** what's passed on leaves spread out and below what
  the upload takes. So each member's upload has to be known: the second proof, below.

**Second proof: done (2026-12-23): each member's upload, learnt without flooding it**
(helper/internal/relay, relay.go and ear.go). Nobody is taken on before it's clear they fit.
Whoever is new gets empty packets first, slowly growing over 3 s to what they'll need. Their app
reports when each packet came (as every browser does); at the first few milliseconds that packets
wait longer than they usually do on that line, it stops, and they're told there's no room and go to
someone else. When the upload gets busy later, whatever the reason, the last who came goes first.

| The player's upload | How many it took on, by itself | The player's input: middle, 95%, worst second |
|---|---|---|
| (nobody else, for comparison) | | 99, 102, 103 ms |
| 12 Mbps | 1, others told no | 100, 103, 105 |
| 25 Mbps | 2, others told no | 99, 102, 103 |
| 60 Mbps | all 6 who came | 99, 102, 106 |
| 25 Mbps, shaky (Wi-Fi, 3 ms) | 2, others told no | 103, 113, 115 (such a line's own wobble) |
| 40 Mbps, very shaky (6 ms) | all 4 who came | 112, 124, 126 (the same) |
| 40 Mbps, shaky, and someone at home sends 15 Mbps | 3, then gave one up | 105, 112, 136 |

- The last row's 136 ms is one second, while it noticed (see the third proof: it can't be much quicker).
- Taking someone on takes about 4 s the first time on a line; the line is then remembered
  (upload.json, by its outside address), so it's at once from then on.

**Third proof: done (2026-12-23): who feeds whom, in the real app, by itself.** On next, not yet in
a candidate. The sharer (22 Mbps up) and the player are the real app, in two cases a watcher too.

| Case | The player: middle, 95%, worst second (ms) | The others |
|---|---|---|
| Nobody else (in every run, to compare) | 96 to 103, 99 to 110, 99 to 111 | |
| 3 watch | 97, 100, 101 | all 60 fps, nothing lost; two from the player, one from a watcher |
| 6 watch, the player has 40 Mbps up | 100, 103, 104 (alone beside it: 100, 104, 108) | all 60 fps, nothing lost; the last one's picture after 14 s |
| 3 watch as a group, **then someone plays** | 100, 111, 112 (alone beside it: 103, 110, 111) | nobody saw anything: no gap, nothing lost |
| One who passes it on vanishes (power cut) | 100, 103, 104 | those fed by them: 0.5 to 2.5 s without a picture |
| A real watcher is handed a controller | 99, 102, 104 | the second player straight from the sharer, input back in 99 ms, no gap |
| Very shaky line (6 ms), 3 watch | 111, 119, 123 | all 60 fps, nothing lost |
| Shaky line, someone at the player's home starts sending 15 of its 40 Mbps, 4 watch | 103, 112, 146 (alone, the same: 104, 111, 116) | one moved to another relay |

- **The last row is the one cost found:** one second about 30 ms slower when a big upload starts at
  the player's home. Hearing of it takes a round trip. Tried and dropped: pausing all relaying at
  the first sign (no better: 146 against 144, and the watchers fared slightly worse).
- **Found on the way, in today's version too:** when several press Watch at the same moment, the
  line was tested with the others' pictures already on it, and looked far too weak (1 Mbps
  picture). Now the first is tested alone; the others wait those 2 s, and are told so.

**How the pieces fit** (on next)
- `app/src/lib/feeds.js`: the rules, plain logic in the sharer's app; `app/test-feeds.mjs` runs it
  through made-up situations and 400 random ones (under a second, before every release). Each
  relay is sent one newcomer at a time, so the number being connected doubles each round.
- What's said between members: `watch-offer` {sdp, specs, can, able, lost} to the sharer, who has the
  helper answer (`watch-answer`), or says `watch-from` {from}, `watch-wait` {plays, test, stopped}
  or, later, `watch-move` {front, lost}: ask again, keeping what you have. `watch-on` {from, lost}
  says it's there. `relay-for` / `relay-not` {id} tell a relay whom it may serve: it answers nobody
  else. `relay-offer`, `relay-answer`, `relay-full` go between the two; `relay-room` {full, kbps,
  gone} tells the sharer about a relay's upload.
- `app/src/lib/voice.svelte.js` (`#ask`, `#takeOver`, `feedSignal`): a new connection beside the one
  shown, which goes only once the new picture is there. `relay.svelte.js`: the relaying helper.
- `helper/cmd/ptsend/relay.go`: `ptsend -relay`, a process of its own. In: `front-offer`,
  `front-up-answer`, `front-keep`, `front-end` (peer: which of our connections), `relay-offer`,
  `relay-end`; out: `relay-ready`, `front-answer`, `front-up`, `relay-answer`, `relay-full`,
  `relay-gone`, `relay-line`. `front.go`: the share comes in and goes to the app packet by packet.
  `internal/relay`: sending it on, trying the line (`fits`), hearing it wait (`ear.go`).
- In a call of two nothing changes: straight, not through the helper. From three on it comes in
  through the helper from the start, or when the sharer asks (`watch-move` {front}).
- **Quality while playing** (15.7 and the rules above): held; worked out again only when another
  player comes (never bigger then) or goes. Moving the watchers off changes nothing.
- Opting out: Settings, Your stream, "Passing shares on". Off by itself on a PC that runs a server;
  not in the browser; private mode can't watch at all.
- `helper/cmd/crowd`: a simulated member. `app/test-relay.sh`: one case (options at its top);
  `app/test-relays.sh "name|OPTIONS" ...`: several side by side, about a minute; the first always
  `alone|WATCHERS=0`. Logs in dist/relay-test.

**What a watcher may notice:** while someone plays and nobody can pass it on (all opted out, in the
browser, hosting at home, or no upload to spare), they wait and the tile says so. That's rule 2
followed to the letter; lighter pictures will make it rare.

**Tied up (2026-12-23), as far as it can be on one PC.** Also tried:
- *The player's relaying helper dies in the middle of a game:* their app has the share straight from
  the sharer again in about half a second, with no freeze counted; passing on is tried again after 20 s.
- *The Windows helper (under Wine) as the player's relay:* found the relay sending far too little where sleeps are
  coarse (its watchers got 17 frames a second). Fixed: all 60, nothing lost, the player at 103, 107, 110 ms
  (alone beside it: 100, 103, 122).

**What real groups show is kept by itself.** There's no summoning testers, so nothing waits for them. When a
share that two or more watched ends (it's stopped, or the last one leaves), the sharer's app writes one line in its log, `share
report`: how long, how many, who played, and for each watcher the first picture, seconds without one, whom they got it
from, whom they lost, what their upload took, and how it came (`watch-how`, once a minute from those fed by
others). It goes with the other diagnostics (16.55) and ends with them. Claude's side collects them daily from the
owner's server and is told at the start of each session.

**Not tested yet:** real Windows (a firewall question the first time, perhaps); home routers between a relay and those it feeds
(addresses were all reachable); real homes; a remembered line on the second day.

**First real groups (2026-12-27, three people each):** danny shared for 171 min to the owner, who passed it on to Chunkatuff: 60 fps, nothing lost, no trouble in the half hour or so measured, first picture after 4.9 s (1.2 s for the owner).
The owner's own share, 217 min: Chunkatuff got it straight from the owner, and at some point through danny; 21 s of trouble in the 16 min measured. Two bursts of loss that evening came as Steam downloaded updates on the owner's PC (up to 16:51 EST, with only Chunkatuff watching).
The owner found danny's share acceptable: a few drops and skips, nothing major (12-28).
danny's share ended with "open capture: Generic error in an external library", most likely the shared window being closed; not looked into.

**Later:** layers for weak lines (measured, below), once real groups show people waiting. Voices after that.

**Who sits where** (the owner, 2026-12-23): after the players, whoever has the best connection and can
feed the most others comes first, nearest the streamer, and gets full quality before anyone's is
lowered. Those who get a lighter picture go to the outer ends and never pass theirs on. **Built 2026-12-23** (feeds.js `#seat`,
`#makeWay`; checked in the real app): someone who can feed clearly more is moved nearer once all is calm, one
at a time, nobody oftener than every 2 minutes, with the new picture there before the old one goes. If the only place is taken by someone who
can feed nobody, they change places with someone waiting who can (about 4 s without a picture for them, the
only case). What an upload can do is known once it has passed something on, and then remembered;
a newcomer's isn't known the first time.

**How lighter pictures are made: one stream in layers** (the owner's idea, 2026-12-23): each gets as
much of it as they can take, and nothing is encoded again on anyone's PC. NVENC makes H.264 with layers of
frame rate (temporal SVC) and, NVIDIA says, no other kind; layers of size exist in VP9 and AV1, but would
mean encoding on the processor. A second, smaller version made by a relay: dropped.

**Measured (2026-12-23, RTX 4070, tools/layers-test), today's settings beside the same with 2 layers:**

| | Today | With layers |
|---|---|---|
| Player, button to screen (middle, 95%, worst second), two runs each | 97, 101, 102 and 98, 100, 101 ms | 97, 102, 102 and 97, 100, 101 ms |
| Encoding a frame | 1.87 ms | 1.88 ms |
| Picture at the same bitrate (SSIM; 1 is perfect), two clips | 0.953, 0.962 | 0.951, 0.960 |
| With lost packets | no freezes, 60 fps | no freezes, 60 fps |
| Data left when every second frame is left out | | 50 to 58% |

- The half-rate copy decodes to exactly the same pictures as those frames of the full stream.
- Layers can be switched on mid-stream (0.12 ms, no full picture needed) if the encoder was started ready
  for them. Tried on the card alone, not yet in the app with someone playing.
- **What it takes:** FFmpeg, which Eris encodes with, can't do this (`nonref_p` does nothing without delay, and
  it rejects the frames when layers are turned on behind its back). Eris would have to talk to the card itself:
  new code in the part that works best today. AMD, Intel and the processor (x264): not looked at; there it
  stays the full picture or none.
- Not measured: Windows; the relay leaving frames out; switching while someone plays. A 30 fps stream halves to 15,
  which is choppy.

**To find out before building** (none of it is decided)
- Each member's own upload, without flooding it: **proven, above.**
- Passing a stream on without touching the player's own picture: **proven, above.** No LiveKit needed.
- Which lighter picture costs least: NVENC can mark frames as safe to leave out
  (`nonref_p`), to be measured for its effect on the players' picture; a second version costs
  a second encoder somewhere.
- Pairs that can't connect straight (too strict routers) need another relay that can reach
  both.

**Order:** a relay for one spectator behind one controller player, proven against the
baseline; then spectators passing on to each other; then several players; then group watching
without controllers; then lighter pictures; voices after that.

**Settled against, not to be proposed again:** a second controller player fed by the first; a
spectator fed by the streamer while anyone plays; a limit on the number of steps; keeping a
player from relaying for fear of their controller data; turning spectators away because a
player can't relay in full.

### 16.28 Files in external storage behind signed links (released in 0.17.0, 2026-12-07)

The owner's server keeps files on its own disk today (server/chat.go: `files/<id>`), and
every upload and download passes through it. With external storage (Cloudflare R2, which
the owner turned on 2026-12-07: S3-compatible, no charge for downloads) the files' bytes
never touch the server:

- **Upload:** the app asks the server for a place (name, size, type). The server checks
  the member may post there, the size against the file limit and the server's total, and
  how often they upload, then answers with a link to R2 that allows one upload of exactly
  that size for 10 minutes. The app sends the file straight to R2 and tells the server it's
  done; the server checks the stored size before the file can be attached to a message.
- **Download:** the app asks the server as now (`/api/files/{id}`). The server checks the
  member may see it and answers with a redirect to a link to R2 good for 5 minutes, naming
  the file. Old links stop working by themselves.
- **The bucket is private:** no public address; only links the server signs work. The
  key lives only on the server, limited to its bucket.
- **Removal:** retention and deletes remove the stored file through R2's API; a rule on
  the bucket removes unfinished uploads after a day and anything older than the longest
  retention, in case a delete is ever missed.
- **Names inside the bucket:** `<server fingerprint>/<file id>`, so one bucket can hold
  several servers' files apart.
- **Servers without it** (home servers) keep files on their disk, as now: the setting is
  off unless a server is given R2's details (`-files-r2 FILE`).
- **Files are encrypted before they leave the app** (decided 2026-12-07, the owner left it
  to Claude's call): each file gets its own key, made by the server and kept in its
  database, handed to the uploader with the upload link and to members with the download
  link. The app encrypts in pieces of 1 MiB (AES-GCM, each piece numbered and the last
  one marked, so pieces can't be swapped, dropped or cut off), decrypting each as it
  arrives. Pictures decrypt when they come into view; audio and video over 40 MB wait for
  a click, then play once downloaded (playing while downloading, with skipping ahead,
  would need the app to serve them itself: a later step if wanted). R2 only ever holds
  unreadable data; a leaked R2 key alone reads nothing. The server can still read files, as today. It costs app work once (the
  browser app too, with the browser's own encryption) and nothing on the server.
- **Backups off the machine (audit item 3):** once a night the server copies its database
  (`VACUUM INTO`) to a second private bucket, keeping 30 days; a few MB each. The database
  holds the files' keys, so backups are encrypted with the server's own backup key
  (`backup.key` in its data folder, never sent to the storage; the owner keeps a copy
  elsewhere). `-open-backup` decrypts one.
- **Built:** server/r2.go (signing, checked against AWS's published example), efile.go
  (the format; app/src/lib/efile.js makes the same bytes), backup.go, chat.go's routes
  (`POST /api/files/new`, `POST /api/files/{id}/done`, `GET /api/files/{id}/link`), the
  browser gateway's allow-list, and app/test-files.sh against the real storage (in the
  release gate when ERIS_R2 is set). The browser client's path is the same code but not yet
  tested end to end.
- **Cost:** R2's free tier (10 GB stored, 1 million uploads and 10 million downloads a
  month) covers the owner's server; past it, $0.015 per GB a month. The server's own
  limits (total size, per file, uploads per member) cap what can be stored. Cloudflare's
  spend limits don't cover R2 yet, so the account has a billing alert at $5 a month.

### 16.29 Re-sends for share viewers (built 2026-12-08; released in 0.17.1 and 0.17.2)

Chunk watched the owner's screen share on 2026-12-08 and the picture froze about every
8 seconds (36 times in 5 minutes), while 7-10 Mbps kept arriving with 0.2-2% loss. A
share went to each viewer as a player's stream does: no re-sends, no recovery packets.
So one lost packet left the picture undecodable until a whole new frame came, and on a
line losing a little in bursts that was every few seconds. Skipzzz froze the same way.

- **Viewers get re-sends** (helper: sig.NewAPIs, ViewerCodec, cmd/ptsend/direct.go). A
  viewer's app may ask for a lost packet again (NACK). The helper keeps about the last
  second of packets for each viewer and sends the asked-for ones again on a stream of
  their own (RTX, as browsers expect; in the picture's own stream they'd look like a
  replay to the encryption and be dropped). It costs a round trip on that frame only.
- **Players don't** (Play Together): their stream stays as 5.6 describes. Both share one
  UDP port: the helper has two WebRTC setups on it, picked by whether the app said it's
  a viewer (it sends its screen's specs) or a player.
- **A lossy line test isn't trusted at its peak.** When more than 10% of the line test
  is lost, the settings are worked out from its average, not its fastest 200 ms.
  Skipzzz's test lost 75%; its peak said 33 Mbps and 16.5 Mbps was chosen.
- **Checked by** helper/internal/sig/sig_test.go (a packet asked for again comes again
  for a viewer, never for a player) and app/test-share-loss.sh: a real share through the
  helper over a simulated line losing 2% in bursts, watched by a second app for 40 s.
  Without re-sends the viewer averaged 9 fps; with them 60 fps and no freezes. In the
  release gate.
- **Servers that are off are tried less often** (app/src/lib/conn.svelte.js): every 3 s
  for the first five tries (a restart is back in seconds), then doubling up to once a
  minute; at once when the network comes back or the server is opened. The same "not
  reachable" log line is written once, then at most every 10 minutes with a count. A
  private server switched off for a day had been tried every few seconds all day (3,167
  log lines in one app, and as many asks to the introducer on the owner's server).

### 16.30 Paced frames to direct connections (built 2026-12-08; released in 0.17.3)

On 0.17.2 Skipzzz still saw short bad patches (2-8% lost, 30-50 fps, brief freezes) about
every minute or two while watching the owner's share at 10.8 Mbps. Re-sends can't cover a
burst at a 90 ms round trip. The loss was on the sharer's side: pings from the owner's PC
to the Eris server (a different path entirely) were lost in the very seconds the picture
froze, and none were lost in between, with no rise in ping time. Every line test from that
PC, to any watcher, topped out at 21-22 Mbps: the upload's speed. Frames to direct
connections went out back to back at the network card's speed, and an upload with little
buffer (a cable modem, a policer) drops the end of such a burst, taking whatever else leaves
the house with it. The playing road of Phase 0 already paced (package pace); the direct
road never had.

- **One pacer for everyone connected straight** (helper/cmd/ptsend/directpace.go): each
  frame is cut into packets once and sent packet by packet to every connection, spread at
  the speed the first watcher's line test measured (the rate the settings were planned on,
  16.29), never under 1.1 times what all of them take. At the line's own speed this costs
  no delay: the line can't deliver a frame faster. A frame that finds another waiting goes
  at once, so pacing never builds up a delay of its own. No line test: no pacing, as before.
  `-pace off` turns it off (for comparison).
- **Checked by** cmd/ptsend/directpace_test.go (a frame is spread at the rate; queued frames
  aren't held back) and `PACE=1 app/test-share-loss.sh`: a real share of a busy moving
  picture over a simulated 22 Mbps upload with 2 ms of buffer. Unpaced the viewer saw 17-26
  fps; paced 60. In the release gate.
- **Not yet checked live**: Play Together through the direct road is paced too, once a
  watcher's line has been tested (the end-to-end play test wasn't run while the owner was
  sharing).
- **Live on 0.17.3** (same evening, Skipzzz and jarro watching): with both at 5.3 Mbps,
  8% of reports showed any loss and nothing froze in 7 minutes, against 29% and about one
  freeze a minute for Skipzzz alone on 0.17.2.
- **Watchers who come during the line test now count** (released in 0.17.4). jarro
  connected while Skipzzz's line was being tested; he got the picture at once, but the
  re-plan for two waited for the first plan and was never made, so both got 10.8 Mbps on a
  21.8 Mbps upload for five minutes (22% lost) until a third connection set it right. The
  first plan now shares the line with anyone already watching, and the tested watcher's
  start re-plans too. cmd/ptsend/replan_test.go checks it.

### 16.31 Accounts: more than one device, merging, leaving, and clean-up (planned 2026-12-08; linking built as 16.36, leaving and clearing out as 16.65; merging not)

danny moved to a new PC on 2026-12-08 and joined again as a second "danny": a member is one
login (a token on one PC), and nothing moves it. Claude merged the two by hand on the live
server: the old account (his picture, history, Dev Notes access, DMs) took the new PC's
login, the new account's 3 messages moved to it, and the new account was deleted (server
stopped for a few seconds; the database before it is in /var/tmp/eris-before-danny-merge
on the VPS). The phone app (17) will need the same thing every day. The owner's plan:

- **Link a device** (first): on a device that's signed in, "Add a device" shows a one-time
  code (and a QR code) good for about 10 minutes; the new PC or phone enters it and gets
  its own login to the same account. A member can have several logins, each named ("PC",
  "Phone") and listed in their profile, where any one can be signed out (a lost phone is cut
  off alone). Needs a logins table in place of the one token per member.
- **Merge two accounts** (next, the owner's and admins' tool): "Merge into..." on a member
  does what was done by hand for danny: one account keeps its picture, history, rooms,
  roles and DMs plus the other's, and takes both logins; the other is gone.
- **Leave a server** (a member removes their own account): their login, picture, profile,
  roles and room access go; the name is free again. Their messages stay, shown as from a
  former member, unless they also choose to delete their messages and files.
  Open: whether deleting messages is offered at all (replies and threads lose their start).
- **Inactive accounts removed after a set time, and what they held freed** (the server's
  owner sets it, off by default; the owner wants a year as the usual choice): an account
  nobody has signed into for that long is removed as above, and what it took up on the
  server goes too: the files it sent (from the server and its outside storage; their
  messages show "file removed: its sender left"), its picture, banner and profile, its
  chips, its test results, and direct messages nobody else is left in. The text of its
  messages stays, as "danny (left)" (a few bytes each, and conversations keep making
  sense). Emoji and game packs it added stay: they're the server's now. Never the owner or
  admins. A week before, the owner's Host view lists who will go and how much it frees.
  Open: whether members also see "removed in N days" beforehand.
- **Later, with 16.26's own identities**: linking a device would move that personal key, so
  one identity works on every server; design the logins with that in mind rather than as a
  separate scheme per server.

Security, the owner's condition for all of it (2026-12-08). Today a login is a random
token: the app keeps it in servers.json (readable only by the user, but plain text), the
server keeps only its SHA-256, and every connection is TLS to a pinned certificate.

- **Linking asks the signed-in device, not the new one.** The new device shows a code and
  QR; the member scans or types it on a device that's already signed in, which then shows
  "Link 'Phone' (from <its address and rough place>)? Yes / No". Nothing is ever read out from the
  signed-in device, so a scammer asking "tell me the code on your screen" gets nothing they
  can use. Codes: random (about 40 bits), one use, 10 minutes, a few wrong tries and they're
  void; each server only accepts its own.
- **Every login is seen.** Linking a device posts a notice to all the account's devices
  ("New device linked: Phone, from ..."), and the profile lists every login with where and
  when it was last used; signing one out ends its connection at once.
- **Logins stored safely.** Each login is its own random token, stored hashed on the server
  as now and never shown again. The app moves its tokens into the system's own protected
  storage (Electron safeStorage: the Windows credential store, the Linux keyring) instead of
  plain servers.json; the phone apps use the phone's keychain.
- **Merging can't be used to take someone's account.** A member merges their own accounts
  (signed in on both: link the second device, then "bring in the account this device was
  on"). The owner's tool is for the owner only, not admins, and posts a notice to the room
  log and to the member. Merging never needs anyone's token to leave their device.
- **Leaving has a grace period.** Removing your account takes effect after 7 days, and
  signing in during them undoes it, so neither a mistake nor someone using a stolen device
  deletes an account for good on the spot. What's deleted is deleted from the server and
  its outside file storage; the nightly encrypted backups still hold it until they expire
  (30 days), which the confirmation says.
- **A freed name can't pass for its old owner.** Messages from a removed account keep
  pointing at that removed account, shown as "danny (left)"; a new member who takes the
  name later is a different account with none of that history, and is marked new for a
  while.
- **Inactive removal only ever removes**: it runs on the server's own clock from the last
  sign-in, never on the owner or admins, and it also retires stale logins (an old PC's
  token stops working), which is itself a safety gain. Its runs are written to the server log.
- **Abuse limits** follow the existing join limits: per-address limits on link codes and
  failed tries, and every link, merge, removal and sign-out written to the server log.

### 16.32 License and free code signing (decided 2026-12-09; license released in 0.18.0, signing not applied for)

Unsigned Windows installers meet "Windows protected your PC", where many people give up. The
owner chose the free route over paying (Microsoft Artifact Signing, $9.99 a month): the
**SignPath Foundation**, which signs open-source projects for free.

- **License: AGPL-3.0-or-later** (decided 2026-12-01). So that nothing depends on anyone
  else's say-so, everything tinducvo had contributed (the loopback browser client: its
  gateway in the server, the Docker setup, and the interface's browser layer) was removed
  or rewritten on 2026-12-09; `git blame` shows no line of it left. The web client is to
  be built anew with real certificates (17), which needs no gateway on the PC. LICENSE, the app's package.json, README, PRIVACY.md and
  CODE_SIGNING_POLICY.md on next; the website's footer links them. SignPath's terms also
  rule out "commercial dual-licensing": Eris can't later be sold under a closed license
  as well.
- **What signing looks like:** the publisher Windows shows is "SignPath Foundation", not
  the owner's name. The warning still fades only as downloads build up a record, as with
  any certificate.
- **What SignPath requires, and where Eris stands:**
  - an open-source license for everything in the package: Eris and everything it bundles
    (Electron MIT, FFmpeg LGPL, SDL zlib, LiveKit Apache-2.0, ViGEmBus BSD-3) are open
    source; nothing proprietary. Bundled programs from other projects stay unsigned or
    keep their own signatures, which is allowed;
  - **builds on GitHub's own machines from the public repository**, every job of the
    workflow; today releases are built on the owner's PC by tools/release.sh. To build:
    a GitHub Actions workflow that builds the Windows helper and app (cross-compiled on
    GitHub's Linux machines, as release.sh does), sends the unpacked app to SignPath to
    sign Eris's own .exe files, builds the installer from those, sends the installer to be
    signed, then recomputes latest.yml (its checksum and size change when it's signed) and
    attaches everything to the release. The release gate's tests stay on the owner's PC.
    The app's updater must be told the new publisher name.
  - **every signing request approved by hand** (the owner, in SignPath): about two clicks
    a release, which fits releases only on the owner's word;
  - two-factor authentication on GitHub and SignPath for every team member;
  - "Code signing policy" on the home page and download pages, with their attribution
    line, the team's roles and a privacy policy (done: CODE_SIGNING_POLICY.md,
    PRIVACY.md, README and the website footer);
  - **software that sends data to places the user didn't pick must show its privacy
    policy during installation and offer to turn that off**: diagnostics go only to
    servers the user joined, but update checks (GitHub) and the introducer
    (ft.erischat.net) are Eris's own. Today's one-click installer shows no pages. Ask
    SignPath whether this applies; if it does, the installer shows the privacy page and
    the introducer gets an off switch (updates can't be turned off: compulsory, 16.14);
  - **changes to the system only with proper warning**: the controller driver (ViGEmBus)
    installs only when a host first shares a controller, with Windows asking permission;
  - "a certain verifiable reputation" for programs, not measured anywhere: Eris is young
    and small, so the application may be refused. Then the cheapest paid fallback is
    Certum's open-source certificate (about EUR 49 a year, the owner's name shown, meant
    for non-commercial open source), then Artifact Signing.
- **The Windows build runs on GitHub's machines** (2026-12-20; since 0.23.0):
  .github/workflows/windows.yml builds the server and helper (on Linux, the same compilers
  and libraries as here, by checksum) and, when asked, the installer on a Windows machine,
  where it's installed and started too. tools/release.sh pushes a release's exact code to the
  `github-build` branch, runs its tests meanwhile, and takes the Windows files from there. It
  publishes nothing by itself. The programs come out byte for byte the same as built here
  (no build time or id in them), so unchanged ones still aren't uploaded again. Tried whole
  without publishing: 4 minutes, installers included. A promotion builds the programs again, as the version is written in
  them; left so by the owner (2026-12-20), since it costs nothing: GitHub's standard machines
  are free for public projects (its pricing page; 0 billable minutes on our runs). The files
  are kept there for a day, as storage isn't clearly free.
- **What happened (2026-12-09 to 12-20):** the owner asked on 12-09 to get this started. The
  licence reached master the same day, with 0.18.0. The GitHub build was Claude's to do and
  needed nothing from anyone, but was written down as coming after the application; the
  owner was never told it was their turn to apply, nor given the promised answers, only a line
  in later reports that it wasn't applied for. Meanwhile CODE_SIGNING_POLICY.md said it was
  all in use. GitHub's own checks had also failed on every run since 12-05 (a library
  missing), unseen. Both fixed on 12-20.
- **Meet the criteria, then ask** (the owner, 2026-12-20). Every condition in their terms, read
  in full that day, and where Eris stands:

| Their condition | Eris | Left |
|---|---|---|
| No malware; no hacking tools | nothing of the kind | |
| Open-source licence, nothing proprietary | AGPL; everything included is open source | |
| Maintained | yes | |
| Already released in the form to be signed | done: 0.23.0's installers were built on GitHub | |
| What it does is described on the download page | erischat.net | |
| Built from source in a verifiable way | windows.yml on GitHub, same bytes as here | |
| Every program says Eris and the same version | done in 0.23.0: tools/winres.sh, app/tools/same-version.cjs; checked by windows.yml | |
| Own programs only are signed | Electron's, SDL's, ViGEmBus' and FFmpeg's files aren't | |
| Warns before changing the system | the controller driver asks first | |
| Ways to uninstall | Windows uninstaller (tried by windows.yml); README says how, for both systems | |
| Privacy policy, others' included | PRIVACY.md | |
| Privacy policy shown while installing, with a way to turn off what it describes | done in 0.23.0 (16.51): shown on a first install, with the introducer's switch. Updates can't be turned off (16.14), and the page says so | they may ask about updates |
| Two-factor sign-in for everyone with write access | the owner's is on (2026-12-20) | tinducvo, asked privately on 2026-12-20 |
| Code signing policy on the home and release pages | website footer, and the release notes since 0.23.0 | |
| **A verifiable reputation** | 0 stars, about 20 installer downloads | people |

- **What "reputation" looks like** (measured 2026-12-20, a random 100 of the 388 projects on
  signpath.org, 97 found on GitHub; as they are now, not when they were accepted): the middle
  one has about 700 stars; nine in ten have 89 or more; four have under 50, the smallest 7
  stars and 57 downloads (a university museum's). They publish no number. A sensible mark to
  ask at: about 100 stars and a few hundred downloads by people we don't know.
- **After that:** apply; then a signing step in windows.yml, the updater told the publisher,
  and the first signed installer. The warning only starts to fade from then.
- The Windows helper carries its version now, so it would be a new download every release;
  release.sh keeps the last published one while its source is unchanged (16.38).

### 16.33 Smaller releases, shorter tests (2026-12-09)

The owner found releases taking 15 minutes and 535 MB. Measured: Eris's own code is 5 MB of
the app; the rest is Electron, bundled programs and the tests' fixed waits.

- **LiveKit is no longer in any release or installer** (115 MB less to upload each time,
  57 MB less in each installer), and servers no longer run it at all (16.34). Members'
  apps will need it when they relay calls (16.27): it's then published once per version
  in its own release of this repository (tools/livekit-release.sh; never "latest", so
  updates ignore it), downloaded once and kept until its version changes.
- **English only**: Electron's other 54 interface languages are left out (Eris is in
  English). **The Linux helper is built without debug symbols**, as the Windows one was.
- **App updates already download only what changed** (both installers' block maps), so a
  member's update is far smaller than the installer.
- **Release tests: what each checks, and the rule for adding one.** Measured: network
  change 6 s, mute key 4 s, introducer 5 s, restart 10 s, direct voice 3 s, files ~7 s. The
  time was in fixed waits: the call test waited a minute for an empty call room to be
  cleared (now 3 s on its own test server, ERIS_ROOM_GRACE: 91 s to 8 s), and both share
  tests ran a second time with their fix turned off, to show the difference (GATE=1 in the
  release: the fixed version only, which must hold 50 fps or more with at most one freeze:
  about 100 s to 50 s each). The comparison runs stay for when that code changes.
  **Rule:** a test joins the release gate only if it checks something members rely on,
  that no other gate test covers, and that could break without anyone noticing; tests that
  prove a single fix run when that code changes, not every release. The gate's budget is
  about 5 minutes: a new test fits in it or replaces one.
- **A flaky test was a real bug**: the network-change test failed now and then because the
  camera button did nothing, silently, while a call was still connecting. Now the camera
  comes on as soon as the call has connected, and a camera that can't be used is logged.
- **FFmpeg is published once too**, not in every release or installer: the Windows app
  downloads it once from its own release (tools/ffmpeg-release.sh writes
  app/main/ffmpeg.json: tag, file, checksum, DLLs) into its folder, in the background soon
  after start and at the latest before the first share or PC sound, keeps it across
  updates, and swaps it only when ffmpeg.json names another (app/main/ffmpeg.js; the
  helper finds the DLLs on its PATH). tools/release.sh refuses to release while ffmpeg.json
  names no published FFmpeg. Linux uses the system's FFmpeg, as before.
- **A Windows FFmpeg with only what the helper uses** (tools/ffmpeg-build.sh): the earlier
  build had every codec (160 MB); the helper loads only avcodec, avfilter and avutil
  (and their swscale and swresample), and names five encoders, two decoders, three
  hardware decoders and nine filters. Built in the same toolchain image the earlier build
  came from, at the same FFmpeg commit; the build fails if any name the helper uses is
  missing from the DLLs.

### 16.34 Servers never carry calls; LiveKit gone from the server (2026-12-09)

The owner's rule: no server ever relays sound or pictures. As calls grow, members' own
PCs will relay for each other, spread evenly by what each can give and with spares
(16.27); they are the ones who will need LiveKit. So the server's switch back to calls
through its own LiveKit (16.25's fallback) was removed, and with it everything that only
served it: running and configuring LiveKit, its call tokens and /rtc, the check of who
LiveKit says is in each call (callcheck.go), the microphone turns enforced through
LiveKit (taking turns is held by the apps, 14), the relay for members reached through an
introducer (turn.go, and the link's relay stream), the router port and firewall rule for
UDP 7301, and the shared-LiveKit option. Every server now runs calls one way only:
straight between the members' PCs. The old flags (-voice, -media-port, -livekit-shared,
-livekit-keys) are accepted and ignored so older service files still start; an owner's
saved "through LiveKit" setting is simply no longer read. The app lost the LiveKit call
path (it keeps livekit-client only for its microphone track) and the server page's Calls
switch. Tests: test-shared-livekit.sh and test-voice-outside.sh (which tested a member
reaching the server's LiveKit from outside) were removed; the call, restart and
end-to-end tests had been running on LiveKit calls and now test direct ones, as members
use them. The streaming helper's LiveKit publishing went too (cmd/ptsend/livekit.go is
now stream.go, peer to peer only): without LiveKit's libraries its Linux program went from
23.7 to 13.4 MB.

### 16.35 The web client (built 2026-12-14; first served from the server, corrected the same day)

The owner's on-ramp: Eris in a browser, nothing to install, opened from the website's
button or straight from a link.
- **It lives on Cloudflare Pages** (app.erischat.net, project eris-app; free), never on an
  Eris server: the VPS carries no extra load for it (the owner's rule: the servers are where
  the margins are). tools/pages-deploy.sh puts it there; tools/release.sh runs it after
  each publish, so it's always the released version. A first build served it from the
  server itself; the owner corrected that against those earlier decisions.
- **Links:** erischat.net's "Use it in your browser" opens it; `app.erischat.net/?server=NAME`
  (and `&invite=CODE`) goes straight to joining that server, with no landing page first.
- **Servers answer it** (server/web.go) with the same API desktop members use, and no files:
  with `-web NAME` on 443 for that name, with a Let's Encrypt certificate the server gets
  and renews itself (TLS-ALPN on 443, in acme/ in the data folder), allowing requests from
  the web client's address only (`-web-app`, CORS). A browser member costs the server what
  a desktop member does. Desktop apps are untouched (their port, their pinned certificate).
- **The same interface** (app/src): bridge.js picks the web bridge (web.js) when there's no
  Electron: requests with fetch, memberships in the browser's storage, downloads by link,
  servers joined by name (a pasted desktop join link works: its name is kept). Missing or
  doing nothing there: the streaming helper (Play Together, Go Live, PC sound), hosting,
  the key outside the tab, updates, the VPN check, link previews. Sharing a screen works,
  by the browser's own picker. Settings hides Network and Your stream.
- **Updates (16.14):** a browser can't update itself; the web client is always the released
  version (deployed by tools/release.sh). If a server is newer, the page says so and loads
  itself again every minute until the newer web client is out.
- **Which servers a browser can reach:** only those with a name of their own, `-web` on and
  TCP 443 reaching them. A server at home reached only through the introducer (16.23) can't
  be (a browser can't use the introducer), nor one with no domain.
- **Many servers on one machine (later):** behind one front door, all under
  `*.erischat.net`, that door holds one wildcard certificate (Let's Encrypt by DNS, through
  Cloudflare's API) for all of them, instead of each server getting its own with `-web` (Let's Encrypt
  also limits certificates to 50 a week per domain). `-web` is for single servers: the
  owner's own, and self-hosters with a domain of their own.
- **Security:** memberships sit in the browser's storage, so the page allows no framing by
  other sites (Pages headers, tools/pages-deploy.sh) and loads nothing from elsewhere
  (its content policy). PRIVACY.md has a web section.
- **One account on the desktop and in the browser:** 16.36.

### 16.36 One account everywhere: a key pair, moved by one-time links (the owner's plan, 2026-12-14; released in 0.19.0)

The owner's requirement before the web client goes live: a member is one account on every
device and client (desktop, browser, later phones), seeing the same history, online on
several at once without anything breaking (as in Discord), and never shown as several
members ("Bob", "Bob (web)"). No central account service (16.26; the VPS load rule).

- **The account is a key pair** (Ed25519, made on the member's device by WebCrypto). Each
  server knows a member by their public key. Any device holding the private key signs in
  to any server the member is on by signing that server's one-time challenge; the server
  then gives that device a session of its own. History, DMs, roles and rooms already live
  on each server under the member, so every device sees all of it.
- **Moving the account to another device or client: a one-time link** (also shown as a QR
  code), in either direction: desktop to browser, browser to desktop, browser to phone.
  The device that has the key encrypts it, with the list of the member's servers, under a
  random secret, and leaves only that encrypted blob in a mailbox (a Cloudflare Pages
  Function beside the web client, app.erischat.net/api/link: free, nothing on any Eris
  server). The link carries the mailbox slot and the secret after `#`, which never leaves
  the browser. Opening it fetches the blob (which the mailbox deletes as it hands it over,
  or after 10 minutes if nobody does), decrypts it and signs in everywhere. The mailbox
  never sees the key.
- **No second "you"** (2026-12-16, from the audit): joining under a name a current member
  already uses is refused, pointing to the account link (BillyBobJoe had become two).
- **Several devices online at once:** the server keeps every connection a member has open;
  they appear once, online if any device is; a call is on one device at a time.
- **Existing members keep their accounts:** on the first start after the update, each app
  makes a key pair (if it has none) and registers its public key, signed in with today's
  login, with every server it's on. Nothing changes for anyone.
- **Safety:**
  - a link works once and for 10 minutes; whoever opens it in time gets the account, so
    the app says so where the link is shown, and the member's other devices are told
    when a new device signs in;
  - **Replace my key** (Settings): a new key pair, registered with every server; every
    other device and session is signed out until it's linked again;
  - **a recovery file**: the key saved to a file the member keeps; losing every device and
    the file loses the account;
  - a browser keeps the key in its own storage (it must be movable, so it can't be locked
    in), and the web client's page allows no framing and loads nothing from elsewhere.
- **Not used:** third-party key services (passkeys through Apple, Google or 1Password):
  they don't work well in the desktop app or on Linux, and they're bound to website
  addresses, not to each Eris server.
- **Later, with 16.26:** the same key is the member's identity for messages between
  servers.
- **Where it lives:** server/keys.go (challenges, the key, key sign-in, sessions; join with
  a key that's already a member's signs in instead), app/src/lib/account.svelte.js (the
  key, registering it, links, the recovery file, replacing), AccountPanel.svelte (Settings,
  Your account, with the link's QR code: uqr), web/functions/api/link/[id].js (the mailbox,
  a KV namespace made by tools/pages-deploy.sh). The Pages token needs Pages and Workers KV.

### 16.37 Two tracks: Eris (stable) and Eris Test (rolling candidates) (the owner's decisions, 2026-12-15; in use since 0.20.0)

The owner's model: work goes out first on a rolling test track; the main app becomes the
stable track, which only moves when a candidate is promoted.
- **Eris Test: one test app, not one per candidate.** The same code built as the test track
  (app/builder-test.cjs: app id net.eris.test, name "Eris Test", its own folder, menu entry
  and desktop icon; VITE_ERIS_TRACK=test for the window's code). It installs beside Eris
  and rolls with every candidate (X.Y.Z-rc.N), as the main app rolls today.
- **Where candidates live:** one rolling GitHub pre-release, tag `test`, titled "Eris Test
  X.Y.Z-rc.N", never marked latest: the code update lists and the server programs (16.38);
  each candidate's replace the last one's, and the commit is tagged vX.Y.Z-rc.N. Eris Test
  installs from the `eris-installers` release; a candidate server updates from `test`
  (server/update.go: testReleaseAPI). Stable apps and servers look only at
  releases/latest, so they never see it. Versions order rc.1 < rc.2 < X.Y.Z.
- **Each track keeps to its servers:** Eris Test joins only servers running a candidate
  (the test server), and Eris says to use Eris Test if pointed at one (conn.svelte.js).
- **Eris (stable)** stays on the last promoted release until a candidate is promoted.
- **The test server** (tools/test-server.sh up|update|down|link): a second eris-server on
  the same VPS, service eris-test, data /var/lib/eris-test, program /opt/eris-test, name
  test.erischat.net (DNS only), TCP and UDP 7310 (UDP 7312 network check), no introducer.
  Browsers reach it on 8443 (its certificate through port 80, since the real server holds
  443: web.go), from its own web client at test-app.erischat.net (Pages project eris-test,
  the same link mailbox). Its data was made once from the real server's members (with
  their account keys, so testers arrive as themselves, with Eris Test borrowing the stable
  Eris's key), roles and rooms: no tokens, messages, files or DMs. Anyone with the link may
  join. It's up only while there are candidates not yet promoted, and down otherwise
  (stopped, not wiped).
- **Publishing a candidate:** tools/release.sh X.Y.Z-rc.N --publish, from next only (no
  merge into master): the usual tests, then Eris Test, the server and the helper onto the
  `test` release, the test web client onto test-app.erischat.net, and the test server up
  on it.
- **Promotion:** tools/release.sh X.Y.Z --publish takes the newest X.Y.Z-rc.N and refuses if
  the code changed since (only the version may differ; NO_CANDIDATE=1 for an urgent fix).
  It releases as usual (the stable track), the production server is updated, which brings
  every stable app with it (16.14), and the test server goes down. Eris Test stays on the
  candidate until the next one.
- **Replaces** the old local dev server: tools/dev.sh, its data and the dev and Eris Server
  desktop icons were removed on 2026-12-15.
- **From now on, work goes out as candidates first.**

### 16.38 Uploading only what changed: code updates (the owner's rule, 2026-12-09; built 2026-12-15)

The owner's rule (16.33): don't re-upload what hasn't changed, and don't make members
download it again. Until now every release uploaded both full installers (~275 MB, mostly
Electron, unchanged between releases), and each candidate plus its promotion would have
doubled that.
- **An installed Eris updates by its code only:** Eris's code (app.asar, the same for both
  platforms and both tracks, a few MB), the helper's files and the server. app/main/boot.js
  is the app's first file: it starts the newest downloaded code in <userData>/code/<version>/
  if it's for this base and newer than the installed copy, otherwise the installed copy.
  app/main/codeupdate.js fetches the track's list (code-<os>-amd64.json: the stable track's
  latest release, or the rolling `test` release), copies files that didn't change from the
  version already on the PC, downloads the rest, checks every sha256, and switches over;
  the app restarts into it with nothing to click (16.14).
- **Found by testing on this PC before any tester did (2026-12-15):** on Linux the restart
  never came back (an AppImage runs from a mount that's gone once it exits, and Electron's
  relaunch didn't start it again): the updater now starts the AppImage itself, after
  letting go of the one-copy lock, and logs any failure; the tidy-up after a good start
  deleted an update still downloading (it now leaves *.part alone); progress counted files
  copied from the PC (it now counts downloads only). Testing uses ERIS_CODE_LIST_URL, a
  local copy of the update files.
- **Safety:** a new version is kept only once it has started properly (the window loaded and
  stayed up ten seconds); it gets two tries, then the installed copy runs and that version
  isn't fetched again, only a newer one. A version that fails to load at all is dropped at
  once.
- **Stored by content:** the code and helper files live compressed in one `eris-files`
  release, named by their checksum: a file already there isn't uploaded again (the helper
  usually isn't). The server is each release's own eris-server-* asset, which servers need
  anyway. app/test-codeupdate.mjs checks all this in the release gate (under a second).
- **Full installers only when the base changes:** the base is Electron's version plus the
  starter's own number (app/package.json erisBase). Each track's installers and update feed
  (latest*.yml, test*.yml) sit in the `eris-installers` release; an app with a different
  base updates through them (electron-updater, generic feed). Stable installers are attached
  to the release that built them, with latest.yml beside them, so apps from before this
  (0.19.1, which only look there) update once more the old way; the feed points at them.
  *(That held only while 0.20.0 was the newest: corrected in 16.47.)*
- **The track is decided where Eris runs, not when it's built:** the installed app says
  (boot.js from its installer's package.json; the window asks the main process), and the
  web client goes by its address (test-app.erischat.net), so one build serves both tracks.
- **Promotion** skips the tests (the same code was tested as the candidate) and uploads only
  the new version's code (a few MB) and server programs; installers only if the base changed
  (once at 0.20.0, the first stable release with code updates).
- **Downloads on the website** go through erischat.net/download (and /windows, /linux):
  redirects written when the site is deployed, from the installers feed.
- **The server programs go up compressed** (gzip, 31 MB to 13 MB; xz would reach 10 MB but
  neither Go's nor Node's standard library reads it): servers from 0.20.0 on update from
  eris-server-*.gz, checked against the program's own checksum in SHA256SUMS
  (server/update.go), as do code updates and tools/test-server.sh. Releases carry only
  the compressed ones; 0.20.0 and 0.20.1 also carried the uncompressed ones for servers
  from before 0.20.0, dropped after 0.20.1 at the owner's word (RAW_SERVERS=1 brings them
  back). A server from before 0.20.0 looks only in the newest release, so since 0.20.2 it can't
  update itself (16.47).
- **Sizes:** a candidate uploads ~15 MB (Eris's code and the two compressed servers), a
  stable release ~46 MB while it keeps the uncompressed servers; it was ~300 MB. Members
  download a few MB.
- **Still open:** fetching FFmpeg (and later LiveKit) from their makers instead of our own
  copies (the owner's question, 2026-12-09).

### 16.39 FFmpeg straight from its builders (the owner's question, 2026-12-09; done 2026-12-15)

The owner asked why Eris publishes FFmpeg at all when its builders already do. It needn't:
the Windows app now downloads the very same build from BtbN's FFmpeg-Builds (the LGPL,
shared build Eris always used), at the address in app/main/ffmpeg.json, checks its sha256,
and keeps only bin's DLLs and the license (app/main/ffmpeg.js). BtbN keep the last build of
each month for two years, so ffmpeg.json names a month-end build and the date it's kept
until; tools/release.sh refuses to release if that address is gone and warns three months
before. The folder name is unchanged, so Windows members who already have FFmpeg download
nothing. Their zip is 80 MB against our trimmed 69 MB: 12 MB more, once per FFmpeg version.
Dropped with it: tools/ffmpeg-release.sh and the slim-build script (tools/ffmpeg-build.sh),
which only made sense for a copy of our own. Our copy (the release
ffmpeg-n8.1.3-27-g8dca1586f4-win64-lgpl-shared-8.1) stays until no Eris pointing at it is
left, then can be deleted on the owner's word. LiveKit, when members need it (16.27), is
to come from LiveKit's own releases the same way.

### 16.40 Never a silent wait (the owner's rule, 2026-12-15)

Testers reported, and the owner saw during screen shares, Eris showing a black screen for
minutes with no word of what it was doing, then sorting itself out. The cause: on Windows,
the video tools (FFmpeg, 16.39) were fetched quietly 15 s after start, and a share started
before that waited for the whole download in silence; update notices were a small corner
note (Dev Notes #170) with a percentage and nothing else; a share tile was plain black until
its first picture; and full installs on Windows ran silently.
- **The rule:** nothing keeps anyone waiting more than a couple of seconds without saying
  what's happening, how far along it is, and, for downloads, the size, speed and time left.
- **The video tools** are fetched as soon as Eris starts (not 15 s later), with a progress
  card (ffmpeg.js reports bytes; update.svelte.js works out speed and time left); a code
  update fetches the next version's tools before restarting, so a share never waits on
  them after an update.
- **Updates** show a panel with a bar, MB done of total, speed and time left, and the step
  (Eris's code, the video tools, restarting, installing). One a server requires covers the
  window while it downloads and restarts (seconds for a code update); a wait for it to be
  published, or a failure, is a card, so other servers stay usable (ProgressPanel.svelte).
- **The Windows installer** shows its own progress window instead of running silently.
- **Share tiles** say what they wait for, with the seconds: connecting to the sharer's PC,
  or the first picture (attach() reports when it's on screen); after 15 s they say why it
  may take longer. The play view (GameView.svelte) says the same since 2026-12-20 (on next);
  it said only that it was waiting, and nothing once the connection was up.
- **Files being sent** (2026-12-16, from the audit) show encrypting %, then MB done of
  total, speed and time left, through outside storage or the server's own.

### 16.41 A stripping pass (the owner's review, 2026-12-16)

A review for bloat and code that no longer serves anything, then removals, tested once
at the end (every release test passed on the first run, 155 s).
- **On the owner's PC:** 59 old release builds in dist/ and the installer build's
  leftovers, 22 GB; tools/release.sh now removes them itself after each publish.
- **On GitHub:** with the owner's OK, the installers (15.4 GB, 2026-12-15) and then the
  server programs and LiveKit copies (4.9 GB) of every release before 0.19.1: release
  storage went from 20.9 GB to 1 GB.
- **LiveKit's library is gone from the app.** It was used only to make the microphone
  track; app/src/lib/mic.js does that now (the browser's own track; mute, restart on a
  new device, and our processor, noise.js). The app's startup code went from 1.8 MB to
  0.9 MB. The tools that published our own LiveKit copy went too (members' relays, 16.27,
  will take LiveKit from LiveKit's own releases, 16.39).
- **Loaded only when needed:** the table and its drawing engine (PixiJS, 435 KB) load when
  a table opens, not at every start; one emoji dataset instead of two (275 KB less).
- **Removed as dead:** the prototype's ptclock and run-*.sh scripts, app/test-e2e.sh (run
  by nothing; covered by the release tests), the server's -exit-with-stdin (only the
  retired dev server used it) and five unused functions, LiveKit-era permission helpers,
  an unused emoji list, a committed deploy cache (.wrangler), stale lines in the READMEs.
- **GitHub Actions** checks pull requests only; our own pushes aren't re-tested there (the
  release tests do that).
- **Left for later, each its own decision:** the streaming helper's prototype modes (its
  standalone network mode, the external-FFmpeg path, experiment options).

### 16.42 Controllers: SDL on Windows, kernel codes on Linux (2026-12-16; 0.20.1 and 0.20.2, straight to stable)

danny's GameSir pad, in a non-Xbox mode, came through with its buttons and axes in the
wrong places (Y as LB, a trigger as the right stick, the left trigger half in at rest), and
flashed between that and the right reading. Two causes: the player's native reader
(eris-keys -padstate) read only XInput, so a pad in another mode fell back to the browser's
raw reading; and that raw reading, never at rest (a trigger resting at -1), kept taking
over from the right one. Now the Windows reader uses SDL's game controllers (SDL2.dll
already ships with the helper; its database knows the layouts of GameSir, PlayStation,
Switch and most other pads, in their various modes), and the browser's reading is used
only for a controller it knows the standard layout of (app/src/lib/pads.js). Linux keeps
its reader (the kernel's standard controller codes). Checked: the reader builds for
Windows and, run under Wine, finds a controller through SDL and reads it right at rest.
**The owner's exception (2026-12-16):** released straight to stable as 0.20.1, no
candidate, so a player wasn't asked to test on Eris Test.

**0.20.1 didn't fix it, because danny is on Linux Mint, not Windows** (found after the
release, from the owner). On Linux the reader read the joystick devices *by position*,
assuming every pad lists its controls in the Xbox order; the GameSir T7 there has two
extra buttons (C, Z) and its right stick on Z/RZ, triggers on brake/gas, so everything
shifted: exactly the symptoms seen (reproduced with a simulated pad of that layout: Y as
LB, LB as Back, Select as R3, Start nothing, the left trigger as the right one, the right
trigger as the right stick, and at rest half a trigger and the right stick up). The Linux
reader now reads the input devices by the controls' names (kernel codes) with each axis's
range, and knows both layouts (eris-keys/padstate_linux.go, TestPadLayouts); the same
simulated pad then comes through right. Also: the native reading always wins over the
browser's when it has a controller, and the player's app tells the host which controller
it reads, so the host's log shows it. Lesson: confirm the player's platform and which
reading is used before fixing.

### 16.43 Voice & video lists the devices again (2026-12-19; released in 0.21.0)

Settings showed "None found" for every microphone, speaker and camera from 0.18.0 to 0.20.2,
while calls worked. The list came from a function of LiveKit's library; the import went with
LiveKit in 0.18.0, the call to it stayed, and an empty `catch {}` turned the error into an
empty list. The browser's own list (enumerateDevices) is used now; if listing fails, the
menu says so and the log says why.
- **Eris's own sound device** (it catches a share's sound on Linux) is left out of the menus.
- **The speakers menu had also stopped doing anything** in the same change. Calls and
  shares play through the speakers picked again; event sounds and ringtones stay on the
  system's default, as before. Speakers saved by older versions are ignored, so nobody's
  sound moves when they update; with nothing picked, nothing is touched.
- **Why nothing caught it:** no test looked at Settings; the stripping pass (16.41) looked
  for "livekit" by name; and the traceability matrix checks decisions, not whether features
  work. The calls test now checks that the lists aren't empty and that picking speakers
  works. And every release now starts with a scan of the app's source files for names that
  no longer exist (app/test-names.mjs, a second; the owner's yes, 2026-12-19), also when the
  other tests are skipped: it finds this bug in 0.20.2's code, and nothing else.

### 16.44 Voice buttons always there; panels resizable (Dev Notes #308, #309; 2026-12-19; released in 0.21.0)

The owner's notes, designed together on a working drawing first.
- **The button bar (VoiceBar.svelte) is always there**, with the same five buttons in the
  same places: mute, deafen, camera, share, phone. The phone is green and joins the room
  looked at (or calls, in a direct message), and is the red hang-up button in a call. Join
  voice beside Send is gone. On phones the Join button in the header stays, since the bar
  is in a drawer there.
- **The line above** says what the phone would join and how many are there, or where you are.
- **Four looks:** faint and dashed, not now; solid, ready; green, on or go; red, muted or
  leave. A button that can't be used now still answers, saying why in the corner.
- **Switching rooms in a call:** the phone hangs up then, so *Switch to #room* appears above
  the buttons while another room is looked at.
- **Camera and share wait for the call** (they don't join by themselves): a stray press
  can't put someone's camera or screen in front of people.
- **PC sound and taking controllers back** show only when they apply: seven buttons are
  cramped at the usual width.
- **Mute and deafen work before joining.** Joining used to switch the call's sound on even
  when deafened (also on rejoining after leaving deafened); it stays off now.
- **The bar is pinned** under the rooms list, which scrolls by itself; it used to scroll
  away with a long list.
- **The rooms' and the members' panels** are sized by dragging their edge (Grip.svelte; arrow
  keys too, double-click to put back), kept on each PC. The chat keeps at least 360 px: in a
  small window the panels give way first. The rooms go down to 180 px, the members to 150.
- **The profile card** opens beside the members list however wide that is, and stays on
  screen on a phone.

Checked in the real app on a hidden display with 30 rooms and real mouse events (every
state, switching, double-click, dragging, limits, a small window, a phone's size, widths
kept after a restart), and the calls test.

### 16.45 The push-to-talk key comes back; the old introducer name (2026-12-19; released in 0.21.0)

- **The key reader (eris-keys) is started again when it stops by itself**, after half a
  second, then longer each time; when it has stopped more than five times in a row (each
  within a minute of starting) Eris gives up, says so, and the key works only while Eris
  has focus. Before, it stayed stopped; and ended by a signal it said nothing, so Eris
  still believed the key was watched and ignored it in its own window too: dead everywhere
  until a restart. Possibly jarro's "my push to talk died" (#275), but there are no
  diagnostics of it. A key held as the reader stops counts as let go, so the microphone
  doesn't stay open. app/test-keys.sh now kills the reader mid-call and presses the key
  again.
- **Links that name ft.zapto.org as their introducer** (from before 2026-12-07) use
  ft.erischat.net: the old name no longer exists, so that road to a server at home was shut.

### 16.46 Each panel sized by itself with Shift+wheel (2026-12-19; released in 0.21.0)

The owner's intention with Dev Notes #48 and #53 all along: every panel zooms on its own.
Built at the time as the whole app by Shift+wheel, and only the members list by itself.
- **Shift+wheel sizes the panel under the mouse** (sizes.svelte.js), 70% to 220%, kept on
  each PC: the rooms (names, pictures, the voice buttons), the chat (its title, messages
  and typing box; @Eris too) and the members. Over anything else it does nothing.
- **Scrolling never sizes the whole app.** Ctrl with + or - still does; Ctrl+0 puts that and
  every panel back.
- **Left alone:** videos and shares (their dividers size those), a table (its own zoom) and
  what pops up (menus, the emoji picker), which are drawn outside the sized parts.
- **The chat keeps its place:** at the newest message it stays there; scrolled up, the
  message at the top stays in view.
- **When the chat is short of room**, the typing box's buttons go under the words, its hint
  stays on one line and it never takes more than about a third of the window. Long room
  names are cut with dots instead of pushing the buttons out.

Checked in the real app on a hidden display (each panel alone, both limits, a restart,
Ctrl+0, the emoji picker and search box in place, 80 messages).

### 16.47 No Eris is ever stranded: old apps can always update (the owner's rule, 2026-12-19; in use since 0.22.0)

Chunkatuff, on 0.19.1, couldn't update to 0.21.0: "Cannot find latest.yml in the latest
release artifacts". Apps from before code updates (16.38) look for latest.yml in the newest
release and nowhere else. 16.38 promised them one more update the old way, but the files
were attached only to releases with new installers: 0.20.0 had them, and 0.20.1, 0.20.2 and
0.21.0 didn't. With updating compulsory (16.14) those apps were shut out and couldn't help
themselves.
- **Every stable release carries latest.yml and latest-linux.yml.** Without new installers
  they point back at the release the installers sit in (`../v0.20.0/...`, which the old
  updater resolves): about 1 KB, nothing re-uploaded. The old app installs 0.20.0, and that
  takes the code update to the newest.
- **Checked by the old updater's own code** (app/test-oldupdate.mjs): what 0.19.1 would
  download on Windows and Linux, there, at its stated size. release.sh refuses to publish
  when it fails, and checks the live release again afterwards.
- **v0.20.0 must stay** (the installers' release), until new installers replace it. *(They have: its installers were taken down 2026-12-28, 16.70 D.)*
- **Servers:** one hosted through the app is refreshed from the app's own, so it follows the
  app. One run on its own from before 0.20.0 can't update itself since 0.20.2: it looks for
  the uncompressed program, dropped at the owner's word after 0.20.1 on the wrong
  understanding that 0.20.1 would go on serving them. None is known to be running. The
  owner, 2026-12-19: not a concern while Eris is being tested among friends; looked at
  again when it's ready for everyone.
- **Fixed the same day**, straight to stable at the owner's word and with no new release: the
  two files were added to 0.21.0. Chunkatuff's 0.19.1 on Windows then updated.
- **The error on screen** is one short line now, the whole of it in the log.

### 16.48 Away that always comes back (2026-12-19; released in 0.22.0)

The owner, typing and talking, was shown as Away and never came back by himself. The app
stored "away" on the server as if he had chosen it, and remembered only in its own window
that it had done so. Anything that lost that memory left him there for good: Eris restarting
while away (every update does), coming back while it was reconnecting, or a second PC going
idle. Dev Notes #63 and #83 had each fixed what counts as being active (controllers, the
voice), never the way back.
- **The status is only what the member chose.** Each open Eris says whether it's idle
  (`idle`, when it changes: nobody has used it for 10 minutes). The server keeps that with
  the connection, in memory, and shows an Online member as Away while all of theirs are idle
  (Hub.idle). A connection that goes takes its idle with it, so nothing is left to undo.
- **Never for another status:** a chosen Away, Busy or Do not disturb stays as it is, and an
  invisible member's idling is told to nobody (it would give them away).
- **The browser version** says it too (the last time its page was used); before, it never did.
- **Cost:** one small message when a device goes idle and one when it's back, then the usual
  news of a member's change. Nothing polled or stored.
- **No one-time change.** 0.22.0 was meant to set everyone left on Away back to Online once, at
  the server's start, and never came to it on an older database. The four it was for were set
  by hand on the owner's server (2026-12-20), so it was taken out, at the owner's word: run
  later, it could only have undone an Away someone chose.
- **Tests:** server/idle_test.go: restart, reconnect, two devices, every other status,
  invisible.
- **Checked in the real app** (two copies on a hidden display, one watching the other): idle
  to Away and back within about 5 seconds, Eris restarted while away, coming back while the
  connection was down, and a chosen Away staying.

### 16.49 Side panels that hold what's in them; no needless retries (2026-12-20; released in 0.22.0)

Two reports from Chunkatuff.
- **Big sizes in narrow panels (Dev Notes #320).** With the side panels at 220% and narrow,
  the voice buttons and the name under them ran out over the chat, the rooms list scrolled
  sideways, and the Owner sign pushed a name out. The voice buttons now go onto more rows
  when they don't fit, nothing is wider than its panel, and the Owner or Admin sign goes
  before the name does (it's on their card too). 16.46's check had covered this size, but
  only that the buttons worked: look at the picture as well.
- **Retries of a server that's off (#266).** 0.17.2 slowed them to one a minute, but opening
  the server started over at one every 3 seconds, so that's what anyone looking saw (his
  log: 9 tries in 10 minutes left alone, 25 while he looked). Opening it now tries once and
  keeps the slow pace; only the network coming back starts over.
- **This PC's own server, when it isn't running,** isn't tried at all: the app knows, and
  says so with *Start server*. It connects within 15 seconds of it running, or at once when
  it's started there. A server at this PC's own address never asks the introducer either:
  it couldn't help, and each try cost the owner's server a question.

Checked in the real app on a hidden display: seven mixes of size and width with nothing
outside its panel, and real connection attempts counted at a server that's off.

### 16.50 A share appears at once (2026-12-20; released in 0.22.0)

Pressing Watch to the first picture took 2.8 to 5.6 s between the owner and danny, and nothing
that took the time needed doing then.

**Why a share took seconds to appear** (traced 2026-12-20 from the streams of 2026-12-16,
  pressing Watch to the first picture; each figure from one PC's own clock):
  - the first viewer of a stream waited 4.5 and 5.6 s, later viewers 2.8 to 3.0 s;
  - **the line test: 1.9 to 2.0 s, every time**, also when every setting is set by hand (then
    it decides only how frames are spread out, directpace.go). It also fills the line: 9 to
    14% of it was lost;
  - **waiting for the sharer's router: about 1.7 and 2.8 s**, for a first viewer soon after
    the share began. The router is asked to open a port as the share starts, and this one
    takes 6 s to say nothing; whoever pressed Watch meanwhile waited for the rest of it;
  - everything else, about 0.9 s: finding each other, and at the same time measuring the
    viewer's screen (about 0.4 s of frame timing, done afresh each time);
  - the share itself is up at once: the encoder ran 0.1 s after it started.

**What changed:**
- **The line is tested once for each pair of internet connections** (helper lines.go). The
  result is kept in lines.json beside the app's settings and used at once from then on, for
  the settings and for the pacing (16.30), which is what keeps controller play smooth. The
  file holds a hash of the two addresses, not the addresses, and goes nowhere. Tested again:
  a new pair (someone new, another network, a VPN switched on), one whose last stream lost
  over 3% on average, one not used for 30 days, and a watcher who's watching other shares
  too (the test says what's left beside those).
- **Nobody waits for a router.** At most 1 s from when it was asked, as the share starts. If
  it agrees later, whoever connects after that is offered its address too.
- **Addresses: enough, not all** (peer.svelte.js, direct.go). Each side used to wait until
  every network card had had its answer or given up, up to 3 s and then 5 s where an address
  server couldn't be reached. Now 0.2 s after the outside address is known, or 1.5 s without
  one. Cameras connect this way too.
- **The viewer's screen** is measured once for each screen, and again in the background.
- **Measured** on one PC over a simulated 22 Mbps line with 30 ms each way, Eris outside the
  VPN as the owner runs it, 0.21.0 against this, one at a time:
  - watching: 2.5 s before; now 0.4 s on a known line, 2.5 s the first time; both then 60 fps
    with nothing lost and no freezes;
  - playing with a controller, five runs each in turn: 36 ms behind and 62 ms for input to
    come back, before and after (medians); on a remembered line 33 to 37 ms and 60 to 64 ms,
    with the picture after 0.7 s;
  - where no address server answers: about 10 s before, 2 to 4 s now.
- **Not yet tried between two homes.** The first share with each person still has the test.

### 16.51 A privacy page in the Windows installer; the introducer can be turned off (2026-12-20; released in 0.23.0)

For SignPath's conditions (16.32), designed with the owner.
- **The page** (app/build/installer.nsh): two lines, the whole of PRIVACY.md (made into plain
  text at each build, so they can't drift apart), and a box, ticked: *Use Eris's introducer to
  reach servers behind home routers*. Only on a first install: not for updates, not over an
  installed Eris, not with /S. The choice waits in installer.json for the app's first start.
- **The switch** (Settings, Network; app.json `introducer`): off, no introducer is asked
  anything: not to reach a server, not for this PC's outside address, and a server hosted here
  doesn't register with one (from its next start). The main process refuses too. A road
  already open ends at once. A server known to need it says so instead of just not answering.
- **The link says goodbye when it ends** (server/link.go): the server showed people who came in
  through an introducer as online for up to a minute after they closed Eris.
- Settings said diagnostics are kept for 14 days; it's 3, as PRIVACY.md says.
- **Checked:** windows.yml clicks through the page on GitHub's Windows machine at every
  installer build (the policy's all there, box unticked, installed, choice followed, not asked
  again); here, the app with the switch on, off and on again through a real introducer.

### 16.52 A VPN switched on or off no longer cuts Eris off (2026-12-20; released in 0.23.0)

The owner, whose Eris runs outside Mullvad, kept hearing the server connection drop for no
reason. Three drops that day, each 7 min 26 to 36 s after Mullvad was switched on or off; the
server had him as gone about 20 to 30 s after each switch, and for the 7 minutes between no
message or call could reach him, with Eris looking connected.
- **Why, though Eris goes around the VPN** (from Mullvad's source, and shown in a sealed-off
  network, app/test-vpnswitch.sh): split tunnelling decides where packets go, but
  - a connection opened while the VPN is on still has the VPN's own address on this PC,
    rewritten on the way out. Switched off, that address is gone and the connection dead,
    without a word;
  - switched on, the VPN's firewall drops whatever arrives on a connection it hasn't marked as
    going around, and it marks one only when this PC speaks on it. Eris sat quiet, the
    server's "are you there?" was dropped, and the server gave up.
  New connections were always fine. Nothing was wrong with the owner's setup.
- **Why 7 minutes:** nothing told Eris, and Linux asks a quiet connection whether it lives
  after 45 s and then 9 times more: 450 s.
- **Now:** the app looks at the PC's network every second (it was 3). When something moves, or
  the PC wakes up, it asks each server at once whether it's there (`ping`, `pong`), and again
  when it has settled. No answer in 1.5 s: a new connection (conn.svelte.js check). In a call,
  cameras, shares and voices are made again after the server is.
- **The sound only for a real loss:** over 15 s. Then Eris also leaves a note (@Eris) saying
  when it went, when it came back and why; before, nothing on screen said so.
- **Cost:** one tiny message each way per network change or wake-up; nothing regular.
- **Checked** (test-vpnswitch.sh, the real app): switched off, connected again in 2.4 s, nothing
  said; switched on, the same connection goes on; the internet gone for 25 s, back with a note.
  The network-change and call tests pass. Confirmed by the owner with the real
  Mullvad on the candidate, and in the logs: three switches, back in about 3 s, about 2 s, and
  no break at all.

### 16.53 Modules as tabs in a room (the owner's design, talked through 2026-12-23; the table and files released in 0.24.0)

How modules (16.6) are met.

**Built (2026-12-23): the common part, and the table as the first.**
- `server/modules.go`: the list of modules, and which are on (`modules` in settings.json; owners change it
  in Settings, Server, Modules). A new server has none; one from before keeps the table. Off: rooms
  don't show it, its commands are refused, its permissions aren't listed (`module` on each), and what rooms had is kept.
- `conn.hasModule`, `shownPerms`; `Chat.svelte` `tabs`: Chat first, then what the room has; none at all with only
  chat. While another tab shows, messages stay unread: a dot on Chat, and "New" above them on coming back.
- `ModuleView.svelte` holds whatever a tab shows, also filling the screen: messages for 7 s, cameras of who speaks,
  Enter to write. For every module, not only the table (that was to be settled).
- The message box stays under the table when it isn't filling the screen, as before.
- Its cost to a server: nothing new is sent or stored but the list itself.
- `app/test-table.sh`: two players in the real app, 20 s. Not in the gate.

**Files, the second module: released in 0.24.0.** `server/shelf.go`, `app/src/lib/FilesTab.svelte`.
- A file is stored and encrypted exactly as a chat file (16.28); `shelf` says where it is (room, folder, name) and
  marks it as one that stays, so cleaning up and making room pass it by.
- **One limit.** `fit` is asked before anything is sent: it fits; or the oldest chat files (how many, how much) have to
  go, and whoever adds it is asked; or not even then, and it's refused. *When permanent files fill the limit,
  new ones are refused and nothing permanent goes by itself* (Claude's proposal; the owner said to start on it).
- A room with files in it can't be deleted, made one that disappears, or lose its tab. With the module off they're hidden and kept.
- `addfiles` (everyone's, given the first time the module is on) and `managefiles`, also per room. A folder can be for some roles, to see or to add;
  what's in it follows. A file's link is refused to those its folder isn't for; on a server that keeps files itself, someone who saw a
  file's address before could still use it, as with chat files.
- **Cost to a server:** a row of some 150 bytes a file, about as much to list it, and with outside storage no file ever passes through it.
- Tests: `server/shelf_test.go` (the rules, the space, and outside storage with a stand-in); `app/test-shelf.sh` (two people in the real
  app, 15 s). Not tried: real outside storage with this, very large files.

**Next:** the whiteboard, once what it costs a server is worked out.

- **Eris with no modules is the Eris most people want** (the owner, 2026-12-23): plain,
  straightforward chat and voice, with communities in charge of their own servers. Modules are for
  particular communities (board games, streamers), and most will use few or none. So a module
  that's off leaves no trace: no tab, menu, setting or permission of its own, and nothing
  downloaded or run for it.
- **Which modules will come isn't known**, on purpose. The common part is made from what the
  table and files turn out to share, not guessed ahead.
- **The chat, voice and video tab is always there** and open by default. A server has further
  modules available, its owner choosing which; a room is given the ones it wants by its creator
  or whoever may manage rooms (as the table is today), and each has a tab at the top. A tab
  shows its module in the whole space of the chat, for anyone who may be in the room.
- **Only chat in a room: no tabs at all.**
- **A call goes on whatever tab is open.** The Chat tab shows when there are new messages. The
  top part, with cameras and shares, can stay above another module.
- **The table** is to be the first made into a tab, as it's nearly one. It can also fill the screen
  with nothing else of Eris around it; then a message shows for a moment as a small bubble,
  someone's camera can come up while they speak, and one can type without going back to chat.
- **Files, the second:** a file browser for the room, with folders. By permission, people see,
  download, add and remove files, make and remove folders, and change a folder's own
  permissions. What's put there is permanent. It counts against the server's one storage limit:
  the more is kept there, the less is left for files in chat, which still go when old or when
  room is needed. A file that doesn't fit may push out the oldest chat files, after a warning to
  whoever adds it (the owner, 2026-12-23). A folder can perhaps be set to clear itself, after some days or above some
  size, oldest first (the owner's idea, not settled).
- **The whiteboard** after that (Dev Notes #267), once what it costs a server is worked out.
- **OBS (16.7) isn't a room's tab** and no longer the first module: it's for whoever streams,
  perhaps several modules. The aim stands: Eris as a streamer's one place for the stream and
  the community. A longer talk of its own, later.

### 16.54 Two of Chunkatuff's suggestions (Dev Notes #327; released in 0.24.0)

Built as below (voice.svelte.js `muteStream`, hearself.svelte.js). Muting isn't kept: next time you hear the stream. A
recording is packed as a call packs a voice (Opus, 24 kbit/s).

- **A mute button on a stream you watch.** Today there's only its volume (0 to 300%, behind 🔊).
  One press mutes, another brings back the volume it had.
- **Hear how you sound to others** (Settings, Voice & video): your own voice, live, or recorded
  and played back, through exactly what a call does to it (noise reduction, the sensitivity
  gate, levelling), so it's what other people would hear. Today's *Test my microphone* only
  shows the level. Live needs headphones, or the speakers feed the microphone: it should say so.
  The recording stays on the PC and goes when the test ends.

### 16.55 Diagnostics taper off to nearly nothing (the owner, 2026-12-23)

Diagnostics are there to get Eris working well. As it settles they're cut back step by step, and
by the time Eris goes public there's next to nothing: members' PCs, their lines and servers aren't
to be kept busy with it. Together with 16.16's privacy review when testing ends.

**Measured on a real share** (owner to Chunkatuff, 2026-12-22, 5.6 hours in the call, 4.8 watched):
283 KB on the server for both, in about 800 small sendings, beside some 20 GB of picture. Most of it
says the same again: 201 KB is the call's state once a minute, 27 KB one line about a server that's
off, 43 KB the end of the sharer's helper log. On the sharer's PC that log is 1.1 MB, 99% of it one
line every 2.5 s. Kept 3 days on the server.

**What the owner wants from it** (2026-12-23): not the size, the principle. This is to be a community
that cares about privacy, and members should be able to know they aren't sharing things about
themselves all the time.

**First step: done (2026-12-23, released in 0.24.0).** Checking what's in the logs against what Eris says about
them found two untruths, put right:
- *Settings said an entry goes to the server it's about; the app's log went to every server joined*
  (so one server's owner could see the address of another). Now each entry goes through
  `app/src/lib/scrub.js`: to the server a line begins with or names, else the one whose call we're in,
  else nowhere (it stays in the PC's own log).
- *PRIVACY.md left things out* (graphics card, VPN, the PC's error log) *and said addresses go only when
  a call fails.* Now no entry holds an internet or home address, a VPN's name or a user's folder name, and
  the page lists the rest. The graphics card and kind of router go only to a server we're in a call on.
- Repeats are gone: the call's state goes when it changes and once at the end; the helper says how a share
  arrives every 10 minutes while all is well, every 2 s while it isn't. **Last night's real entries put
  through the new rules: 282 KB becomes 13 KB**, every note of trouble kept.
- `app/test-scrub.mjs` checks all this before every release.

**Where it ends: no reports at all** (the owner, 2026-12-23). In the finished Eris no diagnostics or
usage data leave a member's PC: not by themselves, and not by asking either. A member's app is
private to them. It shares only with the servers they chose to join and the people they chose to
deal with, and there only what it takes to do what they're doing. In stages:

| When | What's sent |
|---|---|
| Now, while testing | As in the first step above, less whenever something is no longer needed |
| Early on after going public | Nothing by itself. At most, perhaps, when Eris notices something really wrong, it offers once to send a report (the owner isn't sure of this one; decided when it's time) |
| The finished product | Nothing. The sending is taken out of the app and the receiving out of the server, not just turned off |

Settled against: asking people regularly whether they want to send reports (irritating), and planning
new kinds of reports. Each PC keeps its own log for its own user, as now.

### 16.56 Publishing: simpler and faster (the owner, 2026-12-23; done 2026-12-24)

Why: promoting 0.24.0 took far over 10 minutes. A download on GitHub hung with nothing to notice it, and
Claude then cancelled the build unasked and bungled the restart. The attempt that worked took 3 min 37 s.

**Done (2026-12-24):**
1. `checks.yml` runs for pull requests only.
2. While the helper's source is the same as in what's published, `release.sh` asks GitHub for the server alone (`[server only]`), the one
   program that holds the version. So promotions, and most candidates too. `winres.sh` no longer needs a C compiler (same bytes as before).
3. `windows.yml`: the compiler's packages, SDL, FFmpeg and the driver installer are kept between builds. When they do have to be
   fetched, a stalled download is given up after 15 s and tried again (apt: a minute), and each step has a limit.
4. The two share tests watch for 20 s instead of 40. Still far apart: 61 fps against 14 with and without re-sends, 60 against 23 with and
   without pacing.
5. This PC builds its part while GitHub builds, instead of waiting for it first. `release.sh` ends with the time each part took.

Worth knowing: the 0.24.0-rc.1 build had stalled too (130 s of downloads that take 20), unnoticed. The kept Go build remembers which folder the libraries
were in: they have to be unpacked in the same place each time.

**Looked at and left:** building the Windows programs on a Windows machine. The compiler and libraries took 21 s
in the good run, so it would save little, and mean rewriting a script that works. Linux is already built here.

**Times to beat**

| | Tests here | GitHub, Windows | Start to finish |
|---|---|---|---|
| 0.23.0 (12-20) | 152 s | | |
| 0.24.0-rc.1 | 167 s (lossy and paced share: 108 of them) | 3 min 55 s, beside the tests | about 6 min |
| 0.24.0, promoted | none | 46 s | 3 min 37 s |
| 0.25.0-rc.1 (12-24) | 134 s, with the new encryption test (4 s) | about 45 s, beside the tests; 4 s waited for it | **3 min 22 s**; 14 MB uploaded, not 36 |
| 0.25.0-rc.2 (12-24) | 135 s | 4 s waited for it | 3 min 12 s |
| 0.25.0, promoted | none | 191 s, with new installers | 6 min 25 s: over 5 minutes this once, as old installers can't read the new links (191 s building them, 141 s uploading some 260 MB). Without them about 1 min |
| 0.25.1-rc.1 (12-26) | 129 s | whole helper, as it changed: 13 s waited for it | 4 min 13 s; 31 MB uploaded (62 s), as the helper changed on both systems |
| 0.25.1, promoted | none | 35 s waited for it | 3 min 28 s; 107 s of it waiting for GitHub to show the new release as the newest, which is checked last. The rest goes on during that wait from the next release |
| 0.26.0-rc.1 (12-26) | 133 s | server only; 6 s waited for it | 4 min 53 s: 14 MB took 105 s to upload, as the line was slow (31 MB took 62 s earlier the same evening) |
| 0.26.0, promoted | none | 29 s waited for it | **2 min 22 s**; the live server and every open app followed within 10 s of its restart |

### 16.57 Settings in a window of their own, in front of Eris (the owner's request, 2026-12-23; released in 0.25.0)

Settings covered the whole of Eris: nothing behind them can be seen, they can't be moved aside, and the rest of Eris
is gone until they're closed. The owner finds it claustrophobic. **Wanted:** a smaller window in front of
Eris that can be moved about, and may be made to fill it; opening Settings must not take Eris over.

**Decided (the owner, 2026-12-24): a real window of its own, belonging to Eris.** The same program with a second window, as when a
stream is popped out: moved, sized and maximized by itself, over Eris or on another screen, opened and closed without Eris changing.
Not kept inside Eris's window, not a separate program. Claude's earlier proposal of a panel inside Eris is dropped.
**Built (2026-12-24, released in 0.25.0; the owner tried it on their own desktop)**, as a popped-out stream already was: `windows.js` opens a second window that the main window's own page draws in
(`SettingsWindow.svelte`), so it has the same live state, with nothing to pass between them and no connection of its own.
- It follows the palette. Its place and size are kept (settings-window.json). ⚙ again brings it forward. Closing Eris closes it.
- Whatever asks something of "the window" (a question, a file, the clipboard, the right-click menu, the push-to-talk key) asks the one
  being used: `front()` and `here()` in windows.js. New code in Settings has to use those, not `window` or `document`.
- On a phone, or in a browser that blocks it, it opens over Eris as before.
- Esc closes only what's in front (the emoji picker, a menu, a question), then Settings. The emoji picker for a role's icon stays inside the window: its
  top, with the search box, was out of reach.
- `app/test-windows.sh` clicks through it all in the real app (with 16.59). Not tried on Windows.
- **Left:** the table's own window still opens a second connection to the server (TableWindow.svelte). It could be drawn the same way, but the 2D table may be replaced
  (16.58), so it waits for that decision.

### 16.58 Modules from existing open-source software, not from scratch (the owner, reiterated 2026-12-24)

First written down as an order of preference in 16.6 (2026-12-01). The owner wants it to be the rule modules start from.

**The rule**
- **Don't reinvent the wheel.** Look first for open-source software that does the job, and adapt it. Writing a
  module from scratch is the last resort, when the search found nothing that fits.
- **What we already made isn't sacred.** If something from outside fits well, it can replace it: the 2D table may be
  retired altogether.
- **Modules needn't be inside Eris.** The big ones stay out of the installer and out of the server: downloaded only
  by those who use them, when they first do, and updated by themselves. So a module can be large, and there can be more than
  one for the same job (two streaming modules, say) without costing anyone else anything.
- **Work with the authors, don't step on their toes.** A free licence may not require asking; we get in touch all the same,
  early, before building on their work: say what Eris is, what we'd like to do, ask for their blessing, and
  see whether it can help both. They're named in Eris and linked to.

**How a candidate is judged** (research first, written down here, then the owner chooses)
1. *Licence:* free software that fits with AGPL-3.0 (16.8), for the code and also for the art and sounds. Nothing
   that's only for non-commercial use or needs a paid key.
2. *Fit:* how much of what the owner wants it does already, and how much work the rest is.
3. *Joining it to Eris:* Eris's accounts, permissions and rooms; its connections (between members' PCs, or the Eris server for small
   things) instead of the project's own servers; whether it can show in a room's tab or needs its own window; Windows, Linux
   and later the browser.
4. *Cost:* download size, memory, and any load on a server, worked out at scale first (DECISIONS.md).
5. *Privacy:* no reports or usage data, no contact with outside servers members don't know about (16.55).
6. *Health:* still worked on, by how many people, and what happens to us if it stops.
7. *The authors:* what they accept from others, AI-written work included, and whether they welcome it.

**What it fits with already:** other makers' programs are downloaded from the makers and checked, not hosted by Eris (16.39). A
fork is the exception, as we'd have to build and host it ourselves: one more reason it comes third. A module that's
off leaves no trace (16.53). Programs downloaded and run on members' PCs need the same care as Eris's own updates.

**Still to work out, before the first one:** how a module is packed, checked, downloaded, updated and removed; how a separate
program talks to Eris and shows in its tab; and what happens for members on a browser.

**Candidates so far** (looked up 2026-12-24 on their own pages; none tried, none chosen)

| For | Candidate | Licence | What we know |
|---|---|---|---|
| The table | [Tabletop Club](https://github.com/drwhut/tabletop-club) (the owner's example) | MIT | 3D table with physics, multiplayer, its own asset packs; Windows, Linux, macOS; Godot engine; about 80 MB. Active: 0.1.5 in August 2026, a move to Godot 4 in progress, so better not to start from today's version. Players meet through the author's own lobby server, which would have to become Eris's. Doesn't load Tabletop Simulator mods (12.11) |
| The table | [Vassal](https://github.com/vassalengine/vassal) | LGPL-2.1 | 2D, long-lived, many existing game modules; Java. Not looked into |
| Streaming | [OBS Studio](https://github.com/obsproject/obs-studio) | GPL-2.0-or-later | 16.7; about 185 MB to download. Lighter alternatives not looked for yet |
| Whiteboard | [Excalidraw](https://github.com/excalidraw/excalidraw) | MIT | Web technology like Eris, so it could sit in a tab. Not tried |
| Whiteboard | [tldraw](https://github.com/tldraw/tldraw) | its own, not a standard free one | Read the terms before considering it |

**To know before approaching authors: their rules about AI.** Eris is written with Claude, and these two projects have a say on that:
- *Tabletop Club* (2026-12-18): AI may help with code offered to them only if most of it was written by hand, and it must be said; no
  AI-made art in the game. Its author doesn't use AI and has views on it.
- *OBS:* everything sent to them, code, issues and comments, has to be written by a person.

**Decided (the owner, 2026-12-24):** we respect such rules and stay out of those projects' way: use another project that welcomes
work done with AI, or write our own. So a project's rules on AI are checked early, and count in the choice. For now that puts OBS and
Tabletop Club behind others as something to build on or fork. Using a program unchanged beside Eris is still open, since
nothing is sent to them: OBS as people already have it, sending its picture into Eris (16.7, step 1).

### 16.59 Left in full screen when a stream is left (the owner for danny, Dev Notes #333, 2026-12-24; released in 0.25.0)

Leave a stream while it's full screen and Eris stayed in full screen, until one watched again and left full screen first (seen in 0.24.0 with
`app/test-windows.sh`). It's the tile that fills the screen, not the picture: *Stop watching* takes the picture away, but the tile stays, and
the button and double-click that leave full screen were only there while there's a picture.

**Now** (Chat.svelte): a tile without a picture leaves full screen by itself, at once; one still being watched gets 10 s, as the stream may
be reconnecting. Double-click always leaves it.

### 16.60 Modules put no load on servers (the owner, 2026-12-24)

A server is a thin toolbox that helps members connect. Members' PCs carry the load of every module; modules
can keep being added without servers costing more. The exceptions are what has to be kept, messages and files, which the server's owner
pays for. No module opens a new stream of data through a server just because it's switched on. **If one can't be done that way,
or it makes no sense, the owner hears first, with the real cost in numbers.**

**The whiteboard:** drawing goes straight between the PCs of those who have it open; the server only introduces them, as for calls. Nothing
kept on the server unless someone saves the board as a file (16.53, Files).

**The table today doesn't follow this:** the server runs it (server/table.go). Every move goes through it, and up to 16 times a second
while something is dragged, to everyone at the table. *Roughly* (worked out, not measured): 30 KB/s out while someone drags
with four at the table, some tens of MB for a long evening; almost no memory or processing; 4 KB kept. Small, but it's
the server's. A member's PC can't simply take the server's place, as it would then know every hidden card; the
way round that is 16.61. To do with the 3D table or its replacement (16.58), not by rebuilding the 2D one first.

**Messages and the owner's storage** (the owner: text belongs under the same umbrella as files). As it is: messages live in the server's
own database on its disk, and with outside storage a copy, encrypted, goes there every night (16.28). On the owner's server: 309
messages in four weeks take 155 KB, about 500 bytes each, so a million messages are half a GB, under one cent a month.
- *Proposed by Claude, not decided:* keep the working database on the server's disk. Outside storage can't be searched or changed a line at a
  time, and charges for every write, so each message there by itself would cost more than keeping it. What changes: text counts
  towards the server's one storage limit, with files, so owners see and pay for one thing; copies go more often than nightly, so
  a lost machine loses minutes at most, not a day; and if a server ever holds years of messages, the oldest months move out and are fetched when someone scrolls back.
- A server at home, without outside storage, keeps everything in its one folder, as now.

### 16.61 Shared data nobody can look into unseen (the owner's design, 2026-12-24; for every module, not built)

What modules share is held by everyone's PC, encrypted, with no server or single PC in charge of it. Each module says which of two it is:
- **Openable, but never unseen** (board games): anyone may peek, look through a deck, or take someone's card, as at a
  real table on the honour system. Everyone is told, and nobody can do it quietly by changing files or using a changed Eris.
- **Closed:** private data stays private, and there's no way to open it.

**How that can hold** (Claude; a known field, "mental poker", since 1979):
- *Hidden cards:* every player's PC shuffles and locks the deck in turn, so nobody knows the order. Opening a card
  needs a piece of the key from every player's PC. To draw one, the others' PCs hand their pieces to that player only. To peek at
  another's hand, their PCs are asked for pieces, which they give, and **say so to everyone.** So a peek can't be hidden: without
  the others' PCs there's nothing to see. That's stronger than a rule in the app.
- *Dice:* each PC locks in a secret number before any is shown; the roll comes from all of them together.
- *Tampering:* every move is signed and chained to the one before, and every PC holds the same list. A changed one doesn't match and is refused.

**The rule behind it, for later modules:** an alert can be promised only when opening something needs another PC's help.
Once the key itself is on someone's PC, no program can know what they do with it. So whatever must raise an alert never has its whole key in one place.

**What it can't do:** stop two players telling each other their cards, or someone photographing a screen.

**To settle:** a player who leaves takes their pieces of the key along (spares split among the others, or the game waits); a game
carried on another night; joining late; how fast it is with hundreds of cards. Made with an established library, not
encryption of our own (16.58): [LibTMCG](https://www.nongnu.org/libtmcg/) (GPL-2.0-or-later, C++) is made for exactly this; what it does when someone leaves isn't
checked, and its authors say it's designed mainly against players who are curious, not ones who actively cheat.

### 16.62 Keeping history, or keeping people safe (talked through 2026-12-24; for servers decided in 16.66)

**The owner's view:** Eris began as a chat that's really secure. If twenty people each keep everything a community ever
said, one of them with a compromised PC or account gives all of it away, however well it's encrypted, while everybody believes they're
safe. That's a false sense of security. A server can choose permanence, or it can put its members' security first; not both. Importing whole Discord histories
(a tester's wish) adds nothing: the names belong to no Eris account, and it makes one more hoard worth stealing. Not planned.

**Claude's view:** the owner is right about that danger, and encryption is no answer to it. There are two different promises:
- *Nobody outside can read it* (companies, whoever runs or breaks into a server, the storage). Encryption does this, permanent or not.
- *When a member is compromised, little is lost.* Only having little there does this. Permanence breaks it.

So Eris should make the second promise only where messages go after a time. Proposed: that stays the default (30 days
today, set by each server's owner); what's worth keeping is kept on purpose, a message or a file at a time; every member can see how long
the server keeps things, before joining and after; a longer time for private messages only if both agree.

**Where Eris stands today, against the first promise:** it isn't met for text. Messages, private ones too, are encrypted on the way,
but stored readable in the server's database: whoever runs the server, or breaks into it, can read them. Files in outside storage are encrypted, but the
server has their keys. End-to-end encryption is planned only for messages between servers (16.26). Doing it for private messages
within a server is far simpler than for rooms, where search, new members and new devices all need the older messages. For the owner to weigh.

### 16.63 Only members can read a community, not whoever has the machine (the owner's goal, 2026-12-24; being talked through, nothing built)

**The goal, in the owner's terms:** for a community that's by invite only, nobody outside it can read anything of it: messages in any room,
open ones too, files, streams, or who its members are. Not whoever runs the machine, the hosting company, the outside storage, or someone who gets hold of the
disk. Someone running the community has more powers inside it, but can't read what isn't theirs either. On a server anyone may join by a public
link it makes no difference for its open rooms, but private rooms and messages stay private there too.

**Today:** calls, cameras and shares already go between members' PCs. Everything else the server can read: messages (private ones too), names, profiles, pictures,
room names, invites, the last internet address of each member. Files are locked in the outside storage, but the server's database has their keys. Search runs on the server.

**The design (2026-12-24; the owner: go ahead).** After Keybase's team keys: published, checked by outside experts (NCC Group, 2018), and made for what was decided here: groups that
change, several devices, and new members who read what's kept. MLS (RFC 9420) was the other choice: it hides old messages from newcomers and new devices by
design, and needs a state kept per device, so it would have to be worked around. Only standard parts: Ed25519, X25519, HKDF, AES-256-GCM (the browser's own) and HPKE (RFC 9180, the
[hpke](https://github.com/panva/hpke) library, MIT).

1. *Account.* The key pair of 16.36 signs; a second one for locking (X25519) is worked out from it, so every device of a member has both and links stay as they are.
2. *A space* is what has a key of its own: the community (its open rooms), and each private room. A key has a number (epoch); a new one is made when someone leaves or is removed. The new
   key locks the one before it, so whoever has the newest reads all that's kept. The server holds each key only as sealed boxes, one per member.
3. *The record.* Each space has a list of signed entries, each naming the one before it: who founded it, invites, who joined by which, powers given, removals, new keys, public or private. Apps
   work out from it, by themselves, who's in and who may do what, and seal keys only to those. The server keeps it but can't add to it, change it or leave something out of the middle. Each app remembers how far
   it had read, and messages carry the sender's place in it, so a server showing different people different records is noticed.
4. *Invites* are key pairs too. The link carries the secret after "#", which browsers and Eris never send. Whoever joins signs with it. The server knows only its public half. A public community's link is an
   invite without end; there, any app that's online also lets in whoever the server says joined, as anybody may.
5. *A room's password* works as an invite made from the password, so the server never sees it. It's as strong as the password: whoever has the disk can try guesses.
6. *Two people's messages:* a key both sides work out from their own private and the other's public key. Nothing is stored for it.
7. *A message* holds its text, quote, poll, files' names, types and keys, the time and the sender's signature, all locked. The server sees who, which room, when, how big. Votes are kept as numbers of answers, reactions locked.
8. *Files* are locked by the app on every server, not only with outside storage, and their keys travel in the message (or, in Files, in the locked name).
9. *Calls* are arranged through the server, which could have put itself in between; what two apps tell each other for that is now locked for the two.
10. *Search* is done by the app over what it can open.

**Changing over.** Servers there now become public ones. The owner's app founds the record the first time it connects with the new version, naming the members the server had; until then all goes on
as before. Older messages stay as they were and go with time.

**Cost to a server:** about 0.4 KB per entry and 0.15 KB per member and key; for 100 members with a new key each week, some 15 KB a week, and hardly any
processing. Messages grow by about 250 bytes each.

**Later steps, same goal:** names, profiles, pictures, room names and the server's icon and emoji; rooms hidden by roles (today kept by the server's rules, not by a key); the table (16.61).

**Built (2026-12-24, released in 0.25.0): messages, polls, reactions, files and their names, calls' signals; private rooms; public and private, invites.**
- App: `crypt.mjs` (the parts), `record.mjs` (the signed record), `vault.mjs` (keys, joining, rooms, locking and opening; no interface in it), used by
  `conn.svelte.js`; `InvitePanel.svelte` (both links: for the app, and for a browser, which goes straight into the server; the Server page has them too).
  Installers from before 0.25.0 can't read these links, so 0.25.0 has new ones, and an Eris on no server yet looks for updates by itself. Server: `vault.go`. `app/tools/client.mjs` is a member without a window, for tests and bots.
- *Harmful members:* an entry that's signed but not allowed counts for nothing, in every app alike. What one member sends never replaces another's sealed keys on
  the server; each app picks the copy the record names.
- *A harmful server:* changed or missing entries, messages under another name, old messages shown again and ones never locked are noticed. Once locked, a server that says it isn't
  is not believed; nor is one that calls a private room open when nobody who runs it said so.
- *Tests:* `app/test-vault.mjs`, some 60 checks in about 5 s with attacks on the server's own database, before every release; `app/test-locks.sh`, clicked through in the real app.
- *Known limits:* which name belongs to which key is the server's word until names are locked too: Eris remembers the key it first saw for each member. A private room that existed
  before takes its members from the server's list, once. Rooms hidden by roles are hidden by the server, not by a key. The server's own daily check is written unlocked, and marked so.
  A room's password can be guessed at by whoever sees the room's door: long ones are safer. A browser joins by its own link (`app/test-web.sh`, in Chrome). The live server changed over on 2026-12-24 in seconds (three members online, its private room too). Not tried yet: a file through real outside storage.
- *For Claude's bot:* `~/.config/Eris-claude/bin/erisbot.mjs` takes over from the Go one once a server is locked.

**What it can't hide from the machine:** members' internet addresses, when they connect, how much is sent and when, and which member (as a number) wrote in which room (as
a number). It can still delete or hold back messages. A member can always pass on what they read. In a browser, whoever serves the page has to be trusted too.

**What changes with it:** search happens on the member's PC; mentions are worked out by the apps; losing every device means losing the messages (nobody can reset it);
nobody can look into a server from outside, also not to help or check a complaint; the table stays readable by the server until 16.61. Messages from before stay readable until they expire.

**Decided (the owner, 2026-12-24):**
- New members see what's still kept from before they joined.
- Administrators see that a private room exists and can delete it, not read it.
- *(Changed 2026-12-28, 16.70: they can themselves, with their password.)* Nobody can bring messages back for someone who loses every device. The same goes for a whole server: when everybody has lost access, nothing in it can be
  recovered by anyone; it can only stay dead or be deleted and replaced.
- **Public or private is each community's choice,** made when the server is created and changed later by its administrators, either way:
  - *Public:* anyone with the link joins, and the open rooms are open to them.
  - *Private:* the only way in is an invite, made by those with the permission for it.
  - Private rooms and conversations are the same in both. Not every server becomes private; the locking of what's stored is for all of them.

**What there was before:** *Only people with an invite* (Settings, Server; `invite_only`, invites.go), off by default, and only the owner makes invites. Missing: choosing it when
creating a server, a permission for making invites, one clear public/private setting, and the keys that make it more than a rule the server applies.

**Switching, proposed by Claude:**
- *Public to private:* a new key; the public link stops working; members stay (the administrators are shown who's in). What was written while public may have been read by
  anybody, and that can't be taken back; it goes with time.
- *Private to public:* a new key, in the public link. Every member is told before and when it happens.
- The powers people have are signed by those who gave them, so whoever has the machine can't make themselves an administrator in the
  database. The owner code works only for the very first member, as now.
- A community with a single administrator is told to name a second: if the only one loses their key, nobody can run it any more.

**When a private server goes public,** newcomers can't read what was written while it was private: Claude's choice, built so, for the owner to confirm.

**Open:** a check by someone outside before Eris calls itself secure.

### 16.64 Everything asked for and not built yet: the one complete list (made 2026-12-24)

Made because the public server list was left out when the owner asked what's left: it had no row in this section, only a mention in 16.26 and on the
website. Gone through for it: every message of the owner's since 2026-11-25, all of Dev Notes, and these notes. **Whoever asks what's left gets it from here, and is told if anything
is left out of the answer.** Anything newly asked for goes here the same day; it leaves when it's released or dropped.

**Levels** (16.69): how sure the owner is of something, not how soon it comes. Graded by Claude from the owner's words and confirmed by the owner, 2026-12-25; only the owner changes one. *Upkeep*: repairs and chores, which need no level.

| Asked for | Level | By, when | Where | State |
|---|---|---|---|---|
| Public server list ("meta server"): opt in, name and description, browse in Eris and on the website, one click to join; each server's kind (16.66); which servers take new people as a home server | committed | Chunkatuff 11-28; the owner 12-02, 12-07, 12-09, 12-20 | 16.26; the website says "coming soon" | planned, never started; fits with public and private (16.63) |
| Only members can read a community: what's left is names, pictures, profiles, room names, icon and emoji; rooms hidden by roles; the table | committed | the owner, 12-24 | 16.63 | messages, files and the rest released in 0.25.0 |
| Shared data nobody can look into unseen | committed | the owner, 12-24 | 16.61 | designed in outline |
| Two kinds of server, chosen by its administrators and shown in the public list before anyone joins: privacy first (everything fades, for members too), or kept for good (an archive on members' PCs, with copies that check each other) | planned | the owner, 12-24 | 16.66 | decided in outline; for the future; questions open |
| Whiteboard | planned | Skipzzz #267 | 16.53, 16.58, 16.60 | to do with existing software, straight between PCs |
| Friends list; messages between servers; later, calls between friends | committed | testers, the owner 12-07, 12-20, 12-28 | 16.26, 16.70 | home servers go ahead (12-28); details being settled |
| Several devices on one account in step: messages, friends, settings | committed | the owner, 12-28 | 16.70 B | decided 12-28; not built |
| Signing in with a name and password, for everyone; one for each server or the same, and saved if wanted | committed | the owner, 12-28 | 16.70 C | decided 12-28; not built |
| No old builds to be had, and no ugly road between versions | committed | the owner, 12-28 | 16.70 D | old installers taken down 12-28; the rest is kept to at each move |
| Hiding someone's profile picture for yourself, one person at a time, for good (not loaded at all) | committed | Chunkatuff #339 12-27; the owner 12-28 | here | agreed; not built. Outline: right-click someone, *Hide their picture*; their initials show instead; kept by their account's key, so it holds on every server, and on all your devices (16.70 B4); they aren't told |
| Voices passed on in big calls | committed | the owner, 12-07 | 16.27 | shares are done; voices not |
| A lighter picture for weak lines from the same stream | exploring | the owner, 12-20, 12-23 | 16.27 | measured; only if real groups end up waiting |
| 3D table with physics | planned | the owner, 11-28, 12-23 | 12.7, 16.58 | software to be chosen |
| Tabletop Simulator mods in the 3D table | exploring | the owner, 12-23 | 12.11 | legal and technical questions listed, nothing checked |
| Rules modules for games | planned | the owner, 11-28 | 12.5 | optional, later |
| Werewolf and Mafia, and other free party games | planned | the owner, 12-05 | 12.9 | after the table's future is settled |
| OBS, and Eris as a streamer's one place | exploring | the owner, 12-01, 12-23; Chunkatuff #209 | 16.7, 16.58 | a longer talk first; OBS as people have it could come before |
| Bots, and plugins, which a server can run itself | exploring | the owner, 12-01 | 16.6 | not started |
| Pages and wikis served by a community's own server, linked between servers; games by daily turns shared between servers (the old internet's flavour) | idea | the owner, 12-23 | here | ideas, not requirements (the owner's words) |
| Folders in Files that clear themselves by age or size | exploring | the owner, 12-23 | 16.53 | not settled |
| Files sent straight to who's online, kept nowhere | exploring | the owner, 12-01 | 16.5 | not built |
| Limits for messages by size as well as by age; one limit with files | planned | the owner, 12-01, 12-24 | 16.5, 16.60 | age only today |
| Merging two accounts; an administrator letting someone back in | planned | the owner, 12-08 | 16.31, 16.70 C | not built; done by hand |
| Android and iPhone apps | planned | the owner, 12-05 | 17 | much later |
| The phone as camera and microphone | planned | the owner, 11-27 | 17 | with the phone apps |
| Private servers are slow to be found when they come online | upkeep | the owner, 12-07 | here | no record that it was looked into; to be measured |
| The table's own window without a second connection | upkeep | the owner, 12-23 | 16.57 | waits for the table's future |
| A share keeps its frame rate while a game keeps the graphics card fully busy | upkeep | found 12-25 | 16.67 | measured: about 44 of 60 at 100% load; to look into |
| Encoding on the processor uses about a quarter of its bitrate while someone plays with a controller, so the picture is poor | upkeep | found 12-25 | 16.68 | watching only is fixed; for players to look into, without adding delay |
| A check-up in three parts: decisions against the code (the matrix), the code against decisions, and what's planned against the code | upkeep | the owner, 12-25 | 16.69 | set up 12-25 as `/trace`; the first Runway run 12-25; for Orphans, only unused code has been looked for (server and app). Next, when the owner starts it: the one list laid out and filled, by pairing working code with its decisions, an area at a time |
| A temporary invite without a right-click (phones): a button in Joining and invites | upkeep | found 12-25 | the Runway | small |
| The plan for rules modules rewritten: the server can't run them (16.60, 16.61) | upkeep | found 12-25 | 12.5, the Runway | once the table's future is settled |
| Errors in the Files tab reach the server's log | upkeep | agreed 12-23 | 16.53 | small |
| Free code signing | upkeep | the owner, 12-09 | 16.32 | waits for SignPath's conditions |
| The old server address out of the repo and its history | upkeep | the owner, 11-30 | DECISIONS.md | when Eris goes public |

**Dropped, so nobody proposes them again unasked:** the Arcade and game emulators (11-30; "might revisit"), importing Discord history (12-24), a relay on any server
(12-06), fixes for one VPN only (11-28).

### 16.65 Two settings windows: yours, and a server's (the owner, 2026-12-24; released in 0.26.0 the same day)

**Why:** the one settings window (16.57) has become too cluttered: it mixes what's about this Eris and its user with what's about whichever server is open.

**Decided:**
- **Two kinds of window, nothing in both.** One for the app and the user; the other for configuring a server. A server's window holds only what's about that one server, one server at
  a time.
- **Right-click** the server's icon, a room, or the empty space in the rooms list to open *Server settings*, and to make a *temporary invite*. Inviting leaves the user's settings altogether.
- **Temporary invites** are made there, by those whose role or permission allows it. Whoever makes one sets how long it lasts and how many times it can be used. How
  far they may go in both has upper limits, by role or permission.
- **Permanent invites** are optional, and only in the server's window.

**Where today's sections go:**

| Eris's settings | A server's settings |
|---|---|
| Your account | The server itself: name, icon, address, modules, storage, usage, daily check, log, stop, restart, update |
| Voice & video, with private mode | Public or private; permanent invites |
| Sounds | Roles, with how far each may go with invites |
| Network (introducer, VPN) | Bans |
| Your stream, passing shares on | Chips |
| Appearance | |
| About Eris: updates, closing to the tray, diagnostics | |

**Proposed by Claude, to go over before building:**
- Someone who isn't an administrator sees in a server's window only what they may use there; with nothing to see, the menu doesn't offer it.
- *Your server (this PC)* is about one server, so it goes in that server's window. Hosting one for the first time starts from the **+** that adds a server.
- Each server has a window of its own, with its name on it; two can be open at once.
- A temporary invite is a small box right where it was asked for: how long, how many, make, copy; both links (for the app, for a browser).
- Two permissions, *Make temporary invites* and *Make permanent invites*, and for each role the longest time and the most uses. As invites count in the signed record (16.63), the
  limits go there too, so every app holds to them and not only the server.

**The next round (the owner, 2026-12-25: "that sounds good"):** this section, leaving a server and clearing out members long gone (16.31), and *Delete* in Files. Agreed with it:
everyone on a new public server may invite one person for a day, nobody on a private one until allowed; a small gear by the server's name; leaving takes effect after 7 days, messages stay
marked "(left)"; clearing out is off until the owner turns it on, never the owner or administrators. **Before building, read `audits/2026-12-25-traceability.md`:** seven things in the plan (A to G) have to be put
right first, as 16.31 is older than the encryption (16.63) and accounts by key (16.36).

**Built (2026-12-25), with leaving and clearing out** (told in Dev Notes #338; still to hear: Windows, and danny's and the owner's next shares, 16.67, 16.68)**:**
- *Windows:* `windows.js` keeps one for the user and one for each server (`eris-server-ADDRESS`), all drawn by the main window as in 16.57. `Settings.svelte` is the user's,
  `ServerSettings.svelte` a server's (`sectionsOf`: what you may see there; nothing: the menu doesn't offer it), `SettingsFrame.svelte` what both look like. *Your server (this PC)* became
  *On this PC* in that server's window; hosting for the first time starts from **+**.
- *Invites:* `InviteBox.svelte`, where the right-click was. Two permissions: *temporary* (with the role's longest time and most people) and *permanent*. The server holds to them (`inviteRule`, invites.go) and so
  does every app, from the record (`mayInvite`, record.mjs). At most 10 open for each member who isn't an administrator. The invites of someone who leaves or is removed end: until now someone removed from a
  private server could come back by one they had made.
- *Going private* takes inviting from the everyone role and ends ordinary members' invites (B).
- *Leaving:* signed in the record (`leaving`, `staying`, `left`), and the server reads it there and does its part (`server/leave.go`): nothing is done twice, and nobody can be put out before their day. Anyone's Eris who
  is online writes `left` when the day has come.
- *Clearing out:* the server says who is due, to administrators' apps only; one of them takes them out of the record with one new key, then the server deletes. Nobody goes in the first 7 days after it's put on. The server's
  own member (*Eris server*) never goes.
- *Make owner:* the record's `owner` entry; the server follows it.
- *Older records (G):* powers given before have no limits, and entries that mean more now say so (`strict`, `inv`). `app/test-data/record-0.25.json`, written by 0.25.0's own code, has to read the same. What an app had worked out by
  the older rules is worked out anew once (`RULES`), and has to be the same record as before.
- *On a server from before,* Leave and Make owner aren't offered: it couldn't read them.
- *Also:* a file that's no longer kept is said so in its message, instead of vanishing; a role that's deleted takes its powers out of the record too; on a server with one room, a private conversation nobody was left in couldn't be deleted.
- *Tests:* `test-vault.mjs` (92 checks, 8 s, in the gate), `server/leave_test.go`, and `app/test-belong.sh`, clicked through in the real app with two members (25 steps; not in the gate). Not tried: Windows, a phone's or browser's version of the menus,
  a server with many members.

**Was open, settled with the round:** what everyone gets on a new server (Claude: nothing on a private one; a day and one use on a public one); whether there's a gear or button besides the right-click, as a right-click isn't easily found, nor
there on a phone.

### 16.66 Two kinds of server: what's said fades, or what's said stays (the owner, 2026-12-24; for the future, not built)

Settles for servers what 16.62 left open. Every server is set clearly towards one or the other by its administrators. It's a core decision about the server, and **people see
it before they join**: its entry in the public server list (16.64) shows it by itself, as fair warning.

**Decided:**

| | Privacy first | Kept for good |
|---|---|---|
| The promise | messages, files and personal information all fade; nothing is stored permanently | nothing said or done there gets lost |
| How long | within margins the administrators set | for ever |
| Where it's kept | on the server until its time is up | on members' PCs, several copies, which check each other and mend what's missing or changed; the server isn't burdened (16.60) |
| The warning | | still encrypted, but whoever gets hold of one member's PC may be able to read all of it: for communities that would rather be open than lose anything |
| Members' apps | lose access too, even to what they tried to save, for instance by changing keys | hold the archive, with tools to keep it whole |

This is a different choice from public or private (16.63), which says who gets in. A server has both.

**What privacy first can and can't promise (Claude).** When a time is up, its keys can be destroyed everywhere, so that every locked copy left behind, on the server, in a backup, in storage
or on a disk stolen later, stays shut for good. That's a real promise and worth making. It can't reach a member who, while they could still read something, took a picture of it or used a changed Eris
to save it: what a PC has shown, it can keep. So the wording is that Eris forgets, not that nobody can have kept a copy.

**What it takes, seen from today's Eris (Claude's outline, to go over before building):**
- *Privacy first:* today every new key locks the one before, so the newest opens all that's kept (16.63), and a member's own locking key never changes. Both would have to change here: a key for
  each stretch of time, not tied to the last, handed out under short-lived locking keys, and all of it wiped when the time is up. Backups count towards the margin. The signed record of who belongs, and
  names and pictures, need their own way to fade. Files kept in the file module are permanent today (16.53); here they'd need a time too.
- *Kept for good:* messages are already signed by whoever wrote them, so a changed copy can be told apart. New: a list of what there should be, which PC holds what, how many copies are enough, and mending straight between PCs. Each
  member sets how much disk space they give; files need far more than text. "For ever" holds only while enough members keep their copies, so Eris shows how safe the archive is and warns when copies run low.

**Open, for the owner:**
- May a server change kind later? Claude: from privacy first to kept, only for what's written afterwards, with everyone told first. The other way, the copies already on members' PCs can't be called
  back, so that has to be said plainly.
- Which kind today's servers become. They keep messages for 30 days unless set otherwise, which is nearer to privacy first.
- Kept for good: may people delete or change what they wrote themselves? Must every member hold a part, or only those who offer?
- Privacy first: is there a longest time the margins may be set to, so that the name keeps its meaning?
- Private messages between two people: do they follow the server's kind, or do the two choose (16.62)? *(Settled 2026-12-28 for private conversations through home servers: on people's own devices until deleted, or for a time both choose, 16.70.)*

### 16.67 Shares without tearing on Linux (danny through the owner, 2026-12-25; released in 0.25.1, to be confirmed in a real share)

**What was seen:** the picture cut into horizontal pieces, more of them the more happened on screen. Sound was fine. Not the line: 30 fps arrived
for all 70 minutes, no trouble noted.

**Why:** FFmpeg's x11grab reads the screen while it's being drawn. Reading takes 3 ms with the graphics card idle, 18 ms while a game keeps it busy, and whatever is drawn meanwhile ends up in
the same picture. The sharer can't see it: their own screen isn't affected.

**The fix** (`eris_snap`, helper/internal/avenc/avenc.go): the graphics card copies the picture into memory of ours in one go (XCopyArea to a pixmap), and that is read. Nothing in it is
for one make of card. Where it can't be done (a screen that isn't 32 bits a pixel), x11grab does it as before; `ERIS_CAPTURE=x11grab` forces that, to compare.

**Measured on the owner's PC** (2560x1440, RTX 4070), torn pictures:

| | Before | After |
|---|---|---|
| Copying alone, card idle (screen at 30, 47 and 120 fps, one window) | 3 to 21%; 100% in an earlier run at 30 fps, as it depends on when each copy falls | 0 of 277 |
| Copying alone, card at 100% | 96 to 100%, a window in 6 or more pieces | 0 of 156 |
| Helper's capture and encoder, decoded, card at 97%, 30 and 60 fps | 138 of 138 | 0 of 217 |

- *Time to copy:* idle 3.3 to 4.0 ms (before 3.3 to 3.4); busy the same as before, 18 ms.
- *Delay for a player* (`app/test-relays.sh`, an input until it's seen): 98, 100 and 101 ms, before 97 and 101: no difference beyond the runs' own.
- A shared window that shrinks, hides or closes ends the capture as before.
- `tools/tear-test/run.sh` repeats it. **Not tried:** AMD and Intel cards, a real share with danny. Windows captures in another way and wasn't looked at.

**Found on the way:** with the card fully busy, copying takes so long that some 44 of 60 pictures a second are made, before and after alike.

### 16.68 Keyframes that don't pulse (the owner, 2026-12-25; released in 0.25.1, to be confirmed in a real share)

**What was seen:** danny's share (AMD card, Linux) pulsed every couple of seconds. AMD's and Intel's encoders there were told to make a keyframe every 2 s (on Windows every second).

**Why a keyframe pulses:** it's a whole new picture, and takes 16 to 40 times the data of the ones around it to look as good (measured, x264, 1080p60). Every picture was held to about
the same size, for low delay, so it came out coarse and sharpened over the next ones.

**The owner's wish:** a keyframe mustn't break the picture, rather than only being sent less often.

**Built** (`helper/internal/avenc/keys.go`, `avenc.go`, `avenc_windows.go`):
1. *Room.* While nobody plays with a controller, a picture may take up to an eighth of a second's data. More hardly helped. With a player it's one picture's worth, as before: a big one would add
   delay. The encoder is opened again when that changes.
2. *None by the clock:* only when someone joins or a picture is lost, which apps ask for by themselves. Two big ones are at least 300 ms apart.
3. *Bit by bit,* as NVIDIA's does, for AMD's and Intel's on Windows. FFmpeg's VA-API encoder (6.1) can't.
4. *Checked:* if an encoder makes none within 30 pictures of being asked, or won't open with these settings, it goes back to keyframes by the clock, or nobody new would see a picture.

**Measured,** a keyframe asked for in the middle of a moving scene, 1080p60 at 11.9 Mbps, how far quality drops:

| | Before | Now, watching only |
|---|---|---|
| NVIDIA | 9 dB, 2 dB still missing after 11 pictures | 2 to 3 dB, 1 dB after 11 |
| On the processor (x264) | 6 to 9 dB, 3 to 6 dB still missing after 13 | about 1 dB |

- On a sharp picture that stands still a keyframe can still be seen, more weakly: nothing of a sensible size matches a picture that has had seconds to sharpen.
- On the processor, the ordinary pictures gained too: 34.5 dB in place of 26, as only 3.2 of the 11.9 Mbps had been used.
- *A player's delay:* 97 and 98 ms, as before. The lossy and the paced share: no freezes, 60 fps.
- **Not tried:** AMD and Intel cards, anywhere; on Windows it's only known to build. Hence the check in 4.

### 16.69 The full trace: Orphans, Matrix, Runway (the owner's idea, decided 2026-12-25; the first Runway, and Orphans tried on the server, are in `audits/`)

**The owner's idea:** the traceability matrix works, and could be one of three reports, run as one pass with a short name:
- *Past:* code that maps to no decision. For each find: bloat to remove, or a decision that was made and never written down?
- *Present:* the matrix as it is: do the decisions hold in the code? It also brings Claude up to date with them before work.
- *Future:* what's asked for, by how sure the owner is of it, laid onto the code: does today's code leave the way open, what clashes, and what makes a clean next batch?

**What the matrix really does** (for the talk): it starts from the decisions, so it can't see code that no decision names; and rows marked "same" were often carried over, not looked at again.
Earlier, by hand: the stripping pass (16.41) was a first *past* report, and part 1 and 2 of the matrix of 2026-12-25 a small *future* one (seven clashes in the plan).

**Usual names:** forward and backward traceability, together *bidirectional traceability* (NASA's software handbook, ISO/IEC 24765); code with no reason is *orphan* or *extraneous* code, and what nobody asked for *gold plating*;
code and technical ground already there for what comes next is the *architectural runway* (SAFe).

**Decided (the owner, 2026-12-25), the names:** past: **Orphans**. Present: the **Matrix**. Future: the **Runway**. All three: a **full trace**.

**Decided too, the levels** of how sure the owner is of a request, which the Runway goes by: **committed** (the way must stay open, and new work can't block it), **planned** (agreed in outline; clashes are reported),
**exploring** (noted), **idea** (listed). Each open request has one in 16.64.

**Decided (the owner, 2026-12-25: "Set it up"), how they run:** typed as `/trace matrix`, `/trace orphans`, `/trace runway`, or `/trace` for all three. The instructions are in `.claude/skills/trace/SKILL.md`, on the owner's PC (not in the repository).
- *Orphans* is the Matrix the other way round (the owner, put right 2026-12-25): it starts from what the code does, in use or not, and pairs each behaviour with a decision **in the one central list, DECISIONS.md, the same the Matrix checks against** (the owner, 2026-12-25). Dev Notes, conversations and these notes show where a missing decision can be found; it justifies nothing until it's in the list. Getting every decision into one place, in plain words, is as much the point as removing code. With none, the error goes one of two ways: **undocumented** (it was wanted: write the decision down, so later runs don't stop at it) or **unrequested** (Eris does something nobody asked for: it goes, if the owner doesn't want it). Unused code is a smaller part of it. In parts, the first time; then only what changed.
- *Runway* says for each request whether it's clear, needs something first or clashes, and suggests the next batch. It maps the road and builds nothing ahead.
- *When:* the Matrix before each round, the Runway when choosing one, Orphans after big ones, a full trace at milestones.
- Every row says whether it was looked at this time or carried over; one carried twice in a row is looked at.
- Reports change nothing and go in `audits/`.

**Orphans, first trial (2026-12-25), the server only:** 13 finds: `audits/2026-12-25-orphans-server.md`. **Nine put right the same evening** at the owner's word (some 380 lines gone; server and release tests pass; not released, they go
with the next real update), and LiveKit's two old files deleted from the live server. *Left:* the flags that do nothing (an older set-up may still start a server with them, and it wouldn't start; Eris itself still passes
`-media-port`); searching and room passwords for servers from before 0.25; `-auto-update` and the limits Claude chose, for the owner to decide. *For Orphans on the app, first:* the rest of the stream tests, which share code with playing on a
stream, and the comments that still name LiveKit. The helper, tools and tests are to do too.

**Orphans, the app (2026-12-25):** 14 finds, `audits/2026-12-25-orphans-app.md`; nothing removed. The old game window (`ptrecv`, 13 MB in every install) can't be opened by anyone, nor by a test; Go Live as a mode of its own is only used by the relay
test; half of App.svelte is test code. The helper, tools and tests are still to do.

**Both runs were only the smaller half:** they looked for unused code, not for the decision behind working code. **The real Orphans trace hasn't been run on any part yet.**

**What the list lacks today:** DECISIONS.md holds rules and principles (the Matrix has 67 rows from it), hardly any of what Eris is to do for people. That's spread over this document, the open requests (16.64), Dev Notes and conversations. 

**How the one list is laid out (the owner, 2026-12-25: an improvement for now, to be judged in practice; not started):** all in DECISIONS.md. (1) *How we work:* the rules, as now. (2) *What Eris does,* by area (chat, rooms, voice, sharing and playing,
servers, privacy...): one plain line for each decision, with a number (CHAT-7), its date and who asked. (3) *What Eris will do:* the open requests with their levels, moved in from 16.64, so that there's no second list. This document then explains
*how*, and points to the number. It's filled by the first real Orphans run, an area at a time; nothing goes in as the owner's decision without their yes. *To see to then:* the session hook loads DECISIONS.md in two parts of at most about 10,000
characters, so it should load the rules only.

**The name may change** (the owner): "Orphans" led to a search for unused code, which isn't what it's for. Kept until the owner picks another; *reverse Matrix* says it better.

**In order of importance (the owner, 2026-12-25):** the Matrix, then Orphans, both to be kept clean at all times. Then the Runway.

**Proposed by the owner, 2026-12-28: two traces, not three.** The Matrix and Orphans read the same code, so they become **one Matrix that works both ways, in one pass**: for each thing the code does, first which decision in the central list it's there for, then whether it does what that decision says.
What's left over on either side is the find: code without a decision, and decisions without code. Only when that's clean is it time for the **Runway** and for new features. (Claude's explanation of it back to the owner is to be confirmed; then the skill is rewritten.)

**First Runway (2026-12-25):** 3 clear, 8 need something first, 3 clash. One missing piece, a data link straight between members' PCs, holds up five features.

### 16.70 Home servers in detail: waiting messages, several devices, and getting back in (talked through from 2026-12-28; nothing built)

**Decided (the owner with Chunkatuff, 2026-12-27; told to Claude 2026-12-28):** the home-server approach (16.26) goes ahead. The details below are settled first, then the owner says when to build.
- As soon as the person is there, everything waiting goes to their Eris and leaves the home server.
- The load stays small for whoever runs a server, and for the owner.

**The owner's requirements (2026-12-28), to be solved together:**
1. Rules for how long a home server holds what waits, and how much.
2. Several devices on one account stay in step, without much traffic or storage on servers. An existing system rather than one of our own, if there is a decent one.
3. Someone who has lost their key can get back in, perhaps with a password typed beside their name. Nobody ends up with a taken name and no way in.
4. No access to old builds, and no ugly road from one version to the next.

**What happened to Caitlin (looked up 2026-12-28).** She was last on the server on 2026-12-09, before accounts had keys (0.19.0, 12-14), so her account has none.
Her Eris still had the old address: ft.zapto.org no longer leads anywhere (a free No-IP name goes unless it's confirmed by hand every 30 days). Why it hadn't changed over by itself when she connected on 12-09 (16.13) isn't known: the logs are gone.
Joining anew under her name was refused, as it should be (16.36), but with a way out that only works for someone who still has a signed-in device. **jarro and Skipzzz have no key either** (last there 12-10 and 12-09): the same may happen to them.

**Decided (the owner, 2026-12-28, later the same day): A, B, C and D below as proposed,** with these answers:
- *The limits in A:* yes: 30 days, 20 MB for each person, no files waiting.
- *Everyone has a password.* Name and password is the ordinary way in, the one everybody knows; the one-time link (16.36) stays as an extra and a fallback. Eris can remember it, if the person wants, so they never type it again; forgetting it is then their own affair, and getting in without it takes help.
- *Each server may have its own password.* A default one can be saved, so that joining another server asks nothing; whoever wants neither to save it nor to use the same one everywhere can do that.
- *12-24's decision changes (16.63):* nobody else can bring messages back for someone who loses every device, but they can themselves, with their password.
- *Administrators may let someone back in,* seen by everybody.
- *Private conversations* stay on people's own devices until deleted, or for a time both choose. (Claude's reading of the owner's yes to "until deleted, or a time both people choose".)
- *Old installers come down whenever there are new ones,* from now on.

**A password for each server, and still one account (Claude's design, 2026-12-28, from the owner's answer):**
- If every server kept a locked copy of the account's key, whoever runs any one of them could try passwords against it, and the weakest password would open the account everywhere. So each server keeps only what opens *that* server:
  - *An ordinary server:* a second key, made for this person on this server, locked with the password they use there. The account's key signs it into the server's record ("this one acts for me here"), next to today's entry for a changed key (`rekey`, record.mjs). It can sign in, read and write there, and nothing elsewhere.
  - *The home server:* the locked copy of the account itself, with the friends, servers and settings of B4.
- For the person it's one form everywhere: server, name, password. With the same password everywhere, they never notice the difference.
- The password as typed never goes to a server. A dishonest one can still try guesses, so weak ones are refused, and a separate salt is used for each server.
- *Saved on the PC:* in the system's own protected storage, where there is one. A signed-in device needs no password at all (it holds the key), so saving matters for joining further servers. Setting a new password from a signed-in device doesn't ask for the old one; every other device is told.
- *Those there now* are asked to choose one the first time Eris opens after the update. Accounts without a key (Caitlin, jarro, Skipzzz) need an administrator to let them back in.
- *Clash with what's committed (16.63):* names are to be hidden from the server, but signing in by name means it has to find the account. It can keep a scrambled form of the name: enough to find it, though whoever has the disk can check whether a certain name is there. For an unknown name it answers as for a known one.
- *Cost to a server:* about 1 KB for each person, and one more sealed key (0.15 KB) for each key change.
- **On a new device (the owner's words of 12-28 settle it):** signing in at the home server brings back the friends, settings and list of servers. Each server then opens by itself where the password is the same (or saved); one with a password of its own asks for that. No password opens a server it wasn't set for.
  So a server has to ask a new device for its password even when that device holds the account's key, and hand over nothing before: to be worked out with the rest.

**What was proposed and is now decided:**

*A. What waits on a home server.*
- One locked copy of each message, for the person, not one for each device: all of a person's devices hold the same key.
- It goes when every device they use has it, and after 30 days at the latest. With one device, that's the moment they connect. A device not seen for 30 days no longer counts.
- At most 20 MB waits for each person. The server's owner sets both limits, and how many people it takes (16.26).
- **Nothing is lost when time or room runs out:** the sender's own Eris keeps the message, shows it as not delivered, and sends it again when there's room or the person is back. A full mailbox takes nothing new; it doesn't throw out what's there.
- **Files never wait there.** The message says what the file is, with a small preview; the file goes straight between the two PCs when both are on. Pictures wait as a smaller version (about 300 KB), the full one goes straight.
- *Sums (estimates):* a message is about 1 KB locked. 100 a day for someone away a whole month: 3 MB. 100 such people: 300 MB. Someone there daily: about 0.1 MB, and some 0.3 MB of traffic a day with two devices.
- *Others:* WhatsApp holds undelivered messages 30 days; SimpleX's servers 21 days, and files 48 hours; Delta Chat's relays 20 days, 7 for anything over 200 KB, 500 MB each.

*B. Several devices in step.*
1. *Day to day:* the mailbox does it, as each device picks up the same copy. What you send leaves a copy there for your other devices.
2. *A new device,* linked as today (16.36), gets the history straight from the one that's linking it. WhatsApp and Signal hand it over from the old device too.
3. *A device away for longer than 30 days* catches up straight from another of yours, next time both are on. They compare what each has and send only what's missing.
4. *Friends, servers with their addresses now, settings, what's been read:* one small locked file (some KB) on the home server.
- So history lives on your own devices, and costs no server anything. *The limit, to be said plainly in Eris:* if two of your devices are never on together, one that was away over 30 days keeps a gap.
- *Existing systems:* none can be taken whole. Matrix keeps everything on servers; Delta Chat and SimpleX would each bring a second kind of server and account. Taken from others: WhatsApp's and Signal's way of doing it, and [negentropy](https://github.com/hoytech/negentropy) (MIT, JavaScript and Go) for comparing what two devices have. The straight link is the one five other features wait for (the Runway, 12-25).

*C. Getting back in: a password as a second way to the same key.*
- The key stays what the account is. The password only unlocks a locked copy of it, kept on the home server. On any device: name, home server, password, like an email address (caitlin at ft.erischat.net). It brings back the servers with their addresses now, friends and settings too, which would have solved all of Caitlin's trouble at once.
- As Bitwarden does it: the password never leaves the PC and is made slow to guess (Argon2id); changing it locks the copy anew and nothing else. Few wrong tries are allowed, and every other device is told of a new sign-in.
- *What it costs:* whoever gets hold of the home server's disk can try passwords against the locked copy, and with a weak one gets the account on every server. So only the one home server keeps it, never every server; Eris offers a password of several words, and refuses weak ones. OPAQUE (RFC 9807) was looked at: it doesn't stop that either, by its own account.
- *It changes a decision of 12-24* (16.63: nobody can bring messages back for someone who loses every device). Still nobody else can; the person can, with their password.
- *Forgotten and no device left:* the account's key is gone. No reset by email: whoever could reset it could read everything.
- **Let someone back in** (part of merging, 16.31): an administrator gives a member's account on that server to a new key by a one-time link: name, roles and place are back; private conversations from before aren't. Everybody sees it was done, so it can't be used quietly to take someone's account.
- *"That name is taken"* gets three ways on: sign in with your password; link from another device; ask an administrator to let you back in.

*D. Old builds.*
- **Done 2026-12-28:** the installers of 0.20.0 and 0.23.0 are off GitHub (the releases, notes and code stay). app/test-oldupdate.mjs before and after: Eris from before 0.20.0 is sent to 0.25.0's installers, as is the website's download. Eris Test's own (0.20.0-rc.2) stays: there's no newer one.
- **From now on tools/release.sh does it** when a release brings new installers, once old apps are seen to be sent to those (not run for real yet). This replaces 16.47's "releases that hold installers are never deleted".
- A server's name changes only once everyone has come over, or been told in person: 16.13 says so already, and it wasn't kept to here.

**Still to work out before building:** whether the sender's Eris leaves a message at the other's home server itself (fewest parts; that server then sees the sender's address) or through its own home server (a browser can only reach servers with `-web`); friend requests and unwanted ones; moving to another home server; what 16.66's two kinds mean for private conversations.

*Sources:* [WhatsApp's privacy policy](https://www.whatsapp.com/legal/privacy-policy?lang=en) and [several devices](https://engineering.fb.com/2021/07/14/security/whatsapp-multi-device/); [Signal](https://signal.org/blog/a-synchronized-start-for-linked-devices/); [chatmail's settings](https://raw.githubusercontent.com/chatmail/relay/main/chatmaild/src/chatmaild/ini/chatmail.ini.f); [SimpleX's files](https://simplex.chat/docs/xftp-server.html) (its 21 days: from copies of its privacy policy); [Bitwarden](https://bitwarden.com/help/bitwarden-security-white-paper/); [OPAQUE](https://www.rfc-editor.org/rfc/rfc9807.html).

## 17. Later: a web app, an Android app and an iPhone app (owner's request, 2026-12-05)

The web client was started on 2026-12-14 at the owner's request, as the on-ramp from the
website (16.35). Phones: not started, and not for a while: only once Eris is stable and
feature complete, so that every platform isn't being kept up to date while features still
change weekly. The model
is Discord's: the same Eris on the desktop, in any browser, and on phones, all joining the
same servers.

What it changes, to keep in mind until then:
- **One shared app.** The interface (Svelte, app/src) is already the same code in Electron
  and in the local browser client, with platform.js between it and the PC. Keep new
  features in the shared code and anything PC-only behind platform.js, so the web and
  phone apps get them for free. Phones would most likely wrap the same code (Capacitor or
  similar) rather than be rewritten.
- **Desktop-only things stay desktop-only:** the helper (Go Live, Play Together,
  controllers, PC sound, push-to-talk outside the window, NVENC). Web and phones get chat,
  voice, cameras, watching shares and the table; phones may share their screen later.
- **Certificates.** Today each server makes its own certificate and join links pin it;
  a browser can't accept that (the local browser client gets round it with its loopback
  gateway). A web app reached from anywhere needs servers with a real name and a normal
  certificate (Let's Encrypt), or a gateway that does what the local one does.
- **Compulsory updates (16.14)** assume every app updates itself at once. App stores
  review each version first (hours to days), so the server must let a phone app one
  version behind connect for a while, and features must work with it.
- **Phones sleep.** Calls in the background, and notifications when the app is closed,
  need Apple's and Google's push services, which only a central service can send through:
  a small push relay (notifications only, never messages' contents), and a cost.
- **Direct connections** (cameras and shares, 16.3) work on phones too, but mobile networks
  are often the strict kind, so more pairs will fail without a relay.
- **The web app is built anew** (2026-12-09): the earlier local browser client, whose
  gateway on the PC stood in for real certificates, was removed (16.32). The interface
  already reaches the PC only through app/src/lib/bridge.js, which a web version replaces.
- 2026-12-05: 16.19: going around any VPN by its own split tunnelling, checked by Eris.
