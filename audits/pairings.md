# Pairings: what the code does, and the decision it's there for

Kept by the Matrix (DESIGN.md 16.69), an area at a time, so that later runs only go through what changed since. Numbers are lines of DECISIONS.md.

**Done:** Files that stay (2026-12-28; report: `2026-12-28-matrix-files.md`; its places are those after the fixes of that day). Roles and permissions
(2026-12-29; `2026-12-29-matrix-roles.md`; places after the fixes of that day).

**Still to do, in the order Claude suggests** (one at a time, each when the owner says; the owner may pick another):

| | Area | Lines | Why there |
|---|---|---|---|
| 1 | Rooms, roles and people | ROOM, PEOPLE | two finds in Files came from here: roles that were deleted, and changing one's own room. Too big for one go: roles and permissions done 12-29; **next rooms**, then members |
| 2 | Chat | CHAT | what everybody uses most |
| 3 | Accounts, security, privacy | SAFE | before passwords and home servers are built on it |
| 4 | Servers and hosting; updates | SRV, UPD | before servers update themselves (16.71) |
| 5 | The app itself | APP | |
| 6 | Calls | CALL | |
| 7 | Sharing a screen; playing together | SHARE, PLAY | with the streaming helper; the old game window and Go Live go here (PLANNED.md, *To be taken out*) |
| 8 | The table | TABLE | last, as it may be replaced |
| 9 | Tools, tests and the website | the rules and operations | |

## Files that stay

| What it does | Where | Decision |
|---|---|---|
| A room gets a Files tab from whoever runs it or manages files, by its ⚙ or a right-click; off again only when empty | server/shelf.go:78 | ROOM-1 |
| The owner puts the module on for the server | server/modules.go:64 | SRV-10 |
| Module off: no tab, no permissions listed, nothing to fetch; everything is there again when it is on | server/shelf.go:70 | SRV-19 |
| The first time it is on, everyone may add files | server/modules.go:82 | FILE-4 |
| Two permissions, on the server and per room: Add to Files, Manage Files | server/perms.go:73 | FILE-4 |
| Folders in folders, opened by a click, with the way back at the top | app/src/lib/FilesTab.svelte:209 | FILE-1 |
| Adding by button or by dropping, three at a time, each shown with how far it is | app/src/lib/FilesTab.svelte:75 | FILE-1 |
| Asked before sending: does it fit, or do the oldest chat files have to go | server/shelf.go:290 | ROOM-1 |
| Refused when it does not fit beside the files that stay | server/shelf.go:272 | ROOM-1 |
| Files kept stay, whatever the age set for chat files | server/chat.go:555 | ROOM-1 |
| A file sent in the chat while Files fill the limit is taken, and gone within the hour | server/chat.go:453 | ROOM-1 |
| The limit is kept to once an hour, the oldest chat files going first | server/chat.go:565 | SRV-7 |
| Renaming, moving (put down, or dragged), deleting, with a question first | app/src/lib/FilesTab.svelte:170 | FILE-1 |
| You change what you added; those who manage files, everything | server/shelf.go:449 | FILE-1 |
| A folder of yours only while it is empty | server/shelf.go:447 | FILE-1 (follows from) |
| A folder cannot go into itself | server/shelf.go:496 | FILE-1 (follows from) |
| Two of the same name: the second is numbered | app/src/lib/conn.svelte.js:1269 | FILE-6 |
| A folder for some roles only, to see or to add to; the ones in it follow | server/shelf.go:164 | FILE-2 |
| Choosing who a folder is for | app/src/lib/FilesTab.svelte:201 | FILE-2 |
| A file in such a folder cannot be fetched by others | server/shelf.go:206 | FILE-2 |
| Deleting a room shows the files it keeps, and deletes them with it | server/chat.go:157 | FILE-3 |
| A room that disappears cannot have files, nor one with files be made to; nor a direct message | server/shelf.go:89 | FILE-3 |
| The list says how big, by whom and when; ordered by name, newest or biggest | app/src/lib/FilesTab.svelte:217 | FILE-5 |
| How much is kept on the server, of how much | app/src/lib/FilesTab.svelte:254 | FILE-5 |
| Pictures, sound and video open there; anything else is saved. A drawing (SVG) is saved, never opened | app/src/lib/FilesTab.svelte:135 | FILE-5 |
| Names, kinds and keys are locked; the server sees sizes, who, when and where | app/src/lib/conn.svelte.js:1234 | SAFE-2 |
| The file itself is locked before it leaves, and goes straight to outside storage if there is one | app/src/lib/conn.svelte.js:1475 | SRV-14 |
| Largest file: as the owner set it | app/src/lib/FilesTab.svelte:79 | SRV-7 |
| Everyone who has the folder open sees a change at once | server/shelf.go:698 | FILE-1 (follows from) |
| An upload never finished is thrown away after an hour and the time it may take | server/chat.go:549 | SRV-7 (follows from) |
| What someone added stays when they leave, are removed or are cleared out | server/leave.go:89 | FILE-7 |
| Files is locked for a private room to those in it, the owner too | server/shelf.go:169 | ROOM-4 |
| A way for servers whose names are not locked | server/shelf.go:329 | PLANNED |
| A deleted role goes out of folders and rooms; no number is given twice | server/perms.go:294 | PEOPLE-4 |
| A chat file with no room beside the files that stay is refused | server/shelf.go:301 | ROOM-1 |
| Lowering the total asks first, and never goes below what stays | server/control.go:192 | SRV-7 |

## Roles and permissions

| What it does | Where | Decision |
|---|---|---|
| Everyone has the *everyone* role; it can't be deleted, renamed or made Administrator | server/perms.go:280 | PEOPLE-4 |
| Making and changing a role: name, colour, icon, permissions | app/src/lib/RolesPanel.svelte:36 | PEOPLE-4 |
| 23 permissions, in four groups, each with a line of explanation | server/perms.go:51 | PEOPLE-4 |
| What everyone may do on a new server | server/perms.go:91 | PEOPLE-11 |
| In a role, nobody gives or takes a permission they don't have | server/perms.go:205 | PEOPLE-4 |
| Giving a member roles, from their menu or card | server/perms.go:357 | PEOPLE-4 |
| Deleting a role | server/perms.go:341 | PEOPLE-4 |
| A deleted role is gone everywhere, its number never used again | server/perms.go:307 | PEOPLE-4 |
| Only the owner gives or takes Administrator | server/perms.go:205 | PEOPLE-4 |
| *Make admin*, the shortcut | server/members.go:138 | PEOPLE-4 |
| Administrators may do everything, but don't read private rooms they aren't in | server/perms.go:155 | ROOM-9 |
| A name takes the colour of the highest role, with its icon beside it, unless its owner chose colours | app/src/lib/conn.svelte.js:847 | PEOPLE-10 |
| How far a role's temporary invites go; nobody gives more than they have | server/perms.go:205 | SRV-6 |
| Powers over who is in (Administrator, removing, inviting) are signed into the community's record as they're given | app/src/lib/conn.svelte.js:1068 | SAFE-2 (follows from) |
| A change to a role is signed for each member who has it | app/src/lib/conn.svelte.js:873 | SAFE-2 (follows from) |
| Going private takes inviting away from everyone's role | server/invites.go:87 | SAFE-10 |
| Permissions of a module that's off aren't shown | app/src/lib/conn.svelte.js:206 | SRV-19 |
| Files put on for the first time: everyone may add | server/modules.go:82 | FILE-4 |
| What roles from older servers lacked is added once (game packs, limits for invites) | server/perms.go:107 | PLANNED |
| A change of permissions reaches everybody at once | server/hub.go:1046 | PEOPLE-12 |
| Send messages | server/hub.go:580 | PEOPLE-4 |
| Attach files | server/chat.go:369 | PEOPLE-4 |
| Add reactions | server/social.go:144 | PEOPLE-4 |
| Mention @everyone | server/chat.go:342 | CHAT-6 |
| Manage messages: delete anyone's, pin, end polls | server/chat.go:273 | CHAT-4 |
| Create rooms | server/hub.go:721 | ROOM-3 |
| Manage rooms | server/rooms.go:308 | ROOM-3 |
| Join calls | server/hub.go:409 | PEOPLE-4 |
| Speak | app/src/lib/voice.svelte.js:1161 | PEOPLE-4 |
| Camera | server/hub.go:908 | PEOPLE-4 |
| Share screens and go live | server/hub.go:870 | PEOPLE-4 |
| Move members | server/hub.go:473 | CALL-16 |
| Manage tables; Manage emoji; Add game packs | server/table.go:757 | PEOPLE-4 |
| Remove and Ban members, administrators only by the owner | server/members.go:167 | PEOPLE-5 |
| A room's own permissions, for everyone and for each role: ✓, ✕ or as the server has it | server/perms.go:488 | ROOM-5 |
| How they add up: a role's ✓ over another's ✕, both over everyone's; administrators untouched | server/perms.go:488 | ROOM-10 |
| Set by the room's owner and those who manage rooms, who can't allow what they can't do | server/perms.go:525 | ROOM-10 |
| Hiding a room from some | server/rooms.go:63 | ROOM-5 |
| Menus, buttons and settings show only what you may do | app/src/lib/conn.svelte.js:814 | PEOPLE-4 (follows from) |
| A role that allows more than you may do isn't yours to give, take or delete; removing, banning, inviting only by administrators | server/perms.go:341 | PEOPLE-4 |
