package main

// Chips: play money (DESIGN.md 14). A table's creator picks: its own chips
// (each player starts with Start, gone with the table), or the server-wide
// wallets (one per member, kept on the server; the server's owner picks how
// they refill). Bets go in front of you, then into the pot; the pot goes to
// whoever wins it. Chips are never bought, and never cashed out or exchanged
// for anything.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// Chips is a table's play money.
type Chips struct {
	Mode   string         `json:"mode"`             // "table" (its own chips) or "wallet" (the server-wide wallets)
	Start  int            `json:"start"`            // table chips: each player's starting stack
	Rebuy  bool           `json:"rebuy,omitempty"`  // table chips: players may go back to the start
	Stacks map[string]int `json:"stacks,omitempty"` // table chips: member id -> chips
	Bets   map[string]int `json:"bets,omitempty"`   // in front of each player this round
	Pot    int            `json:"pot"`
	Rebuys map[string]int `json:"rebuys,omitempty"` // how often each went back to the start
}

// WalletRules: how the server-wide wallets work (the owner's choice).
type WalletRules struct {
	Start     int  `json:"start"`      // what a wallet starts with (and refills to)
	Daily     bool `json:"daily"`      // once a day, wallets below Start are topped up to it
	WhenEmpty bool `json:"when_empty"` // an empty wallet refills (once a day)
	AskAdmin  bool `json:"ask_admin"`  // members may ask an admin for a refill
	SelfReset bool `json:"self_reset"` // members may reset their own wallet whenever they like
}

func (s *Store) walletRules() WalletRules {
	st := s.Settings()
	if st.Wallet == nil {
		return WalletRules{Start: 1000, WhenEmpty: true, AskAdmin: true}
	}
	r := *st.Wallet
	if r.Start <= 0 {
		r.Start = 1000
	}
	return r
}

// SetWalletRules: the owner's choice of how wallets refill.
func (s *Store) SetWalletRules(r WalletRules) error {
	r.Start = min(max(r.Start, 1), 1_000_000_000)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.Wallet = &r
	return s.saveSettings()
}

func (s *Store) initWallets() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS wallets (member_id INTEGER PRIMARY KEY, chips INTEGER NOT NULL,
		refilled INTEGER NOT NULL DEFAULT 0, resets INTEGER NOT NULL DEFAULT 0, asked INTEGER NOT NULL DEFAULT 0)`)
	return err
}

func dayNumber() int64 { return time.Now().Unix() / 86400 }

// wallet: a member's chips, after any refill the rules give them.
func (s *Store) wallet(id int64) int {
	r := s.walletRules()
	var chips int
	var refilled int64
	if s.db.QueryRow(`SELECT chips, refilled FROM wallets WHERE member_id = ?`, id).Scan(&chips, &refilled) != nil {
		s.db.Exec(`INSERT OR IGNORE INTO wallets (member_id, chips, refilled) VALUES (?, ?, ?)`, id, r.Start, dayNumber())
		return r.Start
	}
	if refilled < dayNumber() && ((r.Daily && chips < r.Start) || (r.WhenEmpty && chips == 0)) {
		chips = r.Start
		s.db.Exec(`UPDATE wallets SET chips = ?, refilled = ? WHERE member_id = ?`, chips, dayNumber(), id)
	}
	return chips
}

// walletAdd moves chips into (or, negative, out of) a wallet.
func (s *Store) walletAdd(id int64, n int) error {
	have := s.wallet(id)
	if have+n < 0 {
		return fmt.Errorf("that's more chips than the wallet has (%d)", have)
	}
	_, err := s.db.Exec(`UPDATE wallets SET chips = chips + ? WHERE member_id = ?`, n, id)
	return err
}

// walletReset: a member resets their own wallet (if the rules allow), or an
// admin refills someone's (asked or not).
func (s *Store) walletReset(by Member, id int64) error {
	r := s.walletRules()
	if id != by.ID && !s.isAdmin(by) {
		return errors.New("only admins refill other people's wallets")
	}
	if id == by.ID && !r.SelfReset && !s.isAdmin(by) {
		return errors.New("this server doesn't let you reset your own wallet: ask an admin")
	}
	s.wallet(id)
	_, err := s.db.Exec(`UPDATE wallets SET chips = ?, resets = resets + 1, asked = 0 WHERE member_id = ?`, r.Start, id)
	return err
}

func (s *Store) walletAsk(id int64) error {
	if !s.walletRules().AskAdmin {
		return errors.New("this server doesn't take refill requests")
	}
	s.wallet(id)
	_, err := s.db.Exec(`UPDATE wallets SET asked = ? WHERE member_id = ?`, time.Now().Unix(), id)
	return err
}

// walletAsks: who has asked for a refill (for admins).
func (s *Store) walletAsks() []map[string]any {
	rows, err := s.db.Query(`SELECT member_id, chips, resets, asked FROM wallets WHERE asked > 0 ORDER BY asked`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, asked int64
		var chips, resets int
		if rows.Scan(&id, &chips, &resets, &asked) == nil {
			out = append(out, map[string]any{"member_id": id, "chips": chips, "resets": resets, "asked": asked})
		}
	}
	return out
}

func (s *Store) walletResets(id int64) int {
	var n int
	_ = s.db.QueryRow(`SELECT resets FROM wallets WHERE member_id = ?`, id).Scan(&n)
	return n
}

// --- At the table ---

func key(id int64) string { return strconv.FormatInt(id, 10) }

// balance: what a member has to bet at this table.
func (h *Hub) balance(t *Table, id int64) int {
	if t.Chips.Mode == "wallet" {
		return h.store.wallet(id)
	}
	if t.Chips.Stacks == nil {
		t.Chips.Stacks = map[string]int{}
	}
	if _, ok := t.Chips.Stacks[key(id)]; !ok {
		t.Chips.Stacks[key(id)] = t.Chips.Start
	}
	return t.Chips.Stacks[key(id)]
}

func (h *Hub) pay(t *Table, id int64, n int) error {
	if t.Chips.Mode == "wallet" {
		return h.store.walletAdd(id, n)
	}
	have := h.balance(t, id)
	if have+n < 0 {
		return fmt.Errorf("you have %d chips", have)
	}
	t.Chips.Stacks[key(id)] = have + n
	return nil
}

var chipOps = map[string]bool{"chips": true, "bet": true, "unbet": true, "collect": true, "win": true, "give": true, "rebuy": true, "chips-reset": true}

// chipsOp handles a table's chips; it says what to tell everyone.
func (h *Hub) chipsOp(t *Table, m Member, op Op, runs bool) (string, error) {
	name := func(id int64) string {
		if mm, ok := h.store.ByID(id); ok {
			return mm.Name
		}
		return "?"
	}
	if op.Op == "chips" { // chips on (the table's own, or the wallets) or off
		if !runs && t.seatOf(m.ID) < 0 {
			return "", errors.New("sit at the table (or run it) to set its chips")
		}
		switch op.Text {
		case "off":
			t.Chips = nil
			return m.Name + " put the chips away", nil
		case "wallet":
			t.Chips = &Chips{Mode: "wallet"}
			return m.Name + " set this table to play with everyone's wallet", nil
		default:
			start := op.N
			if start <= 0 {
				start = 1000
			}
			t.Chips = &Chips{Mode: "table", Start: start, Rebuy: op.On}
			return fmt.Sprintf("%s gave everyone %d chips at this table", m.Name, start), nil
		}
	}
	c := t.Chips
	if c == nil {
		return "", errors.New("this table has no chips: + Add, Chips")
	}
	if c.Bets == nil {
		c.Bets = map[string]int{}
	}
	n := op.N
	switch op.Op {
	case "bet":
		if n <= 0 {
			return "", errors.New("bet a number of chips")
		}
		if err := h.pay(t, m.ID, -n); err != nil {
			return "", err
		}
		c.Bets[key(m.ID)] += n
		return fmt.Sprintf("%s bet %d (%d in front of them)", m.Name, n, c.Bets[key(m.ID)]), nil
	case "unbet": // taking your bet back (before it's collected)
		b := c.Bets[key(m.ID)]
		if b == 0 {
			return "", nil
		}
		delete(c.Bets, key(m.ID))
		return m.Name + " took their bet back", h.pay(t, m.ID, b)
	case "collect":
		total := 0
		for k, b := range c.Bets {
			total += b
			delete(c.Bets, k)
		}
		c.Pot += total
		return fmt.Sprintf("%s put the bets in the pot (%d in it)", m.Name, c.Pot), nil
	case "win": // the pot (or N of it) to To
		if n <= 0 || n > c.Pot {
			n = c.Pot
		}
		if n == 0 {
			return "", errors.New("the pot is empty")
		}
		if err := h.pay(t, op.To, n); err != nil {
			return "", err
		}
		c.Pot -= n
		return fmt.Sprintf("%s won %d", name(op.To), n), nil
	case "give":
		if n <= 0 || op.To == m.ID {
			return "", errors.New("give someone else a number of chips")
		}
		if err := h.pay(t, m.ID, -n); err != nil {
			return "", err
		}
		if err := h.pay(t, op.To, n); err != nil {
			h.pay(t, m.ID, n)
			return "", err
		}
		return fmt.Sprintf("%s gave %s %d chips", m.Name, name(op.To), n), nil
	case "rebuy": // back to the start (table chips), or the wallet's own reset
		if c.Mode == "wallet" {
			if err := h.store.walletReset(m, m.ID); err != nil {
				return "", err
			}
			return fmt.Sprintf("%s reset their wallet (%d times now)", m.Name, h.store.walletResets(m.ID)), nil
		}
		if !c.Rebuy && !runs {
			return "", errors.New("this table doesn't allow going back to the start")
		}
		if h.balance(t, m.ID) >= c.Start {
			return "", errors.New("you have at least the starting stack")
		}
		c.Stacks[key(m.ID)] = c.Start
		if c.Rebuys == nil {
			c.Rebuys = map[string]int{}
		}
		c.Rebuys[key(m.ID)]++
		return fmt.Sprintf("%s went back to %d chips (rebought %dx)", m.Name, c.Start, c.Rebuys[key(m.ID)]), nil
	case "chips-reset":
		if !runs {
			return "", errors.New("only those who run the table reset its chips")
		}
		if c.Mode == "wallet" {
			return "", errors.New("wallets are reset by the server's admins")
		}
		c.Stacks, c.Bets, c.Pot, c.Rebuys = map[string]int{}, map[string]int{}, 0, nil
		return m.Name + " gave everyone their starting chips again", nil
	}
	return "", fmt.Errorf("unknown move %q", op.Op)
}

// chipsView: the table's chips as everyone sees them, with the seated
// players' balances (wallets are read from the server).
func (h *Hub) chipsView(t *Table) map[string]any {
	c := t.Chips
	if c == nil {
		return nil
	}
	bal := map[string]int{}
	for _, s := range t.Seats {
		if s.Member != 0 {
			bal[key(s.Member)] = h.balance(t, s.Member)
		}
	}
	for k := range c.Bets {
		id, _ := strconv.ParseInt(k, 10, 64)
		bal[k] = h.balance(t, id)
	}
	return map[string]any{"mode": c.Mode, "start": c.Start, "rebuy": c.Rebuy, "bets": c.Bets, "pot": c.Pot, "balances": bal, "rebuys": c.Rebuys}
}

// walletMsg: your wallet, resetting it or asking for a refill; for admins,
// the requests and refilling; for the owner, the rules.
func (h *Hub) walletMsg(c *client, in inMsg) {
	me := c.who()
	fail := func(err error) { c.send <- encode(map[string]any{"type": "error", "error": err.Error()}) }
	tell := func() {
		r := h.store.walletRules()
		msg := map[string]any{"type": "wallet", "chips": h.store.wallet(me.ID), "resets": h.store.walletResets(me.ID), "rules": r}
		if h.store.isAdmin(me) {
			msg["asks"] = h.store.walletAsks()
		}
		c.send <- encode(msg)
	}
	switch in.Type {
	case "wallet-get", "wallet-asks":
	case "wallet-reset":
		if err := h.store.walletReset(me, me.ID); err != nil {
			fail(err)
			return
		}
	case "wallet-ask":
		if err := h.store.walletAsk(me.ID); err != nil {
			fail(err)
			return
		}
		h.toAdmins(encode(map[string]any{"type": "wallet-asked", "member_id": me.ID}))
	case "wallet-refill":
		if err := h.store.walletReset(me, in.ID); err != nil {
			fail(err)
			return
		}
		h.toMember(in.ID, encode(map[string]any{"type": "wallet-refilled", "by": me.Name}))
	case "wallet-rules":
		if me.Role != "owner" {
			fail(errors.New("only the server's owner sets how wallets refill"))
			return
		}
		var r WalletRules
		if err := json.Unmarshal(in.Data, &r); err != nil {
			fail(errors.New("rules the server doesn't understand"))
			return
		}
		if err := h.store.SetWalletRules(r); err != nil {
			fail(err)
			return
		}
	}
	tell()
}

// toAdmins sends a message to every connected administrator.
func (h *Hub) toAdmins(msg []byte) {
	h.mu.Lock()
	var ids []int64
	for id := range h.clients {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	for _, id := range ids {
		if m, ok := h.store.ByID(id); ok && h.store.isAdmin(m) {
			h.toMember(id, msg)
		}
	}
}
