package main

// Invites (DESIGN.md 16.24, audit 6), as Discord's: a join link that runs
// out after a time, a number of uses, or both. With "only by invite" on, a
// new member needs one (members already in are unaffected, and the owner
// code always works); off, a plain join link works as before.

import (
	"errors"
	"fmt"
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

const (
	maxInviteHours = 24 * 365
	maxInviteUses  = 1000
	maxOpenInvites = 10 // for each member who isn't an administrator: every invite stays in the record for good
)

// inviteRule: how far a member's invites may go (DESIGN.md 16.65): the widest
// of what their roles allow. The apps hold to the same (record.mjs).
type inviteRule struct {
	any     bool // may invite at all
	forever bool // also without an end, whatever the limits
	hours   int  // the longest (0: any)
	uses    int  // the most (0: any)
}

func (r inviteRule) allows(hours, uses int) bool {
	if r.forever {
		return true
	}
	return r.any && hours > 0 && (r.hours == 0 || hours <= r.hours) && (r.uses == 0 || (uses > 0 && uses <= r.uses))
}

// within: a role with these limits gives nothing the rule doesn't have.
func (r inviteRule) within(hours, uses int) bool {
	wide := func(have, want int) bool { return have == 0 || (want > 0 && want <= have) }
	return r.forever || (r.any && wide(r.hours, hours) && wide(r.uses, uses))
}

func (s *Store) inviteRule(m Member) inviteRule {
	if s.isAdmin(m) {
		return inviteRule{any: true, forever: true}
	}
	var r inviteRule
	roles, _ := s.Roles()
	mine := map[int64]bool{}
	for _, id := range s.rolesOf(m.ID) {
		mine[id] = true
	}
	for _, x := range roles {
		if !x.Everyone && !mine[x.ID] {
			continue
		}
		if x.Perms&PermInviteForever != 0 {
			r.any, r.forever = true, true
		}
		if x.Perms&PermInvite == 0 {
			continue
		}
		if !r.any || (r.hours != 0 && (x.InviteHours == 0 || x.InviteHours > r.hours)) {
			r.hours = x.InviteHours
		}
		if !r.any || (r.uses != 0 && (x.InviteUses == 0 || x.InviteUses > r.uses)) {
			r.uses = x.InviteUses
		}
		r.any = true
	}
	return r
}

// noFreeInvites: the server is private now: everyone's role may no longer
// invite, and the invites of those who aren't administrators end.
func (s *Store) noFreeInvites() {
	s.db.Exec(`UPDATE roles SET perms = perms & ~? WHERE everyone = 1`, int64(PermInvite|PermInviteForever))
	list, _ := s.Invites()
	for _, i := range list {
		if m, ok := s.ByID(i.By); !ok || !s.isAdmin(m) {
			s.RevokeInvite(i.Code)
		}
	}
}

// CreateInvite: valid for hours (0: no limit) and uses (0: no limit).
func (s *Store) CreateInvite(by Member, hours, uses int) (Invite, error) {
	return s.createInvite(by, randomToken(9), hours, uses)
}

func (s *Store) createInvite(by Member, code string, hours, uses int) (Invite, error) {
	if hours < 0 || hours > maxInviteHours || uses < 0 || uses > maxInviteUses {
		return Invite{}, errors.New("an invite lasts up to a year and up to 1,000 uses")
	}
	if rule := s.inviteRule(by); !rule.allows(hours, uses) {
		return Invite{}, errors.New("your roles here don't allow an invite that lasts that long, or for that many people")
	}
	if !s.isAdmin(by) {
		var n int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM invites WHERE by = ? AND uses_left != 0 AND (expires = 0 OR expires >= ?)`, by.ID, time.Now().Unix()).Scan(&n)
		if n >= maxOpenInvites {
			return Invite{}, fmt.Errorf("you have %d invites open: take one back first (the server's settings, Joining and invites)", n)
		}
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
