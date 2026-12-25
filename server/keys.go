package main

// A member's key pair (DESIGN.md 16.36): the account is a key pair the
// member holds (Ed25519); the server knows them by its public key. A device
// with the private key signs in by signing a one-time challenge, and gets a
// session of its own (a token, as members always had), so several devices
// are the same member at once. Existing members register their key, signed
// in with their token, the first time their app starts after the update.
//
// What's signed binds the server, so a signature for one server can't be
// passed on to sign in at another: "eris-key|<server>|<challenge>", where
// <server> is this server's certificate fingerprint (as desktop apps pin it)
// or "web:<name>" (its -web name, as browsers reach it).
//
//	GET  /api/key/challenge  a one-time challenge (2 minutes)
//	POST /api/key            {pubkey, challenge, sig, replace}: this member's key
//	                         (signed in); replace: a new key, and every other
//	                         session of theirs is signed out
//	POST /api/key/login      {pubkey, challenge, sig, version}: a session for
//	                         the member with that key
// POST /api/join also takes {pubkey, challenge, sig}: a key already a
// member's here signs in as that member instead of joining again.

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

// keyNames: what a signature may name as this server (main.go sets it).
var keyNames []string

var challenges = struct {
	sync.Mutex
	m map[string]time.Time
}{m: map[string]time.Time{}}

func newChallenge() string {
	c := randomToken(24)
	challenges.Lock()
	defer challenges.Unlock()
	now := time.Now()
	for k, t := range challenges.m {
		if now.After(t) {
			delete(challenges.m, k)
		}
	}
	if len(challenges.m) < 10000 {
		challenges.m[c] = now.Add(2 * time.Minute)
	}
	return c
}

// useChallenge: whether c was given out and not used yet (it can't be again).
func useChallenge(c string) bool {
	challenges.Lock()
	defer challenges.Unlock()
	t, ok := challenges.m[c]
	delete(challenges.m, c)
	return ok && time.Now().Before(t)
}

type keyProof struct {
	PubKey    string `json:"pubkey"`
	Challenge string `json:"challenge"`
	Sig       string `json:"sig"`
}

var errKeyProof = errors.New("the key's signature doesn't check out")

// check: the proof is a fresh challenge of ours, signed by that key, naming us.
func (p keyProof) check() (string, error) {
	pub, err := base64.RawURLEncoding.DecodeString(p.PubKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return "", errKeyProof
	}
	sig, err := base64.RawURLEncoding.DecodeString(p.Sig)
	if err != nil || !useChallenge(p.Challenge) {
		return "", errKeyProof
	}
	for _, name := range keyNames {
		if name != "" && ed25519.Verify(pub, []byte("eris-key|"+name+"|"+p.Challenge), sig) {
			return p.PubKey, nil
		}
	}
	return "", errKeyProof
}

func (s *Store) initKeys() error {
	if _, err := s.db.Exec(`ALTER TABLE members ADD COLUMN pubkey TEXT NOT NULL DEFAULT ''`); err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	_, err := s.db.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS members_pubkey ON members(pubkey) WHERE pubkey <> '';
		CREATE TABLE IF NOT EXISTS sessions (token_hash TEXT PRIMARY KEY, member_id INTEGER NOT NULL, created INTEGER NOT NULL);
		CREATE INDEX IF NOT EXISTS sessions_member ON sessions(member_id);`)
	return err
}

// byKey finds the member with that public key.
func (s *Store) byKey(pub string) (Member, bool) {
	var id int64
	if s.db.QueryRow(`SELECT id FROM members WHERE pubkey = ? AND removed = 0`, pub).Scan(&id) != nil {
		return Member{}, false
	}
	return s.ByID(id)
}

func (s *Store) keyOf(id int64) string {
	var k string
	_ = s.db.QueryRow(`SELECT pubkey FROM members WHERE id = ?`, id).Scan(&k)
	return k
}

// newSession: a token for one more device signed in as the member.
func (s *Store) newSession(id int64) (string, error) {
	t := randomToken(24)
	_, err := s.db.Exec(`INSERT INTO sessions (token_hash, member_id, created) VALUES (?, ?, ?)`, hashToken(t), id, time.Now().Unix())
	return t, err
}

// sessionMember: the member a session token belongs to, or 0.
func (s *Store) sessionMember(token string) int64 {
	var id int64
	_ = s.db.QueryRow(`SELECT member_id FROM sessions WHERE token_hash = ?`, hashToken(token)).Scan(&id)
	return id
}

// setKey gives the member that key. replace: their old key is gone, and
// every session but keep (the token asking) is signed out.
func (s *Store) setKey(id int64, pub string, replace bool, keep string) error {
	if other, ok := s.byKey(pub); ok && other.ID != id {
		return errors.New("that key is another member's here")
	}
	if !replace {
		res, err := s.db.Exec(`UPDATE members SET pubkey = ? WHERE id = ? AND (pubkey = '' OR pubkey = ?)`, pub, id, pub)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errors.New("this account already has another key: link this device from one that has it")
		}
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE members SET pubkey = ? WHERE id = ?`, pub, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sessions WHERE member_id = ? AND token_hash <> ?`, id, hashToken(keep)); err != nil {
		return err
	}
	// The token from before keys, unless it's the one asking.
	if _, err := tx.Exec(`UPDATE members SET token_hash = ? WHERE id = ? AND token_hash <> ?`, "replaced:"+randomToken(16), id, hashToken(keep)); err != nil {
		return err
	}
	return tx.Commit()
}

func keyRoutes(mux *http.ServeMux, store *Store, hub *Hub) {
	mux.HandleFunc("GET /api/key/challenge", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"challenge": newChallenge()})
	})
	mux.HandleFunc("POST /api/key", func(w http.ResponseWriter, r *http.Request) {
		m, ok := authed(store, r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unknown member token"})
			return
		}
		var in struct {
			keyProof
			Replace bool `json:"replace"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
			return
		}
		pub, err := in.check()
		if err == nil {
			token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			err = store.setKey(m.ID, pub, in.Replace, token)
		}
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		hub.memberChanged(m.ID) // (everyone's app has to know the key: vault.go)
		if in.Replace {
			hub.kickOthers(m.ID, r.Header.Get("Authorization"), "this account's key was replaced on another device: link this one again")
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/key/login", func(w http.ResponseWriter, r *http.Request) {
		ip := hostOf(r.RemoteAddr)
		if badAuthTries.over(ip) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "too many tries from your address: wait a few minutes"})
			return
		}
		var in keyProof
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
			return
		}
		pub, err := in.check()
		m, ok := store.byKey(pub)
		if err != nil || !ok {
			badAuthTries.note(ip)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "no member here has that key"})
			return
		}
		if store.banned(ip) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": errBanned.Error()})
			return
		}
		token, err := store.newSession(m.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "couldn't sign in"})
			return
		}
		hub.toMember(m.ID, encode(map[string]any{"type": "device", "text": "Your account just signed in on another device."}))
		writeJSON(w, http.StatusOK, map[string]any{"token": token, "member": m})
	})
}
