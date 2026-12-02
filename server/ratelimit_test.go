package main

import (
	"testing"
	"time"
)

// Too many tries (DESIGN.md 16.11): an address over its limit is refused
// until the window passes; others, and the PC itself, aren't.
func TestTriesLimit(t *testing.T) {
	tr := newTries(3, 50*time.Millisecond)
	for i := 0; i < 3; i++ {
		if tr.over("203.0.113.5") {
			t.Fatalf("refused at try %d", i+1)
		}
		tr.note("203.0.113.5")
	}
	if !tr.over("203.0.113.5") {
		t.Fatal("a fourth try allowed")
	}
	if tr.over("203.0.113.6") {
		t.Fatal("another address refused")
	}
	for i := 0; i < 10; i++ {
		tr.note("127.0.0.1")
	}
	if tr.over("127.0.0.1") {
		t.Fatal("this PC limited")
	}
	time.Sleep(60 * time.Millisecond)
	if tr.over("203.0.113.5") {
		t.Fatal("still refused after the window")
	}
}
