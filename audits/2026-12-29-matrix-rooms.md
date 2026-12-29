# The Matrix, both ways: rooms (2026-12-29)

What the code does about rooms, each with the decision it's there for, and whether it does what that says; then the decisions no code was found for (DESIGN.md 16.69).
**One area only:** making, changing and deleting rooms, private ones, taking turns, the list. Run at 338f400; every row was *looked* at. Nothing was changed in the code.

**Read:** `server/rooms.go`, `queue.go`, `modules.go`, `Rooms.svelte`, `RoomDialog.svelte` and `RoomRemove.svelte` whole; what belongs to them in `chat.go`, `hub.go`, `vault.go`, `social.go`, `vault.mjs`, `record.mjs`, `conn.svelte.js`.
**Run:** the server's own tests, the quick checks, and trials of my own, not kept: 11 against the server, 6 with several members' locks and the real server, and 4 in the real app with two members on hidden displays.

**Result: 25 things it does.** 18 paired with a decision, 2 follow from one, 4 were undocumented (their lines are in now, counted as asked for by the owner's word of 2026-12-28), 1 on its way out. **None unrequested.**
Do they hold? 14 comply, 8 partly, 3 conflict. The other side: ROOM-1 to 9 all have their code (ROOM-5 and 10 were gone through with the roles, earlier today).

**Afterwards, the same day, at the owner's word: all eight put right** (on `next`, not released), and two more that came up on the way:
- **Whoever came into a private room while its call was going on neither saw nor heard those in it.** Eris asks now. (Shown by leaving the asking out: it fails.)
- **Files opened before one's Eris had the key stayed closed,** also once the key had come. A test that failed now and then under load showed it; since the fix, 35 runs under the same load without one failing.

Lasting tests: `server/rooms_test.go`, three more in `app/test-vault.mjs`, and 15 in the real app (`app/test-rooms.sh`). Left as it is: what the apps remember of a deleted room's record; clearing it because a server says the room is gone would let a server make them forget. Not tried: Windows, the browser. The table below is as it was found.

## What's wrong: eight finds

| | What happens | How it was seen | Goes against | I'd |
|---|---|---|---|---|
| 1 | **The second of two calls in a row says the server may have been tampered with, and nothing can be written on that server while it lasts.** The same for any two private rooms, when the first is gone before the second is made. A new room gets the number of the one deleted last, and everybody's Eris still has that one's record. Until it's noticed, the new room's words can also be locked with the old room's key: somebody who is in the new one can't read them, somebody who was only in the old one could, if they got hold of them. An open room can come up hidden from people, or muted, as the old one was | in the real app; the rest tried | CALL-9, ROOM-4, SAFE-2, SAFE-9 | never use a room's number twice, as with roles; start well above every number so far, as apps out there still remember some; clear away all that names a deleted room, in the apps too |
| 2 | **Taken out of a private room, by the list or by a new password, you stay in its call and are heard.** When a room is deleted during a call, the call goes on in a room that's gone: *In voice:* and no name | in the real app, and tried | ROOM-4 | out of the call at once, told why, as with permissions since this morning |
| 3 | **Somebody who manages rooms and is in another's private room can change who's in it, but it only half works.** The server lets the new person in, the room's own record doesn't: they see the room and can't read a word, and the message is "entry 4 is by someone who may not do that". With a new password they lock themselves out as well | tried | SAFE-2, ROOM-4 | only whoever runs a private room says who's in it, and its password; the others can change the rest |
| 4 | **When a private room's maker leaves or is removed, nobody can change it any more.** The record passes it to whoever has been in it longest, but the server doesn't know | tried | ROOM-3 | the server goes by the same rule |
| 5 | **Not only administrators see that private rooms exist, and delete them, but everybody who may *Manage rooms*** | read | ROOM-9 says administrators | the owner to say |
| 6 | **Somebody who may not speak can raise their hand,** and then holds up the line when it's their turn | tried | ROOM-6 | not without *Speak* |
| 7 | **Settings can be saved by half:** when a room keeps files and is made to disappear, that's refused, but its new topic stays | tried | | check first, then save all |
| 8 | **The last open room can be deleted as long as there's a private one:** then newcomers see no room at all | tried | ROOM-8 | keep at least one open room |

**On the owner's server now:** nothing is left over from deleted rooms, and there's one private room, from the beginning. Its newest room has number 10, so every call and every new room there gets 11: find 1 is waiting for whoever calls twice. Whether it has happened since 0.25.0 (12-24) can't be seen from the server. It clears when the
call's room has gone, a minute after the last one leaves.

## What the owner said (12-29)

- **Find 3:** only whoever made a private room says who's in it and what its password is; once they've gone, whoever has been in it longest.
- **Find 5:** only administrators see private rooms they aren't in, and delete them.
- **The order of the rooms** stays the order they were made in; putting them in order is among the ideas in PLANNED.md.

## Every row

| # | What it does | Where | Decision | How | Holds | Seen by |
|---|---|---|---|---|---|---|
| 1 | Every room has a chat, a voice call and cameras; a new server starts with a Lobby | server/chat.go:134 | ROOM-2 | paired | complies | read; test-calls.sh |
| 2 | Tabs for the modules a room has; none when there's only chat | app/src/lib/Chat.svelte:50 | ROOM-1 | paired | complies | test-shelf.sh, test-table.sh earlier |
| 3 | Making a room, by anyone whose role lets them | server/rooms.go:188 | ROOM-3 | paired | partly | find 1 |
| 4 | It's theirs to change and delete, and those who manage rooms change any | server/rooms.go:308 | ROOM-3 | paired | complies | TestOwnRoomOverTheHub |
| 5 | A member's room disappears a minute after the last one left its call; a new one gets the same minute | server/rooms.go:332 | ROOM-3 | paired | complies | social_test.go; seen in the real app |
| 6 | Those who manage rooms choose whether it disappears | app/src/lib/RoomDialog.svelte:108 | ROOM-3 | paired | complies | read |
| 7 | Several settings changed at once | server/rooms.go:216 | ROOM-3 | follows from | partly | find 7 |
| 8 | A name of 1 to 32 letters | server/chat.go:146 | SRV-18 | paired | complies | read |
| 9 | Private with a password: asked once; the password stays in the app | server/vault.go:338 | ROOM-4 | paired | complies | test-locks.sh |
| 10 | Private for picked people, who alone see it | server/rooms.go:87 | ROOM-4 | paired | partly | test-vault.mjs; find 5 |
| 11 | A new password locks everybody out until they give it; somebody taken off the list is out | server/rooms.go:216 | ROOM-4 | paired | conflicts | find 2 |
| 12 | Who's in a private room is kept in a signed record of its own, with its own key | app/src/lib/vault.mjs:335 | SAFE-2 | follows from | conflicts | finds 1 and 3 |
| 13 | When its maker goes, whoever has been in it longest runs a private room | app/src/lib/record.mjs:100 | ROOM-13 | undocumented | partly | find 4; the line is new |
| 14 | Making a private room open, or private again; what was said in private stays closed to the others | app/src/lib/vault.mjs:601 | ROOM-12 | undocumented | complies | tried; the line is new |
| 15 | A private room the server calls open by itself gets nothing | app/src/lib/vault.mjs:596 | SAFE-9 | paired | complies | test-vault.mjs |
| 16 | Administrators see a private room, without its topic, and can delete it | server/rooms.go:113 | ROOM-9 | paired | partly | find 5 |
| 17 | Deleting a room, with all in it, after a question | server/chat.go:158 | FILE-3 | paired | partly | test-shelf.sh; finds 1 and 2 |
| 18 | The last room can't be deleted | server/chat.go:158 | ROOM-8 | paired | partly | find 8 |
| 19 | A call that takes turns: raise, lower, done, next; leaving takes you out of the line | server/queue.go:108 | ROOM-6 | paired | partly | queue_test.go; find 6 |
| 20 | Whoever runs the room, or moves people there, speaks when they like | app/src/lib/conn.svelte.js:1362 | ROOM-6 | paired | complies | queue_test.go |
| 21 | Members' PC sound in a room's call; the server's owner always may | app/src/lib/VoiceBar.svelte:76 | ROOM-7 | paired | complies | read; the owner's exception (12-05) is in the line now |
| 22 | The list: rooms in the order they were made, private ones under their own heading, then direct messages | app/src/lib/Rooms.svelte:71 | ROOM-11 | undocumented | complies | read; the line is new |
| 23 | Under a private room for picked people: who's allowed in, grey while not in its call | app/src/lib/Rooms.svelte:206 | ROOM-11 | undocumented | complies | read; in the manual; the line is new |
| 24 | Calling someone makes a private room for the two, which goes when the call is over | server/social.go:237 | CALL-9 | paired | conflicts | find 1 |
| 25 | Passwords and rooms as they were before messages were locked | server/rooms.go:285 | PLANNED | ahead | complies | goes with the help for old servers (16.71) |

## What this can't see

Calls themselves, and direct messages, beyond their being rooms: their areas come later. The table wasn't tried. How hard a room's password is to guess for somebody on the server belongs to accounts and security (what it's tried on is shown to everybody who sees the room; each guess costs 600,000 rounds). Windows and the browser weren't tried.
