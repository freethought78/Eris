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
	if src := s.voiceSources(other); len(src) != 3 || src[0] != "camera" {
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
