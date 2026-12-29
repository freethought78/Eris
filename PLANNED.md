# Eris: what's decided or wished for, and not built yet

**The future.** Everything asked for that isn't in Eris yet, complete, in one place. With [DECISIONS.md](DECISIONS.md) (the present) it's the only place a decision counts;
[PAST.md](PAST.md) has what no longer holds.

- **Whoever asks what's left gets it from here,** and is told if anything is left out of the answer.
- **Anything newly asked for goes in the day it's asked for.** Once it's built it moves to DECISIONS.md; dropped or changed, the old one goes to PAST.md with the reason.
  Anything here that turns out to be built already belongs in DECISIONS.md.
- **Levels** say how sure the owner is, not how soon it comes; only the owner changes one. *Committed*: new work can't block it. *Planned*: agreed in outline, clashes are
  reported. *Exploring*: noted. *Idea*: listed. *Upkeep*: repairs and chores, no level. (Graded and confirmed by the owner on 2026-12-25; what came on 12-28 was marked committed by Claude, from how clearly the owner said it.)
- Numbers like 16.70 are sections of DESIGN.md, which has the how.

## What comes first

The Matrix, working both ways, until it's clean; then the Runway; then new features (the owner, 2026-12-28). After that, home servers, devices in step and passwords (16.70). Also ready
to choose from: locking names and pictures, the public server list, the whiteboard. Infrastructure goes before the rest (2026-12-07). Games like Werewolf later, phone apps much later.

## Committed

### Home servers: friends, and messages between servers (testers; the owner 12-07, 12-20, 12-28; 16.26, 16.70)
- **Messages between people on different servers go through home servers, like email.** Each person picks their own; servers' owners choose whether theirs can be one.
- **What waits there goes to the person as soon as they're there, and leaves the server.** Nothing of the owner's (machines, introducer, storage, Cloudflare) carries or keeps
  messages for people who aren't members of the owner's own server.
- **One locked copy of each message for each person,** until all their devices have it, 30 days at most, 20 MB for each person; the server's owner sets both limits. Out of time or room, the
  sender's Eris keeps the message, says it wasn't delivered and tries again.
- **Files never wait there:** they go straight between the two PCs when both are on; only a small version of a picture waits.
- **Private conversations stay on people's own devices** until deleted, or for a time both choose.
- **A friends list,** designed together with it. Later, calls between friends.
- *State:* agreed; a few technical details left (end of 16.70). Not built until the owner says so.

### Several devices on one account, in step (the owner, 12-28; 16.70 B)
- Through the waiting messages, and straight from one device to the other after a longer absence or when a new one is added: messages, friends, settings, what's been read.
- History is kept on people's own devices, never on a server for it.

### Signing in with a name and password (the owner, 12-28; 16.70 C)
- **Everyone has a password.** Name and password is the ordinary way in; the one-time links stay as an extra.
- **Each server has its own, or the same one everywhere.** A default can be saved, so a new server asks nothing. No password opens a server it wasn't set for. Eris remembers it if the person wants.
- **Weak ones are refused;** the password as typed never goes to a server.
- **Someone who lost every device gets back in, and to their messages, with their password.** Nobody else can read or recover them.
- **An administrator can let someone back in:** gives a member's account on that server to their new key. Everybody sees it was done; old private conversations don't come back.

### Hiding someone's profile picture for yourself (Chunkatuff #339, 12-27; the owner, 12-28)
- One person at a time, for good, for anyone who wants it. It isn't loaded at all, their initials show instead, and they aren't told.
- Outline: right-click someone, *Hide their picture*; kept by their account's key, so that it holds on every server and on all your devices.

### Only members can read a community: the rest of it (the owner, 12-24; 16.63)
- Names, profiles, pictures, room names, the server's icon and emoji; rooms hidden by roles; the table. (Messages, files and private rooms are done.)

### What modules share is locked, and never opened unseen (the owner, 12-24; 16.61)
- Encrypted on everyone's PC. A module either lets people look at each other's hidden things, telling everyone, or not at all.
- The 2D table is older than this, and still runs on the server and can be read by it (16.60).

### Public server list, the "meta server" (Chunkatuff 11-28; the owner 12-02, 12-07, 12-09, 12-20; 16.26)
- Opt in, name and description, browse in Eris and on the website, one click to join. With join links passed around, in Eris too, it's how people find a server; an address that changes is each host's own affair (12-28). Shows each server's kind (16.66) and which take new people as a home server.
- Once it's there, new installs are pointed at it, not at the owner's server (12-01).
- *State:* never started; the website says "coming soon".

### Servers keep themselves up to date, without asking GitHub all the time (the owner, 12-28; 16.71)
- **No server is ever closed to people for being out of date,** and members' apps update exactly as they do now.
- **A newer app joining is the sign** that there's a newer version. It never makes the server update there and then, or cuts anybody off: the server tells its administrators, who have 30 days.
- **They update when they like, or let it happen by itself** once nobody is using the server. After 30 days it's done anyway, and people are told beforehand.
- **A server looks for itself** when it's opened, and once 30 days have gone by without a look. It keeps only a date, and compares it once a day on its own. Nothing new? Another 30 days.
- The hourly check goes, and so does `-auto-update`, which this replaces. When it's built, UPD-3 (only when the owner says) changes to this.
- Help for servers older than such a server can get, about 60 days behind, comes out.

### Voices passed on by members' PCs in big calls (the owner, 12-07; 16.27)
- Spread evenly, with spares; never by a server. Shares are done, voices not.

### Diagnostics taken out altogether (the owner, 12-23; 16.55)
- The finished Eris sends no reports or usage data of any kind, not even by asking; the code for it goes, on both sides.

## Planned

| What | By, when | Where | State |
|---|---|---|---|
| **Every server is one of two kinds,** chosen by its administrators and shown before anyone joins: *privacy first* (everything fades, in members' apps too) or *kept for good* (an archive on members' PCs, with copies that check each other) | the owner, 12-24 | 16.66 | decided in outline; questions open |
| Whiteboard | Skipzzz #267 | 16.53, 16.58, 16.60 | with existing software, straight between PCs |
| 3D table with physics | the owner, 11-28, 12-23 | 12.7, 16.58 | software to be chosen |
| Rules modules for games | the owner, 11-28 | 12.5 | optional, later |
| Werewolf and Mafia, and other free party games | the owner, 12-05 | 12.9 | after the table's future is settled |
| Limits for messages by size as well as by age; one limit with files | the owner, 12-01, 12-24 | 16.5, 16.60 | age only today |
| Merging two accounts | the owner, 12-08 | 16.31 | done by hand so far |
| Android and iPhone apps | the owner, 12-05 | 17 | much later |
| The phone as camera and microphone | the owner, 11-27 | 17 | with the phone apps |

## Exploring

| What | By, when | Where | State |
|---|---|---|---|
| A lighter picture for weak lines from the same stream | the owner, 12-20, 12-23 | 16.27 | measured; only if real groups end up waiting |
| Tabletop Simulator mods in the 3D table | the owner, 12-23 | 12.11 | legal and technical questions listed, nothing checked |
| OBS, and Eris as a streamer's one place | the owner, 12-01, 12-23; Chunkatuff #209 | 16.7, 16.58 | a longer talk first; OBS as people have it could come before |
| Bots, and plugins, which a server can run itself | the owner, 12-01 | 16.6 | not started |
| Folders in Files that clear themselves by age or size | the owner, 12-23 | 16.53 | not settled |
| Files sent straight to who's online, kept nowhere | the owner, 12-01 | 16.5 | not built; part of it comes with home servers |

## Ideas

- Pages and wikis served by a community's own server, linked between servers; games by daily turns shared between servers (the old internet's flavour). (The owner, 12-23: ideas, not requirements.)

- Roles that can be put in order, as on Discord. The highest gives a name its colour and icon; today that's the one made last. (Set aside by the owner, 12-29.)

- Set aside on 11-30 ("not now"), when the owner picked from what Discord sells as Nitro: stickers, super reactions, a soundboard and entrance sounds, camera backgrounds, a sharper screen share in calls.

## To be taken out, or changed (the owner, 2026-12-28)

Found while writing down what Eris does, talked through and decided the same day. Done with the next round of work, not before; each is then noted in PAST.md.

| What | Decided | Mind |
|---|---|---|
| **The old game window,** what's left of the stream tests, and the helper's way of streaming without Eris | out: nobody can open it since 12-01, and it's 13 MB in every install | measure a player's delay before and after |
| **"Go Live" as something of its own** | out: people share in a call and offer a controller | first the relay test does what people do; the manual still names it |
| **The server password** | out: from before private servers, and only set by editing a file. Everybody is to have a password of their own (above) | the field when joining goes too |
| **The reminder to confirm a No-IP name** | out altogether: it was for the owner's own server while Eris was being made. The daily check still says when a server's name leads nowhere | its setting and its button go too |
| **Small leftovers:** a switch between two kinds of call where there's one; four server options that do nothing; 24 test settings nothing uses; the tests' code inside the app; LiveKit's name in comments | out | the call tests afterwards |
| **Limits Claude chose** | raised or lifted: About me (400), a room's topic (300), a poll's question (300) and answers (100), 10 files in a message, 20 different reactions, 10 seats, a server's icon (1 MB), your own emoji (10 MB). Kept: SRV-18 | what each becomes is worked out when it's done; the layout has to take it |

Details: `audits/2026-12-25-orphans-app.md` and `-orphans-server.md`. The streaming helper, tools and tests haven't been gone through for more.

## Upkeep

| What | By, when | Where | State |
|---|---|---|---|
| **The first Matrix that works both ways:** the code gone through an area at a time, checked against DECISIONS.md | the owner, 12-25, 12-28 | 16.69, `audits/pairings.md` | Files done and put right 12-28; roles and permissions done and put right 12-29; rooms gone through 12-29. **Next: members,** when the owner says. The Runway and new features wait until it's done |
| **What the Matrix found in rooms,** eight things: above all, the second of two calls in a row warns of tampering and stops all writing on that server, as a new room gets a deleted one's number; and people taken out of a private room stay in its call | found 12-29 | `audits/2026-12-29-matrix-rooms.md` | nothing put right yet: waits for the owner's word, and three answers |
| Texts on screen that are wrong: Settings, Appearance says the server reads linked pages (each app does); a stopped server's page says the server program is only in the Linux app; the daily check says it looks at voice; an old server's page says it updates itself within the hour | found 12-28 | here | small; with the next round |
| Three members' accounts are from before keys: they can't get back in by themselves | found 12-28 | 16.70 | solved by letting someone back in |
| Private servers are slow to be found when they come online | the owner, 12-07 | here | to be measured |
| The table's own window without a second connection | the owner, 12-23 | 16.57 | waits for the table's future |
| A share keeps its frame rate while a game keeps the graphics card fully busy | found 12-25 | 16.67 | about 44 of 60 at 100% load; to look into |
| Short freezes in a share with almost nothing lost | found 12-27 | 16.27 | cause unknown |
| Encoding on the processor uses about a quarter of its bitrate while someone plays with a controller, so the picture is poor | found 12-25 | 16.68 | watching only is fixed; for players, without adding delay |
| A temporary invite without a right-click (phones): a button in Joining and invites | found 12-25 | the Runway | small |
| The plan for rules modules rewritten: the server can't run them (16.60, 16.61) | found 12-25 | 12.5, the Runway | once the table's future is settled |
| Errors in the Files tab reach the server's log | agreed 12-23 | 16.53 | small |
| Free code signing through SignPath | the owner, 12-09 | 16.32 | asked only once Eris meets all its conditions (12-20) |
| The old server address out of the repo and its history | the owner, 11-30 | Dev Notes #149 | before Eris is public |
