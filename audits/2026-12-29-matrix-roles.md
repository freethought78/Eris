# The Matrix, both ways: roles and permissions (2026-12-29)

What the code does about roles and permissions, each with the decision it's there for, and whether it does what that says; then the decisions no code was found for (DESIGN.md 16.69).
**One area only:** who may do what. Run at 82d7f77; every row was *looked* at. Nothing was changed in the code.

**Read:** `server/perms.go`, `RolesPanel.svelte`, `MemberRoles.svelte`, `memberMenu.js`, `RoomDialog.svelte` and `record.mjs` whole; every place in the server and the app that asks for a permission.
**Run:** the server's own tests, the quick checks (names, who feeds whom, diagnostics), and trials of my own, not kept: 20 against the server, 4 with the signed record, and the real app with two members on hidden displays.

**Result: 39 things it does.** 30 paired with a decision, 3 follow from one, 5 were undocumented (their lines are in now, counted as asked for by the owner's word of 2026-12-28), 1 on its way out. **None unrequested.**
Do they hold? 22 comply, 12 partly, 5 conflict. The other side: PEOPLE-4, ROOM-5 and CALL-16 have their code; what's missing is under find 1.

**On the owner's server now:** no roles but *everyone*, as it began, and no room with permissions of its own. So nobody has been affected by any of this.

**Afterwards, the same day, at the owner's word: all twelve put right** (on `next`, not released). Lasting tests: `server/roles_test.go`, one more in `app/test-vault.mjs`, and 28 checks in the real app (`app/test-roles.sh`), one of them with
an Eris changed so that it speaks without the permission: nobody hears it. Not tried: a share that goes through the streaming helper ending because the permission went (one from the app itself was), Windows, the browser. The table below is as it was found.

## What's wrong: twelve finds

| | What happens | How it was seen | Goes against | I'd |
|---|---|---|---|---|
| 1 | **Taking away *Speak* or *Share screens* does nothing.** Whoever has neither can talk, be heard and share all the same, on the whole server and in one room. LiveKit held people to it; it went with 0.18.0 (12-09) and nothing took its place, though DESIGN.md says "the apps hold to them" | in the real app; the server's side tried | PEOPLE-4, ROOM-5 | the speaker's Eris keeps the microphone closed, as when taking turns, and the others' don't play them; the server refuses the share; the buttons are grey and say why (APP-1) |
| 2 | **Who may *Manage roles* can have everything short of Administrator.** They can give themselves, or anyone, a role with *Ban* or *Manage rooms* that they don't have; and take away or delete such a role | tried | PEOPLE-4: "Nobody gives what they don't have" | a role with something you can't do yourself isn't yours to give, take or delete |
| 3 | **Without *Join calls* you seem to be in the call, alone.** The server says no without a word, and Eris shows *In voice*. Taken away during a call, you stay in it and are heard; the same when the room is hidden from you. The camera is refused as silently | in the real app, and tried; the camera read | APP-1, PEOPLE-12 (the manual says it reaches people in a call straight away) | grey, with the reason; and out of the call, told why, when it's taken away |
| 4 | **On a locked server (all of them now), *Remove*, *Ban* and inviting only count when an administrator gives or takes them,** as every Eris checks the signed record. Given by someone who only manages roles, they don't work, and the message is "entry 9 is by someone who may not do that". Taken away by them, they stay in force: somebody without the role any more shut a member out of the messages, by way of their own app's code | tried | SAFE-2, PEOPLE-4 | roles holding one of those three are for administrators to give, take and change, and Eris says so beforehand; the server refuses a removal by someone who may not |
| 5 | **A room's own setting for *Move members* does nothing** for moving, whether ✓ or ✕; it only counts for passing on turns | tried | ROOM-5, CALL-16 | ask the rooms concerned: the one they're taken from and the one they go to |
| 6 | **@everyone allowed in one room only reaches nobody:** it's sent, but the others' Eris looks at the server-wide permission and doesn't mark it | in the real app | ROOM-5, CHAT-6 | the server says with the message whether it counted |
| 7 | **Who manages messages can delete messages, and end polls, in rooms they can't go in:** private ones, and other people's direct messages. Not from the app as it is, only with a changed one, by trying numbers. They can't read them | tried | ROOM-9 | only where they can go in |
| 8 | **A room's owner can't change anything in it once the server's owner allowed a role something they can't do themselves,** and it half works: the new name is kept, an error shown, and nobody sees the name until later | tried | ROOM-3, ROOM-10 | what was there already may stay; check first, then save all or nothing |
| 9 | **Whoever hides their own room from everyone loses it too,** and can't undo it; only an administrator can | tried | ROOM-3 | a room is never hidden from who made it |
| 10 | **An administrator who changes a role that another administrator has too** gets "only the owner makes administrators", and the members after that one aren't signed for | tried, and read | SAFE-2 | pass over administrators, who may do it anyway |
| 11 | **Without *Attach files* a file is sent all the way and only then refused.** The + is there as if it worked | tried, and read | PEOPLE-4; no waste | grey the +, and refuse before the upload |
| 12 | Small: a new role isn't opened when it's made; `perms.go` says rooms' own permissions are for later, and has two functions for one thing (`callPerms`, `roomPerms`) | clicked, and read | | put right |

## What the owner said (12-29)

- **Find 4:** only administrators give, take or change roles that let people remove, ban or invite. (Letting others do it would mean everybody's Eris trusting them with who gets in.)
- **Which role is the highest** decides the colour and icon of a name, and is the one made last. It stays so; putting roles in order is among the ideas in PLANNED.md.

## Every row

| # | What it does | Where | Decision | How | Holds | Seen by |
|---|---|---|---|---|---|---|
| 1 | Everyone has the *everyone* role; it can't be deleted, renamed or made Administrator | server/perms.go:270 | PEOPLE-4 | paired | complies | tried |
| 2 | Making and changing a role: name, colour, icon, permissions | app/src/lib/RolesPanel.svelte:35 | PEOPLE-4 | paired | complies | clicked; find 12 |
| 3 | 23 permissions, in four groups, each with a line of explanation | server/perms.go:51 | PEOPLE-4 | paired | complies | read |
| 4 | What everyone may do on a new server | server/perms.go:84 | PEOPLE-11 | undocumented | complies | TestRolesAndPermissions; the line is new |
| 5 | In a role, nobody gives or takes a permission they don't have | server/perms.go:198 | PEOPLE-4 | paired | complies | TestRolesAndPermissions |
| 6 | Giving a member roles, from their menu or card | server/perms.go:328 | PEOPLE-4 | paired | conflicts | find 2 |
| 7 | Deleting a role | server/perms.go:270 | PEOPLE-4 | paired | conflicts | find 2 |
| 8 | A deleted role is gone everywhere, its number never used again | server/perms.go:294 | PEOPLE-4 | paired | complies | TestShelfRoleGone |
| 9 | Only the owner gives or takes Administrator | server/perms.go:198 | PEOPLE-4 | paired | complies | tried, four ways |
| 10 | *Make admin*, the shortcut | server/members.go:138 | PEOPLE-4 | paired | complies | tried |
| 11 | Administrators may do everything, but don't read private rooms they aren't in | server/perms.go:148 | ROOM-9 | paired | complies | tried; test-vault.mjs |
| 12 | A name takes the colour of the highest role, with its icon beside it, unless its owner chose colours | app/src/lib/conn.svelte.js:833 | PEOPLE-10 | undocumented | complies | read; the line is new; see the question about order |
| 13 | How far a role's temporary invites go; nobody gives more than they have | server/invites.go:55 | SRV-6 | paired | complies | test-vault.mjs |
| 14 | Powers over who is in (Administrator, removing, inviting) are signed into the community's record as they're given | app/src/lib/conn.svelte.js:1054 | SAFE-2 | follows from | conflicts | find 4 |
| 15 | A change to a role is signed for each member who has it | app/src/lib/conn.svelte.js:857 | SAFE-2 | follows from | partly | find 10 |
| 16 | Going private takes inviting away from everyone's role | server/invites.go:93 | SAFE-10 | paired | complies | test-vault.mjs |
| 17 | Permissions of a module that's off aren't shown | app/src/lib/conn.svelte.js:206 | SRV-19 | paired | complies | read |
| 18 | Files put on for the first time: everyone may add | server/modules.go:82 | FILE-4 | paired | complies | TestShelf |
| 19 | What roles from older servers lacked is added once (game packs, limits for invites) | server/perms.go:108 | PLANNED | ahead | complies | goes with the help for old servers (16.71) |
| 20 | A change of permissions reaches everybody at once | server/hub.go:964 | PEOPLE-12 | undocumented | partly | finds 1 and 3; the line is new |
| 21 | Send messages | server/hub.go:553 | PEOPLE-4 | paired | complies | read; the box says so |
| 22 | Attach files | server/hub.go:556 | PEOPLE-4 | paired | partly | find 11 |
| 23 | Add reactions | server/social.go:144 | PEOPLE-4 | paired | complies | read |
| 24 | Mention @everyone | app/src/lib/conn.svelte.js:906 | CHAT-6 | paired | partly | find 6 |
| 25 | Manage messages: delete anyone's, pin, end polls | server/chat.go:272 | CHAT-4 | paired | partly | find 7 |
| 26 | Create rooms | server/hub.go:694 | ROOM-3 | paired | complies | read |
| 27 | Manage rooms | server/rooms.go:308 | ROOM-3 | paired | complies | TestOwnRoomOverTheHub |
| 28 | Join calls | server/hub.go:405 | PEOPLE-4 | paired | partly | find 3 |
| 29 | Speak | server/perms.go:68 | PEOPLE-4 | paired | conflicts | find 1 |
| 30 | Camera | server/hub.go:853 | PEOPLE-4 | paired | partly | TestCameraFollowsTheCall; find 3 |
| 31 | Share screens and go live | server/hub.go:829 | PEOPLE-4 | paired | conflicts | find 1 |
| 32 | Move members | server/hub.go:446 | CALL-16 | paired | partly | find 5 |
| 33 | Manage tables; Manage emoji; Add game packs | server/table.go:757 | PEOPLE-4 | paired | complies | read |
| 34 | Remove and Ban members, administrators only by the owner | server/members.go:167 | PEOPLE-5 | paired | complies | read; with roles, find 4 |
| 35 | A room's own permissions, for everyone and for each role: ✓, ✕ or as the server has it | server/perms.go:457 | ROOM-5 | paired | partly | finds 1, 5 and 6 |
| 36 | How they add up: a role's ✓ over another's ✕, both over everyone's; administrators untouched | server/perms.go:457 | ROOM-10 | undocumented | complies | tried; the line is new |
| 37 | Set by the room's owner and those who manage rooms, who can't allow what they can't do | server/perms.go:490 | ROOM-10 | undocumented | partly | find 8; the line is new |
| 38 | Hiding a room from some | server/rooms.go:63 | ROOM-5 | paired | partly | TestRoomPermissions; finds 3 and 9 |
| 39 | Menus, buttons and settings show only what you may do | app/src/lib/conn.svelte.js:813 | PEOPLE-4 | follows from | partly | finds 1, 3 and 11: not in calls, nor for attaching |

## What this can't see

How rooms and members work beyond their permissions: those are the next two. The permissions of the table and of Files were only looked at where they're asked for. The browser version and Windows weren't tried; the code for this is the same there.
