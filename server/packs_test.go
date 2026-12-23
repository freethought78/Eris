package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackLibrary(t *testing.T) {
	s, owner, other := chatStore(t)
	// A pack with a picture used as a card face and a board's picture.
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(1, 1, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	pic := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	raw := `{"name":"Test game","author":"Someone","licence":"CC0","rules":"Play nicely.","pictures":{"red":"` + pic + `"},
		"items":[{"kind":"card","face":"pic:red","up":true},{"kind":"board","board":{"w":300,"h":200,"img":"pic:red","snaps":[[0,0]]}}]}`
	id, err := s.AddPack(other, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	list := s.Packs()
	if len(list) != 1 || list[0]["info"].(PackInfo).Author != "Someone" {
		t.Fatalf("library: %v", list)
	}
	p, _, err := s.Pack(id)
	if err != nil || !imgRef.MatchString(p.Items[0].Face) || p.Items[0].Face != p.Items[1].Board.Img || len(p.Pictures) != 0 {
		t.Fatalf("pictures not stored: %+v %v", p.Items, err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, packPicsFolder, strings.TrimPrefix(p.Items[0].Face, "img:"))); err != nil {
		t.Fatal("the picture file isn't there")
	}
	// Set out on a table, with its rules.
	withTable(t, s)
	h := newHub(s)
	s.db.Exec(`UPDATE rooms SET has_table = 1 WHERE id = 1`)
	if err := h.setOutPack(owner, 1, p, 0, 0); err != nil {
		t.Fatal(err)
	}
	tb := h.tableAt(1)
	if len(tb.Objs) != 2 || tb.PackRules["Test game"] != "Play nicely." {
		t.Fatalf("set out: %d things, rules %v", len(tb.Objs), tb.PackRules)
	}
	// A picture that isn't one is refused; only the adder (or Manage tables) removes.
	if _, err := s.AddPack(other, []byte(`{"name":"x","pictures":{"a":"data:image/png;base64,bm90IGEgcGljdHVyZQ=="},"items":[{"kind":"note"}]}`)); err == nil {
		t.Fatal("a pack with a broken picture got in")
	}
	third, _, _ := s.Join("Third", "", "")
	if err := s.RemovePack(third, id); err == nil {
		t.Fatal("someone else removed the pack")
	}
	if err := s.RemovePack(other, id); err != nil || len(s.Packs()) != 0 {
		t.Fatal("the adder couldn't remove it", err)
	}
	// Everyone may add packs by default.
	if !s.can(third, PermAddPacks) {
		t.Fatal("Add game packs isn't everyone's")
	}
}
