# Traceability audit: Eris against DECISIONS.md (2026-12-16)

Each standing decision, where it's carried out, the evidence checked, and its status:
**complies**, **partly**, **conflicts**, or **not yet** (decided but not built, or not due).
Checked on `next` at 75e39b9 (0.20.0 plus the stripping pass), the VPS and GitHub. Process
rules are judged from the record of the work (git history, session notes), not from code.

Summary: 37 decisions. 26 comply, 6 partly, 2 conflict, 3 not yet.

## The product and operations

| # | Decision | Where it lives | Evidence | Status |
|---|---|---|---|---|
| 1 | Servers never relay sound, pictures or shares | server/, directvoice.svelte.js, peer.svelte.js | No relay, TURN or media forwarding in the server; the introducer's link accepts only the server's own connection (link.go; a comment there still mentions "the call's relay") | complies (stale comment) |
| 2 | Members' PCs will relay big calls | DESIGN 16.27 | Proposed, not built | not yet |
| 3 | Servers stay slim | server/, VPS | eris-server 22 MB memory (+10 MB watchdog), ~0% CPU on the VPS; nothing new runs on it | complies |
| 4 | Static things on Cloudflare Pages | web.go, pages-deploy.sh | Server answers only /api/; site, web clients and link mailbox are on Pages | complies |
| 5 | Link previews fetched by each app | app/main/preview.js | No preview endpoint on the server | complies |
| 6 | Shares peer to peer only; NVENC first; settings held | helper/cmd/ptsend | Peer-to-peer streams are "held for the stream" (stream.go: hold := p.p2p); NVENC tried first, the encoder in use reported. Re-plans only when watchers come or go (16.2, by design). The step-down code outside peer to peer is dead (no other path is used) | complies |
| 7 | PC sound mixed into the mic | noise.js (setMicMix) | Mixed into the one microphone track; the calls test checks it | complies |
| 8 | Server runnable headless on a rented machine | server/, vps-setup.sh | Runs on the VPS under systemd, no desktop | complies |
| 9 | No artificial limits | server settings, -limits | Limits come only from the owner's settings and the machine's -limits file | complies |
| 10 | Updating is compulsory; bots send bot: true | hub.go (4004), updater.js, App.svelte | Older apps turned away; updates apply with nothing to click; erisbot sends bot | complies |
| 11 | Servers update only on the owner's word | server/main.go (-auto-update off) | VPS service has no -auto-update; hourly check only reports | complies |
| 12 | The owner installs like a normal user | process | Releases reach the owner only through the app's updater | complies |
| 13 | One account everywhere; members never shown twice | keys.go, account.svelte.js | A new device joining under an existing name without the account link becomes a second member: BillyBobJoe is members 6 and 9 on the owner's server (desktop, then phone browser). Nothing stops it or points to the link | **conflicts** |
| 14 | Standard security; outside-storage files encrypted by the apps | efile.js, r2.go | Files in R2 are sealed by the apps; backups encrypted | complies |
| 15 | AGPL-3.0-or-later; no one else's permission needed; free signing | LICENSE, package.json | AGPL in place; no outside contributor's code left. SignPath: not applied for yet | partly (signing not started) |
| 16 | The owner's server address may be in the repo during development | defaults.js, server defaults | Present (6 places); to scrub when Eris goes public | complies (scrub not due) |
| 17 | Claude operates the VPS and Cloudflare | process | Done throughout (DNS, Pages, tokens, VPS) | complies |
| 18 | The live server is hands-off unless asked | process | Restarted only on the owner's word (0.20.0 update) | complies |
| 19 | Secrets never printed; kept mode 600 | ~/.config/Eris-claude | All secret files 600; no real secrets in the repo (the only key-like strings are AWS's published examples in a test) | complies |
| 20 | Dev Notes are suggestions; posts on the owner's word | process | Every post this week was asked for | complies |
| 21 | Claude adds its own audit to planning rounds | process | Done in reviews; not every round | partly |
| 22 | Order of work: infrastructure first (DMs across servers, call hubs) | DESIGN 16 | Domain and file storage done; cross-server DMs (16.26) and call hubs (16.27) not started; recent work went to releases and process | not yet |
| 23 | Private rules (business direction never in the repo, and others) | private register | Findings in a private note, not here | **conflicts** (see private note) |

## Building, testing, releasing

| # | Decision | Where it lives | Evidence | Status |
|---|---|---|---|---|
| 24 | Don't re-upload what's unchanged; code updates; third-party programs from their makers | release.sh, codelist.py, codeupdate.js, ffmpeg.js | Candidates upload ~14 MB; unchanged helper files never resent; FFmpeg from BtbN. Our own FFmpeg copy (69 MB) is still on GitHub, kept until no app points at it | partly (FFmpeg copy still hosted) |
| 25 | Small releases | package.json (en-US), release.sh (-s -w) | English-only Electron; stripped, commit-free helper builds; startup code 0.9 MB | complies |
| 26 | Never a silent wait | ProgressPanel, update.svelte.js, Chat.svelte | Updates, video tools, share tiles and the Windows installer show progress. **File uploads don't**: a file being sent shows only ⏳ and its name, with no size, progress or time left (up to 250 MB). Share-tile text not yet seen on screen | partly |
| 27 | Two tracks; test server up only while candidates wait | release.sh, test-server.sh | eris-test inactive; Eris Test rolls with candidates; promotion verified | complies |
| 28 | Build and test under 5 minutes; gate rule | release.sh | Tests 155–179 s, build under a minute | complies |
| 29 | Branches: master released, next development | git | master = v0.20.0; next one commit ahead | complies |
| 30 | Tests silent, own ports, kill only their PIDs, refuse while the owner streams | app/test-*.sh, test-lib.sh | Silent (fake media, muted), own ports, PID-based stopping. **No test script or release.sh checks for a running stream**: only my own habit does | partly |
| 31 | Sound changes heard on the preview page first | process | No sound changes since the rule | complies |
| 32 | README updated with user-visible changes | README.md | Updated with each release this week | complies |

## How work is done

| # | Decision | Evidence | Status |
|---|---|---|---|
| 33 | First principle: time and money; find bloat unasked | Broken on 2026-12-15 (four candidates, 300 MB uploads, 21 GB left on disk), raised by the owner; since then the cost-check hook and register rules, the stripping pass found 27 GB | partly (improving; proven only over time) |
| 34 | Check before designing | Broken 2026-12-15 (the candidate design ignored the 2026-12-09 upload decisions); done in every design since | complies since 2026-12-15 |
| 35 | Answer every question first | A 2026-12-09 question (why host FFmpeg) went unanswered for six days; answered and acted on | complies since |
| 36 | No building or testing mid-work; nothing published without the word | Candidates published too often on 2026-12-15; a publish without the explicit word was blocked on 2026-12-16 (correctly) | complies since |
| 37 | New decisions recorded the same turn; honest reports | Each new rule went into DECISIONS.md the same turn; failures reported plainly | complies |

## What to do about it

1. **#13 (conflict): stop a second "you".** When someone joins under a name an existing
   member has, the join says "Is this you? Sign in with your account link instead" (or
   asks for a different name). Merge BillyBobJoe's two members (with the owner's OK).
2. **#23 (conflict):** see the private note.
3. **#26: upload progress.** Files being sent show size, progress, speed and time left,
   like downloads.
4. **#30: make the stream check automatic.** test-lib.sh refuses to start a test while
   ptsend is running, instead of relying on habit.
5. **#24:** delete our FFmpeg copy once 0.19.1 apps are gone (the owner's word).
6. **#1:** fix the stale "relay" comment in link.go.
7. **#15:** apply to SignPath when the owner is ready (the owner's own account).

Fitness functions worth automating (so drift is caught as it happens): #1 (no relay code
in the server), #4 (server serves only /api/), #19 (no secrets in the repo), #30 (tests
refuse while streaming), #11 (no -auto-update in service files), and a check for private
terms in public files (#23).

## Follow-up (2026-12-16, same day)

Fixed on next (not released), every test run once and passing (184 s), plus a new release
test for files the server keeps itself:
- **#13:** joining under a name a current member already uses is refused, pointing to the
  account link (server test TestJoinNameTaken). Merging BillyBobJoe's two members waits
  for the owner to pick a time (it needs the server stopped).
- **#23:** the business terms in DESIGN.md reworded (details in the private note).
- **#26:** files being sent show encrypting %, then MB done of total, speed and time left,
  on both paths (outside storage and the server's own).
- **#30:** every test refuses to start while ptsend or ptrecv is running (test-lib.sh).
- **#24:** our FFmpeg copy deleted from GitHub (releases now 0.95 GB).
- **#1:** the stale comment in link.go corrected.
- Still open: #15 (SignPath, the owner's account), #2 and #22 (not due), and the merge.
