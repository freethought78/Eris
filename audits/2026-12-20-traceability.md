# Traceability matrix: Eris against DECISIONS.md (2026-12-20)

Run after 0.22.0 and before the relays (16.27). Checked read-only: `next` at b056fa3,
`master` at 05ebc3c (0.22.0), the VPS, GitHub and Dev Notes. Nothing was built, published or
changed on a server. Follows audits/2026-12-19-traceability.md; rows keep their numbers.

**Complies** / **partly** / **conflicts** / **not yet** (decided, not built or not due).
"Ran" means a script or test gave the answer today; the rest is read from the code, the
server or the record of the work.

Summary: 48 rows. 39 comply, 5 partly, 1 conflicts (on `next`, not live), 3 not yet.

## The product and operations

| # | Decision | Evidence (2026-12-20) | Status | Since 12-19 |
|---|---|---|---|---|
| 1 | Servers never relay sound, pictures or shares | No relay or media code in server/. Leftovers only: a few comments naming LiveKit, and an unused `relayFor` in the app (conn.svelte.js, voice.svelte.js) for a server file that's gone | complies | same |
| 2 | Members' PCs will relay for each other (16.27) | Not built; the plan is agreed, next round | not yet | planned |
| 3 | Servers stay slim | 11 MB of memory, no restarts, disk 8% used | complies | same |
| 4 | Static things on Cloudflare Pages | Site and both web clients answer from Cloudflare; the server's routes listed are all /api/ | complies | same |
| 5 | Link previews fetched by each app | No preview code in server/ | complies | same |
| 6 | Shares and controllers peer to peer; settings held | direct.go: settings change only for a watch-only share when someone starts or stops watching (16.2), never while anyone plays | complies | same; see "Before the relays" |
| 7 | PC sound mixed into the mic | setMicMix (noise.js, pcsound.js) | complies | same |
| 8 | Server runs headless on a rented machine | systemd on the VPS | complies | same |
| 9 | No artificial limits | Only the owner's settings and the machine's limits file | complies | same |
| 10 | Updating is compulsory | Both halves ran: older apps turned away with 4004 (update_gate_test.go), and able to update (row 39). Live: the owner's and danny's apps went from 0.21.0 to 0.22.0 | complies | both halves checked |
| 11 | Servers update only on the owner's word | No -auto-update in the VPS service; 0.22.0 installed at the owner's word | complies | same |
| 12 | The owner installs like a normal user | Releases reach the owner through the app's updater only | complies | same |
| 13 | One account everywhere; never shown twice | No duplicate names on the live server; errNameTaken tested | complies | same |
| 14 | Standard security; outside files sealed by the apps | Encrypted backup last night and after today's update; certificate good to 2027-03-14 | complies | same |
| 15 | AGPL; free signing | License in place; SignPath not applied for (the owner's account) | partly | same |
| 16 | Server address in the repo during development | Still there; scrub when Eris goes public | complies | same |
| 17 | Claude operates the VPS and Cloudflare | Done throughout | complies | same |
| 18 | The live server is hands-off | Updated twice (0.21.0, 0.22.0) and four statuses set, each at the owner's word | complies | same |
| 19 | Secrets never printed; mode 600 | Tokens, keys and their files 600; none in the repo. One Dev Notes query before the last compaction printed a file's key: that column is no longer read | partly | was: complies |
| 20 | Dev Notes are suggestions; posts on the owner's word | Both 0.22.0 messages sent at the owner's word. Nothing new since #324. The check for new messages read every room; from now on only Dev Notes and Claude's own messages | complies | tightened |
| 21 | Claude adds its own audit | This one | complies | same |
| 22 | Order of work | Relays next, after the release; 16.26 waits | complies | was: not yet |
| 23 | The private register's rules | No trace found in the files on `next` and `master`. The git history still has it (goes with the address scrub) | complies | was: conflicts |
| 39 | No Eris is ever stranded (16.47) | Ran test-oldupdate.mjs: 0.19.1 can update on Windows and Linux; v0.20.0 is there | complies | proven on 0.22.0 |
| 40 | A member's status is only what they chose (16.48) | Live: complies, nobody is stuck on Away. **On `next`: the one-time reset would run at the next server update and set anyone on Away to Online, also someone who chose it since.** The four it was for were set by hand on 12-20 | **conflicts** on next | changed |
| 41 | Voice buttons always there, same places (16.44) | VoiceBar.svelte: the five are always drawn, greyed with the reason. PC sound and taking controllers back show only when they apply, as designed with the owner | complies | new |
| 42 | Each panel sized by itself; scrolling never sizes the app (16.46) | Wheel handlers on each panel only; the whole app only by Ctrl and + or - | complies | new |
| 43 | Messages across servers through home servers (16.26) | Not built; waiting for Chunkatuff's thoughts and the owner's word | not yet | new |
| 44 | Today's controller play and settings are the baseline | 0.22.0 on one PC: the same 36 and 62 ms as 0.21.0. Not yet between two homes: nobody has shared on 0.22.0 so far | partly | new |
| 45 | Who a stream goes to: controller players first (16.27) | Not built. Today the streamer sends to spectators too while someone plays | not yet | new |
| 46 | A line is tested once, then remembered (16.50) | lines.go and its tests ran; tried on one PC, with row 44 between two homes | complies | new |

## Building, testing, releasing

| # | Decision | Evidence | Status | Since 12-19 |
|---|---|---|---|---|
| 24 | Don't re-upload what's unchanged; others' programs from their makers | 0.21.0 and 0.22.0 hold 13 MB each; FFmpeg from BtbN | complies | same |
| 25 | Small releases | As above | complies | same |
| 26 | Never a silent wait | Share tiles count the seconds and say why. Playing in full view only says "Waiting for …'s picture...", with no seconds or reason (GameView.svelte) | partly | gap found |
| 27 | Two tracks; test server up only for candidates | 0.21.0 and 0.22.0 both went through candidates; the test server is stopped | complies | same |
| 28 | Released code passes the release tests | 0.22.0 passed all of them as rc.1 | complies | was: partly |
| 29 | Build and test under 5 minutes | Last full run 170 s | complies | faster |
| 30 | Branches | `master` at 0.22.0 and pushed; `next` ahead by documents and the Away reset | complies | same |
| 31 | Tests silent, and refuse while the owner streams | Every test script loads test-lib.sh | complies | same |
| 32 | Sound changes heard first | None made | complies | same |
| 33 | README kept up to date | Sizes, Away, voice buttons and the first-time line test are in | complies | same |
| 47 | Every release starts with the scan for missing names | Ran test-names.mjs: 90 files, none. release.sh runs it first, also with the tests skipped | complies | new |

## How work is done

| # | Decision | Evidence | Status | Since 12-19 |
|---|---|---|---|---|
| 34 | The register is read in full after every compaction | All three parts arrived whole after this compaction (6.1, 6.4 and 1.1 KB) | complies | was: conflicts |
| 35 | First principle: time and money; find bloat unasked | Storage nobody uses, below. Waits for the owner's word | partly | same |
| 36 | Check before designing; answer questions first | The relay plan took several corrections; the rules and what's settled against are written down | complies | same |
| 37 | Nothing published without the word | Each publish, post and update at the owner's word | complies | same |
| 38 | Decisions recorded in DECISIONS.md and DESIGN.md 16 | Every decision since 12-19 is in both. Two old headings (16.24, 16.47) corrected with this | complies | was: partly |
| 48 | Questions for one person go to them privately | The last three went as private messages | complies | new |

## What to do about it

1. **#40, before the next release: take the one-time Away reset out.** It has nobody left to
   help, and could undo a choice. The test for it goes too.
2. **#26:** give the play view the same seconds and reason as the share tiles. Small; with the
   next round.
3. **#44, #46:** one share between two homes, watched twice, and some controller play. It's
   also the fresh baseline the relays are measured against, so it's best had before them.
4. **#35, storage (deleting needs the owner's word):** on the VPS twelve old server programs
   (about 184 MB), LiveKit (57 MB, unused since 0.18.0) and three copies of the database from
   before the merges and the status change; on GitHub 0.19.1's files (306 MB).
5. **#1:** the unused `relayFor` and the stale comments (also the one in preload.js about
   Shift+wheel), when those files are next touched.

**Done the same day, at the owner's word** (on `next`, for the next release; not published):
- **#40:** the one-time reset is out, so the row complies on `next` too.
- **#26:** the play view counts the seconds and says why, watched in the real app.
- **#35:** deleted: the twelve server programs, LiveKit and the three database copies on the
  VPS (237 MB), and 0.19.1's installers and servers (306 MB). The server's own copy of 0.21.0
  stays as the way back. Old apps still update (test-oldupdate.mjs, run after).
- **#19, #20:** messages are now read as Claude's own member, through a command that takes only
  Dev Notes and Claude's private messages, and only their text: no keys, no other rooms.
- **#15:** this row missed the real gap: it said only that the application was outstanding, as
  the last two matrices did, not that the GitHub build agreed on 12-09 had never been started.
  Built the same day (DESIGN.md 16.32). From now on a row for agreed work names whose turn it
  is and since when. The application is drafted; it asks for proof of wide use. CODE_SIGNING_POLICY.md said releases are signed already;
  it now says they aren't yet.
- **#44, #46:** still open: they need two homes. First in the next round.

## Before the relays

- **Two decisions meet.** 15.7 says settings are never changed mid-stream. 16.27 says that
  when the streamer's upload can't carry every controller player, quality drops until it
  does, and a spectator may be handed a controller mid-stream. Today a second controller
  player gets a second full copy and the settings stay. The plan's newer rule seems meant
  to win in exactly that moment (who is being fed changes), and never because the line
  wobbles, as it already works for watchers (16.2). To be confirmed by the owner before
  the step with several players; the first steps don't need it.
- **What the relays fix is visible in today's code:** while someone plays, each spectator
  who joins takes another full copy of the streamer's upload, and nothing gives way.

## Waiting on others or the owner

- Chunkatuff: thoughts on friends and home servers. jarro: push-to-talk.
- Skipzzz #267, the whiteboard: back burner. Leaving a server and the inactive clean-up
  (16.31): not built.
- The owner's own step: the SignPath application.

## What this can't see

Rows 44 and 46 rest on one PC; nothing here was tried on a real Windows PC; and a feature no
decision names isn't covered (the lesson of 16.43).
