package main

import "testing"

func TestRolesAndPermissions(t *testing.T) {
	s, owner, other := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	// Everyone starts with the everyday permissions, not the managing ones.
	if !s.can(other, PermSend|PermConnect|PermSpeak) || s.can(other, PermManageMessages) || s.isAdmin(other) {
		t.Fatalf("everyone's start: %b", s.perms(other))
	}
	if !s.isAdmin(owner) {
		t.Fatal("the owner can't do everything")
	}
	roles, _ := s.Roles()
	everyone := roles[0]
	// Take speaking away from everyone: calls give no microphone.
	everyone.Perms &^= PermSpeak
	if _, err := s.SaveRole(owner, everyone); err != nil {
		t.Fatal(err)
	}
	if src := s.voiceSources(other); len(src) != 0 {
		t.Fatalf("sources without Speak: %v", src)
	}
	// A moderator role: manage messages and roles, given to other.
	mod, err := s.SaveRole(owner, Role{Name: "Moderator", Color: "#3fa7d6", Perms: PermManageMessages | PermManageRoles | PermSpeak})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMemberRoles(other, other.ID, []int64{mod.ID}); err == nil {
		t.Fatal("a member gave themself a role without Manage roles")
	}
	if m, err := s.SetMemberRoles(owner, other.ID, []int64{mod.ID}); err != nil || len(m.Roles) != 1 {
		t.Fatal(m, err)
	}
	other, _ = s.ByID(other.ID)
	if !s.can(other, PermManageMessages|PermSpeak) {
		t.Fatal("the role's permissions don't count")
	}
	// The moderator can't make an Administrator role, nor give what they lack.
	if _, err := s.SaveRole(other, Role{Name: "Boss", Perms: PermAdmin}); err == nil {
		t.Fatal("a moderator made an Administrator role")
	}
	if _, err := s.SaveRole(other, Role{Name: "Banner", Perms: PermBan}); err == nil {
		t.Fatal("a moderator gave a permission they don't have")
	}
	// ...but can make and give a role within their own.
	helper, err := s.SaveRole(other, Role{Name: "Helper", Perms: PermManageMessages})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMemberRoles(other, third.ID, []int64{helper.ID}); err != nil {
		t.Fatal(err)
	}
	// Administrator: only the owner gives it; it sees every room.
	admin, _ := s.SaveRole(owner, Role{Name: "Admins", Perms: PermAdmin})
	if _, err := s.SetMemberRoles(other, third.ID, []int64{helper.ID, admin.ID}); err == nil {
		t.Fatal("a moderator gave Administrator")
	}
	if _, err := s.SetMemberRoles(owner, third.ID, []int64{admin.ID}); err != nil {
		t.Fatal(err)
	}
	third, _ = s.ByID(third.ID)
	if !s.isAdmin(third) || s.perms(third) != permAll {
		t.Fatal("Administrator isn't everything")
	}
	if err := s.DeleteRole(owner, everyone.ID); err == nil {
		t.Fatal("everyone's role was deleted")
	}
	if err := s.DeleteRole(owner, helper.ID); err != nil {
		t.Fatal(err)
	}
}

func TestRoomPermissions(t *testing.T) {
	s, owner, other := chatStore(t)
	third, _, _ := s.Join("Third", "", "")
	roles, _ := s.Roles()
	everyone := roles[0]
	vip, _ := s.SaveRole(owner, Role{Name: "VIP"})
	if _, err := s.SetMemberRoles(owner, third.ID, []int64{vip.ID}); err != nil {
		t.Fatal(err)
	}
	third, _ = s.ByID(third.ID)
	room, _ := s.CreateRoom(owner, RoomSettings{Name: "stage"})
	// Everyone may not speak or write in it; VIPs may speak.
	err := s.SetRoomPerms(owner, room, []RoomPerm{
		{Role: everyone.ID, Deny: PermSpeak | PermSend},
		{Role: vip.ID, Allow: PermSpeak},
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.canIn(other, room, PermSpeak) || s.canIn(other, room, PermSend) || !s.canIn(other, room, PermConnect) {
		t.Fatalf("other in the room: %b", s.roomPerms(other, room))
	}
	if !s.canIn(third, room, PermSpeak) || s.canIn(third, room, PermSend) {
		t.Fatalf("VIP in the room: %b", s.roomPerms(third, room))
	}
	if !s.canIn(other, 1, PermSpeak) {
		t.Fatal("another room lost Speak")
	}
	if src := sourcesFor(s.callPerms(other, room)); len(src) != 0 {
		t.Fatalf("sources in the room: %v", src)
	}
	if src := sourcesFor(s.callPerms(third, room)); len(src) != 1 || src[0] != "microphone" {
		t.Fatalf("VIP's sources in the room: %v", src)
	}
	if _, err := s.AddMessage(other, room, "hi", nil, 0); err != nil {
		t.Log("(AddMessage itself doesn't check Send: the hub does)")
	}
	// Hidden from everyone but VIPs.
	if err := s.SetRoomPerms(owner, room, []RoomPerm{{Role: everyone.ID, Deny: PermView}, {Role: vip.ID, Allow: PermView}}); err != nil {
		t.Fatal(err)
	}
	if s.CanAccess(other, room) || !s.CanAccess(third, room) || !s.CanAccess(owner, room) {
		t.Fatal("View doesn't hide the room")
	}
	list, _ := s.Rooms(other)
	for _, r := range list {
		if r.ID == room {
			t.Fatal("a hidden room is listed")
		}
	}
	// Only those who can change the room set its permissions, and not
	// allowing what they lack.
	if err := s.SetRoomPerms(other, room, nil); err == nil {
		t.Fatal("a member changed another's room's permissions")
	}
	mine, _ := s.CreateRoom(other, RoomSettings{Name: "mine"})
	if err := s.SetRoomPerms(other, mine, []RoomPerm{{Role: everyone.ID, Allow: PermManageMessages}}); err == nil {
		t.Fatal("a member allowed what they can't do")
	}
	if err := s.SetRoomPerms(other, mine, []RoomPerm{{Role: everyone.ID, Deny: PermAttach}}); err != nil {
		t.Fatal(err)
	}
	if s.canIn(third, mine, PermAttach) {
		t.Fatal("a room owner's deny doesn't count")
	}
}
