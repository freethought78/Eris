# Eris: what we once decided, and why we changed our minds

**The past.** Nothing here holds any more, and nothing here justifies code. It's kept so that we don't make the same mistake twice, or bring something back without knowing why it went.
What holds today is in [DECISIONS.md](DECISIONS.md); what's to come in [PLANNED.md](PLANNED.md). Numbers are sections of DESIGN.md.

**Look here before proposing something.** Whenever a decision is replaced or dropped, it's added here with the reason, the same day. "Not written down" means just that: the reason wasn't recorded, and isn't guessed at.

## Calls and streaming

| What it was | Until | What holds now | Why |
|---|---|---|---|
| Servers carry calls, through LiveKit | 12-01 (shares, cameras), 12-06 (voices) | Straight between members' PCs, no relay ever (16.1, 16.25) | Nothing should send pictures through a server the owner pays for; no overhead on servers. |
| Calls straight in small groups, LiveKit on the server for the rest ("Option B") | 12-06, the same day | Straight only ("Option C", 16.25) | The first build kept everyone connected to the relay as a standby, against the owner's own rule, and saved only traffic. |
| A switch back to calls through the server | 12-09 | Gone (16.34) | No server ever relays sound or pictures. Taking it out also made the helper much smaller. |
| LiveKit on members' PCs, for passing calls on | 12-25 | Eris's own helper does it (16.27) | It works without; LiveKit is out of Eris altogether. |
| Playing straight, with the call's copy to fall back on | 12-01, the same day | Everything straight, no fallback (15.6) | No overhead for servers; one way of doing it. |
| Stream settings adjusted while streaming | 12-01 | Worked out once, then held (15.7) | The owner: "we don't want to be jumping around". |
| The line tested for each first watcher | 12-20 | Once for each pair, then remembered (16.50) | Shares are to start at once. |
| PC sound as a track of its own | never built | Mixed into the microphone (16.18) | Fewer parts, nothing new for the server. |
| Chromium's automatic gain | 12-01 | Our own voice leveller (16.17) | It kept adjusting in the pauses. |
| Taking turns in a call held by the server as well as the apps (11-29) | 12-09 | By the apps alone (ROOM-6) | Voices no longer go through the server, so it can't stop one. |
| Go Live outside a call; the controller button always there | 11-30 | Only in a call, while sharing the whole screen | Not written down. |
| A keyframe every second or two on AMD and Intel cards | 12-25 | Only when asked for (16.68) | The picture pulsed. |
| *Tried for relays:* taking frames out of the app (Chromium's encoded transform); a second, smaller version made by a relay | 12-23 | The helper passes it on as it is (16.27) | The first cost a player 2.5 ms a frame; the second would mean encoding on the processor. |

## Messages, accounts and privacy

| What it was | Until | What holds now | Why |
|---|---|---|---|
| The first Eris: anonymous, nothing stored, in the browser, straight between people | November | An app and servers that keep history (section 1) | It became a replacement for Discord. Much of it came back another way: only members can read (16.63), a web client (16.35). |
| "The host can read what's stored on their server" | 12-24 | Only members can read a community (16.63) | A chat that's really secure is what Eris began as (the owner). |
| Messages between servers straight from PC to PC, through the introducer | 12-20 | Home servers, like email (16.26) | It needed both people online at once, couldn't work in a browser, and left a person's devices out of step. |
| Nobody can bring messages back for someone who loses every device | 12-28 | They can themselves, with their password (PLANNED.md) | A member couldn't get back into their account. Everybody knows a name and password. |
| The one-time link as *the* way to another device | 12-28 | An extra, beside name and password (PLANNED.md; still the only way today) | "Weird link sharing" isn't what people expect (the owner). |
| Diagnostics tapered off to nearly nothing | 12-23, the same day | Taken out altogether in the end (PLANNED.md) | The finished Eris is private to its user: the principle, not the size. |
| Being idle saved as the member's status | 12-19 | Told by each open Eris, never stored (16.48) | The owner stayed on Away for good. |
| Whoever manages roles may give any role but Administrator, and let people remove, ban or invite | 12-29 | Only a role within what they may do; removing, banning and inviting are administrators' to give | The first broke "nobody gives what they don't have"; the second never worked on locked servers, where only an administrator's signature counts. |

## The app and its modules

| What it was | Until | What holds now | Why |
|---|---|---|---|
| The Arcade (emulators), released in 0.8.0 | 11-30 | Gone (13); "might revisit" | It didn't land: a window without controls, a close button that didn't respond. |
| Settings covering all of Eris; then a panel inside it (Claude's idea) | 12-24 | A real window of its own (16.57) | Claustrophobic: nothing behind it could be seen or used. |
| One settings window | 12-24 | Two kinds: yours, and a server's (16.65) | Too cluttered: it mixed what's about you with what's about a server. |
| Join voice beside Send | 12-19 | With the voice buttons, always there (16.44) | The buttons are to be in the same places always. |
| Shift+wheel sizes the whole app | 12-19 | Each panel by itself (16.46) | The owner, from trying the candidate. |
| OBS as the first module | 12-23 | The table was; OBS is being explored (16.53) | It isn't a room's tab: it's for whoever streams, and needs a longer talk. |
| Modules written by us | 12-24 | Existing open-source software first (16.58) | Don't reinvent the wheel; what we made isn't sacred (the owner). |
| "Take out" in Files | 12-25 | "Delete" (16.65) | The owner asked for it; the reason isn't written down. |
| The host's PC fetches link previews | 12-01 | Each app fetches its own (15.3) | It isn't the host's job (the owner). |
| Everybody who manages rooms sees private ones, deletes them, and says who's in those they're in | 12-29 | Administrators see and delete them; only a room's maker says who's in it (ROOM-4, ROOM-9) | The first went against what was decided on 12-24; the second only half worked, as a room's record takes it from nobody else. |

## Servers, updates and publishing

| What it was | Until | What holds now | Why |
|---|---|---|---|
| Servers update by themselves every hour | 12-06 | Only when the owner says | A restart could cut people off in the middle of talking. |
| Older apps may still connect | 12-01 | Updating is compulsory (16.14) | The owner: everyone always on the newest. |
| A room that keeps files can't be deleted until they're gone (12-23) | 12-28 | It can, with them, once whoever deletes it has seen which they are and agreed (FILE-3) | Some rooms couldn't be deleted by anybody, and administrators are to be able to delete private rooms. |
| ft.zapto.org as the server's name | 12-07 | ft.erischat.net | A free name goes unless it's confirmed by hand every 30 days. **Lesson:** it went before everybody's Eris had followed, and a member was stranded (16.70). |
| The web client served by the Eris server | 12-14, the same day | On Cloudflare Pages (16.35) | It put load on the server, against what was already decided. |
| The browser client that ran on the member's own PC | 12-09 | The web client, built anew (16.35) | Nothing in Eris may depend on someone else's permission; certificates of its own made the gateway needless (16.32). |
| Full installers and everything else uploaded with each release | 12-15 | Only what changed (16.38) | "We don't want to re-upload every time there's an update." |
| Our own copies of FFmpeg and other programs | 12-15 | From their makers, checked (16.39) | The makers publish them already (the owner asked why we did). |
| Releases that hold installers are never deleted | 12-28 | Old installers come down once new ones are out | Nobody should be able to start from an old build. |
| A local development server and app | 12-15 | Two tracks, Eris and Eris Test (16.37) | Replaced by candidates. |
| Groups test a candidate before it's released | 12-23 | Their first real test is in production | There aren't enough testers. |
| Publishing small fixes by themselves | 12-25 | With the live server's update, once there's enough | 0.25.1 reached nobody: apps move when their server does. |
| Paid code signing | never | Free, through SignPath, once its conditions are met (16.32) | The owner chose the free road. |

## How we work

| What it was | Until | What holds now | Why |
|---|---|---|---|
| Decisions spread over DESIGN.md, Dev Notes and conversations | 12-15, 12-28 | Two documents that count, and this one | Agreed things slipped out of sight (the public server list), and code was justified from all over the place. |
| The open requests as a section of DESIGN.md (16.64) | 12-28 | PLANNED.md | What isn't built was mixed in with what is. |
| Three traces: Matrix, Orphans, Runway | 12-28 | Two: a Matrix that works both ways, then the Runway (16.69) | The first two read the same code; doing them apart paid for it twice. |
| *A mistake of Claude's:* "Orphans" taken for a search for unused code | 12-25 | Working code has to be justified by a decision | Whether code runs says nothing about whether it's wanted. |

## Turned down, or looked at and left

- **A relay on any server** (12-06): no server ever carries calls, not even as a fallback.
- **Importing Discord history** (12-24): the names belong to no Eris account, and it makes one more hoard worth stealing (16.62).
- **Help with dynamic DNS** (12-28): people who host manage their own address. There are join links, and the public server list is to come.
- **Every Eris asking once a day whether there's a new version** (Claude's suggestion, 12-28): members' apps update well as they do, through the servers they join.
- **Eris refusing to open servers more than 30 days behind** (Claude's suggestion, 12-28): it takes something away from people, where a server can be brought up to date instead.
- **Fixes for one VPN only** (11-28): general solutions, for every VPN.
- **Accounts held by Apple, Google or 1Password (passkeys)** (12-14): they don't work well in the desktop app or on Linux, and are bound to website addresses (16.36).
- **MLS for locking messages** (12-24): it hides old messages from newcomers and new devices by design, so it would have to be worked around (16.63).
- **Taking a whole existing system for messages between servers** (12-28: Matrix, Delta Chat, SimpleX): they keep everything on servers, or bring a second kind of server and account (16.70).
- **OPAQUE for passwords** (12-28): it doesn't stop whoever has the server's disk from trying passwords either (16.70).
- **One password that opens every server** (Claude's suggestion, 12-28): the owner had already said each server has its own.
