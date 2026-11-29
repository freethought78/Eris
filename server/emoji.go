package main

// Custom emoji: any member can add pictures to the server's own emoji, used
// in messages and reactions as :name:. No artificial limits: any size comes
// in (up to the same safety cap as pictures), and it's made to fit in 128
// pixels (animated GIFs stay animated). Whoever added one, the owner or an
// admin can remove it.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
)

const emojiSize = 128

var emojiName = regexp.MustCompile(`^[a-z0-9_]{2,32}$`)

// Emoji is one of the server's own.
type Emoji struct {
	Name string `json:"name"`
	File string `json:"file"` // its picture's name (a hash: apps fetch it again when it changes)
	By   int64  `json:"by"`
}

func (s *Store) initEmoji() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS emoji (name TEXT PRIMARY KEY, file TEXT NOT NULL, member_id INTEGER NOT NULL, at INTEGER NOT NULL)`); err != nil {
		return err
	}
	return os.MkdirAll(filepath.Join(s.dir, "emoji"), 0o700)
}

func (s *Store) Emojis() ([]Emoji, error) {
	rows, err := s.db.Query(`SELECT name, file, member_id FROM emoji ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Emoji{}
	for rows.Next() {
		var e Emoji
		if rows.Scan(&e.Name, &e.File, &e.By) == nil {
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

// AddEmoji stores a picture as :name: (replacing your own of that name).
func (s *Store) AddEmoji(m Member, name string, body []byte) (Emoji, error) {
	name = strings.ToLower(strings.Trim(strings.TrimSpace(name), ":"))
	if !emojiName.MatchString(name) {
		return Emoji{}, errors.New("an emoji's name is 2 to 32 letters, digits or _")
	}
	var by int64
	if s.db.QueryRow(`SELECT member_id FROM emoji WHERE name = ?`, name).Scan(&by) == nil && by != m.ID && !s.can(m, PermManageEmoji) {
		return Emoji{}, errors.New("there's already an emoji :" + name + ":")
	}
	pic, ext, err := makeEmoji(body)
	if err != nil {
		return Emoji{}, err
	}
	sum := sha256.Sum256(pic)
	file := hex.EncodeToString(sum[:8]) + "." + ext
	if err := os.WriteFile(filepath.Join(s.dir, "emoji", file), pic, 0o600); err != nil {
		return Emoji{}, err
	}
	var old string
	_ = s.db.QueryRow(`SELECT file FROM emoji WHERE name = ?`, name).Scan(&old)
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO emoji (name, file, member_id, at) VALUES (?, ?, ?, ?)`, name, file, m.ID, time.Now().Unix()); err != nil {
		return Emoji{}, err
	}
	if old != "" && old != file {
		os.Remove(filepath.Join(s.dir, "emoji", old))
	}
	return Emoji{Name: name, File: file, By: m.ID}, nil
}

func (s *Store) RemoveEmoji(m Member, name string) error {
	var by int64
	var file string
	if err := s.db.QueryRow(`SELECT member_id, file FROM emoji WHERE name = ?`, name).Scan(&by, &file); err != nil {
		return errNotFound
	}
	if by != m.ID && !s.can(m, PermManageEmoji) {
		return errors.New("only whoever added it, or someone who manages emoji, removes an emoji")
	}
	if _, err := s.db.Exec(`DELETE FROM emoji WHERE name = ?`, name); err != nil {
		return err
	}
	os.Remove(filepath.Join(s.dir, "emoji", file))
	return nil
}

// makeEmoji fits a picture in emojiSize pixels, keeping its shape; a moving
// GIF keeps moving.
func makeEmoji(body []byte) ([]byte, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return nil, "", errors.New("that isn't a picture Eris can read (PNG, JPEG, GIF or WebP)")
	}
	if cfg.Width*cfg.Height > 80_000_000 {
		return nil, "", errors.New("that picture is too big to work with")
	}
	fit := func(b image.Rectangle) image.Rectangle {
		w, h := b.Dx(), b.Dy()
		if w >= h {
			return image.Rect(0, 0, emojiSize, max(1, emojiSize*h/w))
		}
		return image.Rect(0, 0, max(1, emojiSize*w/h), emojiSize)
	}
	if format == "gif" {
		if g, err := gif.DecodeAll(bytes.NewReader(body)); err == nil && len(g.Image) > 1 {
			bounds := image.Rect(0, 0, g.Config.Width, g.Config.Height)
			if bounds.Empty() {
				bounds = g.Image[0].Bounds()
			}
			out := &gif.GIF{LoopCount: g.LoopCount}
			canvas := image.NewRGBA(bounds)
			pal := g.Image[0].Palette
			for i, f := range g.Image {
				if i >= maxGIFFrames {
					break
				}
				draw.Draw(canvas, f.Bounds(), f, f.Bounds().Min, draw.Over)
				small := image.NewRGBA(fit(bounds))
				xdraw.ApproxBiLinear.Scale(small, small.Bounds(), canvas, bounds, draw.Src, nil)
				frame := image.NewPaletted(small.Bounds(), pal)
				draw.Draw(frame, frame.Bounds(), small, image.Point{}, draw.Src)
				out.Image = append(out.Image, frame)
				d := 10
				if i < len(g.Delay) {
					d = g.Delay[i]
				}
				out.Delay = append(out.Delay, d)
				if i < len(g.Disposal) && g.Disposal[i] == gif.DisposalBackground {
					draw.Draw(canvas, f.Bounds(), image.Transparent, image.Point{}, draw.Src)
				}
			}
			var buf bytes.Buffer
			if err := gif.EncodeAll(&buf, out); err != nil {
				return nil, "", err
			}
			return buf.Bytes(), "gif", nil
		}
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, "", errors.New("that picture couldn't be read")
	}
	out := image.NewRGBA(fit(img.Bounds()))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "png", nil
}

// emojiRoutes: POST /api/emoji?name= (a picture), GET /api/emoji/{name}.
func emojiRoutes(mux *http.ServeMux, store *Store, hub *Hub) {
	mux.HandleFunc("POST /api/emoji", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAvatarIn))
		if err != nil {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "that picture is over 100 MB"})
			return
		}
		e, err := store.AddEmoji(m, r.URL.Query().Get("name"), body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		hub.sendEmoji()
		writeJSON(w, http.StatusOK, e)
	})
	mux.HandleFunc("GET /api/emoji/{name}", func(w http.ResponseWriter, r *http.Request) {
		var file string
		if store.db.QueryRow(`SELECT file FROM emoji WHERE name = ?`, r.PathValue("name")).Scan(&file) != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, filepath.Join(store.dir, "emoji", file))
	})
}

// sendEmoji tells everyone the server's emoji (after a change).
func (h *Hub) sendEmoji() {
	list, err := h.store.Emojis()
	if err == nil {
		h.broadcast(encode(map[string]any{"type": "emoji", "emoji": list}))
	}
}
