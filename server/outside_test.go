package main

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"
)

// Without network: a server without outside storage says so; an upload still
// on the way can't be sent with a message; one member can't hold more than
// maxWaiting uploads open.
func TestOutsideFileSlots(t *testing.T) {
	s, owner, _ := chatStore(t)
	if _, err := s.NewOutsideFile(owner, "a.png", "image/png", 10, 1<<20); err != errNotFound {
		t.Fatalf("no outside storage: %v", err)
	}
	ep, _ := url.Parse("https://acct.r2.cloudflarestorage.com")
	s.r2 = &r2Store{endpoint: ep, bucket: "f", keyID: "k", secret: "s", region: "auto", prefix: "FP"}
	if _, err := s.NewOutsideFile(owner, "big", "", 2<<20, 1<<20); err == nil {
		t.Fatal("a file over the limit got a place")
	}
	f, err := s.NewOutsideFile(owner, `..\..\x.png`, "image/png", 10, 1<<20)
	if err != nil || f.Key == "" || f.Name != "x.png" {
		t.Fatalf("slot: %+v %v", f, err)
	}
	rooms, _ := s.Rooms(owner)
	if _, err := s.AddMessage(owner, rooms[0].ID, "", []string{f.ID}, 0); err == nil {
		t.Fatal("an upload still on the way was sent with a message")
	}
	for i := 1; i < maxWaiting; i++ {
		if _, err := s.NewOutsideFile(owner, "x", "", 1, 1<<20); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.NewOutsideFile(owner, "x", "", 1, 1<<20); err == nil {
		t.Fatal("more uploads on the way than allowed")
	}
}

// Against real storage (ERIS_R2_TEST=FILE): the whole way a file goes, and a
// backup that opens again with its key.
func TestOutsideFileLive(t *testing.T) {
	path := os.Getenv("ERIS_R2_TEST")
	if path == "" {
		t.Skip("ERIS_R2_TEST not set")
	}
	s, owner, other := chatStore(t)
	r, err := loadR2(path, "eris-test-"+randomToken(6))
	if err != nil {
		t.Fatal(err)
	}
	s.r2 = r
	ctx := context.Background()
	plain := []byte("a picture, say")
	upload := func(f FileInfo, body []byte) {
		req, _ := newPut(r.presign(http.MethodPut, r.bucket, r.object(f.ID), time.Minute, efileSize(f.Size), time.Now()), body)
		res, err := r.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	// Whole: it can be sent, and members get its key.
	f, _ := s.NewOutsideFile(owner, "p.png", "image/png", int64(len(plain)), 1<<20)
	sealed, _ := efileSeal(f.Key, plain)
	upload(f, sealed)
	if _, err := s.FinishOutsideFile(ctx, other, f.ID); err == nil {
		t.Fatal("someone else finished the upload")
	}
	if _, err := s.FinishOutsideFile(ctx, owner, f.ID); err != nil {
		t.Fatal(err)
	}
	rooms, _ := s.Rooms(owner)
	msg, err := s.AddMessage(owner, rooms[0].ID, "", []string{f.ID}, 0)
	if err != nil || len(msg.Files) != 1 || msg.Files[0].Key != f.Key {
		t.Fatalf("message: %+v %v", msg, err)
	}
	if got, _, err := s.File(f.ID); err != nil || got.stored != "r2" {
		t.Fatalf("file: %+v %v", got, err)
	}
	// Not whole (a piece missing): thrown away, from the storage too.
	g, _ := s.NewOutsideFile(owner, "q.png", "image/png", int64(len(plain)), 1<<20)
	upload(g, make([]byte, efileSize(g.Size)-1)) // refused: not the signed size
	if _, err := s.FinishOutsideFile(ctx, owner, g.ID); err == nil {
		t.Fatal("an upload that never arrived was accepted")
	}
	// Removed with its message: gone from the storage.
	s.removeFiles([]string{f.ID})
	deadline := time.Now().Add(20 * time.Second)
	for {
		n, _ := r.size(ctx, r.object(f.ID))
		if n == -1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("still in the storage after removing")
		}
		time.Sleep(200 * time.Millisecond)
	}
	// A backup: sent encrypted, and it opens with the key.
	if r.backups != "" {
		now := time.Now()
		if err := s.backup(r, now); err != nil {
			t.Fatal(err)
		}
		name := r.object("eris-" + now.UTC().Format("2006-01-02") + ".db.enc")
		res, err := r.client.Get(r.presign(http.MethodGet, r.backups, name, time.Minute, -1, time.Now()))
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("backup fetch: %v", err)
		}
		dir := t.TempDir()
		enc := dir + "/b.db.enc"
		out, _ := os.Create(enc)
		out.ReadFrom(res.Body)
		out.Close()
		res.Body.Close()
		db, err := openBackup(enc, s.backupKeyPath())
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(db); len(b) < 100 || string(b[:15]) != "SQLite format 3" {
			t.Fatalf("the opened backup isn't a database (%d bytes)", len(b))
		}
		r.remove(ctx, r.backups, name)
	}
}
