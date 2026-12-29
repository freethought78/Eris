package main

// Roles and permissions, after Discord's (Dev Notes #81-82): named,
// coloured roles, each a set of permissions. Everyone has the "everyone"
// role; members get more. What a member may do is everything their roles
// allow together. The owner may do everything, and so may admins (the
// older role, kept: an admin is a member with Administrator). A room can have
// permissions of its own on top (below).

import (
	"errors"
	"strconv"
	"strings"
)

// Perm is a set of permissions.
type Perm uint64

const (
	PermSend Perm = 1 << iota
	PermAttach
	PermReact
	PermMentionEveryone
	PermCreateRooms
	PermConnect
	PermSpeak
	PermVideo
	PermShare
	PermManageMessages
	PermManageRooms
	PermManageTables
	PermManageEmoji
	PermRemove
	PermBan
	PermManageRoles
	PermAdmin
	// Added later: always after the ones before, so saved roles keep their
	// meaning (a role's permissions are stored as these bits).
	PermMove     // move people between rooms' calls (Dev Notes #102)
	PermView     // see a room and go in: everyone has it, unless a room takes it away
	PermAddPacks // add game packs to the server's library (packs.go)
	PermAddShelf // add files to a room's files (shelf.go)
	PermManageShelf
	PermInvite        // make invites that end by themselves, within the role's limits (invites.go)
	PermInviteForever // and ones that don't

	permAll = PermInviteForever<<1 - 1
)

// The permissions as the app shows them, in groups.
var permList = []struct {
	Bit   Perm   `json:"bit"`
	Key   string `json:"key"`
	Group string `json:"group"`
	Name  string `json:"name"`
	Help  string `json:"help"`
}{
	{PermSend, "send", "Messages", "Send messages", "Write in rooms and direct messages."},
	{PermAttach, "attach", "Messages", "Attach files", "Pictures, videos and other files."},
	{PermReact, "react", "Messages", "Add reactions", ""},
	{PermMentionEveryone, "everyone", "Messages", "Mention @everyone", "A message to everyone, which they're told about."},
	{PermManageMessages, "messages", "Messages", "Manage messages", "Delete anyone's messages."},
	{PermCreateRooms, "createrooms", "Rooms", "Create rooms", "Their rooms vanish when everyone has left."},
	{PermManageRooms, "rooms", "Rooms", "Manage rooms", "Add rooms that stay; change and delete any they can go in. Who's in a private room is for its maker to say."},
	{PermManageTables, "tables", "Rooms", "Manage tables", "Put a table in any room, reset it or take it away."},
	{PermManageEmoji, "emoji", "Rooms", "Manage emoji", "Remove anyone's server emoji."},
	{PermConnect, "connect", "Voice and video", "Join calls", ""},
	{PermSpeak, "speak", "Voice and video", "Speak", "Without it, they listen only."},
	{PermVideo, "video", "Voice and video", "Camera", ""},
	{PermShare, "share", "Voice and video", "Share screens and go live", "Screen shares and Play Together."},
	{PermMove, "move", "Voice and video", "Move members", "Drag people from one room's call to another's."},
	{PermAddPacks, "packs", "Rooms", "Add game packs", "Add games to the server's library for everyone's tables."},
	{PermAddShelf, "addfiles", "Rooms", "Add to Files", "Put files and folders in a room's Files, where they stay. They can delete their own."},
	{PermManageShelf, "managefiles", "Rooms", "Manage Files", "Give rooms a Files tab; rename, move and delete anyone's files; choose who a folder is for."},
	{PermInvite, "invite", "Members", "Make temporary invites", "Links that let new people join, for a while. On a private server invites are the only way in."},
	{PermInviteForever, "forever", "Members", "Make permanent invites", "Links that go on until someone takes them back, for as many people as they like."},
	{PermRemove, "remove", "Members", "Remove members", "They can join again with the link."},
	{PermBan, "ban", "Members", "Ban members", "Their internet address can't join again."},
	{PermManageRoles, "roles", "Members", "Manage roles", "Make, change and give roles below Administrator."},
	{PermAdmin, "admin", "Members", "Administrator", "Everything but reading private rooms they aren't in. Only the owner gives it."},
}

// permsSigned count only once an administrator has signed them into the
// community's record, which every app goes by (DESIGN.md 16.63): so only
// administrators give, take or change them (the owner, 2026-12-29).
const permsSigned = PermRemove | PermBan | PermInvite | PermInviteForever

var errSigned = errors.New("only administrators decide who may remove, ban or invite people")

// What everyone may do on a new server.
const defaultEveryone = PermSend | PermAttach | PermReact | PermCreateRooms | PermConnect | PermSpeak | PermVideo | PermShare | PermAddPacks | PermInvite // (one person for a day; not on a private server: noFreeInvites)

// Role is a named set of permissions.
type Role struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`          // "#rrggbb" or ""
	Icon     string `json:"icon,omitempty"` // an emoji beside its members' names
	Position int    `json:"position"`
	Perms    Perm   `json:"perms"`
	Everyone bool   `json:"everyone,omitempty"` // the role everyone has
	// How far its temporary invites go: the longest, and for how many people (0: any).
	InviteHours int `json:"invite_hours"`
	InviteUses  int `json:"invite_uses"`
}

func (s *Store) initRoles() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS roles (
		id INTEGER PRIMARY KEY, name TEXT NOT NULL, color TEXT NOT NULL DEFAULT '', position INTEGER NOT NULL DEFAULT 0,
		perms INTEGER NOT NULL, everyone INTEGER NOT NULL DEFAULT 0);
		CREATE TABLE IF NOT EXISTS member_roles (member_id INTEGER NOT NULL, role_id INTEGER NOT NULL, PRIMARY KEY (member_id, role_id))`); err != nil {
		return err
	}
	// Limits for invites (2026-12-25). Roles that could make them already had none.
	if _, err := s.db.Exec(`ALTER TABLE roles ADD COLUMN invite_hours INTEGER NOT NULL DEFAULT 24`); err == nil {
		if _, err := s.db.Exec(`ALTER TABLE roles ADD COLUMN invite_uses INTEGER NOT NULL DEFAULT 1`); err != nil {
			return err
		}
		if _, err := s.db.Exec(`UPDATE roles SET invite_hours = 0, invite_uses = 0 WHERE perms & ? != 0`, int64(PermInvite)); err != nil {
			return err
		}
	} else if !strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM roles WHERE everyone = 1`).Scan(&n)
	if n == 0 {
		_, err := s.db.Exec(`INSERT INTO roles (name, perms, everyone, position) VALUES ('everyone', ?, 1, 0)`, int64(defaultEveryone))
		return err
	}
	return nil
}

// Roles lists the roles, everyone's first, then by position.
func (s *Store) Roles() ([]Role, error) {
	rows, err := s.db.Query(`SELECT id, name, color, position, perms, everyone, icon, invite_hours, invite_uses FROM roles ORDER BY everyone DESC, position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		var r Role
		var p int64
		if err := rows.Scan(&r.ID, &r.Name, &r.Color, &r.Position, &p, &r.Everyone, &r.Icon, &r.InviteHours, &r.InviteUses); err != nil {
			return nil, err
		}
		r.Perms = Perm(p)
		out = append(out, r)
	}
	return out, rows.Err()
}

// perms is everything m may do.
func (s *Store) perms(m Member) Perm {
	if m.Role == "owner" || m.Role == "admin" {
		return permAll
	}
	var p int64
	rows, err := s.db.Query(`SELECT r.perms FROM roles r JOIN member_roles x ON x.role_id = r.id WHERE x.member_id = ?
		UNION SELECT perms FROM roles WHERE everyone = 1`, m.ID)
	if err == nil {
		for rows.Next() {
			var v int64
			if rows.Scan(&v) == nil {
				p |= v
			}
		}
		rows.Close()
	}
	if Perm(p)&PermAdmin != 0 {
		return permAll
	}
	return Perm(p) | PermView // seeing rooms is everyone's, unless a room says otherwise
}

// can says whether m may do something.
func (s *Store) can(m Member, p Perm) bool { return s.perms(m)&p == p }

// isAdmin: the owner, admins, and members with Administrator: they see
// every room and outrank the rest.
func (s *Store) isAdmin(m Member) bool { return s.can(m, PermAdmin) }

// memberRoles fills members' role lists.
func (s *Store) memberRoles(ms []Member) {
	for i := range ms {
		ms[i].Roles = s.rolesOf(ms[i].ID)
	}
}

func (s *Store) rolesOf(id int64) []int64 {
	var list string
	_ = s.db.QueryRow(`SELECT COALESCE(group_concat(role_id), '') FROM member_roles WHERE member_id = ?`, id).Scan(&list)
	out := []int64{}
	for _, f := range strings.Split(list, ",") {
		if v, err := strconv.ParseInt(f, 10, 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// SaveRole makes (ID 0) or changes a role. Administrator stays the owner's
// to give, and nobody gives permissions they don't have themselves.
func (s *Store) SaveRole(by Member, r Role) (Role, error) {
	if !s.can(by, PermManageRoles) {
		return Role{}, errors.New("you can't manage roles here")
	}
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || len([]rune(r.Name)) > 32 {
		return Role{}, errors.New("a role's name is 1 to 32 letters")
	}
	if r.Color != "" && (len(r.Color) != 7 || r.Color[0] != '#') {
		return Role{}, errors.New("a colour is like #3fa7d6")
	}
	var err error
	if r.Icon, err = cleanIcon(r.Icon); err != nil {
		return Role{}, err
	}
	r.Perms &= permAll
	mine := s.perms(by)
	var old Perm
	var everyone bool
	if r.ID != 0 {
		var p int64
		if err := s.db.QueryRow(`SELECT perms, everyone FROM roles WHERE id = ?`, r.ID).Scan(&p, &everyone); err != nil {
			return Role{}, errNotFound
		}
		old = Perm(p)
	}
	changed := r.Perms ^ old
	if changed&PermAdmin != 0 && by.Role != "owner" {
		return Role{}, errors.New("only the owner gives or takes Administrator")
	}
	if everyone && r.Perms&PermAdmin != 0 {
		return Role{}, errors.New("everyone can't be Administrator")
	}
	if changed&^mine != 0 {
		return Role{}, errors.New("you can't give or take permissions you don't have")
	}
	if r.InviteHours < 0 || r.InviteHours > maxInviteHours || r.InviteUses < 0 || r.InviteUses > maxInviteUses {
		return Role{}, errors.New("an invite lasts up to a year and up to 1,000 uses")
	}
	if changed&permsSigned != 0 && mine&PermAdmin == 0 {
		return Role{}, errSigned
	}
	if r.Perms&PermInvite == 0 { // (as it begins, for when it's given)
		r.InviteHours, r.InviteUses = 24, 1
	} else if mine&PermAdmin == 0 { // (how far they go is part of it)
		var hours, uses int
		if s.db.QueryRow(`SELECT invite_hours, invite_uses FROM roles WHERE id = ?`, r.ID).Scan(&hours, &uses) != nil || hours != r.InviteHours || uses != r.InviteUses {
			return Role{}, errSigned
		}
	}
	if r.ID == 0 {
		var pos int
		_ = s.db.QueryRow(`SELECT COALESCE(MAX(position), 0) + 1 FROM roles`).Scan(&pos)
		// A number of its own, never one a deleted role had: whatever still
		// named that one would be this one's.
		_ = s.db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM roles`).Scan(&r.ID)
		r.ID = max(r.ID, s.Settings().LastRole) + 1
		if err := s.UpdateSettings(func(st *Settings) error { st.LastRole = r.ID; return nil }); err != nil {
			return Role{}, err
		}
		if _, err := s.db.Exec(`INSERT INTO roles (id, name, color, position, perms, icon, invite_hours, invite_uses) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, r.ID, r.Name, r.Color, pos, int64(r.Perms), r.Icon, r.InviteHours, r.InviteUses); err != nil {
			return Role{}, err
		}
		r.Position = pos
		return r, nil
	}
	if everyone {
		r.Name = "everyone" // its name stays
	}
	_, err = s.db.Exec(`UPDATE roles SET name = ?, color = ?, perms = ?, icon = ?, invite_hours = ?, invite_uses = ? WHERE id = ?`, r.Name, r.Color, int64(r.Perms), r.Icon, r.InviteHours, r.InviteUses, r.ID)
	r.Everyone = everyone
	return r, err
}

// DeleteRole removes a role (not everyone's) from the server and its members.
func (s *Store) DeleteRole(by Member, id int64) error {
	if !s.can(by, PermManageRoles) {
		return errors.New("you can't manage roles here")
	}
	var p int64
	var everyone bool
	if err := s.db.QueryRow(`SELECT perms, everyone FROM roles WHERE id = ?`, id).Scan(&p, &everyone); err != nil {
		return errNotFound
	}
	if everyone {
		return errors.New("everyone's role stays")
	}
	if Perm(p)&PermAdmin != 0 && by.Role != "owner" {
		return errors.New("only the owner removes an Administrator role")
	}
	if err := s.mayHandle(by, Perm(p)); err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM roles WHERE id = ?`, id); err != nil {
		return err
	}
	return s.tidyRoles()
}

// tidyRoles takes roles that are gone out of whatever still names them:
// members, rooms' own permissions, and folders (shelf.go). Also at the start,
// for those deleted before this did it.
func (s *Store) tidyRoles() error {
	if _, err := s.db.Exec(`DELETE FROM member_roles WHERE role_id NOT IN (SELECT id FROM roles);
		DELETE FROM room_perms WHERE role_id NOT IN (SELECT id FROM roles)`); err != nil {
		return err
	}
	type folder struct {
		id       int64
		see, put string
	}
	var all []folder
	rows, err := s.db.Query(`SELECT id, see, put FROM shelf WHERE see != '' OR put != ''`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var f folder
		if err := rows.Scan(&f.id, &f.see, &f.put); err != nil {
			rows.Close()
			return err
		}
		all = append(all, f)
	}
	rows.Close()
	for _, f := range all {
		see, put := s.knownRoles(roleList(f.see)), s.knownRoles(roleList(f.put))
		if _, err := s.db.Exec(`UPDATE shelf SET see = ?, put = ? WHERE id = ?`, roleText(see), roleText(put), f.id); err != nil {
			return err
		}
	}
	return nil
}

// mayHandle: whether by may give, take or delete a role with these
// permissions: nobody gives or takes what they don't have.
func (s *Store) mayHandle(by Member, p Perm) error {
	mine := s.perms(by)
	switch {
	case mine&PermAdmin != 0:
		return nil
	case p&permsSigned != 0:
		return errSigned
	case p&^mine != 0:
		return errors.New("that role allows more than you may do yourself")
	}
	return nil
}

// SetMemberRoles gives a member exactly these roles. Roles with
// Administrator are the owner's to give or take, and nobody gives or takes
// one that allows more than they may do (mayHandle).
func (s *Store) SetMemberRoles(by Member, id int64, roles []int64) (Member, error) {
	if !s.can(by, PermManageRoles) {
		return Member{}, errors.New("you can't give roles here")
	}
	m, ok := s.ByID(id)
	if !ok {
		return Member{}, errNotFound
	}
	if m.Role == "owner" {
		return Member{}, errors.New("the owner has every permission already")
	}
	permsOf := func(rid int64) Perm {
		var p int64
		_ = s.db.QueryRow(`SELECT perms FROM roles WHERE id = ? AND everyone = 0`, rid).Scan(&p)
		return Perm(p)
	}
	admin := func(rid int64) bool { return permsOf(rid)&PermAdmin != 0 }
	want := map[int64]bool{}
	for _, r := range roles {
		var n int
		if s.db.QueryRow(`SELECT COUNT(*) FROM roles WHERE id = ? AND everyone = 0`, r).Scan(&n) == nil && n == 1 {
			want[r] = true
		}
	}
	have := map[int64]bool{}
	for _, r := range s.rolesOf(id) {
		have[r] = true
	}
	for r := range want {
		if !have[r] && admin(r) && by.Role != "owner" {
			return Member{}, errors.New("only the owner gives Administrator")
		}
	}
	for r := range have {
		if !want[r] && admin(r) && by.Role != "owner" {
			return Member{}, errors.New("only the owner takes Administrator away")
		}
	}
	if s.isAdmin(m) && by.Role != "owner" && m.ID != by.ID {
		return Member{}, errors.New("only the owner changes an administrator's roles")
	}
	for _, x := range []struct{ now, then map[int64]bool }{{want, have}, {have, want}} { // given, and taken
		for r := range x.now {
			if x.then[r] {
				continue
			}
			if err := s.mayHandle(by, permsOf(r)); err != nil {
				return Member{}, err
			}
		}
	}
	s.db.Exec(`DELETE FROM member_roles WHERE member_id = ?`, id)
	for r := range want {
		s.db.Exec(`INSERT INTO member_roles (member_id, role_id) VALUES (?, ?)`, id, r)
	}
	m.Roles = s.rolesOf(id)
	return m, nil
}

// --- Per-room permissions (Discord's channel overrides) ---
//
// A room can allow or deny permissions for the everyone role and for each
// role, on top of the server-wide ones: first everyone's settings, then the
// member's roles' together (an allow wins over a deny between roles, as on
// Discord). Administrators aren't affected. The room-level permissions are
// the ones that make sense for one room: seeing it, messages, files,
// reactions, @everyone, managing its messages and table, and its call.
const roomPermsMask = PermView | PermSend | PermAttach | PermReact | PermMentionEveryone | PermManageMessages |
	PermManageTables | PermConnect | PermSpeak | PermVideo | PermShare | PermMove |
	PermAddShelf | PermManageShelf

// roomPermList: the permissions a room can change, for its settings.
func roomPermList() []any {
	out := []any{map[string]any{"bit": PermView, "key": "view", "group": "Room", "name": "See the room",
		"help": "Without it, the room is hidden from them. The server does the hiding: for a room nobody else can read at all, make it private."}}
	for _, p := range permList {
		if p.Bit&roomPermsMask != 0 {
			out = append(out, permView(p.Bit, p.Key, p.Group, p.Name, p.Help))
		}
	}
	return out
}

// permView: a permission as apps list it, with the module it's about, if any
// (modules.go), so that one whose module is off isn't shown; signed: only
// administrators give it (permsSigned).
func permView(bit Perm, key, group, name, help string) map[string]any {
	return map[string]any{"bit": bit, "key": key, "group": group, "name": name, "help": help, "module": moduleOf(key), "signed": bit&permsSigned != 0}
}

func permViews() []any {
	out := []any{}
	for _, p := range permList {
		out = append(out, permView(p.Bit, p.Key, p.Group, p.Name, p.Help))
	}
	return out
}

// RoomPerm is one role's settings in one room.
type RoomPerm struct {
	Role  int64 `json:"role"`
	Allow Perm  `json:"allow"`
	Deny  Perm  `json:"deny"`
}

func (s *Store) initRoomPerms() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS room_perms (room_id INTEGER NOT NULL, role_id INTEGER NOT NULL,
		allow INTEGER NOT NULL, deny INTEGER NOT NULL, PRIMARY KEY (room_id, role_id))`)
	return err
}

// RoomPerms lists a room's settings.
func (s *Store) RoomPerms(roomID int64) []RoomPerm {
	rows, err := s.db.Query(`SELECT role_id, allow, deny FROM room_perms WHERE room_id = ?`, roomID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []RoomPerm{}
	for rows.Next() {
		var r RoomPerm
		var a, d int64
		if rows.Scan(&r.Role, &a, &d) == nil {
			r.Allow, r.Deny = Perm(a), Perm(d)
			out = append(out, r)
		}
	}
	return out
}

// roomPerms: what m may do in a room.
func (s *Store) roomPerms(m Member, roomID int64) Perm {
	p := s.perms(m)
	if p&PermAdmin != 0 || roomID == 0 {
		return p
	}
	over := s.RoomPerms(roomID)
	if len(over) == 0 {
		return p
	}
	var everyone int64
	_ = s.db.QueryRow(`SELECT id FROM roles WHERE everyone = 1`).Scan(&everyone)
	mine := map[int64]bool{}
	for _, id := range s.rolesOf(m.ID) {
		mine[id] = true
	}
	var allow, deny Perm
	for _, o := range over {
		if o.Role == everyone {
			p = (p &^ o.Deny) | o.Allow
		} else if mine[o.Role] {
			allow |= o.Allow
			deny |= o.Deny
		}
	}
	p = (p &^ deny) | allow
	if p&PermView == 0 && s.RoomOwner(roomID) == m.ID {
		p |= PermView // never hidden from who made it, or they couldn't undo it
	}
	return p
}

// canIn says whether m may do something in a room.
func (s *Store) canIn(m Member, roomID int64, p Perm) bool { return s.roomPerms(m, roomID)&p == p }

// checkRoomPerms: whether by may give a room these settings (roomID 0: one
// being made). Nobody allows what they can't do themselves (administrators
// can do everything); what somebody who could has allowed there may stay.
func (s *Store) checkRoomPerms(by Member, roomID int64, list []RoomPerm) error {
	mine := s.perms(by)
	if mine&PermAdmin != 0 {
		return nil
	}
	was := map[int64]Perm{}
	for _, r := range s.RoomPerms(roomID) {
		was[r.Role] = r.Allow
	}
	for _, r := range list {
		if r.Allow&roomPermsMask&^mine&^was[r.Role] != 0 {
			return errors.New("you can't allow what you can't do yourself")
		}
	}
	return nil
}

// SetRoomPerms replaces a room's settings, for those who can change the room
// (checkRoomPerms).
func (s *Store) SetRoomPerms(by Member, roomID int64, list []RoomPerm) error {
	if !s.roomExists(roomID) || !s.canChangeRoom(by, roomID) {
		return errors.New("only those who can change this room set its permissions")
	}
	if err := s.checkRoomPerms(by, roomID, list); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM room_perms WHERE room_id = ?`, roomID); err != nil {
		return err
	}
	for _, r := range list {
		r.Allow &= roomPermsMask
		r.Deny &= roomPermsMask &^ r.Allow
		var n int
		if tx.QueryRow(`SELECT COUNT(*) FROM roles WHERE id = ?`, r.Role).Scan(&n) != nil || n == 0 {
			continue
		}
		if r.Allow == 0 && r.Deny == 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO room_perms (room_id, role_id, allow, deny) VALUES (?, ?, ?, ?)`, roomID, r.Role, int64(r.Allow), int64(r.Deny)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
