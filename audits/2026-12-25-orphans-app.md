# Unused code: the app (2026-12-25)

**This is only half of what an Orphans trace is, and the smaller half** (the owner, the same evening). It looked for code nothing uses, and for things that go against a decision. It did **not** match working code to the decision that justifies it, which
is the point of the trace (DESIGN.md 16.69). What it found stands; what it says about the rest being fine doesn't.

Code nobody can point to a reason for (DESIGN.md 16.69). Run at f84ab2b, on `app/src` and `app/main`: 107 files, 22,209 lines. Follows audits/2026-12-25-orphans-server.md. The
streaming helper, the tools and the tests aren't done. Nothing was changed or removed.

**Looked at:** 1,717 names of functions, settings and values; every call to the PC, to the server, between members and to the helper; what's kept on the PC; the automated-test settings; the libraries;
every limit. A script made the first list (`orphans-app.py` beside the `/trace` instructions); everything below was checked by hand.

**Result: 14 finds.** 10 leftovers, 1 bloat, 1 unwritten decision, 2 plumbing. By the script's count, not one of the 1,717 names is unused; whether each is *wanted* wasn't looked at. What's left over is three whole ways of doing things that were
replaced, and test code.

| # | What | Why it's here | Kind | Risk of removing | What I'd do |
|---|---|---|---|---|---|
| 1 | **The old game window:** the program `ptrecv` (13 MB in every install), and the app's side of it in stream.svelte.js and main.js | Playing on someone's stream once opened a window of its own. Since 12-01 it's all inside Eris. **No button, and no test, can start it any more.** It has been uploaded 12 times since, some 5 MB each, and members download it again when it changes | leftover | Middling: the code sits beside today's playing | remove, with 2, and measure a player's delay before and after. `SDL2.dll` stays: controllers and the push-to-talk key need it |
| 2 | The rest of the stream tests (`testWith`, sending results, the invitation) | Their server side went earlier this evening | leftover | as 1 | remove with 1 |
| 3 | **"Go Live" as a mode of its own** (`goLive`, `hosting`, the "game" share) | Today people share a screen in a call and offer a controller. Only the relay test still starts Go Live | leftover | **Real:** app/test-relay.sh uses it to measure a player's delay, the thing we protect most | first have that test do what people do (it then measures the real thing), compare the figures, then remove. The manual still names Go Live twice |
| 4 | 24 settings for automated tests that no script uses (App.svelte: some 370 lines) | Each proved something once | leftover | Very low | remove |
| 5 | The other 540 lines of test code in App.svelte | The tests need them. But they're half of the app's main file, and every member gets them | plumbing | Low | move to a file of its own that only tests load |
| 6 | A switch in the call code for "calls without LiveKit" (`#directMode`, 8 places in voice.svelte.js) | It chose between two kinds of call. There's one now, so it's always on | leftover | Low, but it's the call code | remove, then the call tests |
| 7 | LiveKit's name in 14 comments, a log line and two tests | History | leftover | None | reword |
| 8 | Two test switches nobody sets (`ERIS_AUTO_SHARE`, `ERIS_SHOW_PICKER`) | Older tests | leftover | Very low | remove |
| 9 | `efile.test.mjs`: a test of file encryption that nothing runs | Written with it, never put in the release tests | leftover | None | run it with the release tests: a check nobody runs protects nobody |
| 10 | Two unused styles (ServerPanel.svelte) and 11 names offered to other files that none use | The styles stayed behind when invites moved | bloat | None | remove |
| 11 | Tidying up a setting that went on 12-01 (`eris-play-mode`) | For the first start after that update | leftover | None | remove |
| 12 | Nine places for servers older than the app, some from before 0.10, and 26 checks whether a server's messages are locked | A server's owner updates it when they like | leftover | Real for a server from before 0.25 | leave, as for the server (its find 10) |
| 13 | **Limits I chose:** About me 400 letters; a poll's answer 100; a server's name 48; your own emoji 10 MB, though the server takes any size | You decided: no artificial limits | unwritten decision | | **you decide,** with the server's (its find 12) |
| 14 | 25 files that don't say where they were decided | | **not judged** | | exactly what a real Orphans trace has to look into: calling them plumbing without looking was wrong |

## How the process did

- **Unused names found nothing; following things up to a person found the most.** `goLive` and the game window are used, in the code's eyes: by the tests' own code.
- **Test code hides dead code.** Counting again without it is now a step in the instructions.
- **A replaced way of doing things leaves both halves:** the switch, and what it switched to. Worth asking at each replacement, not months later.

## What this can't see

The helper, where `ptrecv` itself (1,302 lines) and the direct lane behind it live, and the release files that build and ship it. Code that runs but does more than it needs. Whether anyone wants a feature they never use.
