package main

import (
	"net/http/httptest"
	"testing"
	"time"
)

// What the Matrix of 2026-12-29 found in roles (audits/2026-12-29-matrix-roles.md).

// Nobody gives, takes or deletes a role that allows more than they may do;
// who may remove, ban or invite is administrators' to say.
func TestRolesBeyondYourOwn(t *testing.T) {
	s, owner, mgr := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	role := func(name string, p Perm) Role {
		r, err := s.SaveRole(owner, Role{Name: name, Perms: p})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	give := func(by Member, id int64, roles ...Role) error {
		ids := []int64{}
		for _, r := range roles {
			ids = append(ids, r.ID)
		}
		_, err := s.SetMemberRoles(by, id, ids)
		return err
	}
	manager, rooms, plain := role("Manager", PermManageRoles|PermBan|PermInvite), role("Rooms", PermManageRooms), role("Plain", PermReact)
	bans := role("Bans", PermBan)
	if err := give(owner, mgr.ID, manager); err != nil {
		t.Fatal(err)
	}
	mgr, _ = s.ByID(mgr.ID)
	if give(mgr, mgr.ID, manager, rooms) == nil || give(mgr, third.ID, rooms) == nil {
		t.Fatal("gave a role that allows more than their own")
	}
	if give(mgr, third.ID, bans) == nil {
		t.Fatal("gave Ban without being an administrator, though they have it")
	}
	if err := give(mgr, third.ID, plain); err != nil {
		t.Fatal("couldn't give a role within their own: ", err)
	}
	if err := give(owner, third.ID, rooms, bans, plain); err != nil {
		t.Fatal(err)
	}
	if give(mgr, third.ID, bans, plain) == nil || give(mgr, third.ID, rooms, plain) == nil {
		t.Fatal("took a role they may not give")
	}
	if err := give(mgr, third.ID, rooms, bans); err != nil {
		t.Fatal("couldn't take their own kind, leaving the others: ", err)
	}
	if s.DeleteRole(mgr, rooms.ID) == nil || s.DeleteRole(mgr, bans.ID) == nil {
		t.Fatal("deleted a role that allows more than their own")
	}
	if err := s.DeleteRole(mgr, plain.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveRole(mgr, Role{Name: "x", Perms: PermInvite, InviteHours: 24, InviteUses: 1}); err == nil {
		t.Fatal("made a role that invites")
	}
	manager.Name, manager.InviteHours, manager.InviteUses = "Managers", 24, 1
	if _, err := s.SaveRole(mgr, manager); err == nil {
		t.Fatal("changed how far invites go")
	}
	manager.InviteHours, manager.InviteUses = 0, 0
	if _, err := s.SaveRole(mgr, manager); err != nil {
		t.Fatal("couldn't change a role's name: ", err)
	}
	admin := role("Admins", PermAdmin)
	if err := give(owner, mgr.ID, admin); err != nil {
		t.Fatal(err)
	}
	mgr, _ = s.ByID(mgr.ID)
	if err := give(mgr, third.ID, rooms); err != nil {
		t.Fatal("an administrator couldn't take Ban: ", err)
	}
}

// Messages are managed only where one can go in; a hidden room stays its
// maker's; what somebody who could has allowed in a room may stay.
func TestRoomsOfYourOwn(t *testing.T) {
	s, owner, other := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	roles, _ := s.Roles()
	everyone := roles[0].ID
	mod, _ := s.SaveRole(owner, Role{Name: "Mod", Perms: PermManageMessages})
	s.SetMemberRoles(owner, other.ID, []int64{mod.ID})
	other, _ = s.ByID(other.ID)
	dm, _ := s.OpenDM(owner, third.ID)
	inner, _ := s.CreateRoom(owner, RoomSettings{Name: "inner", Private: "list"})
	for _, room := range []int64{dm, inner} {
		m, err := s.AddMessage(owner, room, "ours", nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.DeleteMessage(other, m.ID); err == nil {
			t.Fatal("deleted a message in a room they can't go in")
		}
		if _, _, err := s.EndPoll(other, m.ID); err == nil {
			t.Fatal("ended a poll there")
		}
	}
	m, _ := s.AddMessage(owner, 1, "to all", nil, 0)
	if _, err := s.DeleteMessage(other, m.ID); err != nil {
		t.Fatal(err)
	}

	mine, _ := s.CreateRoom(third, RoomSettings{Name: "mine"})
	if err := s.SetRoomPerms(third, mine, []RoomPerm{{Role: everyone, Deny: PermView}}); err != nil {
		t.Fatal(err)
	}
	if !s.CanAccess(third, mine) || s.CanAccess(other, mine) {
		t.Fatal("a hidden room: its maker sees it, others don't")
	}
	if err := s.SetRoomPerms(owner, mine, []RoomPerm{{Role: mod.ID, Allow: PermManageMessages}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRoomPerms(third, mine, []RoomPerm{{Role: mod.ID, Allow: PermManageMessages}, {Role: everyone, Deny: PermAttach}}); err != nil {
		t.Fatal("the owner's allow kept the room's maker from changing it: ", err)
	}
	if s.SetRoomPerms(third, mine, []RoomPerm{{Role: everyone, Allow: PermManageMessages}}) == nil {
		t.Fatal("allowed what they can't do")
	}

	// @everyone counts where it's allowed, and the message says so.
	if err := s.SetRoomPerms(owner, 1, []RoomPerm{{Role: everyone, Allow: PermMentionEveryone}}); err != nil {
		t.Fatal(err)
	}
	here, _ := s.AddMessage(third, 1, "@everyone", nil, 0)
	there, _ := s.AddMessage(third, mine, "@everyone", nil, 0)
	h1, _ := s.History(1, 0, 10)
	h2, _ := s.History(mine, 0, 10)
	if !here.Everyone || there.Everyone || !h1[len(h1)-1].Everyone || h2[len(h2)-1].Everyone {
		t.Fatal("@everyone: ", here.Everyone, there.Everyone, h1, h2)
	}
}

// In a call, permissions hold at once: who may not speak is named to all, a
// share or camera without the permission is refused and ends, and without
// Join calls, or in a room that's hidden, one is out of it and told why.
func TestCallsKeepToPermissions(t *testing.T) {
	store, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	h := newHub(store)
	srv := httptest.NewServer(routes(store, h))
	defer srv.Close()
	_, host := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Host", "owner_code": store.Settings().OwnerCode})
	_, pl := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Player"})
	a := dial(t, srv, host["token"].(string))
	a.next("hello")
	b := dial(t, srv, pl["token"].(string))
	b.next("hello")
	tok := pl["token"].(string)
	player, _ := store.ByToken(tok)
	roles, _ := store.Roles()
	e := roles[0]
	all := e.Perms
	set := func(p Perm) {
		e.Perms = p
		a.send(map[string]any{"type": "role-save", "role_data": e})
		b.next("roles")
	}
	join := func(room int64) { b.send(map[string]any{"type": "voice", "room_id": room}) }

	set(all &^ (PermSpeak | PermShare))
	join(1)
	if v := a.next("voice"); v["quiet"] != true {
		t.Fatal("nobody is told they may not speak: ", v)
	}
	b.send(map[string]any{"type": "share", "on": true, "kind": "screen", "room_id": 1})
	b.next("error")
	b.send(map[string]any{"type": "live", "on": true, "title": "x"})
	b.next("error")
	set(all)
	if v := a.next("voice-quiet"); v["quiet"] != false {
		t.Fatal(v)
	}
	b.send(map[string]any{"type": "share", "on": true, "kind": "screen", "room_id": 1})
	if v := a.next("share"); v["on"] != true {
		t.Fatal(v)
	}
	// The same by the room's own permissions, during the call.
	perms := func(room int64, deny Perm) {
		a.send(map[string]any{"type": "room-update", "id": room, "room": map[string]any{"name": "Lobby", "perms": []map[string]any{{"role": e.ID, "deny": deny}}}})
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if now := store.RoomPerms(room); (deny == 0 && len(now) == 0) || (len(now) == 1 && now[0].Deny == deny) {
				return
			}
		}
		t.Fatal("the room's permissions didn't change")
	}
	perms(1, PermSpeak|PermShare)
	if v := a.next("voice-quiet"); v["quiet"] != true {
		t.Fatal(v)
	}
	if v := a.next("share"); v["on"] != false {
		t.Fatal(v)
	}
	perms(1, PermView)
	if v := b.next("voice-out"); v["why"] == "" {
		t.Fatal(v)
	}
	perms(1, 0)
	join(1)
	b.next("voice")
	set(all &^ PermConnect)
	b.next("voice-out")
	join(1)
	if v := b.next("voice-out"); v["room_id"] != float64(1) || v["why"] == "" {
		t.Fatal("refused without a word: ", v)
	}
	h.mu.Lock()
	in := h.voice[player.ID]
	h.mu.Unlock()
	if in != 0 {
		t.Fatal("still in the call")
	}

	// Moving people goes by the two rooms' own permissions.
	set(all)
	two, _ := store.CreateRoom(player, RoomSettings{Name: "two"})
	owner, _ := store.ByToken(host["token"].(string))
	_, mv := post(t, srv.URL+"/api/join", "", map[string]any{"name": "Mover"})
	mover, _ := store.ByToken(mv["token"].(string))
	h.setVoice(player, 1)
	for _, x := range []struct {
		here, there RoomPerm
		ok          bool
	}{
		{RoomPerm{Role: e.ID, Allow: PermMove}, RoomPerm{Role: e.ID, Allow: PermMove}, true},
		{RoomPerm{Role: e.ID, Allow: PermMove}, RoomPerm{Role: e.ID}, false},
		{RoomPerm{Role: e.ID}, RoomPerm{Role: e.ID, Allow: PermMove}, false},
	} {
		store.SetRoomPerms(owner, 1, []RoomPerm{x.here})
		store.SetRoomPerms(owner, two, []RoomPerm{x.there})
		if err := h.moveVoice(mover, player.ID, two); (err == nil) != x.ok {
			t.Fatalf("moving with %+v: %v", x, err)
		}
	}

	// A room's settings are taken whole or not at all.
	b.send(map[string]any{"type": "room-update", "id": two, "room": map[string]any{"name": "renamed", "perms": []map[string]any{{"role": e.ID, "allow": PermBan | PermManageMessages}}}})
	b.next("error")
	list, _ := store.Rooms(owner)
	if list[len(list)-1].Name != "two" {
		t.Fatal("half of it was taken")
	}

	// Without Attach files, a file is refused before it's sent.
	set(all &^ PermAttach)
	if code, _ := post(t, srv.URL+"/api/files?name=x&room=1", tok, map[string]any{}); code != 403 {
		t.Fatal("a file taken without the permission: ", code)
	}
}
