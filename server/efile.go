package main

// Encrypted files (DESIGN.md 16.28): files kept in outside storage are
// encrypted by the apps before they leave, so the storage only ever holds
// unreadable data. The server makes each file's key and keeps it; members
// get it with the file's details. The same format holds the server's
// nightly backups (backup.go), with the server's own backup key.
//
// The format: the file in pieces of 1 MiB (the last one shorter; an empty
// file is one empty piece), each sealed with AES-256-GCM. Piece i's nonce is
// i as 8 big-endian bytes, three zero bytes, then 1 for the last piece and 0
// otherwise: pieces can't be swapped, dropped or cut off unnoticed. Each
// piece grows by GCM's 16-byte tag; nothing else is added. The apps' side
// is app/src/lib/efile.js; efile_test.go checks both give the same bytes.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
)

const (
	efileChunk = 1 << 20
	efileTag   = 16
)

// efileChunks: how many pieces a file of n bytes is in.
func efileChunks(n int64) int64 {
	if n <= 0 {
		return 1
	}
	return (n + efileChunk - 1) / efileChunk
}

// efileSize: the encrypted size of a file of n bytes.
func efileSize(n int64) int64 { return n + efileTag*efileChunks(n) }

func efileNonce(i int64, last bool) []byte {
	n := make([]byte, 12)
	binary.BigEndian.PutUint64(n, uint64(i))
	if last {
		n[11] = 1
	}
	return n
}

// newFileKey: a new file's key, as the apps get it (base64url, 32 bytes).
func newFileKey() string {
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	return base64.RawURLEncoding.EncodeToString(k)
}

func efileAEAD(key string) (cipher.AEAD, error) {
	k, err := base64.RawURLEncoding.DecodeString(key)
	if err != nil || len(k) != 32 {
		return nil, errors.New("not a file key")
	}
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// efileSeal encrypts a whole file held in memory (backups: a few MB).
func efileSeal(key string, plain []byte) ([]byte, error) {
	g, err := efileAEAD(key)
	if err != nil {
		return nil, err
	}
	n := efileChunks(int64(len(plain)))
	out := make([]byte, 0, efileSize(int64(len(plain))))
	for i := int64(0); i < n; i++ {
		end := min((i+1)*efileChunk, int64(len(plain)))
		out = g.Seal(out, efileNonce(i, i == n-1), plain[i*efileChunk:end], nil)
	}
	return out, nil
}

// efileOpen decrypts a whole file; it fails on any change, swap or cut.
func efileOpen(key string, sealed []byte) ([]byte, error) {
	g, err := efileAEAD(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(sealed))
	for i := int64(0); ; i++ {
		piece := min(efileChunk+efileTag, len(sealed))
		if piece < efileTag {
			return nil, errors.New("the encrypted file is cut short")
		}
		last := piece == len(sealed)
		out, err = g.Open(out, efileNonce(i, last), sealed[:piece], nil)
		if err != nil {
			return nil, errors.New("the encrypted file is damaged or the key is wrong")
		}
		sealed = sealed[piece:]
		if last {
			return out, nil
		}
	}
}
