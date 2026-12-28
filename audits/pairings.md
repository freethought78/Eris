# Pairings: what the code does, and the decision it's there for

Kept by the Matrix (DESIGN.md 16.69), an area at a time, so that later runs only go through what changed since. Numbers are lines of DECISIONS.md.

**Done:** Files that stay (2026-12-28, at 9eef58a). **Not yet:** everything else.

## Files that stay

| What it does | Where | Decision |
|---|---|---|
| A room gets a Files tab from whoever runs it or manages files, by its ⚙ or a right-click; off again only when empty | server/shelf.go:77 | ROOM-1 |
| The owner puts the module on for the server | server/modules.go:64 | SRV-10 |
| Module off: no tab, no permissions listed, nothing to fetch; everything is there again when it is on | server/shelf.go:69 | SRV-19 |
| The first time it is on, everyone may add files | server/modules.go:82 | FILE-4 |
| Two permissions, on the server and per room: Add to Files, Manage Files | server/perms.go:73 | FILE-4 |
| Folders in folders, opened by a click, with the way back at the top | app/src/lib/FilesTab.svelte:208 | FILE-1 |
| Adding by button or by dropping, three at a time, each shown with how far it is | app/src/lib/FilesTab.svelte:75 | FILE-1 |
| Asked before sending: does it fit, or do the oldest chat files have to go | server/shelf.go:264 | ROOM-1 |
| Refused when it does not fit beside the files that stay | server/shelf.go:246 | ROOM-1 |
| Files kept stay, whatever the age set for chat files | server/chat.go:545 | ROOM-1 |
| A file sent in the chat while Files fill the limit is taken, and gone within the hour | server/chat.go:447 | ROOM-1 |
| The limit is kept to once an hour, the oldest chat files going first | server/chat.go:555 | SRV-7 |
| Renaming, moving (put down, or dragged), deleting, with a question first | app/src/lib/FilesTab.svelte:170 | FILE-1 |
| You change what you added; those who manage files, everything | server/shelf.go:409 | FILE-1 |
| A folder of yours only while it is empty | server/shelf.go:407 | FILE-1 (follows from) |
| A folder cannot go into itself | server/shelf.go:454 | FILE-1 (follows from) |
| Two of the same name: the second is numbered | app/src/lib/conn.svelte.js:1249 | FILE-6 |
| A folder for some roles only, to see or to add to; the ones in it follow | server/shelf.go:138 | FILE-2 |
| Choosing who a folder is for | app/src/lib/FilesTab.svelte:200 | FILE-2 |
| A file in such a folder cannot be fetched by others | server/shelf.go:180 | FILE-2 |
| A room that keeps files cannot be deleted | server/chat.go:166 | FILE-3 |
| A room that disappears cannot have files, nor one with files be made to; nor a direct message | server/shelf.go:88 | FILE-3 |
| The list says how big, by whom and when; ordered by name, newest or biggest | app/src/lib/FilesTab.svelte:216 | FILE-5 |
| How much is kept on the server, of how much | app/src/lib/FilesTab.svelte:253 | FILE-5 |
| Pictures, sound and video open there; anything else is saved. A drawing (SVG) is saved, never opened | app/src/lib/FilesTab.svelte:135 | FILE-5 |
| Names, kinds and keys are locked; the server sees sizes, who, when and where | app/src/lib/conn.svelte.js:1232 | SAFE-2 |
| The file itself is locked before it leaves, and goes straight to outside storage if there is one | app/src/lib/conn.svelte.js:1448 | SRV-14 |
| Largest file: as the owner set it | app/src/lib/FilesTab.svelte:79 | SRV-7 |
| Everyone who has the folder open sees a change at once | server/shelf.go:600 | FILE-1 (follows from) |
| An upload not finished after an hour is thrown away | server/chat.go:540 | SRV-7 (follows from) |
| What someone added stays when they leave, are removed or are cleared out | server/leave.go:89 | FILE-7 |
| Files is locked for a private room to those in it, the owner too | server/shelf.go:143 | ROOM-4 |
| Texts: "take them out", "until someone takes them out" | server/shelf.go:92 | PAST |
| A way for servers whose names are not locked | server/shelf.go:289 | PLANNED |
