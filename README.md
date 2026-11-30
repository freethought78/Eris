<p align="center"><img src="app/build/icon.png" alt="" width="112"></p>

<h1 align="center">Eris</h1>

<p align="center"><b>A Discord-style interface, TeamSpeak-style rooms, and Parsec-style controller sharing,<br>on a server you host yourself.</b></p>

## What that means

- **Rooms, like TeamSpeak.** Everything happens in rooms. Each room has its own text
  chat, voice and cameras; there are no direct calls, because a server is already a
  private community. Rooms can be private, by password or by a list of members.
- **A familiar look, like Discord.** Your servers down the left, the server's rooms, the
  chat in the middle, members on the right. Pictures show in the chat, files can be
  dragged in, messages can be edited and deleted.
- **Play together, like Parsec.** Stream your game and let friends join with their own
  controllers, at low latency. Eris adjusts the picture to each player's connection and PC
  as it goes. In our tests on one PC, the stream ran at 60 fps with about 28 ms from the
  host's screen to the player's.
- **Your own server.** One person hosts it, on their own PC. The connection is encrypted
  with the server's own certificate, the history and files stay on that PC for as long as
  its host chooses, and the server updates itself.

*Not affiliated with Discord, TeamSpeak or Parsec.*

> **Early days.** Eris is at version 0.4. Text chat with replies, reactions, mentions and
> direct messages, files, private rooms, voice, cameras, screen sharing, hosting and Play
> Together work, with push-to-talk, and every room has a table for card and board games. Hosting and going live on Windows are new and still
> being tried out.

---

## Installing

### Run the local browser client from source

With Docker running, open this repository in Zed and run **Eris: Start browser
server** from the task picker. From a terminal at the repo root, the equivalent
command is `docker compose up --build --wait`. The server image includes the
compiled browser assets, so ordinary use runs only the Go server and LiveKit.

Open **[http://127.0.0.1:17300](http://127.0.0.1:17300)** and choose **Add a
server**. To join a friend's server over the internet, paste the full
`eris://` join link, including the fingerprint after `#`, and enter your
name. The local client verifies that exact TLS certificate before sending
join credentials or member tokens. If the certificate changes, ask the
server owner for a fresh link.

To join the Eris server started by Compose, leave **Join link** blank. To
claim ownership on your first local join, use the owner code printed in
`docker compose logs server`. Your browser profile stores your memberships.
The browser shares the Electron interface for rooms, chat, files, tables,
voice, cameras, and screen sharing. Play Together requires the native helper
in Electron.

This setup publishes web traffic and voice UDP on your computer's loopback
interface only. Keep these port bindings local.

For development with automatic rebuilds, run
`docker compose -f compose.yaml -f compose.dev.yaml up --build --watch`.
The renderer rebuilds when its bind-mounted source changes. Refresh the page to
load the new build. Compose Watch rebuilds the server when Go source changes.
Stop the current mode before switching.

Run **Eris: Stop browser server** in Zed to stop either mode from the task
picker. The terminal equivalent is
`docker compose -f compose.yaml -f compose.dev.yaml down`.
Both modes use the same `browser-data` Docker volume.

### Install the desktop app

Download the latest version from the
[releases page](https://github.com/freethought78/Eris/releases/latest).

- **Windows:** run `Eris-Setup-<version>.exe`. It installs for you only, no admin needed,
  with Start menu and desktop icons. It isn't code-signed yet, so Windows asks first:
  choose *More info*, then *Run anyway*.
- **Linux:** download `Eris-<version>.AppImage` and put it wherever you keep programs.
  Make it runnable (right-click, *Properties*, *Executable as Program*, or
  `chmod +x Eris-*.AppImage`) and open it. It adds itself to your app menu and puts an
  icon on the desktop (delete the icon if you don't want it; it won't come back).

**Updates** are offered by the app itself: when a server you connect to has been updated,
or when you press *Check for updates*. It downloads the update and restarts into it when
you say so.

## Joining a server

1. Get the **join link** from the server's host. It looks like
   `eris://their.address:7300#…`. Give the app the whole link: the part after `#`
   proves it's really their server.
2. In Eris, press **+** at the top left, paste the link, and enter the name others will
   see (and the server's password, if it has one).

The first time you open a private room, Eris asks for its password; you only give it once.

**Removing a server:** right-click its icon on the left and choose **Remove server**. It
comes off your list and this PC forgets your membership: to come back you need its join
link, and you join as a new member.

## Chatting

- **Enter** sends, **Shift+Enter** starts a new line, **Up** edits your last message.
- Attach files with the **+** button, by dragging them in, or by pasting (Ctrl+V, or
  right-click and **Paste**): pictures, and files copied in your file manager. They wait
  above the box (pictures with a small preview) until you press **Enter** or **Send**, so
  you can add words first; **×** takes one off. Pictures show in the chat (click one to
  see it full size), audio and videos play in it, and other files get a *Save* button.
- **Right-click** in a text box for cut, copy, paste and spelling suggestions (or to add a
  word to the dictionary); elsewhere to copy text, links and pictures.
- What you've typed but not sent stays with its room while you look at another. Above the
  box, you see who's typing in the room.
- **Replies and reactions:** point at a message for ↩ (reply) and ☺ (react; *More
  reactions* for the rest), or right-click it for those, copying, editing and deleting. A reply shows what it answers; click that to
  jump to it. Click a reaction to add yours, or take it back.
- **@mentions:** type **@** and the start of a name, then Enter or Tab to pick it.
  `@everyone` reaches the whole room. Names with spaces work too. Messages for you are highlighted, the room shows a
  red count, and you get a desktop notification unless you're looking at that room.
- **You:** click your name at the bottom left for your status (**Online**, **Away**, **Busy**,
  or **Invisible**, which shows you offline to others) and your picture: any picture, any
  size, moving GIFs too; drag and zoom it to choose what shows in the circle. After 10
  minutes away from the keyboard, mouse and game controllers you show as Away (never while
  playing Play Together), and Online again when you come back.
- **Others:** click someone in the members list for their card (message, mention); right-click
  them (there, under a room's voice, or a direct message) for the same as a menu.
- **Direct messages:** from someone's card or menu, **Message**.
  Only the two of you can see it, not even the server's owner. It's listed under *Direct
  messages*, and its voice works like a room's, so double-click it to call. Right-click it
  and **Close conversation** to take it off your list (on every PC); it comes back when
  either of you writes in it again.
- **Whisper:** from someone's menu, **Whisper...**: a private message that makes a soft sound
  for them. Private messages to you sound like that, and mentions chime (unless you're
  looking at them; Settings, Voice & video turns sounds off).
- **Calls:** from someone's menu or card, **Call**: a private room for the two of you opens
  (it disappears a minute after you've both left its call) and they hear their ringtone,
  with **Accept** or **Decline** (joining the room's call by hand answers it too). Add more people from the room's ⚙. Your ringtone (what you hear when called)
  is in Settings, Voice & video: try the built-in ones, or choose a sound file of your own.
- **Emoji:** 😀 beside **Send** opens them all, with search. The ★ tab is the server's own
  emoji: anyone can add a picture (any size, moving GIFs too) and use it as `:name:` in
  messages and as a reaction. Right-click yours to remove it (the owner and admins can
  remove any).
- **YouTube links** show the video's picture; click ▶ to play it right in the chat.
- Links open in your browser; a server's join link (`eris://...`) offers to add that
  server to your list instead. A dot next to a room means there's something new in it.
- The chat stays at the newest message while you're there, even as pictures and videos
  load; scrolled up to read, **↓ Newest** takes you back down.

## Talking, cameras and sharing your screen

- **Join a room's voice** by double-clicking the room, or with **Join voice** at the top of
  its chat (or the speaker that appears when you point at a room). You can read another
  room's chat while you talk in one.
- Who's in each room's voice is listed under the room; a green light shows who's speaking
  (measured on your PC, so it follows their voice straight away).
- The panel at the bottom of the rooms list has **mute**, **deafen** (hear nobody, and
  mute), **camera**, **share your screen** and **leave** (point at a button for its name).
  Cameras and shares show above the room's chat, or beside it (the ◨ button on them
  switches; drag the panel's edge to resize): click one to make it big, drag the bar under
  it to resize, and double-click (or its button) for fullscreen. The whole picture
  always shows, with black bars where its shape differs from the space. Your own share
  shows too, as others see it (for a whole screen, press *Show preview*: it's off to spare
  your graphics card). **Right-click a video** for *Media info*: its size, frame rate,
  bitrate, codec, whether the graphics card decodes it, loss and delays, live.
- **Sharing your screen:** pick a whole screen or one window. A **whole screen** goes
  through Eris's streaming helper: encoded on your graphics card (NVIDIA, AMD or Intel; on
  a PC without one, the processor does it, up to 1080p) at full frame rate (60
  fps, up to 1440p, sharper as the watchers' connections allow), with your PC's sound,
  leaving the call's voices out so nobody hears themselves. A **window** is shared by the
  app itself, at a lower frame rate (on Windows, tick *Share sound too* for its sound;
  on Linux a window has no sound). Others in the room see a card saying you're sharing,
  and only those who press **Watch** receive it, so nobody's connection carries a share
  they aren't watching. Watching opens it big above the chat.
- **Send my voice** (Settings, Voice & video): **When I speak** sends it only while you're
  louder than the line you set; speak and watch the bar, and put the line just below your
  voice (outside a call, **Test my microphone** shows the bar). **Push to talk** sends it
  only while you hold the key you pick (the mic button shows PTT, lit while you talk).
  **When I speak, with a key to mute** is the opposite: your voice goes out as you speak,
  and the key mutes you (the mic button shows PTM, red while muted). For either, choose
  *Hold it* or *Press to switch* (press once to talk or mute, again to stop). The key works
  even in a game (Linux needs an X11 desktop for that; Windows works anywhere).
- **Noise reduction** (Settings, Voice & video) cleans up your microphone before others
  hear it. **Strong** (the default) removes keyboards, fans, traffic and room noise and
  keeps your voice, but also removes music and game sound near your microphone.
  **Standard** only takes out steady hum and uses the least of your PC. **Off** sends your
  microphone as it is: for a good microphone, an instrument, or a noise filter you already
  use (NVIDIA Broadcast, NoiseTorch...).
- **Watching:** next to someone sharing their screen, under the room, click the screen icon
  to watch it. **🔊** on the bar under a stream you watch sets its sound's volume, from
  silent to 300% (just for you), and can even out its quiet and loud parts (off by
  default: it suits talk and videos more than games and music).
- **Even out voices** (Settings, Voice & video; on by default) brings quiet and loud people
  closer to the same loudness, before each person's own volume.
- Click someone's name under the room to change how loud they are, from silent to 300%
  (just for you; a limiter keeps loud moments from crackling).
- **Moving people:** those allowed to (the **Move members** permission) can drag someone
  in a call onto another room, and they go to that room's call, with a note saying who
  moved them. Only the owner moves administrators, and nobody is moved into a room they
  couldn't join themselves.
- **Taking turns** (✋ next to a room's name): a room's owner can make its call take turns
  (its ⚙, *Its call takes turns*). Press **✋ Raise** above the voice buttons to get in
  line; only the first in line can speak (everyone else's microphone stays closed), and
  **Done** passes the turn on. Those who run the room can always speak, press **Next** to
  pass the turn on, and click someone's ✋ under the room to take them out of the line.
  Leaving the call takes you out of the line.

## Settings

**⚙** (bottom left, or in the panel under the rooms) opens Settings. Also:

- **Sizes:** Shift+wheel (or Ctrl with +, - or 0) makes everything bigger or smaller; over
  the members list, Shift+wheel sizes just the list. The window opens again where and how
  you left it (maximized too).
- **Side panels:** the two buttons at the top right of a server hide or show the server
  list (left) and the members list (right); Eris remembers your choice.
- **Closing the window** keeps Eris running (a call goes on): open it again from its tray
  icon, or by starting Eris; quit from the tray icon's menu (Settings, About Eris turns
  this off). The tray icon, and the taskbar button on Windows, show a green dot while your
  voice is going out, dim green in a call, red when muted.
- **Videos in their own window:** ⧉ on a camera or a shared screen pops it out, to move and
  size apart from Eris.

- **Voice & video:** your microphone, speakers and camera, how your voice is sent, noise
  reduction, your ringtone, and **Sounds**: a sound for each kind of event (messages and
  mentions for you, people joining or leaving your call, someone sharing or going live,
  someone starting or stopping watching your stream, someone asking to play, being let in
  to play, muting, and the server connection dropping or coming back), each with its own
  switch and a ▶ to hear it, and one switch for all of them.
- **Bans:** (for those who can ban) who's banned from this server, to lift a ban.
- **Roles:** (for those who manage roles) what members may do; see Hosting your own server.
- **Streaming:** how you play someone's game: **through the call** (the default) or by a
  **direct link** between your PCs (see Playing together).
- **Your server (this PC):** host a server on this PC (see below).
- **Server: (name):** for a server you own, from any PC: its status, log, icon, *Check for
  updates*, *Restart* and *Stop*.
- **About Eris:** your version and updates, and **diagnostics**: Eris sends the owner of each
  server you're on what helps them fix problems (this app's log, connection stats while in
  voice, Play Together sessions' logs; never your messages), kept for 3 days. You can turn
  it off there.

## Hosting your own server

The server comes with the app, on Linux and Windows.

1. Open **Settings**, **Your server (this PC)**, and press **Start server**. The server opens
   in its own small terminal window, which shows who's online and stays open as long as it
   runs. It keeps running when you close Eris; close its window (or press *Stop server*) to
   stop it. If it's stopped, its page in Eris says so and offers **Start server**.
2. Copy the **join link** there and give it to your friends. The first time, press
   **Join it** yourself: the **owner code** is filled in, and whoever joins with it first
   becomes the owner.
3. Your friends need to reach your PC. The server asks your router to let them in (UPnP or
   NAT-PMP, which most home routers have on), and puts your internet address in the join
   link; the *Router* line on its page says whether that worked. If it didn't (UPnP is off
   in the router, or your provider shares one internet address among many homes), forward
   **TCP 7300** and, for voice, cameras and screen sharing, **UDP 7301** on your router to
   your PC (and, for the Play Together direct link, **UDP 7401**), or put it in your
   router's DMZ. On Windows, the first time, Windows asks whether to let the server (and
   LiveKit, for voice) use the network: allow it, for private and public networks.
   **Address** on the same page sets what the join link points to: leave it empty for your
   internet address, or give a dynamic DNS name (like `myname.ddns.net`) that keeps working
   when your address changes.
4. **Turn your VPN off while you host.** A VPN blocks the connections your friends make to
   your PC, so with it on nobody can join your server or your Play Together stream.
   (Joining other people's servers, talking and watching work with a VPN on.)

**Roles** (Settings, **Roles**), as on Discord: what members may do. Every member has the
**everyone** role (sending messages, files, reactions, making rooms, joining calls,
speaking, cameras and sharing, to start with); make more roles with a name, a colour and
permissions (managing messages, rooms, tables and emoji, removing, banning, managing roles,
mentioning @everyone, and **Administrator**, which is everything), and give them from
someone's menu or card (**Roles...**). A member's name takes their highest role's colour.
Nobody gives a permission they don't have themselves, and Administrator is the owner's to
give. **Move members** lets someone drag people from one room's call to another's.

**Per-room permissions**, as Discord's channel permissions: a room's ⚙, *Permissions in
this room*, changes what everyone, or a role, may do in that room only: ✓ allows, ✕
denies, / leaves it as the server has it. A role's ✓ wins over another role's ✕, and
both over everyone's. Take away *See the room* to hide it (from everyone but a role, say);
others are seeing, messages, files, reactions, @everyone, managing messages and the table,
and the call (joining, speaking, camera, sharing, moving people). The room's owner and
those who manage rooms set them, and can't allow what they can't do themselves;
Administrators can always do everything. Someone already in the room's call gets the
changes to the call when they join it again.

**Members:** as owner, click someone in the members list to **Make admin** (or back to
member; an admin is the same as an Administrator role). Those allowed can **Remove** someone
(they can join again with the link, as a new member) or **Ban** them (they can't join again
from their internet address); only the owner removes administrators. Administrators can
**change someone's picture** from their card. **Settings, Bans** shows who's banned, to
lift a ban.

As owner, **Settings, Server: (name)** also renames the server and sets its **icon**, which
everyone sees in their server list. The **+** next to *Rooms* adds a room; the gear beside a room changes
it or makes it private, makes its call take turns, or changes its permissions.

**Rooms (everyone):** anyone can add a room with **+**; it's theirs (its ⚙ changes it and
who's allowed in), and rooms members make disappear a minute after everyone has left its
call (those who manage rooms choose that per room, for a game night or a call). Private rooms are listed under
*Private*, and a members-list room is only shown to the people on its list, with who's
allowed in listed under it (grey while they're not in the call).

**Updates:** the server checks for a new version every hour and installs it as soon as
nobody is streaming; members' apps reconnect by themselves. *Check for updates* does it
straight away, and updates the app too. After an update, and when you press *Restart*,
the server really starts again, fresh, in the same window.

**Its files** live in `~/.config/Eris-server` on Linux: `host.json` holds the data
folder, the port and the address in the join link; `server-data/settings.json` holds the
server's name, an optional password, and how long messages and files are kept (30 days by
default), the largest file allowed (100 MB) and the total space for files (10 GB). Its
logs (its own, LiveKit's and members' diagnostics) are in `server-data/logs`, kept for 3
days.

## The table: cards, dice and board games

A room can have a table for board and card games. Its owner (or anyone who manages tables)
puts one in with **＋ Table** at the top of the room; then everyone presses **🎲 Table** to
see it (the message box stays below it, to talk while playing). Everyone in the room can play
on it, and it's kept, so a game can carry on another night. The table doesn't know any
game's rules: you play by the rules you agree on, as at a real table.

- **Setting out:** **+ Add** (or right-click the table) sets out a deck of cards (with or
  without jokers), dice and tokens, **checkers** or **chess**, or adds a single die, a
  token or a note.
- **Boards and pieces:** a board comes locked in place (drag on it to look around;
  right-click it to unlock and move it). Pieces dropped on a board land in the middle of
  a square. Right-click a checkers piece to crown it, or any piece to mark it.
- **Undo:** **Undo** at the top (or Ctrl+Z) takes back the last move, whoever made it,
  and everyone sees who undid what; the last 30 moves can be undone (resetting the table
  too), until the table is closed by everyone.
- **Game packs:** **+ Add**, *Load a game pack...* sets out a game from a file (a
  `.eris-game.json`). The room's owner (and those who manage tables) can save what's on
  the table as one, with *Save the table as a game pack...*, to share with friends or set
  out another night; it includes the decks' cards and face-down cards, but not anyone's
  hand. Cards in a pack can be the built-in deck's or say anything in words.
- **Moving things:** drag them; drag the table itself to look around, and use the wheel to
  zoom. Shift-click to pick several.
- **Cards:** double-click to turn one over. Double-click a deck to draw a card into your
  hand; right-click it to draw onto the table, deal to everyone at the table, shuffle, or
  gather every card back in. Drag a card onto a deck to put it on top, or onto your hand to
  take it.
- **Your hand** is along the bottom: only you see those cards (the server never sends them
  to anyone else, and shuffles and dice are rolled by the server, so they're fair). Drag a
  card from your hand onto the table to play it (hold Shift to play it face down).
- **Dice:** double-click (or R) to roll: the die tumbles and lands on its number, and
  everyone sees who rolled what.
- **Keys:** F turn over, R roll, Q and E turn (by the **Turn by** steps at the top: 90° down
  to 5°), Delete, WASD look around, + and - zoom, C (or **Centre**) to see everything,
  Ctrl+Z undo.
- **Resetting the table** (right-click it) clears everything for everyone; **Remove the
  table** takes it out of the room, and adding one again gives a fresh table. The room's
  owner and those who manage tables can do both.
- You see everyone's pointer moving on the table.

## Playing together

Press **🎮** to go live: your main screen and its sound, encoded on your graphics card at
full frame rate, with **controllers on**, so people can ask to play. In a call, 🎮 sits
next to the share button: if you're already sharing your whole screen, 🎮 just switches
controllers on (or off again) and the share goes on; started with 🎮, the share button
lights up too, and pressing it stops both. Outside a call, 🎮 is next to your name at the
bottom, for players on the direct link.

- **In a call (the usual way):** your game goes to the call, at 60 fps and as sharp as
  everyone's connection allows (up to 1440p): Eris lowers the bitrate, then the picture
  size, when anyone's picture suffers, and raises them again when nobody's has for a
  while. Everyone presses **Watch** on the card, as with any shared screen, and nothing is
  sent until someone does. *Stop sharing* on that card stops it (Play Together goes on);
  sharing a screen or window by hand replaces it.
- **Players:** members press **Ask to play** on your card (or next to your name in the
  members list). You see who's asking, at the top, and choose **Let them play** or
  **Decline**. Once in, when they're in your call, your game fills their Eris window, with
  no waiting to smooth the picture out (*Full screen*, or a double-click), and their
  controller works in your game. The bar at the top (move the mouse to see it) shows the
  picture's size, frame rate, bitrate and how far behind it is; **Stop playing** ends it.
  Up to 3 players at once (players 2 to 4; you're player 1), each with their own
  controller. **Take controller back**, on your live card, unplugs a player's controller;
  they can ask again.
- **Direct link:** when a player isn't in your call, or chose *Direct link* in Settings,
  Streaming, your PC sends the game straight to theirs, in a window of its own (F11,
  Alt+Enter or a double-click for fullscreen). That needs your router to forward the port
  (see Hosting your own server). Both ways send their figures to the server's
  diagnostics, so they can be compared.
- **On Windows:** players' controllers need **ViGEmBus**, a free driver that makes them look
  like Xbox controllers to games. Install it once from
  https://github.com/nefarius/ViGEmBus/releases (Eris says so if it's missing). Windows
  asks once to let Play Together use the network.
- **Sound:** players and spectators hear your game and everything else your PC plays,
  except Eris itself: the call's voices are left out, so nobody hears themselves (on
  Windows this needs Windows 10 version 2004 or later, or Windows 11).
- **Controllers:** a player's controller is read by Eris itself (Xbox controllers, and
  others through Steam or DS4Windows, on Windows; most controllers on Linux), whichever
  they used last if several are plugged in.

---

## For developers

| Folder | What's there |
|---|---|
| `app/` | The Electron app (Svelte). See [app/README.md](app/README.md). |
| `server/` | eris-server, in Go. See [server/README.md](server/README.md). |
| `helper/` | The streaming helper (capture, encoding, the player, controllers), in Go. See [helper/README.md](helper/README.md) for the measurements. |
| `tools/` | `release.sh` builds and publishes a release; `dev.sh` runs this folder's code next to an installed Eris. |

[DESIGN.md](DESIGN.md) is the design, and the order things are built in.

- **Try changes:** `tools/dev.sh` builds the code in this folder and runs it as a separate
  dev app with its own dev server (a copy of your real server's data), without touching
  your installed Eris. A dev server never installs a release over itself.
- **Tests:** `go test ./...` in `server/` and `helper/`; `app/test-e2e.sh` runs a server
  and two apps end to end on one PC (chat, files and a stream test); `app/test-calls.sh`
  tests calling, ringing and the call's room vanishing; `app/test-voice-outside.sh` has the
  app join a voice room as a member outside the server's home would (the server in a
  Docker container behind port forwarding and a router-like firewall, with a real delay).
