# The Matrix, both ways: files that stay (2026-12-28)

The first run of the Matrix as the owner means it (DESIGN.md 16.69): each thing the code does, which decision it's there for, and whether it does what that says; then the decisions no code was found for.
**One small area only:** a room's Files tab. Run at 9eef58a; every row was *looked* at. Nothing was changed in the code.

**Read:** `server/shelf.go` (604 lines) and `app/src/lib/FilesTab.svelte` whole; what belongs to it in `conn.svelte.js`, `chat.go`, `modules.go`, `perms.go`, `leave.go`, `hub.go`, `rooms.go`, `ServerPanel.svelte`, `RoomDialog.svelte`, `Rooms.svelte`.
**Run:** the server's own tests for it, the real app with two members (`app/test-shelf.sh`: PASS), and 19 trials of my own on throwaway databases, not kept.

**Result: 34 things it does.** 20 paired with a decision, 4 follow from one, 8 were undocumented (their lines are in now, counted as asked for by the owner's word of 2026-12-28), 1 from the past, 1 on its way out. **None unrequested.**
Do they hold? 25 comply, 6 partly, 3 conflict. The other side: FILE-1 to 3, ROOM-1 and SRV-10 all have their code; no decision about Files is without.

**Afterwards, the same day, at the owner's word: all eight put right** (on `next`, not released). For 4 the owner decided: the room can be deleted, its files go with it, and whoever deletes it sees which ones before agreeing. Lasting tests: `TestShelfRoleGone`, `TestShelfFull`,
`TestRoomWithFilesDeleted`, `TestOwnRoomOverTheHub`, and 13 clicks in the real app (`app/test-shelf.mjs`). The clicking found one more: with the server's only role deleted, the window for its folder had no *Save*. The table below is as it was found.

## What's wrong: eight finds

| | What happens | How it was seen | Goes against | I'd |
|---|---|---|---|---|
| 1 | **A new role can inherit a deleted role's access.** Deleting a role leaves its number in the folders made for it, and in rooms' own permissions. The next role made can get that number. Someone given only the new role then opened the closed folder, and could manage the room's messages. And while a folder is for a role that's gone, the window for it can't take that role off | tried | FILE-2, ROOM-5 | never use a number twice; clear a deleted role out of rooms and folders; a folder left with none stays closed until someone who manages files says whom it's for |
| 2 | **A file sent in the chat vanishes when Files fill the storage.** It's taken as usual, and deleted at the next hourly clean-up. Nobody is told | tried | ROOM-1: "new files are refused" | check the limit when it's sent, and refuse with the reason |
| 3 | **Lowering the storage limit below what Files keep deletes every chat file** within the hour, without a question | tried | ROOM-1 has a warning for adding, none here | say how many go, and ask; don't go below what stays |
| 4 | **Some rooms with files can't be deleted at all:** when the module is off (there's no tab to empty them in), and a private room, by an administrator who isn't in it, though they may delete it (12-24) | tried | ROOM-9, which FILE-3 contradicts: the owner to say which wins | let the question say how many files go with it, and delete |
| 5 | **Someone who runs a room, but not rooms in general, can't change it once it keeps files,** not even its name: any change of theirs counts as making it a room that disappears. Without files the same change quietly makes a lasting room one that disappears | tried, and read (hub.go) | ROOM-3 | leave that setting as it is unless someone who manages rooms changes it |
| 6 | **An upload that takes more than an hour is thrown away** just before it's done; chat files too. At 250 MB that needs a very slow line | tried | | count from the last sign of life, or allow longer for bigger files |
| 7 | "Take out" is still said in three texts and the manual; it became *Delete* on 12-25 | read | PAST.md | reword |
| 8 | Two things of the same name can end up in one folder by moving one, on servers with locked names (all of them now). Nothing is lost | read | FILE-6 | number it in the app, as when adding |

**On the owner's server now:** Files is on, in one room, with nothing in it; no folder for a role, no permission left by a deleted role. So nobody has been affected by 1 to 4.

## Every row

| # | What it does | Where | Decision | How | Holds | Seen by |
|---|---|---|---|---|---|---|
| 1 | A room gets a Files tab from whoever runs it or manages files, by its ⚙ or a right-click; off again only when empty | server/shelf.go:77 | ROOM-1 | paired | complies | test-shelf.sh, TestShelf |
| 2 | The owner puts the module on for the server | server/modules.go:64 | SRV-10 | paired | complies | TestShelf |
| 3 | Module off: no tab, no permissions listed, nothing to fetch; everything is there again when it is on | server/shelf.go:69 | SRV-19 | undocumented | complies | tried; the line is new |
| 4 | The first time it is on, everyone may add files | server/modules.go:82 | FILE-4 | undocumented | complies | the line is new |
| 5 | Two permissions, on the server and per room: Add to Files, Manage Files | server/perms.go:73 | FILE-4 | undocumented | complies | the line is new |
| 6 | Folders in folders, opened by a click, with the way back at the top | app/src/lib/FilesTab.svelte:208 | FILE-1 | paired | complies | test-shelf.sh |
| 7 | Adding by button or by dropping, three at a time, each shown with how far it is | app/src/lib/FilesTab.svelte:75 | FILE-1 | paired | complies | test-shelf.sh; never a silent wait (16.40) |
| 8 | Asked before sending: does it fit, or do the oldest chat files have to go | server/shelf.go:264 | ROOM-1 | paired | complies | TestShelfSpace |
| 9 | Refused when it does not fit beside the files that stay | server/shelf.go:246 | ROOM-1 | paired | complies | TestShelfSpace |
| 10 | Files kept stay, whatever the age set for chat files | server/chat.go:545 | ROOM-1 | paired | complies | tried: 400 days |
| 11 | A file sent in the chat while Files fill the limit is taken, and gone within the hour | server/chat.go:447 | ROOM-1 | paired | conflicts | find 2 |
| 12 | The limit is kept to once an hour, the oldest chat files going first | server/chat.go:555 | SRV-7 | paired | partly | find 3 |
| 13 | Renaming, moving (put down, or dragged), deleting, with a question first | app/src/lib/FilesTab.svelte:170 | FILE-1 | paired | complies | test-shelf.sh |
| 14 | You change what you added; those who manage files, everything | server/shelf.go:409 | FILE-1 | paired | complies | TestShelf, test-shelf.sh |
| 15 | A folder of yours only while it is empty | server/shelf.go:407 | FILE-1 | follows from | complies | what others put in it is not yours to delete |
| 16 | A folder cannot go into itself | server/shelf.go:454 | FILE-1 | follows from | complies | its contents would be lost |
| 17 | Two of the same name: the second is numbered | app/src/lib/conn.svelte.js:1249 | FILE-6 | undocumented | partly | find 8; the line is new |
| 18 | A folder for some roles only, to see or to add to; the ones in it follow | server/shelf.go:138 | FILE-2 | paired | conflicts | find 1 |
| 19 | Choosing who a folder is for | app/src/lib/FilesTab.svelte:200 | FILE-2 | paired | partly | find 1 |
| 20 | A file in such a folder cannot be fetched by others | server/shelf.go:180 | FILE-2 | paired | complies | TestShelfOutside; held by the server, not by a key, now said in the line |
| 21 | A room that keeps files cannot be deleted | server/chat.go:166 | FILE-3 | paired | partly | find 4 |
| 22 | A room that disappears cannot have files, nor one with files be made to; nor a direct message | server/shelf.go:88 | FILE-3 | paired | partly | find 5 |
| 23 | The list says how big, by whom and when; ordered by name, newest or biggest | app/src/lib/FilesTab.svelte:216 | FILE-5 | undocumented | complies | the line is new |
| 24 | How much is kept on the server, of how much | app/src/lib/FilesTab.svelte:253 | FILE-5 | undocumented | complies | the line is new |
| 25 | Pictures, sound and video open there; anything else is saved. A drawing (SVG) is saved, never opened | app/src/lib/FilesTab.svelte:135 | FILE-5 | undocumented | complies | the line is new |
| 26 | Names, kinds and keys are locked; the server sees sizes, who, when and where | app/src/lib/conn.svelte.js:1232 | SAFE-2 | paired | complies | an unlocked name is refused (shelf.go, errNotLocked) |
| 27 | The file itself is locked before it leaves, and goes straight to outside storage if there is one | app/src/lib/conn.svelte.js:1448 | SRV-14 | paired | complies | TestShelfOutside |
| 28 | Largest file: as the owner set it | app/src/lib/FilesTab.svelte:79 | SRV-7 | paired | complies | read |
| 29 | Everyone who has the folder open sees a change at once | server/shelf.go:600 | FILE-1 | follows from | complies | test-shelf.sh; two people in one folder would act on an old list |
| 30 | An upload not finished after an hour is thrown away | server/chat.go:540 | SRV-7 | follows from | partly | find 6 |
| 31 | What someone added stays when they leave, are removed or are cleared out | server/leave.go:89 | FILE-7 | undocumented | complies | tried for a removed member, read for the others; the line is new |
| 32 | Files is locked for a private room to those in it, the owner too | server/shelf.go:143 | ROOM-4 | paired | complies | tried |
| 33 | Texts: "take them out", "until someone takes them out" | server/shelf.go:92 | PAST | from the past | conflicts | find 7 |
| 34 | A way for servers whose names are not locked | server/shelf.go:289 | PLANNED | ahead | complies | goes with the help for old servers (16.71) |

## What this can't see

The rest of Eris. Real outside storage with a room's Files (never tried by a person, as far as is known), very large files, Windows, and a phone. Finds 1 and 5 reach beyond Files, into roles and rooms; those areas weren't gone through. Decisions that aren't about
code (how we work, the live server's health) are left for a run of their own; the quick checks (names, who feeds whom, diagnostics, old updates) all pass.
