package main

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// AWS's published example of a signed link (S3 docs, "Authenticating
// Requests: Using Query Parameters"): the same inputs must give its signature.
func TestPresignAWSExample(t *testing.T) {
	ep, _ := url.Parse("https://examplebucket.s3.amazonaws.com")
	r := &r2Store{endpoint: ep, keyID: "AKIAIOSFODNN7EXAMPLE", secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", region: "us-east-1"}
	at := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	got := r.presign("GET", "", "test.txt", 86400*time.Second, -1, at)
	want := "https://examplebucket.s3.amazonaws.com/test.txt?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Credential=AKIAIOSFODNN7EXAMPLE%2F20130524%2Fus-east-1%2Fs3%2Faws4_request&X-Amz-Date=20130524T000000Z&X-Amz-Expires=86400&X-Amz-SignedHeaders=host&X-Amz-Signature=aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if got != want {
		t.Fatalf("signed link\n got %s\nwant %s", got, want)
	}
}

func TestLoadR2(t *testing.T) {
	p := t.TempDir() + "/r2.conf"
	os.WriteFile(p, []byte("# notes\naccount_id = x\nendpoint = https://acct.r2.cloudflarestorage.com\nfiles_bucket = f\nbackups_bucket = b\naccess_key_id = k\nsecret_access_key = s\n"), 0o600)
	r, err := loadR2(p, "FP")
	if err != nil || r.bucket != "f" || r.backups != "b" || r.keyID != "k" || r.secret != "s" || r.endpoint.Host != "acct.r2.cloudflarestorage.com" {
		t.Fatalf("loadR2: %+v %v", r, err)
	}
	if r.object("id1") != "FP/id1" {
		t.Fatal(r.object("id1"))
	}
	os.WriteFile(p, []byte("endpoint = http://x\nfiles_bucket = f\naccess_key_id = k\nsecret_access_key = s\n"), 0o600)
	if _, err := loadR2(p, "FP"); err == nil {
		t.Fatal("a plain http endpoint was accepted")
	}
}

// Against real storage, when its details are given (ERIS_R2_TEST=FILE): a
// signed upload of the agreed size works, a different size is refused, and
// the object can be sized, read through a signed link and removed.
func TestR2Live(t *testing.T) {
	path := os.Getenv("ERIS_R2_TEST")
	if path == "" {
		t.Skip("ERIS_R2_TEST not set")
	}
	r, err := loadR2(path, "eris-test")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	obj := r.object("live-" + randomToken(6))
	body := []byte("eris live test")
	put := func(n int64, b []byte) int {
		req, _ := newPut(r.presign("PUT", r.bucket, obj, time.Minute, n, time.Now()), b)
		res, err := r.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := put(int64(len(body))+1, body); c == 200 {
		t.Fatal("an upload of another size than signed was accepted")
	}
	if c := put(int64(len(body)), body); c != 200 {
		t.Fatalf("signed upload: %d", c)
	}
	if n, err := r.size(ctx, obj); err != nil || n != int64(len(body)) {
		t.Fatalf("size: %d %v", n, err)
	}
	res, err := r.client.Get(r.presign("GET", r.bucket, obj, time.Minute, -1, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	got.ReadFrom(res.Body)
	res.Body.Close()
	if got.String() != string(body) {
		t.Fatalf("read back %q", got.String())
	}
	if err := r.remove(ctx, r.bucket, obj); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.size(ctx, obj); n != -1 {
		t.Fatalf("still there after remove: %d", n)
	}
	if r.backups != "" {
		bo := r.object("live-backup-" + randomToken(6))
		if err := r.put(ctx, r.backups, bo, []byte("b")); err != nil {
			t.Fatal(err)
		}
		if err := r.remove(ctx, r.backups, bo); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasPrefix(obj, "eris-test/") {
		t.Fatal(obj)
	}
}

func newPut(u string, b []byte) (*http.Request, error) {
	req, err := http.NewRequest(http.MethodPut, u, bytes.NewReader(b))
	if err == nil {
		req.ContentLength = int64(len(b))
	}
	return req, err
}
