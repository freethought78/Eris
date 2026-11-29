package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testPNG(t *testing.T, w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func testGIF(t *testing.T, w, h, frames int) []byte {
	g := &gif.GIF{}
	pal := color.Palette{color.Black, color.White, color.RGBA{255, 0, 0, 255}}
	for i := 0; i < frames; i++ {
		f := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		for x := i * 10; x < i*10+50 && x < w; x++ {
			for y := 0; y < h; y++ {
				f.SetColorIndex(x, y, 2)
			}
		}
		g.Image = append(g.Image, f)
		g.Delay = append(g.Delay, 10)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestProfilesAndModeration(t *testing.T) {
	s, owner, other := chatStore(t)
	third, token3, _ := s.Join("Third", "", "")

	if err := s.SetStatus(other.ID, "busy"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(other.ID, "sleeping"); err == nil {
		t.Fatal("an unknown status was accepted")
	}
	if m, _ := s.ByID(other.ID); m.Status != "busy" {
		t.Fatalf("status: %q", m.Status)
	}

	name, err := s.SetAvatar(other.ID, testPNG(t, 1200, 800), Crop{X: 100, Y: 50, Side: 600})
	if err != nil || !strings.HasSuffix(name, ".png") {
		t.Fatal(name, err)
	}
	if _, err := s.SetAvatar(other.ID, []byte("<html>not a picture</html>"), Crop{}); err == nil {
		t.Fatal("a web page was accepted as a picture")
	}
	if m, _ := s.ByID(other.ID); m.Avatar != name {
		t.Fatal("the avatar wasn't kept")
	}
	stored, _ := os.ReadFile(filepath.Join(s.dir, "avatars", name))
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(stored)); err != nil || cfg.Width != avatarSize || cfg.Height != avatarSize {
		t.Fatalf("stored picture: %v %+v", err, cfg)
	}
	// An animated GIF stays animated, every frame cut the same.
	gname, err := s.SetAvatar(other.ID, testGIF(t, 400, 300, 5), Crop{})
	if err != nil || !strings.HasSuffix(gname, ".gif") {
		t.Fatal(gname, err)
	}
	gb, _ := os.ReadFile(filepath.Join(s.dir, "avatars", gname))
	g, err := gif.DecodeAll(bytes.NewReader(gb))
	if err != nil || len(g.Image) != 5 || g.Image[0].Bounds().Dx() != avatarGIF {
		t.Fatalf("stored GIF: %v, %d frames", err, len(g.Image))
	}
	if s.canManage(other, owner) || !s.canManage(owner, other) {
		t.Fatal("who may change whose picture")
	}

	if _, err := s.SetRole(other, third.ID, "admin"); err == nil {
		t.Fatal("a member made someone an admin")
	}
	if m, err := s.SetRole(owner, other.ID, "admin"); err != nil || m.Role != "admin" {
		t.Fatal(m, err)
	}
	if _, err := s.SetRole(owner, owner.ID, "member"); err == nil {
		t.Fatal("the owner stopped being the owner")
	}

	admin, _ := s.ByID(other.ID)
	if _, err := s.Remove(admin, owner.ID, false); err == nil {
		t.Fatal("an admin removed the owner")
	}
	s.seen(third.ID, "203.0.113.7")
	if _, err := s.Remove(admin, third.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.ByToken(token3); ok {
		t.Fatal("a removed member's token still works")
	}
	if !s.banned("203.0.113.7") {
		t.Fatal("the ban didn't take")
	}
	members, _ := s.Members()
	for _, m := range members {
		if m.ID == third.ID {
			t.Fatal("a removed member is still listed")
		}
	}
	s.Unban("203.0.113.7")
	if s.banned("203.0.113.7") {
		t.Fatal("unban didn't take")
	}
	// This PC itself is never banned (the owner's own app connects from it).
	fourth, _, _ := s.Join("Fourth", "", "")
	s.seen(fourth.ID, "127.0.0.1")
	s.Remove(owner, fourth.ID, true)
	if s.banned("127.0.0.1") {
		t.Fatal("this PC was banned")
	}
}

func TestCustomEmoji(t *testing.T) {
	s, owner, other := chatStore(t)
	e, err := s.AddEmoji(other, ":party_cat:", testGIF(t, 300, 200, 3))
	if err != nil || e.Name != "party_cat" || !strings.HasSuffix(e.File, ".gif") {
		t.Fatal(e, err)
	}
	if _, err := s.AddEmoji(owner, "a b", testPNG(t, 10, 10)); err == nil {
		t.Fatal("a name with a space was accepted")
	}
	third, _, _ := s.Join("Third", "", "")
	if _, err := s.AddEmoji(third, "party_cat", testPNG(t, 10, 10)); err == nil {
		t.Fatal("someone replaced another's emoji")
	}
	if err := s.RemoveEmoji(third, "party_cat"); err == nil {
		t.Fatal("someone removed another's emoji")
	}
	list, _ := s.Emojis()
	if len(list) != 1 {
		t.Fatal(list)
	}
	rooms, _ := s.Rooms(owner)
	msg, _ := s.AddMessage(owner, rooms[0].ID, "hi :party_cat:", nil, 0)
	if _, _, err := s.React(other, msg.ID, ":party_cat:", true); err != nil {
		t.Fatal("a custom emoji reaction:", err)
	}
	if err := s.RemoveEmoji(owner, "party_cat"); err != nil {
		t.Fatal("the owner couldn't remove an emoji:", err)
	}
}
