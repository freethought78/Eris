# Traceability matrix: Eris against DECISIONS.md (2026-12-23)

Run after 0.23.0, in the middle of the relays (16.27), right after a compaction, so that the
work goes on against the right rules. `next` at 476316c, `master` at 0.23.0. Read-only: the
code, the VPS, GitHub, the diagnostics the apps send, and messages to Claude. Follows
audits/2026-12-20-traceability.md; rows keep their numbers.

**Complies** / **partly** / **conflicts** / **not yet** (decided, not built, or not due).
"Ran" means a script or test gave the answer today.

Summary: 55 rows. 47 comply, 3 partly, 0 conflict, 5 not yet (2 of them being built now).

## The work in hand: the relay rules (16.27), one by one

Nothing of this runs in the app yet: `relay.front` and `relay.on` are false except in tests.
Today's direct way is unchanged in peer.svelte.js and direct.go.

| Rule (the owner's) | Where it is | Status |
|---|---|---|
| Never through a server | The sharer's app decides; signals only, as for any share | complies |
| A controller player gets it straight from the streamer, always | Nothing decides yet; today everyone does | **next step** |
| While anyone plays, the streamer sends to nobody else | Today it still does: 3 watchers bring the game to 4 fps (measured) | **next step** |
| Quality gives way first, never delay | The relay side holds: it stops before packets wait. The streamer's side, for several players: not built | partly |
| Players are the first tier; spectators spread evenly, any number of steps | Passing on is proven (one player to 6; 6 in a row). Who gets whom: not built | **next step** |
| Nobody playing: best lines first | Not built | **next step** |
| Handed a controller mid-stream: straight first, then off the relay | Not built | **next step** |
| No delay for the player | Measured: 98 to 100 ms with watchers, 97 to 99 without. One second at 136 ms when the home line gets busy | complies, one gap |
| Controller data first | It goes in its own helper process, and what's passed on stays below the line | complies |
| Never by default for someone hosting at home, on a phone, or in private mode; an opt-out in Settings | Not built | **before anyone gets it** |
| A relay passes on only to those the sharer sent | Not written down before; today it would answer anyone in the call who asks. Goes in with the next step | **next step** |
| Never a silent wait | Taking someone on takes about 4 s the first time: the tile has to say so | with the next step |
| Lighter pictures for weak lines; voices | Later, in that order | not yet |

**Two decisions that meet** (noted on 12-20): 15.7 holds a stream's settings; 16.27 lets the
quality drop when the upload can't carry every *player*. 16.27 is the newer and says so in the
owner's own words, so it wins in exactly that case, when a player joins or leaves, and never
because a line wobbles. That's how watch-only shares have worked since 16.2.

## The product and operations

| # | Decision | Evidence (2026-12-23) | Status | Since 12-20 |
|---|---|---|---|---|
| 1 | Servers never relay sound, pictures or shares | No media code in server/; the only finds are comments and two ignored flags | complies | same |
| 2 | Members' PCs will relay for each other (16.27) | Being built, table above | not yet | two proofs done |
| 3 | Servers stay slim | 12 MB of memory, no restarts, disk 7% | complies | same |
| 4 | Static things on Cloudflare Pages | All three sites answer from Cloudflare | complies | same |
| 5 | Link previews fetched by each app | No preview code in server/ | complies | same |
| 6 | Shares and controllers peer to peer; settings held | Last night's share: straight between two homes, one setting for all 5.6 hours | complies | seen for real |
| 7 | PC sound mixed into the mic | Unchanged | complies | same |
| 8 | Server runs headless on a rented machine | systemd on the VPS | complies | same |
| 9 | No artificial limits | None added | complies | same |
| 10 | Updating is compulsory | The owner's, danny's and Chunkatuff's apps all on 0.23.0 | complies | same |
| 11 | Servers update only on the owner's word | 0.23.0 put on at the owner's word; no automatic update set | complies | same |
| 12 | The owner installs like a normal user | Through the app's updater only | complies | same |
| 13 | One account everywhere; never shown twice | Unchanged | complies | same |
| 14 | Standard security | Last night's encrypted backup succeeded | complies | same |
| 15 | AGPL; free signing | GitHub builds done and used for 0.23.0. Open: Tin's 2FA (asked 12-20, no answer), wide enough use, then the owner applies | partly | my part done |
| 16 | Server address in the repo during development | Still there; scrub when Eris goes public | complies | same |
| 17 | Claude operates the VPS and Cloudflare | Done throughout | complies | same |
| 18 | The live server is hands-off | Touched once since: the 0.23.0 update | complies | same |
| 19 | Secrets never printed; mode 600 | Keys and tokens 600, their folder 700; none in the repo; messages read without keys | complies | was: partly |
| 20 | Dev Notes are suggestions; posts on the owner's word | #326 at the owner's word; #327 brought to the owner first | complies | same |
| 21 | Claude adds its own audit | This one | complies | same |
| 22 | Order of work | Relays, then modules; 16.26 waits | complies | same |
| 23 | The private register's rules | No trace in the files of `next`; the history goes with the address scrub | complies | same |
| 39 | No Eris is ever stranded (16.47) | Ran test-oldupdate.mjs: 0.19.1 finds 0.23.0 on Windows and Linux | complies | same |
| 40 | A member's status is only what they chose (16.48) | The one-time reset is gone from the code and the live server | complies | was: conflicts |
| 41 | Voice buttons always there (16.44) | Not touched since | complies | same |
| 42 | Each panel sized by itself (16.46) | Not touched since | complies | same |
| 43 | Messages across servers through home servers (16.26) | Waiting: Chunkatuff asked 12-20 and 12-23, no answer; reminder about 12-26 | not yet | asked directly |
| 44 | Today's controller play and settings are the baseline | On one PC: 0.23.0's bench is the relays' comparison. Between two homes: watching only so far, nobody has played since 0.22.0 | partly | half |
| 45 | Who a stream goes to: controller players first | Table above | not yet | being built |
| 46 | A line is tested once, then remembered (16.50) | **Seen between two homes** last night: Chunkatuff's first look took 2.9 s with the test, the second 0.6 s without | complies | proven |
| 49 | The introducer can be turned off (16.51) | Checked in one place, `introducerFor`. The relay asks for addresses through the same function, so it's covered | complies | new |
| 50 | A change of network is mended quietly (16.52) | The owner confirmed it on 12-20 (one in the log then, mended); none since | complies | new |
| 51 | Modules are tabs in a room (16.53) | Not started; after the relays, at the owner's word | not yet | new |
| 52 | A mute button on streams; hearing how you sound (16.54) | Agreed 12-23, not started | not yet | new |
| 53 | Ask people directly and chase answers | waiting-on.md; checked today: nothing new from Chunkatuff, Tin or jarro | complies | new |

## Building, testing, releasing

| # | Decision | Evidence | Status | Since 12-20 |
|---|---|---|---|---|
| 24 | Don't re-upload what's unchanged | 0.23.0 needed new installers (the privacy page), so 274 MB once; the next is about 13 MB again | complies | same |
| 25 | Small releases | As above | complies | same |
| 26 | Never a silent wait | The play view counts and says why, since 0.23.0 | complies | was: partly |
| 27 | Two tracks; test server up only for candidates | 0.23.0 went through rc.1; the test server is stopped | complies | same |
| 28 | Released code passes the release tests | All passed as rc.1 | complies | same |
| 29 | Build and test under 5 minutes | 152 s. The relay tests aren't in the gate; about a minute when run | complies | faster |
| 30 | Branches | `master` = 0.23.0, pushed; `next` ahead by 10, not pushed | complies | same |
| 31 | Tests silent, and refuse while the owner streams | test-relay.sh loads test-lib.sh too, and runs in a network of its own | complies | same |
| 32 | Sound changes heard first | None made | complies | same |
| 33 | README kept up to date | 0.23.0's changes are in. The relays go in when they're in the app | complies | same |
| 47 | Every release starts with the scan for missing names | Ran: 91 files, none | complies | same |
| 54 | Windows files are built on GitHub (16.32) | 0.23.0's were. Its working files there (156 MB) expire today; from now on after a day | complies | new |

## How work is done

| # | Decision | Evidence | Status | Since 12-20 |
|---|---|---|---|---|
| 34 | The register is read in full after every compaction | All three parts arrived whole today | complies | same |
| 35 | First principle: time and money; find bloat unasked | The relay tests keep each run's whole app profile on the owner's disk (120 MB so far), and the last release's build folder is 503 MB | partly | new find |
| 36 | Check before designing; answer questions first | This matrix, before the next step | complies | same |
| 37 | Nothing published without the word | Each at the owner's word | complies | same |
| 38 | Decisions recorded | Everything decided since 12-20 is in DECISIONS.md and DESIGN.md 16 | complies | same |
| 48 | Questions for one person go to them privately | #325, #328 | complies | same |
| 55 | Carry agreed work through without being chased | Kept in memory and waiting-on.md, with whose turn it is | complies | new |

## Found in last night's real share

The owner shared to Chunkatuff on 0.23.0 for 5.6 hours, 4.8 of them watched: 1080p30 at 10 Mbps,
set by hand. The straight connection, the remembered line and the held settings all did what
they should. What wasn't right:
- **A bad two minutes** (4600 to 4726 s): half to three quarters of the packets lost. Nothing in
  the log says why, and nothing in Eris changed then.
- **A short freeze about every ten minutes** all evening, some with a lost packet or two.
- The line was tested at 18.7 Mbps, for which Eris itself would have picked up to 9.2 Mbps; the
  10 set by hand is a little above. That alone doesn't explain either.
- For the relays: this is a member who watched for hours, the kind who would pass a share on. And
  a real line does have a bad two minutes, so a relay that goes bad has to be left at once.

## What to do about it

1. **Go on with who feeds whom**, with the two things the plan didn't say yet: a relay serves
   only those the sharer sent, and someone fed badly by a relay is moved.
2. **#35:** the relay tests keep only their logs from now on.
3. **#44:** controller play between two homes, whenever it happens; not waited for.

## What this can't see

Nothing here was tried on a real Windows PC, and the relay figures are from simulated members.
A feature no decision names isn't covered (the lesson of 16.43).
