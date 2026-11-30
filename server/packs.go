package main

// Game packs, version 2 (DESIGN.md 12.8): a pack is a JSON file
// (.eris-game.json) with a name, author, licence, version, players, a
// description, its rules, its pictures (as data: addresses) and the things
// to set out. The server keeps a library of packs for everyone (members with
// "Add game packs" add them; whoever added one, and those who manage tables,
// remove it); members keep their own in the app. Pictures are checked and
// redrawn here (like profile pictures), stored once by their hash, and the
// pack's items point at them ("img:<hash>").

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// PackInfo: what a pack says about itself.
type PackInfo struct {
	Name        string `json:"name"`
	Author      string `json:"author,omitempty"`
	Licence     string `json:"licence,omitempty"`
	Version     string `json:"version,omitempty"`
	Players     string `json:"players,omitempty"`
	Description string `json:"description,omitempty"`
	Rules       string `json:"rules,omitempty"`
}

const (
	maxPackBytes   = 16 << 20
	maxPackPics    = 200
	maxPicSide     = 2048
	packPicsFolder = "packpics"
)

var imgRef = regexp.MustCompile(`^img:[0-9a-f]{64}$`)

func (s *Store) initPacks() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS packs (id INTEGER PRIMARY KEY, name TEXT NOT NULL, info TEXT NOT NULL,
		data TEXT NOT NULL, added_by INTEGER NOT NULL, added_at INTEGER NOT NULL)`); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(s.dir, packPicsFolder), 0o700); err != nil {
		return err
	}
	// "Add game packs" is everyone's by default: given to the everyone role
	// of servers from before it, once.
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS done_once (name TEXT PRIMARY KEY, at INTEGER NOT NULL)`); err != nil {
		return err
	}
	const name = "packs-permission-2026-11-30"
	var n int
	if s.db.QueryRow(`SELECT COUNT(*) FROM done_once WHERE name = ?`, name).Scan(&n) == nil && n == 0 {
		s.db.Exec(`UPDATE roles SET perms = perms | ? WHERE everyone = 1`, int64(PermAddPacks))
		s.db.Exec(`INSERT INTO done_once (name, at) VALUES (?, ?)`, name, time.Now().Unix())
	}
	return nil
}

// packFile is a pack as a file.
type packFile struct {
	PackInfo
	Pictures map[string]string `json:"pictures,omitempty"` // name -> data: address (in a file); empty once stored
	Items    []PackItem        `json:"items"`
}

// savePictures checks and redraws a pack's pictures, stores them by their
// hash, and points the items at them. Items may name pictures "pic:<name>".
func (s *Store) savePictures(p *packFile) error {
	if len(p.Pictures) > maxPackPics {
		return fmt.Errorf("a game pack has up to %d pictures", maxPackPics)
	}
	refs := map[string]string{}
	for name, data := range p.Pictures {
		_, b64, ok := strings.Cut(data, ";base64,")
		if !ok || !strings.HasPrefix(data, "data:image/") {
			return fmt.Errorf("picture %q isn't a picture", name)
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return fmt.Errorf("picture %q couldn't be read", name)
		}
		ref, err := s.storePicture(raw)
		if err != nil {
			return fmt.Errorf("picture %q: %v", name, err)
		}
		refs["pic:"+name] = ref
	}
	fix := func(v string) string {
		if r, ok := refs[v]; ok {
			return r
		}
		return v
	}
	for i := range p.Items {
		it := &p.Items[i]
		it.Face, it.Back, it.Text = fix(it.Face), fix(it.Back), fix(it.Text)
		for j := range it.Cards {
			it.Cards[j].Face, it.Cards[j].Back = fix(it.Cards[j].Face), fix(it.Cards[j].Back)
		}
		if it.Board != nil {
			it.Board.Img = fix(it.Board.Img)
		}
	}
	p.Pictures = nil
	return nil
}

// storePicture redraws a picture as PNG (or JPEG for photos), no bigger
// than maxPicSide, and keeps it by its hash: "img:<hash>".
func (s *Store) storePicture(raw []byte) (string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return "", errors.New("not a picture Eris can read (PNG, JPEG, GIF or WebP)")
	}
	if cfg.Width*cfg.Height > 40_000_000 {
		return "", errors.New("too big to work with")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", errors.New("couldn't be read")
	}
	b := img.Bounds()
	if w, h := b.Dx(), b.Dy(); w > maxPicSide || h > maxPicSide {
		f := float64(maxPicSide) / float64(max(w, h))
		out := image.NewRGBA(image.Rect(0, 0, int(float64(w)*f), int(float64(h)*f)))
		xdraw.CatmullRom.Scale(out, out.Bounds(), img, b, draw.Src, nil)
		img = out
	}
	var buf bytes.Buffer
	if format == "jpeg" {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88})
	} else {
		err = png.Encode(&buf, img)
	}
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(buf.Bytes())
	h := hex.EncodeToString(sum[:])
	path := filepath.Join(s.dir, packPicsFolder, h)
	if _, err := os.Stat(path); err != nil {
		if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
			return "", err
		}
	}
	return "img:" + h, nil
}

// readPack reads and checks a pack file, storing its pictures.
func (s *Store) readPack(raw []byte) (*packFile, error) {
	var p packFile
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, errors.New("that isn't an Eris game pack")
	}
	p.Name = trimRunes(strings.TrimSpace(p.Name), 80)
	if p.Name == "" {
		p.Name = "A game pack"
	}
	p.Author, p.Licence, p.Version, p.Players = trimRunes(p.Author, 120), trimRunes(p.Licence, 120), trimRunes(p.Version, 30), trimRunes(p.Players, 30)
	p.Description, p.Rules = trimRunes(p.Description, 2000), trimRunes(p.Rules, 60000)
	if len(p.Items) == 0 {
		return nil, errors.New("that game pack is empty")
	}
	if err := s.savePictures(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

// AddPack puts a pack in the server's library.
func (s *Store) AddPack(by Member, raw []byte) (int64, error) {
	if !s.can(by, PermAddPacks) {
		return 0, errors.New("you can't add game packs here")
	}
	p, err := s.readPack(raw)
	if err != nil {
		return 0, err
	}
	info, _ := json.Marshal(p.PackInfo)
	data, _ := json.Marshal(p)
	r, err := s.db.Exec(`INSERT INTO packs (name, info, data, added_by, added_at) VALUES (?, ?, ?, ?, ?)`, p.Name, string(info), string(data), by.ID, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// Packs lists the library (without the packs' contents).
func (s *Store) Packs() []map[string]any {
	rows, err := s.db.Query(`SELECT id, info, added_by, added_at FROM packs ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, by, at int64
		var info string
		if rows.Scan(&id, &info, &by, &at) == nil {
			var pi PackInfo
			json.Unmarshal([]byte(info), &pi)
			pi.Rules = "" // fetched with the pack
			out = append(out, map[string]any{"id": id, "info": pi, "added_by": by, "added_at": at})
		}
	}
	return out
}

func (s *Store) Pack(id int64) (*packFile, int64, error) {
	var data string
	var by int64
	if err := s.db.QueryRow(`SELECT data, added_by FROM packs WHERE id = ?`, id).Scan(&data, &by); err != nil {
		if err == sql.ErrNoRows {
			return nil, 0, errNotFound
		}
		return nil, 0, err
	}
	var p packFile
	err := json.Unmarshal([]byte(data), &p)
	return &p, by, err
}

// RemovePack: whoever added it, and those who manage tables.
func (s *Store) RemovePack(by Member, id int64) error {
	_, adder, err := s.Pack(id)
	if err != nil {
		return err
	}
	if adder != by.ID && !s.can(by, PermManageTables) {
		return errors.New("only whoever added it, or those who manage tables, remove a game pack")
	}
	_, err = s.db.Exec(`DELETE FROM packs WHERE id = ?`, id)
	return err
}

// packRoutes: the library over HTTP (packs can be bigger than the live
// connection's messages), and the packs' pictures.
func packRoutes(mux *http.ServeMux, store *Store, hub *Hub) {
	mux.HandleFunc("GET /api/packs", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := authed(store, r); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"packs": store.Packs()})
	})
	mux.HandleFunc("GET /api/packs/{id}", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := authed(store, r); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		p, _, err := store.Pack(id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such game pack"})
			return
		}
		writeJSON(w, http.StatusOK, p)
	})
	mux.HandleFunc("POST /api/packs", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPackBytes))
		if err != nil {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": fmt.Sprintf("a game pack is up to %d MB", maxPackBytes>>20)})
			return
		}
		id, err := store.AddPack(m, raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		hub.broadcast(encode(map[string]any{"type": "packs"}))
		writeJSON(w, http.StatusOK, map[string]any{"id": id})
	})
	mux.HandleFunc("DELETE /api/packs/{id}", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err := store.RemovePack(m, id); err != nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
			return
		}
		hub.broadcast(encode(map[string]any{"type": "packs"}))
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	// Setting a pack out on a room's table: one from the library (id) or a
	// file the member has (the body), at x, y.
	mux.HandleFunc("POST /api/rooms/{room}/table/pack", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		room, _ := strconv.ParseInt(r.PathValue("room"), 10, 64)
		x, _ := strconv.ParseFloat(r.URL.Query().Get("x"), 64)
		y, _ := strconv.ParseFloat(r.URL.Query().Get("y"), 64)
		var p *packFile
		if lib := r.URL.Query().Get("id"); lib != "" {
			id, _ := strconv.ParseInt(lib, 10, 64)
			var err error
			if p, _, err = store.Pack(id); err != nil {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such game pack"})
				return
			}
		} else {
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPackBytes))
			if err != nil {
				writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": fmt.Sprintf("a game pack is up to %d MB", maxPackBytes>>20)})
				return
			}
			if p, err = store.readPack(raw); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
		}
		if err := hub.setOutPack(m, room, p, x, y); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/packpics/{hash}", func(w http.ResponseWriter, r *http.Request) {
		h := r.PathValue("hash")
		if !imgRef.MatchString("img:" + h) {
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile(filepath.Join(store.dir, packPicsFolder, h))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("Access-Control-Allow-Origin", "*") // the table draws them (a canvas needs it)
		w.Header().Set("Content-Type", http.DetectContentType(b))
		w.Write(b)
	})
}

// setOutPack puts a pack on a room's table, for someone at it, as a move
// (it can be undone).
func (h *Hub) setOutPack(m Member, room int64, p *packFile, x, y float64) error {
	if !h.store.roomExists(room) || !h.store.CanAccess(m, room) || !h.store.hasTable(room) {
		return errors.New("that room has no table you can use")
	}
	h.tb.mu.Lock()
	defer h.tb.mu.Unlock()
	t := h.tableAt(room)
	runs := h.store.canChangeRoom(m, room) || h.store.canIn(m, room, PermManageTables)
	if err := t.mayMove(m, runs); err != nil {
		return err
	}
	op := Op{Op: "pack", Set: &Pack{Name: p.Name, Items: p.Items}, X: x, Y: y}
	noted := t.snap(m, op)
	changed, removed, say, err := t.apply(m, op, h.players(room), runs)
	if err != nil {
		if noted {
			t.unsnap()
		}
		return err
	}
	if p.Rules != "" {
		if t.PackRules == nil {
			t.PackRules = map[string]string{}
		}
		t.PackRules[p.Name] = p.Rules
	}
	h.tableUpdate(room, t, changed, removed, say, "pack", m.ID)
	h.tableDirty(room)
	return nil
}
