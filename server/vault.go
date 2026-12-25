package main

// The vault (DESIGN.md 16.63): what members' apps need to read a community
// that this server itself can't read. Three things are kept for each space
// ("c", the community; "r12", private room 12):
//
//   - its record: signed entries, each naming the one before it (who founded
//     it, invites, who joined, powers, removals, new keys). The apps work out
//     from it who's in; here it's only checked that an entry is the next one
//     and signed by the member who sends it.
//   - keys, each sealed for one member or invite: useless to anyone else.
//   - for each new key, the one before it, locked with it.
//
//	GET  /api/vault?c=SEQ&r12=SEQ&as=PUB   what's new since those entries, and our keys
//	POST /api/vault/{space}                {entries, boxes, chain}: all of it, or nothing
//	POST /api/invites, DELETE /api/invites/{code}   an invite, by those who may make them

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxEntry  = 64 << 10 // an entry's text (the first one names every member there was)
	maxLocked = 40000    // a locked message's text: 4000 characters, whatever they are, and what's round them
)

type vaultEntry struct {
	Body string `json:"body"`
	Sig  string `json:"sig"`
}
type vaultBox struct {
	Epoch int64  `json:"epoch"`
	Pub   string `json:"pub,omitempty"`
	Box   string `json:"box"`
}
type vaultChain struct {
	Epoch int64  `json:"epoch"`
	Data  string `json:"data"`
}

// vaultHead is what an entry says that the server looks at.
type vaultHead struct {
	Space string `json:"space"`
	Seq   int64  `json:"seq"`
	Prev  string `json:"prev"`
	Type  string `json:"type"`
	By    string `json:"by"`
	Who   any    `json:"who"` // remove: a key; add: a list
	Epoch int64  `json:"epoch"`
	Pub   string `json:"pub"`
	Mode  string `json:"mode"`
}

var (
	errVaultRace   = errors.New("someone else changed that at the same moment") // (the app reads what's new and tries again)
	errVaultBad    = errors.New("that entry doesn't fit this server's record")
	errNotLocked   = errors.New("this server takes only locked messages: restart Eris to get the newest version")
	lockedText     = regexp.MustCompile(`^e1\.\d{1,9}\.[A-Za-z0-9_-]{38,}$`)
	vaultSpaceName = regexp.MustCompile(`^(c|r\d{1,18})$`)
	vaultKey       = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

func isLocked(s string) bool { return lockedText.MatchString(s) }

func (s *Store) initVault() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS vault_log (space TEXT NOT NULL, seq INTEGER NOT NULL, body TEXT NOT NULL, sig TEXT NOT NULL, PRIMARY KEY (space, seq));
		CREATE TABLE IF NOT EXISTS vault_box (space TEXT NOT NULL, epoch INTEGER NOT NULL, pub TEXT NOT NULL, box TEXT NOT NULL, PRIMARY KEY (space, pub, epoch));
		CREATE TABLE IF NOT EXISTS vault_chain (space TEXT NOT NULL, epoch INTEGER NOT NULL, data TEXT NOT NULL, PRIMARY KEY (space, epoch));`)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`ALTER TABLE rooms ADD COLUMN door TEXT NOT NULL DEFAULT ''`); err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	seq, _ := s.vaultTop("c")
	s.vaultOn.Store(seq > 0)
	return nil
}

// locked: the community has its record, so from now on only locked messages
// are taken. (A server from before has none until its owner's app founds it.)
func (s *Store) locked() bool { return s.vaultOn.Load() }

// vaultTop: a space's newest entry, and its hash.
func (s *Store) vaultTop(space string) (int64, string) {
	var seq int64
	var body string
	if s.db.QueryRow(`SELECT seq, body FROM vault_log WHERE space = ? ORDER BY seq DESC LIMIT 1`, space).Scan(&seq, &body) != nil {
		return 0, ""
	}
	h := sha256.Sum256([]byte(body))
	return seq, base64.RawURLEncoding.EncodeToString(h[:])
}

// vaultRoom: the room a space is for (0: the community's), if m may see it.
func (s *Store) vaultRoom(m Member, space string) (int64, bool) {
	if !vaultSpaceName.MatchString(space) {
		return 0, false
	}
	if space == "c" {
		return 0, true
	}
	id, _ := strconv.ParseInt(space[1:], 10, 64)
	return id, s.roomExists(id) && s.CanAccess(m, id)
}

// vaultPut adds entries and keys to a space, in one go.
func (s *Store) vaultPut(m Member, space string, entries []vaultEntry, boxes []vaultBox, chain *vaultChain) error {
	mine := s.keyOf(m.ID)
	if mine == "" {
		return errors.New("your account has no key here yet")
	}
	if len(entries) > 20 || len(boxes) > 5000 {
		return errors.New("too much at once")
	}
	admin := s.isAdmin(m) // (asked now: the one connection to the database is taken once we've begun)
	seq, head := s.vaultTop(space)
	if seq == 0 && space == "c" && m.Role != "owner" {
		return errors.New("only the server's owner starts its record")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	newKey, mode := int64(0), ""
	for _, e := range entries {
		var h vaultHead
		if len(e.Body) > maxEntry || json.Unmarshal([]byte(e.Body), &h) != nil || h.Space != space {
			return errVaultBad
		}
		if h.Seq != seq+1 || h.Prev != head {
			return errVaultRace
		}
		pub, err1 := base64.RawURLEncoding.DecodeString(h.By)
		sig, err2 := base64.RawURLEncoding.DecodeString(e.Sig)
		if err1 != nil || err2 != nil || len(pub) != ed25519.PublicKeySize || h.By != mine || !ed25519.Verify(pub, []byte("eris-record-v1|"+e.Body), sig) {
			return errVaultBad
		}
		if _, err := tx.Exec(`INSERT INTO vault_log (space, seq, body, sig) VALUES (?, ?, ?, ?)`, space, h.Seq, e.Body, e.Sig); err != nil {
			return errVaultRace
		}
		sum := sha256.Sum256([]byte(e.Body))
		seq, head = h.Seq, base64.RawURLEncoding.EncodeToString(sum[:])
		switch h.Type {
		case "key":
			newKey = h.Epoch
		case "remove", "gone": // their sealed keys go with them
			if who, ok := h.Who.(string); ok {
				tx.Exec(`DELETE FROM vault_box WHERE space = ? AND pub = ?`, space, who)
			}
		case "mode", "found":
			if !admin && space == "c" {
				return errVaultBad
			}
			if space == "c" && (h.Mode == "public" || h.Mode == "private") {
				mode = h.Mode
			}
		case "uninvite":
			tx.Exec(`DELETE FROM vault_box WHERE space = ? AND pub = ?`, space, h.Pub)
		}
	}
	for _, b := range boxes {
		if !vaultKey.MatchString(b.Pub) || len(b.Box) > 400 || b.Epoch < 1 {
			return errVaultBad
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO vault_box (space, epoch, pub, box) VALUES (?, ?, ?, ?)`, space, b.Epoch, b.Pub, b.Box); err != nil {
			return err
		}
	}
	if chain != nil && newKey > 0 && chain.Epoch == newKey && len(chain.Data) < 400 {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO vault_chain (space, epoch, data) VALUES (?, ?, ?)`, space, chain.Epoch, chain.Data); err != nil {
			return err
		}
		// The newest opens the ones before it, as far back as they're linked: sealed copies of those aren't needed any more.
		tx.Exec(`DELETE FROM vault_box WHERE space = ? AND epoch < ? AND EXISTS (SELECT 1 FROM vault_chain c WHERE c.space = vault_box.space AND c.epoch = vault_box.epoch + 1)`, space, newKey)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if space == "c" && len(entries) > 0 {
		s.vaultOn.Store(true)
	}
	if mode != "" { // (and here: whether anyone with the link may join)
		return s.UpdateSettings(func(st *Settings) error { st.InviteOnly = mode == "private"; return nil })
	}
	return nil
}

// vaultView: a space since an entry the app has: what's new, the keys sealed
// for these holders, and who has none of the newest yet.
func (s *Store) vaultView(space string, since int64, pubs []string) map[string]any {
	entries := []vaultEntry{}
	if rows, err := s.db.Query(`SELECT body, sig FROM vault_log WHERE space = ? AND seq > ? ORDER BY seq`, space, since); err == nil {
		for rows.Next() {
			var e vaultEntry
			if rows.Scan(&e.Body, &e.Sig) == nil {
				entries = append(entries, e)
			}
		}
		rows.Close()
	}
	boxes := []vaultBox{}
	for _, p := range pubs {
		if rows, err := s.db.Query(`SELECT epoch, pub, box FROM vault_box WHERE space = ? AND pub = ? ORDER BY epoch`, space, p); err == nil {
			for rows.Next() {
				var b vaultBox
				if rows.Scan(&b.Epoch, &b.Pub, &b.Box) == nil {
					boxes = append(boxes, b)
				}
			}
			rows.Close()
		}
	}
	chains := []vaultChain{}
	if rows, err := s.db.Query(`SELECT epoch, data FROM vault_chain WHERE space = ? ORDER BY epoch`, space); err == nil {
		for rows.Next() {
			var c vaultChain
			if rows.Scan(&c.Epoch, &c.Data) == nil {
				chains = append(chains, c)
			}
		}
		rows.Close()
	}
	seq, _ := s.vaultTop(space)
	return map[string]any{"seq": seq, "entries": entries, "boxes": boxes, "chains": chains, "have": s.vaultHave(space)}
}

// vaultHave: who has the space's newest key (the first few letters are
// enough to tell), so an app that has it can hand it to those who don't.
func (s *Store) vaultHave(space string) []string {
	out := []string{}
	rows, err := s.db.Query(`SELECT pub FROM vault_box WHERE space = ?1 AND epoch = (SELECT MAX(epoch) FROM vault_box WHERE space = ?1)`, space)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if rows.Scan(&p) == nil {
			out = append(out, p)
		}
	}
	return out
}

// vaultDrop: a room is gone, and its record with it.
func (s *Store) vaultDrop(room int64) {
	sp := "r" + strconv.FormatInt(room, 10)
	s.db.Exec(`DELETE FROM vault_log WHERE space = ?; DELETE FROM vault_box WHERE space = ?; DELETE FROM vault_chain WHERE space = ?`, sp, sp, sp)
}

// Knock: m has a room's password: their app signed for this very moment with
// the key made from it (the room's door). From then on they may go in.
func (s *Store) Knock(m Member, id int64, challenge, sig string) error {
	var private, door string
	if err := s.db.QueryRow(`SELECT private, door FROM rooms WHERE id = ?`, id).Scan(&private, &door); err != nil {
		return errNotFound
	}
	var d struct {
		Pub string `json:"pub"`
	}
	if private != "password" || json.Unmarshal([]byte(door), &d) != nil {
		return errors.New("that room has no password")
	}
	pub, err1 := base64.RawURLEncoding.DecodeString(d.Pub)
	b, err2 := base64.RawURLEncoding.DecodeString(sig)
	if err1 != nil || err2 != nil || len(pub) != ed25519.PublicKeySize || !useChallenge(challenge) ||
		!ed25519.Verify(pub, []byte("eris-knock-v1|"+strconv.FormatInt(id, 10)+"|"+s.keyOf(m.ID)+"|"+challenge), b) {
		return errors.New("wrong room password")
	}
	_, err := s.db.Exec(`INSERT OR IGNORE INTO room_access (room_id, member_id) VALUES (?, ?)`, id, m.ID)
	return err
}

func vaultRoutes(mux *http.ServeMux, store *Store, hub *Hub) {
	with := func(f func(http.ResponseWriter, *http.Request, Member)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			m, ok := authed(store, r)
			if !ok {
				writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
				return
			}
			f(w, r, m)
		}
	}
	mux.HandleFunc("GET /api/vault", with(func(w http.ResponseWriter, r *http.Request, m Member) {
		q := r.URL.Query()
		pubs := []string{store.keyOf(m.ID)}
		for _, p := range q["as"] {
			if vaultKey.MatchString(p) && len(pubs) < 5 {
				pubs = append(pubs, p)
			}
		}
		out := map[string]any{}
		for space, v := range q {
			if _, ok := store.vaultRoom(m, space); ok && len(out) < 500 {
				since, _ := strconv.ParseInt(v[0], 10, 64)
				out[space] = store.vaultView(space, since, pubs)
			}
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /api/vault/{space}", with(func(w http.ResponseWriter, r *http.Request, m Member) {
		space := r.PathValue("space")
		room, ok := store.vaultRoom(m, space)
		if !ok {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": errLocked.Error()})
			return
		}
		var in struct {
			Entries []vaultEntry `json:"entries"`
			Boxes   []vaultBox   `json:"boxes"`
			Chain   *vaultChain  `json:"chain"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
			return
		}
		was := store.locked()
		if err := store.vaultPut(m, space, in.Entries, in.Boxes, in.Chain); err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, errVaultRace) {
				status = http.StatusConflict
			}
			writeJSON(w, status, map[string]any{"error": err.Error()})
			return
		}
		seq, _ := store.vaultTop(space)
		msg := encode(map[string]any{"type": "vault", "space": space, "seq": seq, "started": !was && store.locked()})
		if room == 0 {
			hub.broadcast(msg)
		} else {
			hub.toRoom(room, msg)
		}
		writeJSON(w, http.StatusOK, map[string]any{"seq": seq})
	}))
	// Invites, by whoever may make them (perms.go). The code is the invite's
	// public key; its secret is only ever in the link.
	mux.HandleFunc("POST /api/invites", with(func(w http.ResponseWriter, r *http.Request, m Member) {
		var in struct {
			Code  string `json:"code"`
			Hours int    `json:"hours"`
			Uses  int    `json:"uses"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || !vaultKey.MatchString(in.Code) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
			return
		}
		if !store.can(m, PermInvite) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "you can't make invites here"})
			return
		}
		inv, err := store.createInvite(m, in.Code, in.Hours, in.Uses)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, inv)
	}))
	mux.HandleFunc("GET /api/invites", with(func(w http.ResponseWriter, r *http.Request, m Member) {
		if !store.can(m, PermInvite) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "you can't make invites here"})
			return
		}
		list, err := store.Invites()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		if !store.isAdmin(m) { // (only their own)
			mine := []Invite{}
			for _, i := range list {
				if i.By == m.ID {
					mine = append(mine, i)
				}
			}
			list = mine
		}
		writeJSON(w, http.StatusOK, list)
	}))
	mux.HandleFunc("DELETE /api/invites/{code}", with(func(w http.ResponseWriter, r *http.Request, m Member) {
		var by int64
		store.db.QueryRow(`SELECT by FROM invites WHERE code = ?`, r.PathValue("code")).Scan(&by)
		if !store.isAdmin(m) && by != m.ID {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": errNotYours.Error()})
			return
		}
		store.RevokeInvite(r.PathValue("code"))
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
}
