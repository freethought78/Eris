# Unused code, the first trial: the server only (2026-12-25)

**This is only half of what an Orphans trace is, and the smaller half** (the owner, the same evening). It looked for code nothing uses, and for things that go against a decision. It did **not** match working code to the decision that justifies it, which
is the point of the trace (DESIGN.md 16.69). What it found stands; what it says about the rest being fine doesn't.

Code nobody can point to a reason for (DESIGN.md 16.69). Run at 5c6814e. **Only the server** (53 files, 14,742 lines, about a third of Eris), to try the
process. The app, the helper, tools and tests aren't done.

**Afterwards, the same evening, at the owner's word:** put right: 1, 2, 3, 5, 6, 7, 8, 13, and of 4 the server's part and the fetch on every connect. The LiveKit files on the live server are deleted; its empty `tests` folder is still
there. Left: 9, 10, the rest of 4, and 11 and 12 for the owner. **Missed at first:** a fourth flag that does nothing, `-media-port`, which Eris still passes when it starts a server.

**Looked at:** 566 functions, 53 addresses, 57 kinds of message, 25 flags, 27 tables, 27 columns added later, 18 settings, and every limit. A script made a
first list; everything below was then checked by hand. Three suspicions were wrong (stop, restart and update: the app puts their addresses together as it runs).

**Result: 13 finds.** 3 bloat, 7 leftovers, 1 against a decision, 1 unwritten decision, 1 plumbing. Some 400 lines in all, under 3% of the server: it's lean.

| # | What | Why it's here | Kind | What I'd do |
|---|---|---|---|---|
| 1 | Two board shapes, `crossBoard` and `circleAt` (boards.go, 33 lines) | Made with the games on 11-30; no game ever used them | bloat | remove |
| 2 | `pcSound` (queue.go) and the introducer's `serve` (link.go), some 20 lines | Only their own tests call them | bloat | remove, and have the tests use what the server really uses |
| 3 | `wallet-asks`, a message no app sends (chips.go, hub.go) | A second name for one that is sent | bloat | remove |
| 4 | **Stream tests** (`test-invite`, `/api/tests`, the table for results: some 110 lines here, more in the app) | Decided and built early (DESIGN.md, *Built-in stream tests*). The button went; only a test setting no script uses can still start one. **Each app still fetches the results every time it connects, and shows them nowhere.** The live server holds none | leftover | remove, unless you want the button back |
| 5 | `/api/admin/invites`, three addresses (control.go, 37 lines) | Replaced by `/api/invites` with the encryption (0.25.0) | leftover | remove |
| 6 | `/api/admin/diag` (diag.go, 17 lines) | Reading members' logs from afar; they're read on the server itself | leftover | remove: diagnostics are being phased out anyway |
| 7 | `table-removed`, sent and read by nobody (table.go, modules.go) | The rooms list says it now | leftover | remove |
| 8 | `stopChild` (voice_linux.go, voice_other.go) | Stopped LiveKit, which is gone | leftover | remove; rename the files, as the rest in them serves the server's window |
| 9 | Three flags that do nothing (`-voice`, `-livekit-shared`, `-livekit-keys`) | Kept so older set-ups still start. The live server's doesn't use them | leftover | remove once no such set-up is left |
| 10 | Searching, and room passwords, on servers whose messages aren't locked (find.go, rooms.go: some 110 lines) | How it was before 0.25.0. A server from before still needs it until its owner's app comes by | leftover | leave for now; remove when no server is older than 0.25 |
| 11 | `-auto-update` and `-no-auto-update` (main.go, update.go) | The first way updates worked. **You decided on 12-06: never automatic server updates.** It's off unless someone asks for it | against a decision | **you decide:** remove it, or allow owners who choose it |
| 12 | **Limits I chose and never asked about:** names 32 letters; a poll's question 300; 10 seats at a table; a server icon 1 MB; an animated picture 400 frames; a game pack 200 pictures or 16 MB; 20 uploads under way | You decided: no artificial limits, only ones the host sets for practical reasons | unwritten decision | **you decide:** which stay, as protection against misuse, and which go |
| 13 | Eight files with a good reason that isn't named in them (router ports, certificates, logs, pictures, disk space, the server's window) | Found in DESIGN.md or the manual | plumbing | keep; add a line saying where |

**On the live server's disk, not in the code:** `livekit.json`, `livekit.yaml` and an empty `tests` folder, from November and early December. LiveKit is gone, and one of the files holds an old
password for it that opens nothing any more. I'd remove them.

## How the process did

- **It works, and it's cheap in this form:** the list took a second, the checking a few minutes.
- **The best find wasn't unused code.** The stream tests are called, documented and tested; only following them up to a person showed that nobody can reach them.
- *(Taken back: this said nearly everything had a reason. That was never checked; only whether files mention one.)*
- **The limits were the surprise:** a decision of yours, and numbers of mine beside it that you never saw.
- What it taught is in the `/trace` instructions, and the script is kept for next time.

## What this can't see

Anything outside the server. Code that runs but does more than it needs to. Whether a game nobody plays or a setting nobody changes is wanted: only you know that.
