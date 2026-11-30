package main

import "testing"

func TestChips(t *testing.T) {
	s, owner, other := chatStore(t)
	h := newHub(s)
	tb := s.loadTable(1)
	do := func(m Member, op Op, runs bool) string {
		t.Helper()
		say, err := h.chipsOp(tb, m, op, runs)
		if err != nil {
			t.Fatalf("%s: %v", op.Op, err)
		}
		return say
	}
	// Table chips: 500 each, rebuys allowed.
	do(owner, Op{Op: "chips", Text: "table", N: 500, On: true}, true)
	do(other, Op{Op: "bet", N: 100}, false)
	do(owner, Op{Op: "bet", N: 100}, false)
	do(owner, Op{Op: "collect"}, false)
	if tb.Chips.Pot != 200 || h.balance(tb, other.ID) != 400 {
		t.Fatalf("pot %d, other has %d", tb.Chips.Pot, h.balance(tb, other.ID))
	}
	do(owner, Op{Op: "win", To: other.ID}, false)
	if tb.Chips.Pot != 0 || h.balance(tb, other.ID) != 600 {
		t.Fatal("the pot didn't go to the winner")
	}
	if _, err := h.chipsOp(tb, owner, Op{Op: "bet", N: 9999}, false); err == nil {
		t.Fatal("bet more than they have")
	}
	do(owner, Op{Op: "give", To: other.ID, N: 400}, false)
	if say := do(owner, Op{Op: "rebuy"}, false); say != "Owner went back to 500 chips (rebought 1x)" {
		t.Fatalf("rebuy: %q", say)
	}
	// Wallets: the server's own chips, kept per member.
	do(owner, Op{Op: "chips", Text: "wallet"}, true)
	if s.wallet(other.ID) != 1000 {
		t.Fatalf("a new wallet has %d", s.wallet(other.ID))
	}
	do(other, Op{Op: "bet", N: 1000}, false)
	if s.wallet(other.ID) != 0 {
		t.Fatal("the bet didn't leave the wallet")
	}
	if err := s.walletReset(other, other.ID); err == nil {
		t.Fatal("reset their own wallet without the rule")
	}
	s.SetWalletRules(WalletRules{Start: 50, SelfReset: true})
	if err := s.walletReset(other, other.ID); err != nil || s.wallet(other.ID) != 50 || s.walletResets(other.ID) != 1 {
		t.Fatal("self reset", err)
	}
	// Refill when empty, the next day.
	s.SetWalletRules(WalletRules{Start: 50, WhenEmpty: true})
	s.walletAdd(other.ID, -50)
	s.db.Exec(`UPDATE wallets SET refilled = refilled - 1 WHERE member_id = ?`, other.ID)
	if s.wallet(other.ID) != 50 {
		t.Fatal("an empty wallet didn't refill the next day")
	}
	// An admin refills someone's; a member can't refill someone else's.
	s.walletAdd(other.ID, -20)
	if err := s.walletReset(other, owner.ID); err == nil {
		t.Fatal("a member refilled someone else's wallet")
	}
	if err := s.walletReset(owner, other.ID); err != nil || s.wallet(other.ID) != 50 {
		t.Fatal("admin refill", err)
	}
}
