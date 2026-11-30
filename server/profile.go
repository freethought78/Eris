package main

// Profile extras (DESIGN.md 15, what Discord keeps for Nitro, free here):
// an About me, a banner picture and an accent colour on the profile card,
// and a colour or gradient for your name. Roles get an icon (an emoji shown
// beside their members' names).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	xdraw "golang.org/x/image/draw"
)

// Profile is what a member says about themself.
type Profile struct {
	About      string `json:"about,omitempty"`       // up to 400 characters
	Accent     string `json:"accent,omitempty"`      // the card's colour, #rrggbb
	NameColor  string `json:"name_color,omitempty"`  // their name's colour, #rrggbb
	NameColor2 string `json:"name_color2,omitempty"` // with this one: a gradient
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const (
	bannerW = 680
	bannerH = 240
)

func (s *Store) initProfiles() error {
	for _, col := range []string{
		`ALTER TABLE members ADD COLUMN profile TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN banner TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE roles ADD COLUMN icon TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := s.db.Exec(col); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	return nil
}

// decodeProfile reads the stored profile (nil: nothing set).
func decodeProfile(s string) *Profile {
	if s == "" {
		return nil
	}
	var p Profile
	if json.Unmarshal([]byte(s), &p) != nil || p == (Profile{}) {
		return nil
	}
	return &p
}

func (p *Profile) clean() error {
	p.About = strings.TrimSpace(p.About)
	if utf8.RuneCountInString(p.About) > 400 {
		return errors.New("About me is up to 400 characters")
	}
	for _, c := range []*string{&p.Accent, &p.NameColor, &p.NameColor2} {
		*c = strings.TrimSpace(*c)
		if *c != "" && !hexColor.MatchString(*c) {
			return errors.New("a colour is like #3fa7d6")
		}
	}
	if p.NameColor == "" {
		p.NameColor2 = ""
	}
	return nil
}

// SetProfile replaces a member's About me and colours.
func (s *Store) SetProfile(id int64, p Profile) error {
	if err := p.clean(); err != nil {
		return err
	}
	v := ""
	if p != (Profile{}) {
		b, _ := json.Marshal(p)
		v = string(b)
	}
	_, err := s.db.Exec(`UPDATE members SET profile = ? WHERE id = ?`, v, id)
	return err
}

// SetBanner stores a member's banner, cut to its shape from the middle of
// the picture (nil removes it).
func (s *Store) SetBanner(id int64, body []byte) (string, error) {
	var old string
	_ = s.db.QueryRow(`SELECT banner FROM members WHERE id = ?`, id).Scan(&old)
	name := ""
	if body != nil {
		out, err := makeBanner(body)
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(out)
		name = "banner-" + hex.EncodeToString(sum[:8]) + ".jpg"
		if err := os.WriteFile(filepath.Join(s.dir, "avatars", name), out, 0o600); err != nil {
			return "", err
		}
	}
	if _, err := s.db.Exec(`UPDATE members SET banner = ? WHERE id = ?`, name, id); err != nil {
		return "", err
	}
	if old != "" && old != name {
		os.Remove(filepath.Join(s.dir, "avatars", old))
	}
	return name, nil
}

func makeBanner(body []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("that isn't a picture Eris can read (PNG, JPEG, GIF or WebP)")
	}
	if cfg.Width*cfg.Height > 80_000_000 {
		return nil, errors.New("that picture is too big to work with")
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("that isn't a picture Eris can read (PNG, JPEG, GIF or WebP)")
	}
	b := img.Bounds()
	// The widest band of the banner's shape, from the middle.
	w, h := b.Dx(), b.Dx()*bannerH/bannerW
	if h > b.Dy() {
		h, w = b.Dy(), b.Dy()*bannerW/bannerH
	}
	x, y := b.Min.X+(b.Dx()-w)/2, b.Min.Y+(b.Dy()-h)/2
	dst := image.NewRGBA(image.Rect(0, 0, bannerW, bannerH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, image.Rect(x, y, x+w, y+h), xdraw.Src, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 86}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// cleanIcon: a role's icon is one emoji (or a few characters), or none.
func cleanIcon(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > 8 || strings.ContainsAny(s, "<>\n") {
		return "", errors.New("a role's icon is an emoji")
	}
	return s, nil
}

func profileRoutes(mux *http.ServeMux, store *Store, hub *Hub) {
	// POST /api/banner (the picture; empty removes it), &member= for the
	// owner or an admin changing someone else's.
	mux.HandleFunc("POST /api/banner", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		target := m.ID
		if v := r.URL.Query().Get("member"); v != "" {
			id, _ := strconv.ParseInt(v, 10, 64)
			t, ok := store.ByID(id)
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such member"})
				return
			}
			if id != m.ID && !store.canManage(m, t) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "only the owner and admins change others' banners (admins: members only)"})
				return
			}
			target = id
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAvatarIn))
		if err != nil {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "that picture is over 100 MB"})
			return
		}
		if len(body) == 0 {
			body = nil
		}
		name, err := store.SetBanner(target, body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		hub.memberChanged(target)
		writeJSON(w, http.StatusOK, map[string]any{"banner": name})
	})
	mux.HandleFunc("GET /api/banner/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		m, ok := store.ByID(id)
		if !ok || m.Banner == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, filepath.Join(store.dir, "avatars", m.Banner))
	})
}
