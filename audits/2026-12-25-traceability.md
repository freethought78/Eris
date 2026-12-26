# Traceability matrix: before the "running and belonging to a server" round (2026-12-25)

Run after 0.25.1, before anything of the next round is built. `next` at 1acf673, `master` at 0.25.1,
the live server on 0.25.0. Read-only (code, live server, GitHub, the owner's own messages), apart from
one repair, #67. Follows audits/2026-12-23-traceability.md; rows keep their numbers.

**Complies** / **partly** / **conflicts** / **not yet** (decided, not built, or not due).

**Result:** the round fits the decisions once seven things in its plan are put right (A to G below). In the standing
decisions: 67 rows. 57 comply, 3 partly, 0 conflict, 7 not yet.

## 1. The round, request by request

| # | Asked for, in the owner's words | When | Today | To do |
|---|---|---|---|---|
| R1 | "Two types of settings window": the client and user; "configuring individual servers" | 12-24 | One window, 13 sections, both kinds mixed (Settings.svelte) | Split as in 16.65 |
| R2 | "There shouldn't be any overlap between the two" | 12-24 | Server sections sit among the user's | Each section in exactly one |
| R3 | "Only settings relevant to one particular server at a time" | 12-24 | Follows whichever server is open; *Your server (this PC)* is a second page about a server | Each window is tied to its server, not to what's selected |
| R4 | Right-click "on the server icon", "an individual room", "the empty space in the rooms list" | 12-24 | Icon: only *Remove server*. Room: a menu, neither item in it. Empty space: nothing | Both items in all three |
| R5 | "Permanent server invites should be optional and available from the server configuration window" | 12-24 | *With no time limit* is offered to all who may invite | Only there, with a permission of its own |
| R6 | "Temporary server invites should be creatable based on role and or permission" | 12-24 | One permission, *Make invites* (perms.go) | Split in two |
| R7 | "Limits ... for how long each invite can last and how many times it can be used" | 12-24 | There, on the Settings page (4 lengths, 4 numbers) | Moves to the small box |
| R8 | "Upper limits set on that based on roles and permissions" | 12-24 | None; the server only stops at a year and 1,000 uses | A limit for each role, in the server and in the signed record |
| R9 | A private server's invites only "by people with the permissions to create those" | 12-24 | Held by the server and the record | See B |
| R10 | "Allowing people to remove their account" | 12-08 | *Remove server* only takes it off this PC's list; the membership stays | *Leave server*. See C, D, E |
| R11 | "Automatically purging inactive accounts after a fixed time"; "over a year ... free up the resources" | 12-08 | Nothing. The server doesn't even keep when someone was last there | See A, F |
| R12 | "Take out" is renamed to "Delete" | 12-24 | FilesTab.svelte:150 and :176, perms.go:72-73, README 634. **Also found:** shelf.go:247, "Take something out" when storage is full | Six places, not five |

**In the same plan (16.31), not in this round:** merging two accounts. It stays on the list (16.64).

## 2. What the plan has to put right first

- **A. The server can't remove anyone by itself any more.** 16.31 (12-08) has the server's clock do it. Since 0.25.0 who's in is a
  record signed by members (16.63), and the server can't sign: someone it dropped would still hold the keys. *Instead:* the
  server says who is due, and the Eris of any administrator, whenever one is online, signs it without asking anything. The same for someone whose
  7 days are over; there any member's Eris may do it, as the one leaving signed that they want to.
- **B. Going private would leave everyone inviting.** With "everyone may invite" as the start of a public server, switching to private keeps
  that power (record.mjs, `all`), against R9. *Instead:* going private takes it from the everyone role, and invites made by ordinary
  members stop with the public link. Administrators' invites stay.
- **C. "Signing in again cancels leaving" no longer works.** One account is now on several devices (16.36), and each connects by itself: the
  PC at home would cancel what was decided on the laptop. *Instead:* each device says "You leave on ...", with a **Stay** button.
- **D. Two decisions about files meet.** 16.31 frees the files of whoever is cleared out; 16.53 says what's kept in Files is
  permanent. *Proposed:* files sent in chat go; what's in a room's Files stays, as emoji and game packs do.
- **E. The owner can't leave, and there's no way to hand a server over.** The record has an entry for it (`owner`); nothing in the app or server uses
  it. *Proposed:* **Make owner...** on a member, in this round: small, and an owner who's had enough needs it.
- **F. When someone was last there is new to keep.** 16.55 wants a need for it: this is one. *So:* the day only, seen only by whoever runs the
  server, and written in PRIVACY.md. Counting starts with the update, so nobody can be a year away before the end of 2027.
- **G. Old entries in the record mustn't be judged by new rules.** Every app replays the record from its start. If limits applied to invites
  made before there were any, people who joined by them could drop out. *So:* limits hold only from the entry that sets them; test with a record made by 0.25.

**Wrong today, found on the way** (goes with R10): *Remove server*, and the README about it, say you'd come back "as a new member",
"without your owner rights". Untrue since accounts are key pairs (0.19): the link signs you back in as yourself (main.go, `byKey`), owner's
rights included. (For someone an administrator removed it's true.)

**Worth knowing for building:**
- windows.js, main.js and settings-window.json know one second window; now there can be several, and `front()`/`here()` have to pick the right one.
- Giving *Make invites* by someone who manages roles but isn't an administrator only counts once an administrator confirms it. The limits go the same way.
- Someone cleared out or gone costs a new key for everybody. Several at once: one new key, not one each.
- A server's page is the owner's only, today. Administrators get the window with what they may use now (public or private, invites, roles, bans); no new powers.
- Each invite adds about 0.4 KB to the record for good. With everyone allowed: at most 10 open at once for each member.

## 3. The round against the decisions it touches

| Decision | How the round respects it |
|---|---|
| Only members can read a community (16.63) | A, B and G; new attacks on the limits go into test-vault.mjs |
| Settings is a real window; new settings go where they belong (16.57, 16.65) | R1 to R3 |
| One account everywhere, never shown twice (16.36) | C; coming back after leaving is a new membership of the same account |
| Files kept are permanent (16.53) | D |
| Diagnostics phased out, nothing kept without a need (16.55) | F |
| Servers stay slim; no artificial limits | One small daily look for who's due. The limits are the host's own, besides the 10 open invites |
| Updating is compulsory (16.14) | The record gets new kinds of entries, so app and server change together |
| Never publish what won't reach the members | The server changes too: one release and the live server's update, asked for together |
| Build and test under 5 minutes | Checks go into test-vault.mjs (4 s today). Clicking through the windows runs only for this round |
| README with every visible change | Settings, inviting, roles, removing a server, Files, and PRIVACY.md |
| No central service, nothing on the owner's network | Nothing new |

## 4. Standing decisions: what changed since 12-23

Not listed: rows 1, 3 to 9, 12, 13, 16, 18, 20, 22, 23, 25, 26, 30 to 34, 36 to 42, 46 to 50, 53 and 54: they comply, as before. For those,
checked today: no media or preview code in server/, 13 MB of memory, no restarts, disk 7%, the three sites answer from Cloudflare, the scans for names and
diagnostics are clean, 0.19.1 still finds the newest version, the test server is stopped.

| # | Decision | Evidence (2026-12-25) | Status | Since 12-23 |
|---|---|---|---|---|
| 2 | Members' PCs relay for each other (16.27) | Shares released in 0.24.0; voices not built | not yet | half |
| 10 | Updating is compulsory | Holds, but 0.25.1 moved nobody, as the server stayed: now a rule (65) | complies | learned |
| 11 | Servers update only on the owner's word | 0.25.0 at the owner's word; it reports 0.25.1 as available and does nothing | complies | same |
| 14 | Standard security | Encrypted backup outside went well on 12-25 (376 KB) | complies | same |
| 15 | AGPL; free signing | Tin's 2FA still unanswered (asked 12-20) | partly | same |
| 17 | Claude operates the VPS | #67 | complies | same |
| 19 | Secrets never printed | Held today | complies | same |
| 21 | Claude adds its own audit | A to G, "wrong today" and #67 | complies | same |
| 24 | Don't re-upload what's unchanged | 0.25.1: 31 MB for the candidate, 14 MB for the release; the helper had changed | complies | same |
| 27 | Two tracks | 0.25.1 went through rc.1 | complies | same |
| 28 | Released code passes the release tests | All passed as rc.1 | complies | same |
| 29 | Under 5 minutes | 4 min 13 s and 3 min 28 s | complies | same |
| 35 | Time and money; find bloat unasked | A test release went out that reached nobody. Build folder 73 MB (was 503). GitHub keeps 2.8 GB of build caches; it drops them itself | partly | new find |
| 43 | Messages across servers (16.26) | Chunkatuff's answer on history awaited since 12-24 | not yet | partly answered |
| 44 | Controller play is the baseline | On one PC 97 to 98 ms, unchanged; not between two homes since 0.22.0 | partly | same |
| 45 | Who a stream goes to | In 0.24.0; test-feeds.mjs right in every case | complies | was: not yet |
| 51 | Modules are tabs (16.53) | Tabs, table and Files released; whiteboard not started | not yet | mostly done |
| 52 | Mute on streams; hearing yourself (16.54) | Released in 0.24.0 | complies | was: not yet |
| 55 | Carry agreed work through | R10 and R11 had waited since 12-08; now in the round | complies | same |
| 56 | Only members can read a community (16.63) | Messages, files, private rooms; names and pictures left | not yet | new |
| 57 | Modules from existing software (16.58) | None started | not yet | new |
| 58 | Modules put no load on servers (16.60) | Table and Files don't break it; nothing new | complies | new |
| 59 | Nobody opens hidden shared things unseen (16.61) | Table not locked yet | not yet | new |
| 60 | Settings a real window (16.57) | Released in 0.25.0; the owner tried it | complies | new |
| 61 | Two kinds of server (16.66) | For the future; questions open | not yet | new |
| 62 | Diagnostics phased out (16.55) | Scan clean; nothing added | complies | new |
| 63 | Groups test in production | 0.25.1 not held up for testers | complies | new |
| 64 | Publishing gets faster, never slower | The slow last step of 0.25.1 (107 s) found and put right the same round | complies | new |
| 65 | Never publish what won't reach the members | Written down 12-25, after 0.25.1 | complies | new |
| 66 | One complete list of requests (16.64) | Every request in part 1 has its row there | complies | new |
| 67 | Nightly backup on the server itself | **Failed on 12-25:** Claude's extra backup before the update left that day's folder to the administrator. Nothing was lost (that copy is whole, and the one outside went well); put right today | complies | found, mended |

## 5. What this can't see

Nothing was tried on Windows. Nobody has clicked through the new menus, as they don't exist yet. A feature no decision names isn't covered.
