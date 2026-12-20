# Traceability matrix: Eris against DECISIONS.md (2026-12-19)

Done after a compaction, before any new work, to get back up to date. Checked read-only on
`next` = `master` at bd02ef2 (0.20.2), the VPS, GitHub and Dev Notes. Nothing was built,
tested, published or changed. Follows audits/2026-12-16-traceability.md.

**Complies** / **partly** / **conflicts** / **not yet** (decided, not built or not due).
Process rules are judged from the record of the work, not from code.

Summary: 38 rows. 29 comply, 5 partly, 2 conflict, 2 not yet. (Later the same day: row 10
was wrong, and row 39 added: see the follow-up.)

## The product and operations

| # | Decision | Evidence (2026-12-19) | Status | Since 12-16 |
|---|---|---|---|---|
| 1 | Servers never relay sound, pictures or shares | No relay or media code in server/; calls and shares straight between PCs. Four comments still mention LiveKit (main.go, logs.go, diag.go, voice_linux.go) | complies | same |
| 2 | Members' PCs will relay big calls (16.27) | Not built | not yet | same |
| 3 | Servers stay slim | 12 MB memory, 28 s of CPU in 2.3 days, no restarts; disk 8% used | complies | better |
| 4 | Static things on Cloudflare Pages | Every server route is under /api/; site and both web clients answer from Pages | complies | same |
| 5 | Link previews fetched by each app | No preview code in server/ | complies | same |
| 6 | Shares and controllers peer to peer; settings held | The 0.20.2 session: direct connection, 10.0 Mbps 1080p30 set once and held, 52,972 controller inputs | complies | seen live |
| 7 | PC sound mixed into the mic | setMicMix (noise.js, pcsound.js) | complies | same |
| 8 | Server runs headless on a rented machine | systemd on the VPS | complies | same |
| 9 | No artificial limits | Only the owner's settings and the machine's -limits file | complies | same |
| 10 | Updating is compulsory | hub.go closes older apps with 4004. *Corrected the same day:* this row checked only that old apps are turned away, not that they can then update. They couldn't (row 39) | complies since the row 39 fix | wrongly passed |
| 39 | No Eris is ever stranded (16.47, new 2026-12-19) | `node app/test-oldupdate.mjs`: 0.19.1 can't update on Windows or Linux since 0.20.1 (2026-12-17). release.sh now checks it before and after every stable release. Fixed live the same day: the script passes, and Chunkatuff's 0.19.1 on Windows updated | complies (was: conflicts) | new |
| 40 | A member's status is only what they chose (16.48, new 2026-12-19) | server/idle_test.go (TestIdle, TestAwayOffOnce). Released in 0.22.0. Its one-time change (those left on Away) didn't run on a real server: its test called it directly. Fixed on next, tested by opening a database as a server does | partly | new |
| 11 | Servers update only on the owner's word | No -auto-update in the VPS service; it only reported 0.20.1 | complies | same |
| 12 | The owner installs like a normal user | Releases reach the owner through the app's updater only | complies | same |
| 13 | One account everywhere; never shown twice | errNameTaken released; no duplicate names on the live server | complies | was: conflicts |
| 14 | Standard security; outside files sealed by the apps | Encrypted backup every night, last 12-19 01:26; certificate good to 2027-03-14 | complies | same |
| 15 | AGPL; free signing | License in place; SignPath not applied for (the owner's account) | partly | same |
| 16 | Server address in the repo during development | 10 files; scrub when Eris goes public | complies | same |
| 17 | Claude operates the VPS and Cloudflare | Done throughout | complies | same |
| 18 | The live server is hands-off | Updated twice on 12-17, both at the owner's word; read-only since | complies | same |
| 19 | Secrets never printed; mode 600 | Tokens and keys 600; none in the repo | complies | same |
| 20 | Dev Notes are suggestions; posts on the owner's word | Read to #310; two new notes, below | complies | same |
| 21 | Claude adds its own audit | This one | complies | was: partly |
| 22 | Order of work: infrastructure first | Cross-server DMs (16.26) and call hubs (16.27) not started | not yet | same |
| 23 | The private register's rules | Findings in the private note | **conflicts** | 12-16 fix incomplete |

## Building, testing, releasing

| # | Decision | Evidence | Status | Since 12-16 |
|---|---|---|---|---|
| 24 | Don't re-upload what's unchanged; others' programs from their makers | 0.20.2 holds 12.4 MB plus changed files; FFmpeg from BtbN, kept to 2028-10; our copy gone | complies | was: partly |
| 25 | Small releases | English-only Electron, stripped helpers | complies | same |
| 26 | Never a silent wait | Upload progress released in 0.20.1. The share tile's waiting text has still not been seen on a screen | partly | better |
| 27 | Two tracks; test server up only for candidates | eris-test stopped. 0.20.1 and 0.20.2 went straight to stable, both as the owner's recorded exceptions | complies | same |
| 28 | Released code passes the release tests | 0.20.2 has not (the owner's recorded exception). The controller part is proven by unit tests and by playing; the rest of the suite last passed on 0.20.1 | partly | new |
| 29 | Build and test under 5 minutes | Last full run 224 s | complies | same |
| 30 | Branches | master and next level at 0.20.2, both pushed | complies | same |
| 31 | Tests silent, and refuse while the owner streams | Every test script loads test-lib.sh, which checks for ptsend and ptrecv | complies | was: partly |
| 32 | Sound changes heard first | None made | complies | same |
| 33 | README kept up to date | Controllers brought up to date with 0.20.1; its Linux wording still holds for 0.20.2 | complies | same |

## How work is done

| # | Decision | Evidence | Status | Since 12-16 |
|---|---|---|---|---|
| 34 | The register is read in full after every compaction | **The hook no longer delivers it.** Its output has grown to 10.4 KB, and anything that long is cut to the first 2 KB: the release, server, account and private rules don't arrive. Read by hand this time | **conflicts** | new |
| 35 | First principle: time and money; find bloat unasked | Since 12-16: one wasted release (0.20.1, fixed for the wrong platform). Bloat found now: below | partly | same |
| 36 | Check before designing; answer questions first | 0.20.1 was designed without confirming the player's platform. Lesson recorded (16.42) | complies since | same |
| 37 | Nothing published without the word | 0.20.1 and 0.20.2 both at the owner's explicit word | complies | same |
| 38 | Decisions recorded in DECISIONS.md and DESIGN.md 16 | DECISIONS.md is current. DESIGN.md's plan is not: its table stops at 16.27 with 16.20-16.25 as "built on next", 16.28, 16.36 and 16.37 say "not released", 16.8 still waits on tinducvo, 16.12 says its report room isn't picked (it is), and 16.9 ends on 12-15 | partly | not checked then |

## What to do about it

1. **#34: make the hook deliver everything.** Split it into parts below the limit, and
   have it say to read the file in full if anything is cut. Local settings only.
2. **#23:** see the private note.
3. **#38:** bring DESIGN.md's status table, headings and change log up to 0.20.2.
4. **#28:** no run now. The next release's normal test run covers it.
5. **#35, storage:** 0.19.1's installers and servers (292 MB on GitHub) are no longer what
   any updater points at, and ten old server programs (about 155 MB) sit in /var/tmp on
   the VPS. Deleting either needs the owner's word.
6. **#1:** correct the four stale comments next time those files are touched.

## Open work, waiting on the owner

- **Dev Notes #308 (Alex):** panels resizable in width at all times.
- **Dev Notes #309 (Alex):** Join voice moves from beside Send to the button bar at the
  bottom left, always visible, with clear greyed, available and on states. Replaces the
  owner's earlier choice (#186, 15.8), and needs designing together first.
- **Asked twice, no reply:** Chunkatuff #266 (retries against a stopped server), jarro
  #275 (push-to-talk died).
- **To discuss:** the whiteboard (Skipzzz #267).
- **Decided, not built:** cross-server DMs (16.26), call hubs (16.27).
- **The owner's own step:** the SignPath application.

## Follow-up (2026-12-19, same day; on next, not released)

- **#34:** the hook now loads the register in three parts, each below the limit; every line
  of both files is covered. It's proven at the next compaction.
- **#23:** reworded (details in the private note); the old text stays in the git history.
- **#38:** DESIGN.md's status table, headings and change log brought up to date.
- **What this matrix couldn't see:** the same day the owner found Settings listing no
  microphones, speakers or cameras, broken since 0.18.0 (DESIGN.md 16.43). A matrix of
  decisions says nothing about a feature no decision names. Two things cover that better:
  a test that looks at the feature (the calls test now does), and a scan for names that no
  longer exist (no others found; now part of every release, app/test-names.mjs).
- **#10 and #39 (found by Chunkatuff's screenshot):** apps from before 0.20.0 couldn't
  update. Row 10 passed because its evidence covered half the promise. From now on, a rule
  with two halves ("old apps are turned away **and** update themselves") needs evidence for
  both, and where a script can give it, the row names the script: run it, don't read code.
