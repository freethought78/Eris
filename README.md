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
- **Your own server.** One person hosts it, on their own PC. The history and files stay on
  that PC for as long as its host chooses, and the server updates when its host says so.
- **Only for the people in it.** Messages and files are locked on your PC and opened on
  theirs: whoever runs the server, or gets hold of its disk, can't read them
  ([more](#what-is-locked)).

*Not affiliated with Discord, TeamSpeak or Parsec.*

> **Early days.** Text chat with replies, reactions, mentions and
> direct messages, files, private rooms, voice, cameras, screen sharing, hosting and Play
> Together work, with push-to-talk, and a server can have tables for card and board games in its rooms. Hosting and going live on Windows are new and still
> being tried out.

---

## Installing

Download Eris from [erischat.net/download](https://erischat.net/download) (Windows:
[erischat.net/download/windows](https://erischat.net/download/windows), Linux:
[erischat.net/download/linux](https://erischat.net/download/linux)).

- **Windows:** run `Eris-Setup-<version>.exe`. It installs for you only, no admin needed,
  with Start menu and desktop icons. The first time, it shows the
  [privacy policy](PRIVACY.md) and asks whether Eris may use its introducer (below; Settings,
  Network changes it later). It isn't code-signed yet, so Windows asks first:
  choose *More info*, then *Run anyway*. As soon as Eris first starts, it downloads its
  video tools (FFmpeg, from the people who build it) once, showing how far along it is,
  for sharing and watching screens; they're kept, so updates don't download them again.
- **Linux:** download `Eris-<version>.AppImage` and put it wherever you keep programs.
  Make it runnable (right-click, *Properties*, *Executable as Program*, or
  `chmod +x Eris-*.AppImage`) and open it. It adds itself to your app menu and puts an
  icon on the desktop (delete the icon if you don't want it; it won't come back).

**Updates:** when a server you connect to has been updated, Eris updates itself straight
away: it says so, downloads the new version, restarts into it and connects again. There's
no connecting to a newer server with an older Eris, so everyone is always on the newest
version (the server turns older apps away). Otherwise Eris offers new versions itself, and
*Check for updates* looks straight away. Updates are small: usually just Eris's own code
(a few MB), not the whole app again; a full installer comes only when the part Eris is
built on (Electron) changes. While an update runs, Eris shows what it's doing, how far
along it is, the download's speed and the time left; a share you're waiting for says
what it's waiting for, too.

**Eris Test:** new versions go out first as release candidates, for anyone who'd like to
try them before everyone else. They come in a separate app, **Eris Test**, installed
beside Eris (Windows: `Eris-Test-Setup-….exe`; Linux: `Eris-Test-….AppImage`, from the
[eris-installers](https://github.com/freethought78/Eris/releases/tag/eris-installers)
release), which updates itself to each new
candidate and joins only the Eris test server, as you (with your account's key). The test
server is only up while there's something to test. Eris itself stays on the released
version until a candidate has been tested and is released.

**Removing Eris:**
- **Windows:** *Settings*, *Apps*, *Installed apps*, **Eris**, *Uninstall*. If you ever shared
  your controller, its driver is listed there too, as **ViGEm Bus Driver** (other programs may
  use it).
- **Linux:** delete the AppImage, its icon on the desktop, and
  `~/.local/share/applications/eris.desktop`.
- **Your own data stays**, in case you come back: your account's key, your servers, your
  settings and the video tools. To remove those too, delete the folder `%APPDATA%\Eris`
  (Windows) or `~/.config/Eris` (Linux). Your account can't be recovered without its key, so
  make a sign-in link on another device first if you want to keep it. A server you hosted
  from this PC is in `Eris-server`, beside that folder.

## Joining a server

1. Get the **join link** from the server's host. It looks like
   `eris://their.address:7300#…`. Give the app the whole link: the part after `#`
   proves it's really their server.
2. In Eris, press **+** at the top left, paste the link, and enter the name others will
   see (and the server's password, if it has one).

The first time you open a private room, Eris asks for its password; you only give it once.

While Eris is in development, a fresh install offers to join the Eris development server
straight away (or add another).

**Inviting someone:** right-click the server's icon, one of its rooms, or the empty space in the
rooms list, and choose **Invite someone...** Say how long the link works and for how many people,
and copy it. It's shown once; send it privately. How far your invites may go depends on your
roles there.

**Taking a server off your list:** right-click its icon, **Take off my list**. You stay a member:
any link to it signs you back in as yourself.

**Leaving a server:** right-click its icon, **Leave server**. You leave in 7 days, on all your
devices; until then a line at the bottom right says when, with a **Stay** button. After that your
profile, roles and place in its rooms are gone, and the server is off your list. What you wrote
stays, marked *(left)*. To come back you join again as a new member, on a private server with a new
invite. An owner first makes someone else the owner (below).

## Chatting

- **Enter** sends, **Shift+Enter** starts a new line, **Up** edits your last message (the
  cursor goes to its end).
- **Formatting**, as on Discord: `**bold**`, `*italic*`, `__underline__`, `~~struck~~`,
  `` `code` ``, a block of code between ` ``` ` lines, `> ` at the start of a line for a
  quote, and `||spoiler||` (hidden until clicked).
- Attach files with the **+** button, by dragging them in, or by pasting (Ctrl+V, or
  right-click and **Paste**): pictures, and files copied in your file manager. They wait
  above the box (pictures with a small preview) until you press **Enter** or **Send**, so
  you can add words first; **×** takes one off. Pictures show in the chat (click one to
  see it full size), audio and videos play in it, and other files get a *Save* button.
  Your app locks each file before it leaves your PC and opens it when it comes back;
  audio and videos over 40 MB wait for a click (*Load*) before they download.
- **Right-click** in a text box for cut, copy, paste and spelling suggestions (or to add a
  word to the dictionary); elsewhere to copy text, links and pictures.
- What you've typed but not sent stays with its room while you look at another. Above the
  box, you see who's typing in the room.
- **Replies and reactions:** point at a message for ↩ (reply) and ☺ (react; *More
  reactions* for the rest), or right-click it for those, copying, editing and deleting. A reply shows what it answers; click that to
  jump to it. Click a reaction to add yours, or take it back.
- **Opening a room** shows its newest messages, with a **New** line above the ones that came
  since you last looked there (it goes when you type, click in the chat or leave).
- **@mentions:** type **@** and the start of a name, then Enter or Tab to pick it.
  `@everyone` reaches the whole room. Names with spaces work too. Messages for you are highlighted, the room shows a
  red count, and you get a desktop notification unless you're looking at that room.
- **You:** click your name at the bottom left for your status (**Online**, **Away**, **Busy**,
  **Do not disturb**: no calls, no pop-ups and no notification sounds until you change it,
  or **Invisible**, which shows you offline to others, though you still show in a call
  you're in: the server itself checks who is in every call, so nobody can listen in
  unseen), a **status message** (shown under your name), your picture (any picture, any
  size, moving GIFs too; drag and zoom it to choose what shows in the circle) and **Edit
  profile...**: an **About me**, a **banner** picture and a colour for your card, and a
  colour for your name (or two, fading from one to the other). Everyone on that server sees
  them on your card. After 10
  minutes away from the keyboard, mouse, game controllers and your microphone you show as
  Away (never while playing Play Together), and Online again as soon as you're back. With
  Eris open on several devices, you show as Away only when you're away from all of them. An
  **Away** you choose yourself stays until you change it.
- **Others:** click someone in the members list for their card (message, mention); right-click
  them (there, under a room's voice, or a direct message) for the same as a menu.
- **Direct messages:** from someone's card or menu, **Message**.
  Only the two of you can see it, not even the server's owner. It's listed under *Direct
  messages*, and its voice works like a room's, so double-click it to call. Right-click it
  and **Close conversation** to take it off your list (on every PC); it comes back when
  either of you writes in it again.
- **Whisper:** from someone's menu, **Whisper...**: a private message that makes a soft sound
  for them. Private messages to you sound like that, and mentions chime (unless you're
  looking at them; Settings, Sounds turns sounds off).
- **Calls:** from someone's menu or card, **Call**: a private room for the two of you opens
  (it disappears a minute after you've both left its call) and they hear their ringtone,
  with **Accept** or **Decline** (joining the room's call by hand answers it too). Add more people from the room's ⚙. Your ringtone (what you hear when called)
  is in Settings, Sounds: try the built-in ones, or choose a sound file of your own.
- **Emoji:** 😀 beside **Send** opens them all, with search. The ★ tab is the server's own
  emoji: anyone can add a picture (any size, moving GIFs too) and use it as `:name:` in
  messages and as a reaction. Right-click yours to remove it (the owner and admins can
  remove any). Typing **:** and two letters offers the emoji that fit, the server's own
  first. **Your own emoji** (the ♥ tab) go with you to every server: right-click a
  server's emoji and **Keep it**, or **+ Add** a picture; using one on a server that hasn't
  got it adds it there.
- **YouTube links** show as the video's title and channel, with its picture; click ▶ to play it right in the chat. Other
  links show a **preview** (the page's title, a few words and its picture). Your own app
  reads the page, as when you open the link (the site sees your address, never the
  server's host); put a link in `<angle brackets>` for no preview, or switch previews off
  in Settings, Appearance.
- **Polls:** the ballot box beside the message box: a question, 2 to 10 answers, one choice or several.
  Click an answer to vote (again to take it back); hover a bar to see who chose it. Whoever
  made it (or someone who manages messages) can **End poll**. Tick **Hide the results until
  it ends** for a secret vote: until then everyone sees only their own choice and how many
  have voted (the server sends no more), and the results show when it ends.
- **Pins:** right-click a message, **Pin to the room** (the room's owner, those who manage
  messages, and both people in a direct message). 📌 at the top of the room lists them.
- **Search:** 🔍 at the top of a room: words, `from:name`, `before:2026-11-30`,
  `after:...` or `on:...`, in that room or every room you can read. Click a result to go
  to it.
- **Message links:** right-click a message, **Copy message link**; clicking it in Eris goes
  to that message.
- **Room topics:** a line under the room's name, set in the room's settings.
- **Notifications per room:** right-click a room: **Every message**, **Only @mentions**
  (as usual) or **Nothing** (muted: 🔕, no dot, no count).
- Links open in your browser; a server's join link (`eris://...`) offers to add that
  server to your list instead. A dot next to a room means there's something new in it.
- The chat stays at the newest message while you're there, even as pictures and videos
  load; scrolled up to read, **↓ Newest** takes you back down.

## Talking, cameras and sharing your screen

- **Join a room's voice:** click the room, then the green **phone** button at the bottom of
  the rooms list (in a direct message it calls them), or double-click the room. The line
  above the buttons says which room it joins and how many are there. On a phone, the button
  is at the top too. You can read another room's chat while you talk in one; **Switch to**
  appears above the buttons to move your voice there.
- Who's in each room's voice is listed under the room, with their picture; a green ring
  round it shows who's speaking (measured on your PC, so it follows their voice straight
  away).
- The buttons at the bottom of the rooms list are always there: **mute**, **deafen** (hear
  nobody, and mute), **camera**, **share your screen** and the **phone**, which turns red
  and leaves the call while you're in one (point at a button for its name). Faint and
  dashed means not now (press it to hear why); solid, ready; green, on; red, muted or
  leave. You can mute or deafen yourself before joining.
- **Make the rooms or the members list wider or narrower** by dragging its edge beside the
  chat; double-click the edge to put it back. Each PC keeps its own widths.
- **The media area**, above the room's chat while you're in its call (or beside it: the ◨
  button switches; drag the edge to resize), works as Discord's does: everyone in the call
  has a tile with their picture (or their camera, when it's on), ringed green while they
  speak, and every share gets a tile of its own, all the same size. With only pictures
  (nobody on camera, nothing watched) the area is shorter, so the chat keeps its room;
  drag its bottom edge to change either height. A share's tile has **Watch**: you can
  watch several at once. Each new one's settings leave room for the ones you already
  watch: all of them together stay within three quarters of your line. Click a tile to see only it, and click it again
  (or the minimise button) to see everyone; double-click (or the rightmost button) for
  fullscreen, and ⧉ pops it out into a window of its own. Cameras have the same buttons.
  The whole picture always shows, with black bars where its shape differs.
  Your own share has a tile too, as others see it (for a whole screen, press *Show
  preview*: it's off to spare your graphics card), with what encodes it and the settings
  picked. **Right-click a video** for *Media info*: its size, frame rate, bitrate, codec,
  whether the graphics card decodes it, loss and delays, live. **Right-click your own
  share** for its settings (resolution, bitrate, frame rate, each by hand or Automatic),
  the same as Settings, *Your stream*.
- **Messages from Eris** are kept small: passing news is one quiet line in the bottom
  corner that goes by itself (click it to go sooner). Anything you need to answer, or may
  want to come back to (a controller offered to you, a missed call, a driver to install),
  goes to **@Eris**, a conversation of the app's own under *Direct messages*, with a count
  when there's something new. Each server's @Eris has only what came from that server
  (plus the app's own, like a driver to install). Its buttons work there until what they answer is over;
  remove each note with × when you're done. It's kept on your PC only.
- **Sharing your screen:** pick a whole screen or one window. Either goes through Eris's
  streaming helper: encoded on your graphics card (NVIDIA's NVENC, or AMD's or Intel's;
  only a PC without one uses the processor, up to 1080p; once the graphics card has
  worked, Eris never switches to the processor) at full frame rate (60 fps, up to 1440p,
  sharper as the watchers' connections allow; Settings, *Your stream* sets it by hand),
  with your PC's sound (for a window, tick *Share this PC's sound too*), leaving the call's
  voices out so nobody hears themselves. A shared window keeps its own size; resizing it
  restarts its picture for a moment. Others in the call see a tile saying you're sharing,
  and only those who press **Watch** receive it. With many windows open, the list of
  windows scrolls; *Share* and *Cancel* stay in view (Enter shares, Esc cancels).
- **Shares and cameras go peer to peer:** a share goes straight from your PC to each
  person watching, and your camera straight to each person in the call, never through the
  server, which only tells the room who shares what and whose camera is on, and introduces
  the two PCs. Voices go straight between you too. A packet of a share lost on the way is asked for again by the
  watcher's app, so a line that loses a little doesn't freeze the picture (Play Together
  never waits for one: there the next frame repairs it). Each frame leaves spread out at
  the speed your line was measured at, not in one burst, since many home uploads drop the
  end of a burst. When more people watch than your upload carries, they pass it on to each
  other (below). Your camera takes one copy for each person in the call:
  a camera's picture is sharp with one or two people in the call (720p) and gets smaller
  as more join (360p with five to eight, so eight people take about 4 Mbps of your
  upload), set again each time someone joins or leaves. Everyone needs this version of
  Eris: an older app can't turn its camera on in the call, and doesn't see the new
  cameras. Nothing to set up for most homes: your Eris asks your router to let
  watchers in (as a server does), and both PCs ask the server which way their routers
  open. When two PCs can't reach each other, Watch says so (and a camera's tile says
  *Camera can't reach you directly*); there's no other way round. Eris keeps trying
  again by itself while the camera or share is still on (after a few seconds at first,
  then every 30 seconds, for about ten minutes), and when your network changes (a VPN
  switched on or off, Wi-Fi to a cable) it reconnects cameras and shares at once, on both
  sides, with no restart. A VPN that lets nothing in can still stop your own camera and
  share reaching others: see **Your VPN** below.
- **Your VPN** (Settings, Network): Eris tells whether a VPN carries its traffic, and
  which one, and shows how to leave Eris outside it (split tunnelling) while your other
  apps stay inside: that VPN's own steps (NordVPN, ExpressVPN, Proton VPN, Surfshark,
  Private Internet Access, Windscribe, IPVanish, Norton, Hotspot Shield, TunnelBear), or
  one click with Mullvad. Some VPNs can't do it on some systems, and it says so. **Check
  again** shows whether it worked: Eris compares the address it comes out from with your
  home address (learnt while no VPN is on). Outside the VPN, the server and the people you
  connect to straight see your home address, as with no VPN. Switching the VPN on or off
  while Eris runs is fine: it's connected again within seconds.
- **Private mode** (Settings, Voice & video): when two PCs connect directly, each can
  learn the other's internet address (a rough location; it doesn't open your PC). With
  private mode on, your PC makes no direct connections at all, so nobody learns your
  address. You chat as usual, but since calls, cameras and shares all go straight between
  PCs, you can't join calls, send or see cameras, share, watch or play; a controller
  offered to you is declined. Only chat goes to the server.
- **Send my voice** (Settings, Voice & video): **When I speak** sends it only while you're
  louder than the line you set; speak and watch the bar, and put the line just below your
  voice (outside a call, **Test my microphone** shows the bar). **Push to talk** sends it
  only while you hold the key you pick (the mic button shows PTT, lit while you talk).
  **When I speak, with a key to mute** is the opposite: your voice goes out as you speak,
  and the key mutes you (the mic button shows PTM, red while muted, and everyone in the
  call sees you muted, as with the mute button). For either, choose
  *Hold it* or *Press to switch* (press once to talk or mute, again to stop). A key to mute
  set to *Press to switch* is the mute button on a key: it's the same mute, so the key
  unmutes what the button muted and the other way round. The key works
  even in a game (Linux needs an X11 desktop for that; Windows works anywhere), Num Lock
  and the number pad's keys included. If Eris can't watch your key outside its window,
  Settings says so under it: pick another key.
- **How you sound to others** (Settings, Voice & video): *Record 10 seconds and play it back*,
  or *Listen live* (with headphones: from speakers your voice goes back into the
  microphone). You hear your voice as others get it, after noise reduction, your
  sensitivity and evening-out, so you can try settings and hear the difference. It works in
  a call too. The recording stays on your PC and is gone once it has played.
- **Your voice goes out as one channel**, so everyone hears you in both ears, even with a
  microphone or sound card that opens as two (earlier versions could send such a
  microphone to the left ear only).
- **Noise reduction** (Settings, Voice & video) cleans up your microphone before others
  hear it. **Strong** (the default) removes keyboards, fans, traffic and room noise and
  keeps your voice, but also removes music and game sound near your microphone.
  **Standard** only takes out steady hum and uses the least of your PC. **Off** sends your
  microphone as it is: for a good microphone, an instrument, or a noise filter you already
  use (NVIDIA Broadcast, NoiseTorch...).
- **Your loudness is evened out as you speak:** after noise reduction, Eris brings your
  voice to a steady level, adjusting only while you're talking, so the background is never
  turned up in your pauses. The order is: echo cancellation, noise reduction, evening out,
  then *Send my voice* (your sensitivity or key).
- **Passing a share on:** one home's upload can't send a screen to everybody at once. So when
  several people watch, some get it from you and pass it on to the others, person to
  person, never through the server. Whoever plays with a controller always gets it straight
  from you, and while anyone plays you send to nobody else: the player's PC passes it on,
  and those watching pass it on further. It never slows the player down: Eris tries what
  each upload has to spare, uses only that, and stops when it's needed for something else.
  You don't have to do anything. If you watch, your tile says whom you're getting it from
  while it connects, or that you're waiting for someone who can pass it on. Someone drops
  out? You're given another within seconds. Don't want to pass shares on? Turn it off in
  Settings, *Your stream*, *Passing shares on* (it's off by itself on a PC that runs an
  Eris server; the browser version never does).
- **Watching:** press **Watch** on a share's tile (or click the screen icon next to them
  under the room); watch as many as you like at once, each straight from its sharer's PC or passed on by
  someone else watching.
  The speaker on the bar of a stream you watch (point at it) mutes it, just for you, and
  another press brings it back as it was. The percentage beside it sets its volume, from
  silent to 300%, and can even out its quiet and loud parts (off by
  default: it suits talk and videos more than games and music). The sound comes
  with the picture, from PC to PC; your Eris plays it through the same volume, evening-out
  and limiter as voices.
- **Even out voices** (Settings, Voice & video; on by default) brings quiet and loud people
  closer to the same loudness, before each person's own volume.
- Click someone's name under the room to change how loud they are, from silent to 300%
  (just for you; a limiter keeps loud moments from crackling).
- **Moving people:** those allowed to (the **Move members** permission) can drag someone
  in a call onto another room, or right-click them, *Move to...*: they go to that room's
  call, with a note saying who moved them (a share they had going ends). Only the owner
  moves administrators, and nobody is moved into a room they couldn't join themselves.
- **Taking turns** (✋ next to a room's name): a room's owner can make its call take turns
  (its ⚙, *Its call takes turns*). Press **✋ Raise** above the voice buttons to get in
  line; only the first in line can speak (everyone else's Eris keeps
  their microphone closed), and
  **Done** passes the turn on. Those who run the room can always speak, press **Next** to
  pass the turn on, and click someone's ✋ under the room to take them out of the line.
  Leaving the call takes you out of the line.
- **PC sound** (💿 in the voice buttons): a room's owner can let members mix what their PC
  plays (music, a video) into their voice (its ⚙, *Members can play their PC's sound into
  its call*), say for taking turns at DJing. Eris's own sound is left out, so nobody hears
  the call back, and noise reduction and the voice gate don't touch it. It goes with your
  voice: muting, deafening or waiting for your turn stops both. Desktop app only. The
  server's owner can use it in any room.

## What is locked

Your Eris locks what you say with keys that only members' devices have, and theirs opens it.
The server keeps and passes on what it can't read.

- **Locked:** messages in every room and direct messages, polls and reactions, files and their
  names, and how two PCs set up a call. Voice, cameras and shares never go through a server anyway.
- **Who can read:** open rooms, the server's members; a private room, those in it (not the
  administrators, who can only see that it's there and delete it); direct messages, the two of you.
- **Not locked yet:** names, pictures and profiles, room names and topics, and the board game table.
- **What a server always knows:** its members' internet addresses, and who (as a number) wrote
  when, in which room, and how much.
- **Someone new** can read what a room still keeps from before they came. When someone is removed,
  what's written from then on is closed to them.
- **If you lose all your devices,** nobody can bring your messages back, not even the server's
  owner. Keep a recovery file, or sign in on a second device (Settings, Your account). A server
  whose members have all lost their devices can't be opened by anyone: only started over.
- **Warnings:** Eris says so when a server's record of its members was changed, when a message
  isn't from who it says, or when one wasn't locked at all.

Someone who can read something can always pass it on, and a break-in at one member's PC opens
what that member can read. Messages from before a server's update stay as they were until they
run out. The locks haven't been examined by outside experts yet.

## Settings

**⚙** in the panel under the rooms (by your name) opens Settings; with no server open,
**Settings** on the welcome page. That's about you and this Eris. What's about one server is in
**that server's settings**: the small ⚙ by its name at the top, or right-click its icon, a room or
the empty space in the rooms list. Each is a window of its own: move it, size it or put it on another
screen while you go on using Eris. They open again where and how you left them; Esc closes one. (On a
phone, or in a browser that doesn't allow another window, they open over Eris.) Also:
- **Messages from Eris** (someone moved you, a call, a stream starting, something that
  didn't work) appear in the bottom right corner over the window, not across the top: passing
  news goes by itself after a few seconds (or press ×), and questions (a call, someone
  asking to play) stay until you answer.

- **Sizes:** Shift and the mouse wheel over the rooms, the chat or the members list makes
  just that one bigger or smaller. Ctrl with + or - sizes all of Eris, and Ctrl+0 puts
  everything back. The window opens again where and how
  you left it (maximized too).
- **Appearance:** the colour palette on this PC: Classic, Slate (darker), Light, Midnight,
  Forest, Plum, Ember, Nord, Dracula, Solarized (dark and light), Gruvbox, Sakura, Sumi-e,
  Kyoto Night, Noir, Film Noir, Winter Holiday and Halloween, or start from
  one and change any of its colours; and whether links show previews.
- **Side panels:** the two buttons at the top right of a server hide or show the server
  list (left) and the members list (right); Eris remembers your choice.
- **Closing the window** keeps Eris running (a call goes on): open it again from its tray
  icon, or by starting Eris; quit from the tray icon's menu (Settings, About Eris turns
  this off). The tray icon, and the taskbar button on Windows, show a green dot while your
  voice is going out, dim green in a call, red when muted.
- **Videos in their own window:** ⧉ on a camera or a shared screen pops it out, to move and
  size apart from Eris.

- **Voice & video:** your microphone, speakers and camera, how your voice is sent, noise
  reduction, and private mode.
- **Sounds:** your ringtone (five built in, Eris's own among them, or a sound file of
  yours), and a sound for each kind of event (messages and mentions for you, people
  joining or leaving your call, someone sharing or going live, someone starting or
  stopping watching your stream, someone asking to play, being let in to play, muting,
  and the server connection dropping or coming back), each with its own switch and a ▶
  to hear it, one switch for all of them, and their volume.
- **If a server is lost** for more than 15 seconds, Eris plays a sound, and a note from **@Eris**
  says when it went, when it came back and why. Shorter breaks are mended quietly.
- **Network:** whether a VPN carries Eris's traffic, and how to leave Eris outside it.
- **Your stream:** the picture your whole-screen share or Go Live sends: **resolution**,
  **bitrate** and **frame rate**, each set by hand or *Automatic*, and **Automatic** for all
  three. Automatic is worked out once, when the first person starts watching, and then
  held for as long as anyone watches: nothing changes mid-stream. The first time
  you share with someone, Eris tests the line between your two PCs for about a second and
  a half before their picture starts; it remembers the result on your PC, so after that
  the picture comes at once. It uses half of what the line carries. The frame rate is the lower of your screen's refresh and
  theirs. The resolution is the biggest that bitrate keeps clean, up to their screen, and
  up to 1080p when either PC encodes or decodes on the processor. Your share card shows
  the result. Changes by hand work straight away, even while you stream, and each one
  goes into the stream's diagnostics with how the picture arrived, so test sessions can
  compare settings.
- **About Eris:** your version and updates, and **diagnostics**: Eris sends the owner of each
  server what helps them fix problems there, and nobody else: the app's errors and, once
  you're in a call there, its log during it, how calls and shares connect, Play Together sessions' logs, your
  graphics card and driver, your kind of router and whether a VPN is on. Never your
  messages, internet address or VPN's name. Kept for 3 days. You can turn it off there.

**A server's settings** show only what you may see or do there:
- **The server:** (its owner, from any PC) its status, name, icon, modules, log, *Check for
  updates*, *Restart* and *Stop*, its **Storage** (how long messages and files are kept,
  the largest file, files in total), **Members long gone** and its **Daily check** (below).
- **On this PC:** for a server hosted on the PC you're at (see below).
- **Joining and invites:** public or private, its link, permanent invites, and the invites that work now.
- **Roles:** (for those who manage roles) what members may do.
- **Bans:** (for those who can ban) who's banned, to lift a ban.
- **Chips:** your wallet for the table.

## Eris in your browser

Eris also runs in a browser, with nothing to install: **[app.erischat.net](https://app.erischat.net)**
(or *Use it in your browser* on [erischat.net](https://erischat.net)). Type the server's
name (for example `ft.erischat.net`; a join link works too) and yours, and you're in. A link
like `https://app.erischat.net/?server=ft.erischat.net` goes straight to joining that server
(with what the link has after `#`, which your browser never sends to anyone). You chat, send files,
talk, turn your camera on, watch shares and share your own screen, as in the app. Play
Together, Go Live, hosting a server, and a push-to-talk key that works outside the tab need
the Eris app. Already use the app? Make a sign-in link there first (Settings, *Your
account*) and open it in the browser: you're the same account, with everything. The browser
keeps your account; clearing the site's data signs it out (link it again, or use your
recovery file). The server must have its browser access turned on
(below).

## Your account, on every device

You're one account on every device and in the browser: the same name, history and rooms
everywhere, and you can be online on several at once. Your account is a key that Eris
keeps on your device (nobody else holds it, and there's no Eris account service).

- **Another device, or a browser:** Settings, **Your account**, *Make a sign-in link*. Open
  the link (or scan its QR code with a phone) on the other device: it signs in as you on
  all your servers. A link works once and for 10 minutes, and whoever opens it becomes
  you, so open it yourself and never send it to anyone. It works both ways: from the app
  to a browser, or from a browser to the app (paste it under *Use a link from another
  device*). Your other devices are told when a new one signs in.
- **Recovery file:** *Save a recovery file* keeps your account's key in a file. If you lose
  every device, *Restore* brings your account back. Anyone with the file can be you.
- **Replace my key:** if a link or file may have got out. Every other device is signed out
  until you link it again.

## Hosting your own server

The server comes with the app, on Linux and Windows.

1. Press **+** at the top left, **host a server on this PC**, and press **Start server**. The server opens
   in its own small terminal window, which shows who's online and stays open as long as it
   runs. It keeps running when you close Eris; close its window (or press *Stop server*) to
   stop it. If it's stopped, its settings (**On this PC**) say so and offer **Start server**.
2. Copy the **join link** there and give it to your friends. The first time, press
   **Join it** yourself: the **owner code** is filled in, and whoever joins with it first
   becomes the owner.
3. Your friends need to reach your PC. Eris tries, by itself, every way there is, and the
   **Friends getting in** list on the server's page shows each with ✓ or ✗ and what to do:
   - **Your router:** the server asks it to let friends in (UPnP, PCP or NAT-PMP, which
     most home routers have on), and puts your internet address in the join link.
   - **IPv6:** if your provider gives you IPv6 (most that share one IPv4 address among
     many homes do), the server asks the router's IPv6 firewall to let friends in, and
     friends who have IPv6 too get in with no port forwarding at all.
   - **The introducer:** the server keeps in touch with Eris's introducer, so friends who
     can't reach it straight are introduced and then connect **straight to your PC**,
     whatever the routers on either side (most home routers allow it). The introducer
     only introduces: it never carries your chat, and the server's certificate is checked
     end to end. Calls, cameras and screen shares then connect straight between the
     members' PCs, as everywhere. To do without it, turn it off in Settings, Network, then
     start the server again.
   - **By hand,** if none of those work: forward **TCP 7300** (and **UDP 7300**, which
     helps calls, cameras, shares and Play Together find the way straight between PCs)
     on your router to your PC, or put it in your router's DMZ.
   On Windows, the first time, Windows asks whether to let the server use the network:
   allow it, for private and public networks.
   **Address** on the same page sets what the join link points to: leave it empty for your
   internet address, or give a dynamic DNS name (like `myname.ddns.net`) that keeps working
   when your address changes.
4. **Turn your VPN off while you host.** A VPN blocks the connections your friends make to
   your PC, so with it on nobody can join your server or your Play Together stream.
   (Joining other people's servers, talking and watching work with a VPN on.) The Host
   page warns you when this PC's internet goes through a VPN.

**Public or private** (the server's settings, **Joining and invites**): on a *public* server anyone with its
link can join. On a *private* one people join only by an invite that someone there made for
them. The page has two links: one for the app, and one that opens straight in a browser. You
choose when you set your server up, and administrators can switch at any time:
- **Going private,** the public link stops working, and so do invites made by anyone who isn't an
  administrator; only administrators invite until you give a role the permission again. Everyone who's in stays, so look through
  the members. What was written while it was public may have been read by others already.
- **Going public,** newcomers can't read what was written while it was private.

**Invites** are links for one person or more. **Temporary** ones end by themselves and are made by a
right-click (*Invite someone...*, above) by those with the permission *Make temporary invites*; each role has its own
limits for how long they may last and for how many people. On a new public server everyone may invite
one person for a day. **Permanent** ones are made in the server's settings, Joining and invites, by those with
*Make permanent invites*, and go on until someone takes them back. That page also lists the
invites that work now (an administrator sees all, others their own), to take one back. Someone who leaves
or is removed takes their invites with them.

**Voice goes straight between the members' PCs** in every call: the server carries none of
it. Each person uploads a copy of their voice for each listener (about 35 kbit/s each
while talking). If two people's PCs can't connect, the call shows "can't hear each other"
on that person: if either uses a VPN, leave Eris outside it (Settings, **Network**); if
not, one of the networks is too strict for Eris (some workplaces, schools and mobile
networks). Private mode means no voice on such a server (it makes no direct
connections). A server never carries anyone's calls.

**Usage:** the server's page shows what it used today, in the last 7 and 30 days:
messages, files sent and fetched, time in calls, and the most people online at once.

**Roles** (the server's settings, **Roles**), as on Discord: what members may do. Every member has the
**everyone** role (sending messages, files, reactions, making rooms, joining calls,
speaking, cameras and sharing, to start with; inviting too on a public server); make more roles with a name, a colour and
permissions (managing messages, rooms, tables and emoji, removing, banning, managing roles,
mentioning @everyone, making invites, and **Administrator**, which is everything but reading
private rooms they aren't in), and give them from
someone's menu or card (**Roles...**). A member's name takes their highest role's colour
(unless they chose their own), and a role can have an **icon** (an emoji shown beside its
members' names). Changing permissions reaches people already in a call straight away: without
*Speak* they only listen, a camera or share they may not have ends, and without *Join calls*
they're out of it; Eris says why, and greys the buttons.
Nobody gives or takes a permission or a role that allows more than they may do themselves, and
Administrator is the owner's to give. Who may remove, ban or invite people is decided by
administrators only. **Move members** lets someone drag people from one room's call to another's.

**Per-room permissions**, as Discord's channel permissions: a room's ⚙, *Permissions in
this room*, changes what everyone, or a role, may do in that room only: ✓ allows, ✕
denies, / leaves it as the server has it. A role's ✓ wins over another role's ✕, and
both over everyone's. Take away *See the room* to hide it (from everyone but a role, say);
others are seeing, messages, files, reactions, @everyone, managing messages and the table,
and the call (joining, speaking, camera, sharing, moving people). The room's owner and
those who manage rooms set them, and can't allow what they can't do themselves (what somebody else allowed there may stay);
Administrators can do everything in it, but don't get into a private room by that. Hiding a room
is done by the server, never from whoever made it; for one nobody else can read at all, make it private. Changes reach
people in the room's call at once. Moving someone needs *Move members* in both rooms.

**Members:** as owner, click someone in the members list to **Make admin** (or back to
member; an admin is the same as an Administrator role). Those allowed can **Remove** someone
(they can join again with the link, as a new member) or **Ban** them (they can't join again
from their internet address); only the owner removes administrators. Administrators can
**change someone's picture** from their card. The server's settings, **Bans**, show who's banned, to
lift a ban.

**Another owner:** as owner, click someone in the members list, **Make owner**. The server is
theirs from then on, and you become an administrator; only they can give it back. (A server on
your PC goes on running there.)

**Members long gone** (the server's settings, *The server*; off to begin with): Eris can let go of members
nobody has seen for as long as you choose, 90 days to 2 years. It happens by itself whenever an administrator's Eris is
online; the page names them a week before, and how much space it frees. Their profile, roles, chips and the
files they sent in chat go; what they wrote stays, and so does what's in rooms' **Files**. They can
join again. The owner and administrators never go. Days are counted from the update to 0.26.

As owner, the server's settings also rename the server and set its **icon**, which
everyone sees in their server list. The **+** next to *Rooms* adds a room; the gear beside a room changes
it or makes it private, makes its call take turns, or changes its permissions.

**Rooms (everyone):** anyone can add a room with **+**; it's theirs (its ⚙ changes it and
who's allowed in), and rooms members make disappear a minute after everyone has left its
call (those who manage rooms choose that per room, for a game night or a call). Who's in a private room, and its password, is
only for its maker to say; when they've left the server, for whoever has been in it longest. Taken out of one, you're out of
its call too. At least one room stays open to everybody. Private rooms are listed under
*Private*, and a members-list room is only shown to the people on its list, with who's
allowed in listed under it (grey while they're not in the call).

**Updates:** the server checks for a new version every hour, but only says one is out:
it never restarts by itself while people are talking. *Check for updates* installs it
when you choose and updates the app too; members' apps then update themselves (with
nothing to press) and reconnect. After an update, and when you press *Restart*,
the server really starts again, fresh, in the same window.

**The daily check:** once a day the server checks that its name (in the join link) still
leads to it, its disk space, updates and backups. Pick a room for its reports in
the server's settings, Daily check: it posts there, as "Eris server", when something
goes wrong and again when it's fixed, and nothing while all is well. *Check now* runs it
straight away. If the name is a free No-IP one, No-IP deletes it unless you confirm it
every 30 days: mark the day you did (*I confirmed it today*), and the server posts a
reminder each day from day 23 until you confirm it again.

**On a rented server (a VPS):** `tools/vps-setup.sh NAME` in this repository sets one up
(Ubuntu or Debian, run once as root): a service that starts by itself, its own user, a
firewall open only for Eris, automatic security updates, a nightly backup of the database,
and **limits** in `/etc/eris/limits.json` (25 GB of files, 250 MB each, by default) that
the settings in the app can't go above, so the disk never fills. Any server takes such a
file with `-limits FILE`.

**Files in outside storage** (optional): a server started with `-files-r2 FILE` keeps new
files in Cloudflare R2 (or another S3-compatible storage) instead of on its own disk.
Members' apps send and fetch them straight there through short-lived links the server
signs, so files never use the server's own traffic. Each file is locked by the app with a key
only members have: neither the storage nor the server can read it. FILE
holds the storage's details, one `key = value` per line: `endpoint` (for R2,
`https://ACCOUNT.r2.cloudflarestorage.com`), `files_bucket`, `access_key_id` and
`secret_access_key` (a key limited to the buckets), and optionally `backups_bucket`. With a
backups bucket the server also sends a copy of its database there each night, encrypted
with its own backup key (`backup.key` in its data folder: keep a copy somewhere else;
`eris-server -open-backup NAME.db.enc -backup-key backup.key` opens one). The buckets should
be private, with a CORS rule allowing GET, PUT and HEAD from any origin (the links are the
lock), and the backups bucket should delete copies after 30 days. Files sent before stay on
the server's disk until they expire.

**A new address:** when you give the server an address (*Address*, or `-public`), members'
apps that joined by another one (an old name, an IP) move to it by themselves, as soon as
it leads to your server. They check it's the same server first.

**Browser access** (members using Eris in a browser): a server with a name of its own (a
domain whose address points at it) answers browsers with `-web NAME` (for example
`-web ft.example.net`). It then also answers on port 443 for that name, with a certificate
from Let's Encrypt that it gets and renews by itself (so turning it on accepts Let's
Encrypt's terms), and TCP 443 must reach it. It serves no web pages: the web client comes
from app.erischat.net. Desktop apps go on using the usual port.

**Its files** live in `~/.config/Eris-server` on Linux: `host.json` holds the data
folder, the port and the address in the join link; `server-data/settings.json` holds the
server's name, an optional password, and how long messages and files are kept (30 days by
default), the largest file allowed (100 MB) and the total space for files (10 GB); you can
change those from the app too (the server's settings, Storage). Its
logs (its own and members' diagnostics) are in `server-data/logs`, kept for 3
days.

## Files: folders that stay

A room can keep files in folders, for as long as you want them: maps for a game, photos,
documents. It's a module: the server's owner puts it on in the server's settings,
**Modules**; then a room's owner (or anyone who manages files) gives the room its **Files** tab,
in its ⚙ or by right-clicking the room. A room that disappears when everyone has left can't
have one.

- **Adding:** press **Add files**, or drop files onto the list. **New folder** makes a folder.
  You see how far along each file is.
- **Opening:** click a folder to go in, a picture, sound or video to see or hear it, and
  anything else to save it to your PC. The way back up is at the top.
- **Changing:** right-click something (or **⋯**): *Rename*, *Move* (then go to the folder and
  press *Put it here*; or drag it onto a folder), *Delete*. You can change what you added;
  those who manage files, everything. What's deleted can't be brought back.
- **Who a folder is for** (right-click it, for those who manage files): only some roles see it,
  or only some add to it. A folder in it follows it unless it says otherwise.
- **They stay** until someone deletes them, whatever the server's settings say about how
  long chat files are kept. They count against the same storage as chat files. If a new file
  only fits when the oldest chat files go, Eris asks first; if it doesn't fit beside the files
  that stay, it says so before sending anything. A file sent in a chat is refused in the same
  way when the files that stay leave no room for it.
- **Deleting a room deletes the files it keeps too:** Eris first shows you all of them, and only goes on when you say
  so. (For a private room you aren't in, it says how many there are and how big, not which.) The Files tab itself can
  only be taken away once it's empty.
- Two permissions (the server's settings, Roles, and each room's own): *Add to Files* (everyone has it when
  the module is first put on) and *Manage Files*.

## The table: board games, cards and tiles

The table is a **module**: something a server can have besides chat, voice and video. A new
server has none; its owner puts them on in the server's settings, **Modules** (a server
from before there was a choice has the table). One that's off isn't seen anywhere, and what
rooms had in it is kept.

A room can then have a table for board, card and tile games. Its owner (or anyone who manages
tables) switches it on: tick *It has a table* when adding the room or in its ⚙, or
right-click the room, **Add a table** (and **Remove the table**, which takes it away with
everything on it). Then the room has two
tabs, **Chat** and **Table** (a room with only chat has none). The message box stays below the
table, to talk while playing; a dot on *Chat* says there are new messages; a call goes on
whichever tab you're on. At the right of the tabs:
- **⛶** fills the screen with the table and nothing else of Eris. A new message shows for a
  moment, someone who speaks with their camera on comes up while they do, and **Enter**
  writes to the room. **Esc** leaves it.
- **⧉** opens the table in a window of its own, as big as you like (closing that window brings
  it back).

Rooms have no table until one is added. Everyone in the room can play on it, and it's kept,
so a game can carry on another night. The table doesn't enforce any game's rules: you play
by the rules, as at a real table.

- **Setting out a game:** **+ Add** (or right-click the table), *Set out a game...*:
  - **Classics:** Go (9, 13 or 19 lines), Reversi, Backgammon, Nine and Twelve Men's
    Morris, Mancala.
  - **Race games:** Chinese Checkers (2, or up to 6), Ludo, Snakes and Ladders.
  - **The chess family:** Chess, Shogi, Xiangqi, and the Viking games Hnefatafl and Tablut.
  - **Quick games:** Four in a Row, Gomoku, Tic-tac-toe, Checkers, and International,
    Russian, Italian and Turkish draughts.
  - **Cards and tiles:** a deck (with or without jokers; pick its back's colour), Poker,
    the Euchre, 32-card, Pinochle and Canasta decks, Dominoes (double six or nine),
    Mahjong, and the piecepack (a public-domain set for 100+ games).
- **Rules:** **📖 Rules** shows the rules of the games on the table (written for Eris:
  short for simple games, fuller where a game needs it). For card games, the deck's menu
  and the Rules panel link to pagat.com, with the rules of hundreds of card games.
- **Seats and turns:** a game suggests a number of seats; sit in any free one (**Sit
  here**, or **+** for another seat), and the table turns so your seat is at the bottom.
  Turns go round the seats: **End my turn** passes it on (it glows once you've moved), a
  sound tells you when it's your turn, and others can **Nudge** you. **Turns: free / strict**
  at the top: strict means only the player whose turn it is moves things. Whoever runs the
  table can take a seat away (**×** on it).
- **Boards and pieces:** boards come locked in place (drag on them to look around;
  right-click one to unlock and move it, or for the table's own menu). Pieces dropped on a
  board land on its squares or points. Pieces come out of **bags**: drag one out of the
  bag, or double-click it; drop pieces on a bag to put them back. Reversi's discs flip
  (double-click or F). Mancala's pits count their seeds. Right-click a piece to crown or
  mark it.
- **Counters, scores, a clock:** *+ Add* has a counter (double-click: +1; right-click for
  more), a score sheet for the people sitting at the table, and a chess clock (minutes
  each; it follows the turns, or double-click it to pass).
- **Chips (play money):** *+ Add*, *Chips...*: the table's own chips (a starting stack for
  everyone, gone with the table; whether players may go back to it is the table's choice),
  or everyone's server-wide **wallet**. Bet, put the bets in the pot, pay the pot to the
  winner, give chips. Chips are never bought and never cashed out. Wallets: the server's settings,
  **Chips**, show yours; the server's owner chooses how they refill (a daily top-up, a
  refill when empty, asking an admin, or resetting your own).
- **Undo and redo:** **Undo** and **Redo** at the top (Ctrl+Z, Ctrl+Y), whoever made the
  move; everyone sees who undid what. The last 30 moves are kept, even when the server
  restarts.
- **Game packs:** games made by players: pictures, rules, the author and licence.
  - *Set out a game...* lists the server's games (anyone may add one, unless the owner took
    *Add game packs* away from a role) and your own (kept in your app, for any server).
  - *Load a game pack from a file* sets out a `.eris-game.json`; one sent in chat has
    **Set out on the table** and **Add to my games**.
  - *Save the table as a game pack...* (the room's owner, and those who manage tables): its
    name, who made it, its licence and rules, then save it as a file, keep it in your games,
    or add it to the server's. Everything on the table goes in, with its pictures (not
    anyone's hand).
- **Moving things:** drag them; drag the table itself to look around, and use the wheel to
  zoom. Shift-click to pick several.
- **Cards and tiles:** double-click to turn one over. Double-click a deck (the Mahjong wall,
  the dominoes boneyard) to draw into your hand; right-click it to draw onto the table,
  deal, shuffle, gather everything back, put another deck into it, or sort mixed decks out
  by their backs. Drag a card onto a deck to put it on top, or onto your hand to take it.
- **Your hand** (your rack) is along the bottom: only you see those cards and tiles (the
  server never sends them to anyone else, and shuffles and dice are rolled by the server, so
  they're fair); others see how many you hold. Drag one from your hand onto the table to play
  it (hold Shift to play it face down).
- **Hidden cards** (for Werewolf-style games): right-click a face-down card and **Look at
  it**: only you see its face, for a few seconds, and the others see that you looked.
  Select two things and **Swap these two**: they trade places, face-down cards staying face
  down. **Be the moderator** (right-click the table) to run a game without playing: you see
  every face-down card (dimmed: still face down for everyone else) and everyone's hand.
  Whoever runs the table can also pick or stop a moderator. If it's someone's turn,
  **Nudge** now really reaches them.
- **Dice:** double-click (or R) to roll: the die tumbles and lands on its number; roll
  several at once for their total.
- **Keys:** F turn over or flip, R roll, Q and E turn (by the **Turn by** steps), Delete,
  WASD look around, + and - zoom, C (or **Centre**) to see everything, Ctrl+Z undo, Ctrl+Y
  redo.
- **Resetting the table** (right-click it) clears everything for everyone; **Remove the
  table** takes it out of the room. The room's owner and those who manage tables can do both.
- You see everyone's pointer moving on the table.

## Playing together

In a call, share your whole screen (the share button; a whole screen is encoded on your
graphics card at full frame rate, with its sound). Then **right-click someone in the call**
(under the room, in the members list, or their tile) and choose **Share controller**: they
get the offer in **@Eris** and accept or decline it. While anyone has your controller (or
an offer is waiting), **🎮** shows next to the share button: press it to take every
controller back; the share goes on. Right-click a player, **Take your controller back**,
for just theirs. Stopping the share, or leaving the call, stops it all. (A shared window
can't take controllers: share the whole screen.)

- **Your game** goes peer to peer to everyone who presses **Watch** on its tile, as any
  share, with its settings worked out once when the first person watches and then held
  (see *Your stream*). *Stop sharing* on its tile stops it.
- **Players:** once a player accepts your controller, your game fills their Eris window, with
  no waiting to smooth the picture out (*Full screen*, or a double-click), and their
  controller works in your game. Players must be in your call. The bar at the top (move
  the mouse to see it) shows the picture's size, frame rate, bitrate and **your input back
  in about N ms**: how long your controller takes to show its result on your screen (there
  and back, your host's next frame and its encoding, and the picture's wait and decoding
  here; the game's own reaction and your screen's come on top; point at it for the parts).
  **Stop playing** ends it.
- **Players' controllers** go straight to your PC on the same connection as the picture
  (peer to peer), each change sent three times in a row so a lost packet costs nothing.
  Up to 3 players at once (players 2 to 4; you're player 1), each with their own
  controller. **Take your controller back** (right-click them, or 🎮 for everyone) unplugs
  a player's controller; you can offer it again.
- **How quick your controller is on the host:** Media info on the game you play shows how
  long the host's Eris takes from your input arriving to the game's controller having it
  (it's a fraction of a millisecond; each session's diagnostics keep it too).
- Every session's figures go to the server's diagnostics when it ends, with the encoder
  used and how the two PCs connected.
- **On Windows:** games only see a controller through a driver, so Eris comes with one
  (ViGEmBus, which makes players' controllers look like Xbox controllers to games). The
  first time you share your controller, Eris installs it, and Windows asks for your
  permission once; nothing to download. If it couldn't, **@Eris** has a button to try
  again. Windows asks once to let Play Together use the network.
- **Sound:** players and spectators hear your game and everything else your PC plays,
  except Eris itself: the call's voices are left out, so nobody hears themselves (on
  Windows this needs Windows 10 version 2004 or later, or Windows 11).
- **Controllers:** a player's controller is read by Eris itself (on Windows: Xbox,
  PlayStation, Switch and most other controllers, such as GameSir pads in any of their
  modes; on Linux: most controllers), whichever
  they used last if several are plugged in.

---

## For developers

| Folder | What's there |
|---|---|
| `app/` | The Electron app (Svelte). See [app/README.md](app/README.md). |
| `server/` | eris-server, in Go. See [server/README.md](server/README.md). |
| `helper/` | The streaming helper (capture, encoding, the player, controllers), in Go. See [helper/README.md](helper/README.md) for the measurements. |
| `tools/` | `release.sh` builds and publishes a release candidate (`X.Y.Z-rc.N`, as Eris Test) or promotes one (`X.Y.Z`); `test-server.sh` brings the test server up or down (DESIGN.md 16.37). |

[DESIGN.md](DESIGN.md) is the design, and the order things are built in.

- **Tests:** `go test ./...` in `server/` and `helper/`; the release tests (tools/release.sh)
  run servers and apps end to end on one PC (calls, shares, keys, restarts); `ERIS_R2=FILE
  app/test-files.sh` sends files through real outside storage and back;
  `app/test-share-loss.sh` shares a screen over a simulated lossy line, with and without
  re-sends (`PACE=1`: over an upload that drops bursts, with and without pacing);
  `app/test-calls.sh`
  tests calling, ringing and the call's room vanishing; `node app/test-names.mjs` finds
  names the app uses that no longer exist.

## License, privacy and code signing

Eris is free software: you can redistribute it and/or change it under the terms of the
[GNU Affero General Public License](LICENSE), version 3 or (at your option) any later
version. Anyone who runs a changed Eris as a service for others must offer them its source
code.

- [Privacy](PRIVACY.md): what the app sends, and where.
- [Code signing policy](CODE_SIGNING_POLICY.md): how Windows releases are built and signed.
