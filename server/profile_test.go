package main

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestProfileBannerIcon(t *testing.T) {
	s, owner, other := chatStore(t)
	if err := s.SetProfile(other.ID, Profile{About: "hi", Accent: "#123456", NameColor: "#ff0000", NameColor2: "#00ff00"}); err != nil {
		t.Fatal(err)
	}
	m, _ := s.ByID(other.ID)
	if m.Profile == nil || m.Profile.About != "hi" || m.Profile.NameColor2 != "#00ff00" {
		t.Fatalf("profile: %+v", m.Profile)
	}
	if s.SetProfile(other.ID, Profile{Accent: "red; x"}) == nil {
		t.Fatal("a bad colour was accepted")
	}
	if s.SetProfile(other.ID, Profile{}) != nil {
		t.Fatal("clearing failed")
	}
	if m, _ = s.ByID(other.ID); m.Profile != nil {
		t.Fatal("the profile stayed")
	}
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 1000, 1000)))
	name, err := s.SetBanner(other.ID, pic.Bytes())
	if err != nil || name == "" {
		t.Fatal(err)
	}
	if m, _ = s.ByID(other.ID); m.Banner != name {
		t.Fatal("the banner wasn't kept")
	}
	if _, err := s.SetBanner(other.ID, []byte("nope")); err == nil {
		t.Fatal("not a picture, accepted")
	}
	r, err := s.SaveRole(owner, Role{Name: "Mods", Icon: "🛡️"})
	if err != nil {
		t.Fatal(err)
	}
	roles, _ := s.Roles()
	if roles[len(roles)-1].ID != r.ID || roles[len(roles)-1].Icon != "🛡️" {
		t.Fatalf("roles: %+v", roles)
	}
	if _, err := s.SaveRole(owner, Role{Name: "x", Icon: "<script>"}); err == nil {
		t.Fatal("a bad icon was accepted")
	}
}
