package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

// The shared example: app/src/lib/efile.test.mjs must make the same bytes.
func efileExample() (string, []byte) {
	k := make([]byte, 32)
	for i := range k {
		k[i] = byte(i)
	}
	plain := make([]byte, efileChunk+5)
	for i := range plain {
		plain[i] = byte(i % 251)
	}
	return base64.RawURLEncoding.EncodeToString(k), plain
}

const efileExampleSHA = "f9143edb027b8fe5a571800dc784946b3f71922387f7ce1e587e18e013778ecd"

func TestEfileRoundTrip(t *testing.T) {
	key := newFileKey()
	for _, n := range []int{0, 1, efileChunk - 1, efileChunk, efileChunk + 1, 3*efileChunk + 5} {
		plain := bytes.Repeat([]byte{7}, n)
		sealed, err := efileSeal(key, plain)
		if err != nil || int64(len(sealed)) != efileSize(int64(n)) {
			t.Fatalf("%d bytes: sealed %d, want %d (%v)", n, len(sealed), efileSize(int64(n)), err)
		}
		back, err := efileOpen(key, sealed)
		if err != nil || !bytes.Equal(back, plain) {
			t.Fatalf("%d bytes: round trip failed: %v", n, err)
		}
	}
}

func TestEfileRefusesChanges(t *testing.T) {
	key := newFileKey()
	plain := bytes.Repeat([]byte("eris"), efileChunk/2) // two pieces
	sealed, _ := efileSeal(key, plain)
	flipped := bytes.Clone(sealed)
	flipped[10] ^= 1
	piece := efileChunk + efileTag
	swapped := append(bytes.Clone(sealed[piece:]), sealed[:piece]...)
	for name, bad := range map[string][]byte{
		"a changed byte":      flipped,
		"the last piece gone": sealed[:piece],
		"pieces swapped":      swapped,
		"cut mid-piece":       sealed[:len(sealed)-3],
	} {
		if _, err := efileOpen(key, bad); err == nil {
			t.Errorf("%s: opened anyway", name)
		}
	}
	if _, err := efileOpen(newFileKey(), sealed); err == nil {
		t.Error("another key opened it")
	}
}

func TestEfileExample(t *testing.T) {
	key, plain := efileExample()
	sealed, err := efileSeal(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(sealed)
	if got := hex.EncodeToString(sum[:]); got != efileExampleSHA {
		t.Fatalf("the shared example's sealed bytes: sha256 %s, want %s", got, efileExampleSHA)
	}
}
