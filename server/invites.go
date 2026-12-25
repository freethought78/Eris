package main

// Invites (DESIGN.md 16.24, audit 6), as Discord's: a join link that runs
// out after a time, a number of uses, or both. With "only by invite" on, a
// new member needs one (members already in are unaffected, and the owner
// code always works); off, a plain join link works as before.

import (
	"errors"
	"time"
)

type Invite struct {
	Code     string `json:"code"`
	By       int64  `json:"by"`
	Created  int64  `json:"created"`   // Unix seconds
	Expires  int64  `json:"expires"`   // Unix seconds; 0: never
	UsesLeft int    `json:"uses_left"` // -1: no limit
	Used     int    `json:"used"`
}

var errInvite = errors.New("this server takes new members by invite only, and that invite is missing, used up or out of date: ask for a new one")

func (s *Store) initInvites() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS invites (
		code TEXT PRIMARY KEY, by INTEGER NOT NULL, created INTEGER NOT NULL,
		expires INTEGER NOT NULL DEFAULT 0, uses_left INTEGER NOT NULL DEFAULT -1, used INTEGER NOT NULL DEFAULT 0)`)
	return err
}

// CreateInvite: valid for hours (0: no limit) and uses (0: no limit).
func (s *Store) CreateInvite(by Member, hours, uses int) (Invite, error) {
	return s.createInvite(by, randomToken(9), hours, uses)
}

func (s *Store) createInvite(by Member, code string, hours, uses int) (Invite, error) {
	if hours < 0 || hours > 24*365 || uses < 0 || uses > 1000 {
		return Invite{}, errors.New("an invite lasts up to a year and up to 1,000 uses")
	}
	now := time.Now()
	inv := Invite{Code: code, By: by.ID, Created: now.Unix(), UsesLeft: -1}
	if hours > 0 {
		inv.Expires = now.Add(time.Duration(hours) * time.Hour).Unix()
	}
	if uses > 0 {
		inv.UsesLeft = uses
	}
	_, err := s.db.Exec(`INSERT INTO invites (code, by, created, expires, uses_left) VALUES (?, ?, ?, ?, ?)`, inv.Code, inv.By, inv.Created, inv.Expires, inv.UsesLeft)
	return inv, err
}

// Invites: the ones still usable (spent and out-of-date ones are removed).
func (s *Store) Invites() ([]Invite, error) {
	s.db.Exec(`DELETE FROM invites WHERE uses_left = 0 OR (expires > 0 AND expires < ?)`, time.Now().Unix())
	rows, err := s.db.Query(`SELECT code, by, created, expires, uses_left, used FROM invites ORDER BY created DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invite{}
	for rows.Next() {
		var i Invite
		if rows.Scan(&i.Code, &i.By, &i.Created, &i.Expires, &i.UsesLeft, &i.Used) == nil {
			out = append(out, i)
		}
	}
	return out, rows.Err()
}

func (s *Store) RevokeInvite(code string) error {
	_, err := s.db.Exec(`DELETE FROM invites WHERE code = ?`, code)
	return err
}

// useInvite takes one use of an invite (call with s.mu held).
func (s *Store) useInvite(code string) bool {
	if code == "" {
		return false
	}
	res, err := s.db.Exec(`UPDATE invites SET used = used + 1, uses_left = CASE WHEN uses_left > 0 THEN uses_left - 1 ELSE uses_left END
		WHERE code = ? AND uses_left != 0 AND (expires = 0 OR expires >= ?)`, code, time.Now().Unix())
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}
